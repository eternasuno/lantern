package httpserver

import (
	"context"
	"net/http"
	"testing"

	"github.com/eternasuno/lantern/internal/domain"
)

func TestBrowserlessSettingsUpdate(t *testing.T) {
	t.Parallel()

	var repo *recordingSettingRepo
	h := newHarnessWith(t, func(cfg *Config) {
		repo = &recordingSettingRepo{SettingRepository: cfg.Settings}
		cfg.Settings = repo
	})
	target := "/api/settings/services/browserless"
	secret := "browserless-secret"

	requireStatus(t, h.authed(http.MethodPut, target, map[string]any{
		"url":              "  " + browserlessTestURL + "/  ",
		"token":            secret,
		"residentialProxy": true,
	}), http.StatusNoContent)

	saved := domain.BrowserlessSettings{URL: browserlessTestURL, Token: &secret, ResidentialProxy: true}
	requireBrowserlessSaves(t, repo.browserless, saved)
	requireStoredBrowserless(t, h, saved)

	requireStatus(t, h.authed(http.MethodPut, target, map[string]any{"url": browserlessTestURL, "token": "   "}), http.StatusNoContent)
	requireStatus(t, h.authed(http.MethodPut, target, map[string]any{"url": browserlessTestURL}), http.StatusNoContent)

	withoutToken := domain.BrowserlessSettings{URL: browserlessTestURL}
	requireBrowserlessSaves(t, repo.browserless, saved, withoutToken, withoutToken)
	requireStoredBrowserless(t, h, domain.BrowserlessSettings{URL: browserlessTestURL, Token: &secret})

	for name, body := range map[string]map[string]any{
		"missing url":    {"token": secret},
		"blank url":      {"url": "   "},
		"unknown scheme": {"url": "ftp://browserless.example.com"},
		"credentials":    {"url": "https://user:pass@browserless.example.com"},
		"query":          {"url": browserlessTestURL + "?token=abc"},
	} {
		t.Run(name, func(t *testing.T) {
			requireAPIError(t, h.authed(http.MethodPut, target, body), http.StatusBadRequest, "InvalidBrowserlessSetting")
		})
	}

	requireBrowserlessSaves(t, repo.browserless, saved, withoutToken, withoutToken)
}

func TestBrowserlessSettingsDelete(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	secret := "browserless-secret"
	seeded := domain.BrowserlessSettings{URL: browserlessTestURL, Token: &secret, ResidentialProxy: true}

	if err := h.db.Settings().UpdateBrowserless(context.Background(), seeded); err != nil {
		t.Fatalf("seed browserless: %v", err)
	}

	requireStatus(t, h.authed(http.MethodDelete, "/api/settings/services/browserless/token", nil), http.StatusNoContent)
	requireStoredBrowserless(t, h, domain.BrowserlessSettings{URL: browserlessTestURL, ResidentialProxy: true})

	if err := h.db.Settings().UpdateBrowserless(context.Background(), seeded); err != nil {
		t.Fatalf("reseed browserless: %v", err)
	}

	requireStatus(t, h.authed(http.MethodDelete, "/api/settings/services/browserless", nil), http.StatusNoContent)
	if stored := h.loadSettings().Browserless; stored != nil {
		t.Fatalf("browserless settings were not deleted: %+v", stored)
	}
}

func TestSMTPSettingsUpdate(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	body := map[string]any{
		"senderEmail": "reader@example.com",
		"host":        "smtp.example.com",
		"port":        465,
		"security":    "tls",
		"user":        "  smtp-user  ",
		"password":    "smtp-secret",
	}

	requireStatus(t, h.authed(http.MethodPut, "/api/settings/services/smtp", body), http.StatusNoContent)

	stored := h.loadSettings().SMTP
	if stored == nil || stored.SenderEmail != "reader@example.com" || stored.Port != 465 || stored.Security != domain.SMTPSecurityTLS {
		t.Fatalf("stored smtp = %+v", stored)
	}

	if stored.User == nil || *stored.User != "smtp-user" {
		t.Fatalf("stored smtp user = %v", stored.User)
	}

	if stored.Password == nil || *stored.Password != "smtp-secret" {
		t.Fatal("smtp password was not stored")
	}

	body["password"] = "   "
	body["user"] = "   "
	requireStatus(t, h.authed(http.MethodPut, "/api/settings/services/smtp", body), http.StatusNoContent)

	stored = h.loadSettings().SMTP
	if stored.Password == nil || *stored.Password != "smtp-secret" {
		t.Fatal("blank smtp password must preserve the stored secret")
	}

	if stored.User != nil {
		t.Fatalf("blank user must clear user, got %q", *stored.User)
	}

	invalid := map[string]any{
		"senderEmail": "not-an-email",
		"host":        "smtp.example.com",
		"port":        465,
		"security":    "tls",
	}
	requireAPIError(t, h.authed(http.MethodPut, "/api/settings/services/smtp", invalid), http.StatusBadRequest, "InvalidSMTPSetting")

	invalid["senderEmail"] = "reader@example.com"
	invalid["host"] = "   "
	requireAPIError(t, h.authed(http.MethodPut, "/api/settings/services/smtp", invalid), http.StatusBadRequest, "InvalidSMTPSetting")

	invalid["host"] = "smtp.example.com"
	invalid["port"] = 0
	requireAPIError(t, h.authed(http.MethodPut, "/api/settings/services/smtp", invalid), http.StatusBadRequest, "InvalidSMTPSetting")

	invalid["port"] = 465
	invalid["security"] = "ssl"
	requireAPIError(t, h.authed(http.MethodPut, "/api/settings/services/smtp", invalid), http.StatusBadRequest, "InvalidSMTPSetting")

	requireStatus(t, h.authed(http.MethodDelete, "/api/settings/services/smtp/password", nil), http.StatusNoContent)
	if smtp := h.loadSettings().SMTP; smtp == nil || smtp.Password != nil {
		t.Fatalf("smtp password was not deleted: %+v", smtp)
	}

	requireStatus(t, h.authed(http.MethodDelete, "/api/settings/services/smtp", nil), http.StatusNoContent)
	if smtp := h.loadSettings().SMTP; smtp != nil {
		t.Fatalf("smtp settings were not deleted: %+v", smtp)
	}
}
