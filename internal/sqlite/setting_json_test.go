package sqlite

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/eternasuno/lantern/internal/domain"
)

const (
	testSMTPPassword     = "smtp-secret-password"
	testBrowserlessToken = "browserless-secret-token"
)

// Corrupt secret-bearing documents fail as repository errors whose text never
// carries the stored secret, whatever part of the document is broken.
var corruptSecretDocuments = map[string]string{
	"smtp unknown field":         `smtp = json_set(smtp, '$.extra', '` + testSMTPPassword + `')`,
	"smtp secret as unknown key": `smtp = json_set(smtp, '$.` + testSMTPPassword + `', '` + testBrowserlessToken + `')`,
	"smtp port type":             `smtp = json_set(smtp, '$.port', json_extract(smtp, '$.password'))`,
	"smtp missing host":          `smtp = json_remove(smtp, '$.host')`,
	"smtp blank password":        `smtp = json_set(smtp, '$.password', '   ')`,
	"smtp trailing data":         `smtp = smtp || ' "` + testSMTPPassword + `"'`,
	"smtp case-folded duplicate": `smtp = substr(smtp, 1, length(smtp) - 1) || ',"HOST":"other.example.com"}'`,
	"smtp exact duplicate":       `smtp = substr(smtp, 1, length(smtp) - 1) || ',"password":' || json_quote(json_extract(smtp, '$.password')) || '}'`,
	"kindle schedule duplicate":  `kindle = substr(kindle, 1, length(kindle) - 2) || ',"HOUR":9}}'`,
	"browserless url type":       `browserless = json_set(browserless, '$.url', json_extract(browserless, '$.token'))`,
	"browserless missing proxy":  `browserless = json_remove(browserless, '$.residentialProxy')`,
	"browserless token type":     `browserless = json_set(browserless, '$.token', 7)`,
	"browserless trailing slash": `browserless = json_set(browserless, '$.url', 'https://browserless.example.com/')`,
}

func TestSettingRepoCorruptSecretDocumentsDoNotLeakSecrets(t *testing.T) {
	t.Parallel()

	for name, assignment := range corruptSecretDocuments {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			store := newTestStore(t)
			seedSecretSettings(t, store)

			if _, err := store.WriteDB().ExecContext(context.Background(), `UPDATE setting SET `+assignment+` WHERE id = 1`); err != nil {
				t.Fatalf("corrupt stored settings with %q: %v", assignment, err)
			}

			_, err := store.Settings().Get(context.Background())
			requireCode(t, err, domain.ErrSettingRepositoryError)

			for _, secret := range []string{testSMTPPassword, testBrowserlessToken} {
				if strings.Contains(err.Error(), secret) {
					t.Fatalf("error %q leaks a stored secret", err)
				}
			}

			if strings.HasSuffix(name, "duplicate") && !strings.HasSuffix(err.Error(), ": duplicate field") {
				t.Fatalf("error = %q, want duplicate field", err)
			}
		})
	}
}

func seedSecretSettings(t *testing.T, store *Store) {
	t.Helper()

	ctx := context.Background()
	smtp := domain.SMTPSettings{
		SenderEmail: "sender@example.com",
		Host:        "smtp.example.com",
		Port:        587,
		Security:    domain.SMTPSecuritySTARTTLS,
		Password:    new(testSMTPPassword),
	}
	if err := store.Settings().UpdateSMTP(ctx, smtp); err != nil {
		t.Fatalf("update smtp: %v", err)
	}

	browserless := domain.BrowserlessSettings{URL: "https://browserless.example.com", Token: new(testBrowserlessToken)}
	if err := store.Settings().UpdateBrowserless(ctx, browserless); err != nil {
		t.Fatalf("update browserless: %v", err)
	}

	kindle := domain.KindleSettings{
		KindleEmail: "reader@kindle.com",
		Language:    domain.KindleLanguageChinese,
		Schedule:    &domain.KindleSchedule{Hour: 8, Minute: 30, Timezone: "UTC"},
	}
	now := time.Date(2024, 6, 1, 8, 0, 0, 0, time.UTC)
	if err := store.Settings().UpdateKindle(ctx, kindle, now); err != nil {
		t.Fatalf("update kindle: %v", err)
	}
}
