package httpserver

import (
	"net/http"
	"strconv"
	"sync"
	"testing"
	"time"
)

func TestLoginRateLimitPerIP(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	limitedIP := "198.51.100.7:41000"

	for range loginFailureLimit - 1 {
		req := h.newRequest(http.MethodPost, "/api/auth/login", map[string]any{"password": "wrong"})
		req.RemoteAddr = limitedIP
		requireAPIError(t, h.do(req), http.StatusUnauthorized, "InvalidCredentials")
	}

	success := h.newRequest(http.MethodPost, "/api/auth/login", map[string]any{"password": testPassword})
	success.RemoteAddr = limitedIP
	requireStatus(t, h.do(success), http.StatusNoContent)

	for range loginFailureLimit {
		req := h.newRequest(http.MethodPost, "/api/auth/login", map[string]any{"password": "wrong"})
		req.RemoteAddr = limitedIP
		requireAPIError(t, h.do(req), http.StatusUnauthorized, "InvalidCredentials")
	}

	req := h.newRequest(http.MethodPost, "/api/auth/login", map[string]any{"password": testPassword})
	req.RemoteAddr = limitedIP
	requireAPIError(t, h.do(req), http.StatusTooManyRequests, "TooManyRequests")

	otherClient := h.newRequest(http.MethodPost, "/api/auth/login", map[string]any{"password": testPassword})
	otherClient.RemoteAddr = "198.51.100.8:41000"
	requireStatus(t, h.do(otherClient), http.StatusNoContent)

	h.clock.Advance(loginFailureWindow + time.Second)

	retry := h.newRequest(http.MethodPost, "/api/auth/login", map[string]any{"password": testPassword})
	retry.RemoteAddr = limitedIP
	requireStatus(t, h.do(retry), http.StatusNoContent)
}

func TestLoginLimiterReservesAttemptsAtomically(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 3, 14, 8, 0, 0, 0, time.UTC)
	limiter := newLoginLimiter(func() time.Time { return now })

	const concurrent = 50

	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		allowed int
	)

	for range concurrent {
		wg.Add(1)

		go func() {
			defer wg.Done()

			if limiter.reserveAttempt("203.0.113.9") {
				mu.Lock()
				allowed++
				mu.Unlock()
			}
		}()
	}

	wg.Wait()

	if allowed != loginFailureLimit {
		t.Fatalf("allowed attempts = %d, want %d", allowed, loginFailureLimit)
	}
}

func TestLoginLimiterBoundsTrackedIPs(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 3, 14, 8, 0, 0, 0, time.UTC)
	clock := now
	limiter := newLoginLimiter(func() time.Time { return clock })

	for i := range maxTrackedLoginIPs {
		if !limiter.reserveAttempt("192.0.2." + strconv.Itoa(i)) {
			t.Fatalf("attempt %d for a fresh ip was rejected before table filled", i)
		}
	}

	for i := range loginFailureLimit {
		if !limiter.reserveAttempt("192.0.3." + strconv.Itoa(i)) {
			t.Fatalf("overflow attempt %d within shared budget was rejected", i)
		}
	}

	if limiter.reserveAttempt("192.0.3.999") {
		t.Fatal("expected overflow attempt beyond shared budget to be rejected")
	}

	limiter.mu.Lock()
	tracked := len(limiter.attempts)
	limiter.mu.Unlock()

	if tracked != maxTrackedLoginIPs {
		t.Fatalf("tracked ips = %d, want %d (must not evict live windows)", tracked, maxTrackedLoginIPs)
	}

	// Stagger window starts so only half the entries expire before pruning.
	clock = now
	expLimiter := newLoginLimiter(func() time.Time { return clock })
	for i := range maxTrackedLoginIPs {
		if i == maxTrackedLoginIPs/2 {
			clock = clock.Add(loginFailureWindow / 2)
		}

		if !expLimiter.reserveAttempt("198.51.100." + strconv.Itoa(i)) {
			t.Fatal("unexpected limit on fresh ip")
		}
	}

	clock = now.Add(loginFailureWindow)
	if !expLimiter.reserveAttempt("203.0.113.200") {
		t.Fatal("expected fresh ip after pruning expired entries")
	}

	expLimiter.mu.Lock()
	afterPrune := len(expLimiter.attempts)
	expLimiter.mu.Unlock()
	if afterPrune != maxTrackedLoginIPs/2+1 {
		t.Fatalf("tracked after pruning expired = %d, want %d", afterPrune, maxTrackedLoginIPs/2+1)
	}
}

func TestLoginLimiterSaturationPreservesBlockedIP(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	blockedAddr := "198.51.100.77:41000"

	for range loginFailureLimit {
		req := h.newRequest(http.MethodPost, "/api/auth/login", map[string]any{"password": "wrong"})
		req.RemoteAddr = blockedAddr
		requireAPIError(t, h.do(req), http.StatusUnauthorized, "InvalidCredentials")
	}

	req := h.newRequest(http.MethodPost, "/api/auth/login", map[string]any{"password": testPassword})
	req.RemoteAddr = blockedAddr
	requireAPIError(t, h.do(req), http.StatusTooManyRequests, "TooManyRequests")

	// The blocked IP occupies one slot, so only the last request uses overflow.
	for i := range maxTrackedLoginIPs {
		flood := h.newRequest(http.MethodPost, "/api/auth/login", map[string]any{"password": "wrong"})
		flood.RemoteAddr = "192.0.2." + strconv.Itoa(i) + ":41000"
		requireAPIError(t, h.do(flood), http.StatusUnauthorized, "InvalidCredentials")
	}

	retry := h.newRequest(http.MethodPost, "/api/auth/login", map[string]any{"password": testPassword})
	retry.RemoteAddr = blockedAddr
	requireAPIError(t, h.do(retry), http.StatusTooManyRequests, "TooManyRequests")

	h.clock.Advance(loginFailureWindow + time.Second)

	afterWindow := h.newRequest(http.MethodPost, "/api/auth/login", map[string]any{"password": testPassword})
	afterWindow.RemoteAddr = blockedAddr
	requireStatus(t, h.do(afterWindow), http.StatusNoContent)
}

func TestLoginLimiterOverflowKeepsBlockingUntilExpiry(t *testing.T) {
	t.Parallel()

	h := newHarness(t)

	// Seed one early tracked entry so it expires before the overflow window does.
	earlyTrackedReq := h.newRequest(http.MethodPost, "/api/auth/login", map[string]any{"password": "wrong"})
	earlyTrackedReq.RemoteAddr = "198.51.100.10:41000"
	requireAPIError(t, h.do(earlyTrackedReq), http.StatusUnauthorized, "InvalidCredentials")

	h.clock.Advance(loginFailureWindow / 2)

	for i := range maxTrackedLoginIPs - 1 {
		fillReq := h.newRequest(http.MethodPost, "/api/auth/login", map[string]any{"password": "wrong"})
		fillReq.RemoteAddr = "192.0.2." + strconv.Itoa(i) + ":41000"
		requireAPIError(t, h.do(fillReq), http.StatusUnauthorized, "InvalidCredentials")
	}

	overflowAddr := "203.0.113.50:41000"
	for range loginFailureLimit {
		req := h.newRequest(http.MethodPost, "/api/auth/login", map[string]any{"password": "wrong"})
		req.RemoteAddr = overflowAddr
		requireAPIError(t, h.do(req), http.StatusUnauthorized, "InvalidCredentials")
	}

	blockedReq := h.newRequest(http.MethodPost, "/api/auth/login", map[string]any{"password": testPassword})
	blockedReq.RemoteAddr = overflowAddr
	requireAPIError(t, h.do(blockedReq), http.StatusTooManyRequests, "TooManyRequests")

	// Free a tracked slot by expiry while the overflow window is still live.
	h.clock.Advance(loginFailureWindow / 2)

	afterExpiryRetry := h.newRequest(http.MethodPost, "/api/auth/login", map[string]any{"password": testPassword})
	afterExpiryRetry.RemoteAddr = overflowAddr
	requireAPIError(t, h.do(afterExpiryRetry), http.StatusTooManyRequests, "TooManyRequests")

	rotatedAfterExpiry := h.newRequest(http.MethodPost, "/api/auth/login", map[string]any{"password": testPassword})
	rotatedAfterExpiry.RemoteAddr = "203.0.113.51:41000"
	requireAPIError(t, h.do(rotatedAfterExpiry), http.StatusTooManyRequests, "TooManyRequests")

	// Already-tracked addresses keep their own window; a success frees another slot.
	trackedSuccess := h.newRequest(http.MethodPost, "/api/auth/login", map[string]any{"password": testPassword})
	trackedSuccess.RemoteAddr = "192.0.2.0:41000"
	requireStatus(t, h.do(trackedSuccess), http.StatusNoContent)

	afterResetRetry := h.newRequest(http.MethodPost, "/api/auth/login", map[string]any{"password": testPassword})
	afterResetRetry.RemoteAddr = overflowAddr
	requireAPIError(t, h.do(afterResetRetry), http.StatusTooManyRequests, "TooManyRequests")

	rotatedAfterReset := h.newRequest(http.MethodPost, "/api/auth/login", map[string]any{"password": testPassword})
	rotatedAfterReset.RemoteAddr = "203.0.113.52:41000"
	requireAPIError(t, h.do(rotatedAfterReset), http.StatusTooManyRequests, "TooManyRequests")

	// Once the overflow window expires, the formerly blocked client is admitted normally.
	h.clock.Advance(loginFailureWindow/2 + time.Second)

	afterOverflowExpiry := h.newRequest(http.MethodPost, "/api/auth/login", map[string]any{"password": testPassword})
	afterOverflowExpiry.RemoteAddr = overflowAddr
	requireStatus(t, h.do(afterOverflowExpiry), http.StatusNoContent)
}
