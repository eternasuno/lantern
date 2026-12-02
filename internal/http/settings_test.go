package httpserver

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/eternasuno/lantern/internal/domain"
)

func TestSettingsRedaction(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	ctx := context.Background()
	browserlessToken := "browserless-super-secret"
	smtpPassword := "smtp-super-secret"
	smtpUser := "smtp-user"

	for _, err := range []error{
		h.db.Settings().UpdateRetention(ctx, 42),
		h.db.Settings().UpdateBrowserless(ctx, domain.BrowserlessSettings{
			URL:              browserlessTestURL,
			Token:            &browserlessToken,
			ResidentialProxy: true,
		}),
		h.db.Settings().UpdateSMTP(ctx, domain.SMTPSettings{
			SenderEmail: "reader@example.com",
			Host:        "smtp.example.com",
			Port:        465,
			Security:    domain.SMTPSecurityTLS,
			User:        &smtpUser,
			Password:    &smtpPassword,
		}),
		h.db.Settings().UpdateKindle(ctx, domain.KindleSettings{
			Language:    domain.KindleLanguageChinese,
			KindleEmail: "reader@kindle.com",
			Schedule:    &domain.KindleSchedule{Hour: 8, Minute: 30, Timezone: "Asia/Shanghai"},
		}, h.clock.Now()),
	} {
		if err != nil {
			t.Fatalf("seed settings: %v", err)
		}
	}

	recorder := h.authed(http.MethodGet, "/api/settings", nil)
	requireStatus(t, recorder, http.StatusOK)
	requireJSONContentType(t, recorder)

	body := recorder.Body.String()
	for _, secret := range []string{browserlessToken, smtpPassword} {
		if strings.Contains(body, secret) {
			t.Fatalf("settings response leaked %q: %s", secret, body)
		}
	}

	var payload struct {
		Retention   int `json:"retention"`
		Browserless struct {
			URL              string `json:"url"`
			TokenConfigured  bool   `json:"tokenConfigured"`
			ResidentialProxy bool   `json:"residentialProxy"`
		} `json:"browserless"`
		SMTP struct {
			SenderEmail        string `json:"senderEmail"`
			Host               string `json:"host"`
			Port               int    `json:"port"`
			Security           string `json:"security"`
			User               string `json:"user"`
			PasswordConfigured bool   `json:"passwordConfigured"`
		} `json:"smtp"`
		Kindle struct {
			KindleEmail string `json:"kindleEmail"`
			Language    string `json:"language"`
			Schedule    struct {
				Hour     int    `json:"hour"`
				Minute   int    `json:"minute"`
				Timezone string `json:"timezone"`
			} `json:"schedule"`
			NextSendAt string `json:"nextSendAt"`
		} `json:"kindle"`
	}
	decodeBody(t, recorder, &payload)

	if payload.Retention != 42 {
		t.Fatalf("settings = %+v", payload)
	}

	if payload.Browserless.URL != browserlessTestURL || !payload.Browserless.TokenConfigured || !payload.Browserless.ResidentialProxy {
		t.Fatalf("browserless = %+v", payload.Browserless)
	}

	if payload.SMTP.SenderEmail != "reader@example.com" || payload.SMTP.Host != "smtp.example.com" || payload.SMTP.Port != 465 || payload.SMTP.Security != "tls" {
		t.Fatalf("smtp = %+v", payload.SMTP)
	}

	if payload.SMTP.User != "smtp-user" || !payload.SMTP.PasswordConfigured {
		t.Fatalf("smtp auth = %+v", payload.SMTP)
	}

	// The schedule was saved at the harness clock (08:00 UTC), after that day's
	// 08:30 Asia/Shanghai occurrence (00:30 UTC), so the stored next send is the following day's.
	if payload.Kindle.KindleEmail != "reader@kindle.com" || payload.Kindle.Language != "zh" || payload.Kindle.Schedule.Timezone != "Asia/Shanghai" || payload.Kindle.Schedule.Hour != 8 || payload.Kindle.Schedule.Minute != 30 || payload.Kindle.NextSendAt != "2026-03-02T00:30:00Z" {
		t.Fatalf("kindle = %+v", payload.Kindle)
	}

	for _, err := range []error{
		h.db.Settings().DeleteSMTP(ctx),
		h.db.Settings().UpdateSMTP(ctx, domain.SMTPSettings{
			SenderEmail: "reader@example.com",
			Host:        "smtp.example.com",
			Port:        587,
			Security:    domain.SMTPSecuritySTARTTLS,
		}),
		h.db.Settings().UpdateKindle(ctx, domain.KindleSettings{Language: domain.KindleLanguageChinese, KindleEmail: "reader@kindle.com"}, h.clock.Now()),
		h.db.Settings().DeleteBrowserlessToken(ctx),
		h.db.Settings().UpdateBrowserless(ctx, domain.BrowserlessSettings{URL: browserlessTestURL}),
	} {
		if err != nil {
			t.Fatalf("update partial settings: %v", err)
		}
	}

	recorder = h.authed(http.MethodGet, "/api/settings", nil)
	requireStatus(t, recorder, http.StatusOK)

	var partial map[string]any
	decodeBody(t, recorder, &partial)
	browserlessObj := partial["browserless"].(map[string]any)
	if browserlessObj["url"] != browserlessTestURL || browserlessObj["tokenConfigured"] != false || browserlessObj["residentialProxy"] != false {
		t.Fatalf("browserless without token = %v", browserlessObj)
	}

	smtpObj := partial["smtp"].(map[string]any)
	if _, hasUser := smtpObj["user"]; hasUser {
		t.Fatalf("smtp.user must be omitted when nil: %s", recorder.Body.String())
	}

	if smtpObj["passwordConfigured"] != false {
		t.Fatalf("passwordConfigured = %v", smtpObj["passwordConfigured"])
	}

	kindleObj := partial["kindle"].(map[string]any)
	if _, hasTimezone := kindleObj["timezone"]; hasTimezone {
		t.Fatalf("kindle.timezone must not be a top-level field: %s", recorder.Body.String())
	}

	if _, hasSchedule := kindleObj["schedule"]; hasSchedule {
		t.Fatalf("kindle.schedule must be omitted when scheduled sending is off: %s", recorder.Body.String())
	}

	if _, hasNextSendAt := kindleObj["nextSendAt"]; hasNextSendAt {
		t.Fatalf("kindle.nextSendAt must be omitted when scheduled sending is off: %s", recorder.Body.String())
	}

	for _, err := range []error{
		h.db.Settings().DeleteSMTP(ctx),
		h.db.Settings().DeleteBrowserless(ctx),
	} {
		if err != nil {
			t.Fatalf("clear settings: %v", err)
		}
	}
	for _, statement := range []string{
		`DELETE FROM kindle_schedule WHERE setting_id = 1`,
		`UPDATE setting SET kindle_email = NULL, send_hour = NULL, send_minute = NULL WHERE id = 1`,
	} {
		if _, err := h.db.WriteDB().ExecContext(ctx, statement); err != nil {
			t.Fatalf("clear kindle settings: %v", err)
		}
	}

	recorder = h.authed(http.MethodGet, "/api/settings", nil)
	requireStatus(t, recorder, http.StatusOK)

	var generic map[string]any
	decodeBody(t, recorder, &generic)
	if _, present := generic["smtp"]; present {
		t.Fatalf("smtp must be omitted when unconfigured: %s", recorder.Body.String())
	}

	if _, present := generic["kindle"]; present {
		t.Fatalf("kindle must be omitted when unconfigured: %s", recorder.Body.String())
	}

	if _, present := generic["browserless"]; present {
		t.Fatalf("browserless must be omitted when unconfigured: %s", recorder.Body.String())
	}

	for _, removed := range []string{"provider", "jinaKeyConfigured", "browserEndpointConfigured"} {
		if _, present := generic[removed]; present {
			t.Fatalf("%s was removed from the settings response: %s", removed, recorder.Body.String())
		}
	}
}

func TestSettingsUpdates(t *testing.T) {
	t.Parallel()

	h := newHarness(t)

	requireAPIError(t, h.authed(http.MethodPut, "/api/settings/retention", map[string]any{"retention": 0}), http.StatusBadRequest, "InvalidRetention")
	requireStatus(t, h.authed(http.MethodPut, "/api/settings/retention", map[string]any{"retention": 25}), http.StatusNoContent)
	if got := h.loadSettings().Retention; got != 25 {
		t.Fatalf("retention = %d", got)
	}

	requireAPIError(t, h.authed(http.MethodPut, "/api/settings/retention", map[string]any{"retention": 0}), http.StatusBadRequest, "InvalidRetention")
}

func TestRetentionUpdateLimits(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.seedFeed("First", "https://first.example.com/rss", nil)
	h.seedFeed("Second", "https://second.example.com/rss", nil)

	const target = "/api/settings/retention"
	requireStatus(t, h.authed(http.MethodPut, target, map[string]any{"retention": 5000}), http.StatusNoContent)
	requireAPIError(t, h.authed(http.MethodPut, target, map[string]any{"retention": 5001}), http.StatusBadRequest, "FeedItemBudgetExceeded")
	requireAPIError(t, h.authed(http.MethodPut, target, map[string]any{"retention": 10001}), http.StatusBadRequest, "InvalidRetention")

	if got := h.loadSettings().Retention; got != 5000 {
		t.Fatalf("retention after rejected updates = %d, want 5000", got)
	}
}
