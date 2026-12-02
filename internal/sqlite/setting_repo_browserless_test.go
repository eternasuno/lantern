package sqlite

import (
	"context"
	"fmt"
	"reflect"
	"strconv"
	"testing"

	"github.com/eternasuno/lantern/internal/domain"
)

func browserlessString(browserless *domain.BrowserlessSettings) string {
	if browserless == nil {
		return "nil"
	}

	token := "nil"
	if browserless.Token != nil {
		token = strconv.Quote(*browserless.Token)
	}

	return fmt.Sprintf("{url=%q token=%s residentialProxy=%t}", browserless.URL, token, browserless.ResidentialProxy)
}

func requireBrowserless(t *testing.T, repo *SettingRepo, want *domain.BrowserlessSettings) {
	t.Helper()

	settings, err := repo.Get(context.Background())
	if err != nil {
		t.Fatalf("get settings: %v", err)
	}

	if !reflect.DeepEqual(settings.Browserless, want) {
		t.Fatalf("browserless = %s, want %s", browserlessString(settings.Browserless), browserlessString(want))
	}
}

func TestSettingRepoBrowserlessRoundTrip(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()
	repo := store.Settings()

	requireBrowserless(t, repo, nil)

	full := domain.BrowserlessSettings{URL: "https://browserless.example.com", Token: ptr("token-1"), ResidentialProxy: true}
	if err := repo.UpdateBrowserless(ctx, full); err != nil {
		t.Fatalf("update browserless: %v", err)
	}

	requireBrowserless(t, repo, &full)

	if got := countRows(t, store, `SELECT COUNT(*) FROM setting WHERE browserless_residential_proxy = 1`); got != 1 {
		t.Fatalf("rows with residential proxy stored as 1 = %d, want 1", got)
	}

	changed := domain.BrowserlessSettings{URL: "http://browserless.internal:3000/base"}
	if err := repo.UpdateBrowserless(ctx, changed); err != nil {
		t.Fatalf("update browserless without token: %v", err)
	}

	requireBrowserless(t, repo, &domain.BrowserlessSettings{URL: changed.URL, Token: ptr("token-1")})
}

func TestSettingRepoBrowserlessWithoutTokenStoresNoToken(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	repo := store.Settings()

	service := domain.BrowserlessSettings{URL: "https://browserless.example.com"}
	if err := repo.UpdateBrowserless(context.Background(), service); err != nil {
		t.Fatalf("update browserless: %v", err)
	}

	requireBrowserless(t, repo, &service)
}

func TestSettingRepoBrowserlessBlankTokenKeepsStoredToken(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()
	repo := store.Settings()

	service := domain.BrowserlessSettings{URL: "https://browserless.example.com", Token: ptr("token-1")}
	if err := repo.UpdateBrowserless(ctx, service); err != nil {
		t.Fatalf("update browserless: %v", err)
	}

	for name, token := range map[string]*string{"nil": nil, "blank": ptr("   "), "empty": ptr("")} {
		t.Run(name, func(t *testing.T) {
			update := domain.BrowserlessSettings{URL: service.URL, Token: token}
			if err := repo.UpdateBrowserless(ctx, update); err != nil {
				t.Fatalf("update browserless: %v", err)
			}

			requireBrowserless(t, repo, &service)
		})
	}

	rotated := domain.BrowserlessSettings{URL: service.URL, Token: ptr("token-2")}
	if err := repo.UpdateBrowserless(ctx, rotated); err != nil {
		t.Fatalf("update browserless with rotated token: %v", err)
	}

	requireBrowserless(t, repo, &rotated)
}

func TestSettingRepoDeleteBrowserlessToken(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()
	repo := store.Settings()

	service := domain.BrowserlessSettings{URL: "https://browserless.example.com", Token: ptr("token-1"), ResidentialProxy: true}
	if err := repo.UpdateBrowserless(ctx, service); err != nil {
		t.Fatalf("update browserless: %v", err)
	}

	if err := repo.DeleteBrowserlessToken(ctx); err != nil {
		t.Fatalf("delete browserless token: %v", err)
	}

	requireBrowserless(t, repo, &domain.BrowserlessSettings{URL: service.URL, ResidentialProxy: true})
}

func TestSettingRepoDeleteBrowserlessClearsEverythingElseStays(t *testing.T) {
	t.Parallel()

	store := newTestStore(t)
	ctx := context.Background()
	repo := store.Settings()

	if err := repo.UpdateRetention(ctx, 250); err != nil {
		t.Fatalf("update retention: %v", err)
	}

	smtp := domain.SMTPSettings{SenderEmail: "sender@example.com", Host: "smtp.example.com", Port: 587, Security: domain.SMTPSecuritySTARTTLS}
	if err := repo.UpdateSMTP(ctx, smtp); err != nil {
		t.Fatalf("update smtp: %v", err)
	}

	service := domain.BrowserlessSettings{URL: "https://browserless.example.com", Token: ptr("token-1"), ResidentialProxy: true}
	if err := repo.UpdateBrowserless(ctx, service); err != nil {
		t.Fatalf("update browserless: %v", err)
	}

	if err := repo.DeleteBrowserless(ctx); err != nil {
		t.Fatalf("delete browserless: %v", err)
	}

	requireBrowserless(t, repo, nil)

	cleared := `SELECT COUNT(*) FROM setting WHERE browserless_url IS NULL AND browserless_token IS NULL AND browserless_residential_proxy = 0`
	if got := countRows(t, store, cleared); got != 1 {
		t.Fatalf("setting rows with cleared browserless columns = %d, want 1", got)
	}

	settings, err := repo.Get(ctx)
	if err != nil {
		t.Fatalf("get settings: %v", err)
	}

	if settings.Retention != 250 || settings.SMTP == nil {
		t.Fatalf("settings after deleting browserless = %+v, want retention 250 and smtp kept", settings)
	}

	if err := repo.UpdateBrowserless(ctx, domain.BrowserlessSettings{URL: service.URL}); err != nil {
		t.Fatalf("update browserless after delete: %v", err)
	}

	requireBrowserless(t, repo, &domain.BrowserlessSettings{URL: service.URL})
}
