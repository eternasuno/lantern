package httpserver

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func passwordFillingLoginBudget(t *testing.T, unit string) string {
	t.Helper()

	envelope := len(encodeLoginRequest(t, ""))

	encodedUnit := len(encodeLoginRequest(t, unit)) - envelope
	if encodedUnit <= 0 {
		t.Fatalf("unit %q encodes to %d bytes", unit, encodedUnit)
	}

	budget := maxLoginBodyBytes - envelope
	count := budget / encodedUnit

	return strings.Repeat(unit, count) + strings.Repeat("a", budget-count*encodedUnit)
}

func unauthenticatedLoginRequest(body string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(body))
	req.Header.Set("Origin", testAppURL)
	req.Header.Set("Content-Type", "application/json")

	return req
}

func encodeLoginRequest(t *testing.T, password string) string {
	t.Helper()

	body, err := json.Marshal(loginRequest{Password: password})
	if err != nil {
		t.Fatalf("encode login request: %v", err)
	}

	return strings.NewReplacer(`\u003c`, "<", `\u003e`, ">", `\u0026`, "&", `\u2028`, "\u2028", `\u2029`, "\u2029").Replace(string(body))
}
