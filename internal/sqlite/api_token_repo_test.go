package sqlite

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/eternasuno/lantern/internal/domain"
)

func TestAPITokenRepoListEmpty(t *testing.T) {
	t.Parallel()

	repo := newTestStore(t).APITokens()
	tokens, err := repo.List(t.Context())
	if err != nil {
		t.Fatalf("list tokens: %v", err)
	}

	if tokens == nil || len(tokens) != 0 {
		t.Fatalf("list tokens = %#v, want a non-nil empty slice", tokens)
	}
}

func TestAPITokenRepoCreateAndList(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	repo := newTestStore(t).APITokens()
	createdAt := time.Date(2026, time.January, 2, 12, 0, 0, 123456789, time.FixedZone("UTC+8", 8*60*60))
	wantTime := time.Date(2026, time.January, 2, 4, 0, 0, 123000000, time.UTC)
	input := []domain.APIToken{
		{ID: "b", Name: "Shortcuts", CreatedAt: createdAt},
		{ID: "a", Name: "Shortcuts", CreatedAt: createdAt.Add(time.Hour)},
	}
	wantCreated := []domain.APIToken{
		{ID: "b", Name: "Shortcuts", CreatedAt: wantTime},
		{ID: "a", Name: "Shortcuts", CreatedAt: wantTime.Add(time.Hour)},
	}

	for i, token := range input {
		expected := wantCreated[i]
		got, err := repo.Create(ctx, token, domain.HashAPITokenSecret(token.ID))
		if err != nil {
			t.Fatalf("create token %q: %v", token.ID, err)
		}

		if got != expected {
			t.Fatalf("created token = %+v, want %+v", got, expected)
		}
	}

	got, err := repo.List(ctx)
	if err != nil {
		t.Fatalf("list tokens: %v", err)
	}

	wantListed := []domain.APIToken{wantCreated[1], wantCreated[0]}
	if !slices.Equal(got, wantListed) {
		t.Fatalf("listed tokens = %+v, want %+v", got, wantListed)
	}
}

func TestAPITokenRepoCreateLimit(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store := newTestStore(t)
	repo := store.APITokens()
	createdAt := time.Unix(123, 0).UTC()
	const limit = 20
	for i := range limit {
		id := fmt.Sprintf("token-%d", i)
		token := domain.APIToken{ID: id, Name: "Token", CreatedAt: createdAt}
		if _, err := repo.Create(ctx, token, domain.HashAPITokenSecret(id)); err != nil {
			t.Fatalf("create token %q: %v", id, err)
		}
	}

	extra := domain.APIToken{ID: "overflow", Name: "Token", CreatedAt: createdAt}
	_, err := repo.Create(ctx, extra, domain.HashAPITokenSecret(extra.ID))
	requireCode(t, err, domain.ErrAPITokenLimitExceeded)

	if got := countRows(t, store, `SELECT COUNT(*) FROM api_token`); got != limit {
		t.Fatalf("stored token count = %d, want %d", got, limit)
	}

	if got := countRows(t, store, `SELECT COUNT(*) FROM api_token WHERE id = ?`, extra.ID); got != 0 {
		t.Fatalf("stored overflow token count = %d, want 0", got)
	}
}

func TestAPITokenRepoDeleteAndExistsByHash(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	repo := newTestStore(t).APITokens()
	token := domain.APIToken{ID: "token", Name: "Shortcuts", CreatedAt: time.Unix(123, 0).UTC()}
	hash := domain.HashAPITokenSecret("fixture")
	if _, err := repo.Create(ctx, token, hash); err != nil {
		t.Fatalf("create token: %v", err)
	}

	requireAPITokenHashExists(t, repo, hash, true)
	requireAPITokenHashExists(t, repo, domain.HashAPITokenSecret("other fixture"), false)

	if err := repo.Delete(ctx, "unknown"); err != nil {
		t.Fatalf("delete unknown token: %v", err)
	}

	requireAPITokenHashExists(t, repo, hash, true)

	if err := repo.Delete(ctx, token.ID); err != nil {
		t.Fatalf("delete token: %v", err)
	}

	requireAPITokenHashExists(t, repo, hash, false)

	tokens, err := repo.List(ctx)
	if err != nil {
		t.Fatalf("list tokens after delete: %v", err)
	}

	if len(tokens) != 0 {
		t.Fatalf("list after delete = %+v, want no tokens", tokens)
	}
}

func requireAPITokenHashExists(t *testing.T, repo *APITokenRepo, hash []byte, want bool) {
	t.Helper()

	got, err := repo.ExistsByHash(t.Context(), hash)
	if err != nil {
		t.Fatalf("check token hash: %v", err)
	}

	if got != want {
		t.Fatalf("token hash exists = %t, want %t", got, want)
	}
}

func TestAPITokenRepoCreateDuplicateHash(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store := newTestStore(t)
	repo := store.APITokens()
	token := domain.APIToken{ID: "first", Name: "Shortcuts", CreatedAt: time.Unix(123, 0).UTC()}
	hash := domain.HashAPITokenSecret("fixture")
	if _, err := repo.Create(ctx, token, hash); err != nil {
		t.Fatalf("create first token: %v", err)
	}

	token.ID = "second"
	token.Name = "Browser"
	_, err := repo.Create(ctx, token, hash)
	requireCode(t, err, domain.ErrAPITokenRepositoryError)

	if got := countRows(t, store, `SELECT COUNT(*) FROM api_token`); got != 1 {
		t.Fatalf("stored token count = %d, want 1", got)
	}
}
