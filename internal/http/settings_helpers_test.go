package httpserver

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/eternasuno/lantern/internal/domain"
)

const browserlessTestURL = "https://browserless.example.com"

type recordingSettingRepo struct {
	domain.SettingRepository
	browserless []domain.BrowserlessSettings
}

func (r *recordingSettingRepo) UpdateBrowserless(ctx context.Context, browserless domain.BrowserlessSettings) error {
	r.browserless = append(r.browserless, browserless)

	return r.SettingRepository.UpdateBrowserless(ctx, browserless)
}

func requireBrowserlessSaves(t *testing.T, got []domain.BrowserlessSettings, want ...domain.BrowserlessSettings) {
	t.Helper()

	if !reflect.DeepEqual(got, want) {
		gotJSON, _ := json.Marshal(got)
		wantJSON, _ := json.Marshal(want)
		t.Fatalf("browserless saves = %s, want %s", gotJSON, wantJSON)
	}
}

func requireStoredBrowserless(t *testing.T, h *harness, want domain.BrowserlessSettings) {
	t.Helper()

	stored := h.loadSettings().Browserless
	if stored == nil {
		t.Fatalf("browserless settings were not stored, want %+v", want)
	}

	requireBrowserlessSaves(t, []domain.BrowserlessSettings{*stored}, want)
}

func seedKindleSchedule(t *testing.T, h *harness, now time.Time) {
	t.Helper()

	ctx := context.Background()
	smtp := domain.SMTPSettings{
		SenderEmail: "reader@example.com",
		Host:        "smtp.example.com",
		Port:        587,
		Security:    domain.SMTPSecuritySTARTTLS,
	}

	if err := h.db.Settings().UpdateSMTP(ctx, smtp); err != nil {
		t.Fatalf("seed smtp: %v", err)
	}

	kindle := domain.KindleSettings{
		Language:    domain.KindleLanguageChinese,
		KindleEmail: "reader@kindle.com",
		Schedule:    &domain.KindleSchedule{Hour: 8, Minute: 30, Timezone: "Asia/Shanghai"},
	}

	if err := h.db.Settings().UpdateKindle(ctx, kindle, now); err != nil {
		t.Fatalf("seed kindle: %v", err)
	}
}
