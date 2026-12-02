package httpserver

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/eternasuno/lantern/internal/domain"
)

func TestKindleSettingsUpdate(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	body := map[string]any{
		"kindleEmail": "reader@kindle.com",
		"language":    "ja",
		"schedule":    map[string]any{"hour": 9, "minute": 30, "timezone": "Asia/Shanghai"},
	}

	requireAPIError(t, h.authed(http.MethodPut, "/api/settings/kindle", body), http.StatusUnprocessableEntity, "SMTPNotConfigured")

	requireStatus(t, h.authed(http.MethodPut, "/api/settings/services/smtp", map[string]any{
		"senderEmail": "reader@example.com",
		"host":        "smtp.example.com",
		"port":        465,
		"security":    "tls",
		"password":    "smtp-secret",
	}), http.StatusNoContent)

	requireStatus(t, h.authed(http.MethodPut, "/api/settings/kindle", body), http.StatusNoContent)

	stored := h.loadSettings().Kindle
	if stored == nil {
		t.Fatal("kindle settings were not stored")
	}

	if stored.KindleEmail != "reader@kindle.com" || stored.Language != domain.KindleLanguageJapanese {
		t.Fatalf("stored kindle = %+v", stored)
	}

	if stored.Schedule == nil || *stored.Schedule != (domain.KindleSchedule{Hour: 9, Minute: 30, Timezone: "Asia/Shanghai"}) {
		t.Fatalf("schedule = %v, want 09:30 Asia/Shanghai", stored.Schedule)
	}

	// 09:30 Asia/Shanghai on the harness day (01:30 UTC) is before the request time (08:00 UTC).
	wantNextSendAt := time.Date(2026, time.March, 2, 1, 30, 0, 0, time.UTC)
	if stored.NextSendAt == nil || !stored.NextSendAt.Equal(wantNextSendAt) {
		t.Fatalf("next send at = %v, want %v", stored.NextSendAt, wantNextSendAt)
	}

	delete(body, "schedule")
	requireStatus(t, h.authed(http.MethodPut, "/api/settings/kindle", body), http.StatusNoContent)

	stored = h.loadSettings().Kindle
	if stored.Schedule != nil || stored.NextSendAt != nil {
		t.Fatalf("disabled schedule = %+v, want no schedule", stored)
	}

	for name, invalid := range map[string]map[string]any{
		"email":            {"kindleEmail": "not-an-email", "language": "zh"},
		"missing language": {"kindleEmail": "reader@kindle.com"},
		"language":         {"kindleEmail": "reader@kindle.com", "language": "fr"},
		"timezone":         {"kindleEmail": "reader@kindle.com", "language": "zh", "schedule": map[string]any{"hour": 9, "minute": 30, "timezone": "Mars/Olympus_Mons"}},
		"missing timezone": {"kindleEmail": "reader@kindle.com", "language": "zh", "schedule": map[string]any{"hour": 9, "minute": 30}},
		"schedule":         {"kindleEmail": "reader@kindle.com", "language": "zh", "schedule": map[string]any{"hour": 9, "minute": 7, "timezone": "UTC"}},
	} {
		t.Run(name, func(t *testing.T) {
			requireAPIError(t, h.authed(http.MethodPut, "/api/settings/kindle", invalid), http.StatusBadRequest, "InvalidKindleSetting")
		})
	}

	requireStatus(t, h.authed(http.MethodDelete, "/api/settings/services/smtp", nil), http.StatusNoContent)
	if kindle := h.loadSettings().Kindle; kindle == nil || kindle.KindleEmail != "reader@kindle.com" {
		t.Fatalf("clearing smtp must keep kindle address: %+v", kindle)
	}

	requireAPIError(t, h.authed(http.MethodPut, "/api/settings/kindle", body), http.StatusUnprocessableEntity, "SMTPNotConfigured")
}

func TestKindleSettingsUpdateRequiresScheduleHourAndMinute(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	seedKindleSchedule(t, h, h.clock.Now())

	for name, schedule := range map[string]map[string]any{
		"missing hour":   {"minute": 30, "timezone": "UTC"},
		"missing minute": {"hour": 9, "timezone": "UTC"},
		"null hour":      {"hour": nil, "minute": 30, "timezone": "UTC"},
		"null minute":    {"hour": 9, "minute": nil, "timezone": "UTC"},
	} {
		t.Run(name, func(t *testing.T) {
			body := map[string]any{"kindleEmail": "reader@kindle.com", "language": "zh", "schedule": schedule}
			requireAPIError(t, h.authed(http.MethodPut, "/api/settings/kindle", body), http.StatusBadRequest, "InvalidKindleSetting")
		})
	}

	if stored := h.loadSettings().Kindle; stored == nil || stored.Schedule == nil || stored.Schedule.Hour != 8 || stored.Schedule.Minute != 30 {
		t.Fatalf("rejected updates must keep the stored schedule: %+v", stored)
	}

	midnight := map[string]any{
		"kindleEmail": "reader@kindle.com",
		"language":    "zh",
		"schedule":    map[string]any{"hour": 0, "minute": 0, "timezone": "UTC"},
	}
	requireStatus(t, h.authed(http.MethodPut, "/api/settings/kindle", midnight), http.StatusNoContent)

	stored := h.loadSettings().Kindle
	if stored == nil || stored.Schedule == nil || *stored.Schedule != (domain.KindleSchedule{Hour: 0, Minute: 0, Timezone: "UTC"}) {
		t.Fatalf("explicit 00:00 schedule = %+v, want 00:00 UTC", stored)
	}
}

func TestSettingsKindleNextSendAtReturnsStoredValue(t *testing.T) {
	t.Parallel()

	// The stored time is returned as is, so an overdue send that has not been
	// claimed yet stays visible instead of being recomputed to the next day.
	cases := map[string]time.Duration{
		"upcoming": time.Hour,
		"overdue":  -3 * time.Hour,
	}

	for name, offset := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			h := newHarness(t)
			seedKindleSchedule(t, h, h.clock.Now())

			stored := h.clock.Now().Add(offset)
			if _, err := h.db.WriteDB().ExecContext(
				context.Background(),
				`UPDATE kindle_schedule SET next_send_at = ? WHERE setting_id = 1`,
				stored.UnixMilli(),
			); err != nil {
				t.Fatalf("store next send time: %v", err)
			}

			recorder := h.authed(http.MethodGet, "/api/settings", nil)
			requireStatus(t, recorder, http.StatusOK)

			var payload struct {
				Kindle struct {
					NextSendAt string `json:"nextSendAt"`
				} `json:"kindle"`
			}
			decodeBody(t, recorder, &payload)

			if payload.Kindle.NextSendAt != stored.Format(time.RFC3339) {
				t.Fatalf("nextSendAt = %q, want the stored %q", payload.Kindle.NextSendAt, stored.Format(time.RFC3339))
			}
		})
	}
}

func TestSettingsGetReportsCorruptedStoredScheduleAsInternalError(t *testing.T) {
	t.Parallel()

	for name, corrupt := range map[string]string{
		"hour":              `kindle = json_set(kindle, '$.schedule.hour', 24)`,
		"minute":            `kindle = json_set(kindle, '$.schedule.minute', 7)`,
		"timezone":          `kindle = json_set(kindle, '$.schedule.timezone', 'Mars/Olympus_Mons')`,
		"padded timezone":   `kindle = json_set(kindle, '$.schedule.timezone', ' Asia/Shanghai')`,
		"minute out of cap": `kindle = json_set(kindle, '$.schedule.minute', 60)`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			h := newHarness(t)
			seedKindleSchedule(t, h, h.clock.Now())

			if _, err := h.db.WriteDB().ExecContext(context.Background(), `UPDATE setting SET `+corrupt+` WHERE id = 1`); err != nil {
				t.Fatalf("corrupt stored schedule: %v", err)
			}

			requireAPIError(t, h.authed(http.MethodGet, "/api/settings", nil), http.StatusInternalServerError, "SettingRepositoryError")
		})
	}
}
