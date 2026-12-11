package httpserver

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

const apiTokensPath = "/api/settings/tokens"

type createdAPIToken struct {
	Item struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		CreatedAt string `json:"createdAt"`
	} `json:"item"`
	Token string `json:"token"`
}

func createTestAPIToken(t *testing.T, h *harness, name string) createdAPIToken {
	t.Helper()

	response := h.authed(http.MethodPost, apiTokensPath, map[string]string{"name": name})
	if response.Code != http.StatusCreated {
		t.Fatalf("create token status = %d, want 201", response.Code)
	}

	var created createdAPIToken
	if err := json.Unmarshal(response.Body.Bytes(), &created); err != nil {
		t.Fatal("cannot decode token creation response")
	}

	return created
}

func TestAPITokenLifecycle(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	created := createTestAPIToken(t, h, "  快捷指令  ")
	if !strings.HasPrefix(created.Token, "lt_") || len(created.Token) != 46 {
		t.Fatal("unexpected API token format")
	}

	if created.Item.ID == "" || created.Item.Name != "快捷指令" || created.Item.CreatedAt != h.clock.Now().UTC().Format(time.RFC3339) {
		t.Fatalf("created item = %+v", created.Item)
	}

	listed := h.authed(http.MethodGet, apiTokensPath, nil)
	if strings.Contains(listed.Body.String(), created.Token) || strings.Contains(listed.Body.String(), `"token"`) {
		t.Fatal("token list exposes a secret or token field")
	}

	requireStatus(t, listed, http.StatusOK)

	var list listResponse[map[string]string]
	decodeBody(t, listed, &list)
	if len(list.Items) != 1 || len(list.Items[0]) != 3 || list.Items[0]["id"] != created.Item.ID ||
		list.Items[0]["name"] != created.Item.Name || list.Items[0]["createdAt"] != created.Item.CreatedAt {
		t.Fatalf("listed items = %+v, want %+v", list.Items, created.Item)
	}

	deletePath := apiTokensPath + "/" + created.Item.ID
	requireStatus(t, h.authed(http.MethodDelete, deletePath, nil), http.StatusNoContent)
	requireStatus(t, h.authed(http.MethodDelete, apiTokensPath+"/unknown", nil), http.StatusNoContent)

	empty := h.authed(http.MethodGet, apiTokensPath, nil)
	requireStatus(t, empty, http.StatusOK)
	if got := empty.Body.String(); got != "{\"items\":[]}\n" {
		t.Fatalf("empty list = %q", got)
	}
}

func TestAPITokenValidationAndLimit(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	for _, name := range []string{"  ", strings.Repeat("字", 65)} {
		response := h.authed(http.MethodPost, apiTokensPath, map[string]string{"name": name})
		requireAPIError(t, response, http.StatusBadRequest, "InvalidAPITokenName")
	}

	for range 20 {
		createTestAPIToken(t, h, "Script")
	}

	overLimit := h.authed(http.MethodPost, apiTokensPath, map[string]string{"name": "Script"})
	requireAPIError(t, overLimit, http.StatusBadRequest, "APITokenLimitExceeded")
}

func TestAPITokenSessionAndCSRF(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	for _, route := range []struct{ method, path string }{
		{http.MethodGet, apiTokensPath},
		{http.MethodPost, apiTokensPath},
		{http.MethodDelete, apiTokensPath + "/unknown"},
	} {
		requireAPIError(t, h.raw(route.method, route.path, nil), http.StatusUnauthorized, "Unauthorized")
		if route.method == http.MethodGet {
			continue
		}

		request := h.newRequest(route.method, route.path, nil)
		request.Header.Del("Origin")
		request.AddCookie(h.sessionCookie())
		requireAPIError(t, h.do(request), http.StatusForbidden, "Forbidden")
	}
}
