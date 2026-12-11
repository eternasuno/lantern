package httpserver

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/eternasuno/lantern/internal/domain"
)

const externalSavedPagesPath = "/external/api/saved-pages"

const externalPageBody = `{"url":"https://example.com/post?utm_source=script"}`

func externalRequest(method, path, authorization, body string) *http.Request {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}

	return req
}

func TestExternalAPICreatesSavedPage(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.extractor.article = domain.ExtractedArticle{Title: "External article", Content: "<p>hello</p>"}
	token := createTestAPIToken(t, h, "Script").Token
	response := h.do(externalRequest(http.MethodPost, externalSavedPagesPath, "bearer "+token, externalPageBody))
	requireStatus(t, response, http.StatusCreated)
	requireJSONContentType(t, response)

	if got := response.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}

	var created itemResponse[savedPageJSON]
	decodeBody(t, response, &created)
	if created.Item == nil || created.Item.ID == "" || created.Item.URL != "https://example.com/post" ||
		created.Item.Title != "External article" || created.Item.Content != "<p>hello</p>" || created.Item.Read {
		t.Fatalf("created page = %+v", created.Item)
	}

	duplicate := h.do(externalRequest(http.MethodPost, externalSavedPagesPath, "Bearer "+token, externalPageBody))
	requireAPIError(t, duplicate, http.StatusConflict, "SavedPageAlreadyExists")

	if h.extractor.calls != 1 {
		t.Fatalf("extractor calls = %d, want 1", h.extractor.calls)
	}
}

func TestExternalAPIRejectsInvalidAuthorization(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	created := createTestAPIToken(t, h, "Script")
	for name, header := range map[string]string{
		"missing":      "",
		"wrong scheme": "Basic " + created.Token,
		"extra space":  "Bearer  " + created.Token,
		"tab":          "Bearer " + created.Token + "\t",
		"unknown":      "Bearer lt_" + strings.Repeat("a", 43),
	} {
		t.Run(name, func(t *testing.T) {
			req := externalRequest(http.MethodPost, externalSavedPagesPath, header, externalPageBody)
			requireAPIError(t, h.do(req), http.StatusUnauthorized, "Unauthorized")
		})
	}
}

func TestExternalAPIRejectsSessionAndRevokedToken(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	sessionOnly := externalRequest(http.MethodPost, externalSavedPagesPath, "", externalPageBody)
	sessionOnly.AddCookie(h.sessionCookie())
	requireAPIError(t, h.do(sessionOnly), http.StatusUnauthorized, "Unauthorized")

	created := createTestAPIToken(t, h, "Script")
	requireStatus(t, h.authed(http.MethodDelete, apiTokensPath+"/"+created.Item.ID, nil), http.StatusNoContent)

	revoked := externalRequest(http.MethodPost, externalSavedPagesPath, "Bearer "+created.Token, externalPageBody)
	requireAPIError(t, h.do(revoked), http.StatusUnauthorized, "Unauthorized")
}

func TestExternalAPIBodyLimitAndNotFound(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	authorization := "Bearer " + createTestAPIToken(t, h, "Script").Token
	oversize := externalPageBody + strings.Repeat(" ", 4096-len(externalPageBody)+1)
	req := externalRequest(http.MethodPost, externalSavedPagesPath, authorization, oversize)
	requireAPIError(t, h.do(req), http.StatusBadRequest, "RequestFailed")

	for _, route := range []struct{ method, path string }{
		{http.MethodGet, externalSavedPagesPath},
		{http.MethodPost, "/external/api/unknown"},
		{http.MethodGet, "/external/api"},
		{http.MethodHead, externalSavedPagesPath},
		{http.MethodPost, "/external/api//saved-pages"},
		{http.MethodPost, "/external/api/saved-pages/"},
		{http.MethodPost, "/external/api%2Fsaved-pages"},
		{http.MethodGet, "/external/api/x/../../../settings"},
	} {
		response := h.do(externalRequest(route.method, route.path, authorization, ""))
		requireAPIError(t, response, http.StatusNotFound, "RequestFailed")

		if got := response.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("%s %s Cache-Control = %q, want no-store", route.method, route.path, got)
		}

		if got := response.Body.String(); got != "{\"error\":\"RequestFailed\"}\n" {
			t.Fatalf("not-found response = %q", got)
		}
	}
}

func TestExternalAPIFailedAttemptsAreNotRateLimited(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.extractor.article = domain.ExtractedArticle{Title: "External article", Content: "<p>hello</p>"}
	authorization := "Bearer " + createTestAPIToken(t, h, "Script").Token

	for range 20 {
		req := externalRequest(http.MethodPost, externalSavedPagesPath, "Bearer lt_wrong", externalPageBody)
		requireAPIError(t, h.do(req), http.StatusUnauthorized, "Unauthorized")
	}

	valid := externalRequest(http.MethodPost, externalSavedPagesPath, authorization, externalPageBody)
	requireStatus(t, h.do(valid), http.StatusCreated)
}

type failingTokenLookup struct {
	domain.APITokenRepository
}

func (failingTokenLookup) ExistsByHash(context.Context, []byte) (bool, error) {
	return false, domain.NewError(domain.ErrAPITokenRepositoryError, errors.New("lookup failed for https://user:db-password@example.com"))
}

func TestExternalAPILookupErrorKeepsTokenSecret(t *testing.T) {
	logs := captureLogs(t)
	h := newHarnessWith(t, func(cfg *Config) {
		cfg.APITokens = failingTokenLookup{APITokenRepository: cfg.APITokens}
	})

	const secret = "lt_test-secret"

	req := externalRequest(http.MethodPost, externalSavedPagesPath, "Bearer "+secret, externalPageBody)
	response := h.do(req)
	if strings.Contains(response.Body.String(), secret) || strings.Contains(logs.String(), secret) {
		t.Fatal("token leaked in response or logs")
	}

	requireAPIError(t, response, http.StatusInternalServerError, "APITokenRepositoryError")

	if !strings.Contains(logs.String(), "lookup failed") || strings.Contains(logs.String(), "db-password") {
		t.Fatal("logs must contain the sanitized repository error")
	}
}
