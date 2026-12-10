package httpserver

import (
	"context"
	"reflect"
	"testing"
	_ "time/tzdata"

	"github.com/eternasuno/lantern/internal/domain"
)

const browserlessTestURL = "https://browserless.example.com"

func requireStoredBrowserless(t *testing.T, h *harness, want domain.BrowserlessSettings) {
	t.Helper()

	stored := h.loadSettings().Browserless
	if !reflect.DeepEqual(stored, &want) {
		t.Fatalf("stored browserless settings = %+v, want %+v", stored, &want)
	}
}

func seedKindleSchedule(t *testing.T, h *harness) {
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

	if err := h.db.Settings().UpdateKindle(ctx, kindle, h.clock.Now()); err != nil {
		t.Fatalf("seed kindle: %v", err)
	}
}
