package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Freshify-HHS-ICT/backend/structs"
	"github.com/MonkyMars/gecho"
)

const scannerOrigin = "https://freshify-hhs-ict.github.io"

func testLogger() *gecho.Logger {
	return gecho.NewLogger(gecho.NewConfig(
		gecho.WithOutput(io.Discard),
		gecho.WithErrorOutput(io.Discard),
		gecho.WithColorize(false),
	))
}

func TestValidateAllowedOriginsRejectsPaths(t *testing.T) {
	if err := validateAllowedOrigins([]string{scannerOrigin}); err != nil {
		t.Fatalf("valid origin rejected: %v", err)
	}
	if err := validateAllowedOrigins([]string{scannerOrigin + "/scanner"}); err == nil {
		t.Fatal("origin containing a path was accepted")
	}
}

func TestCORSAllowsScannerPreflightAndRejectsOtherOrigin(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	handler := corsMiddleware([]string{scannerOrigin}, testLogger(), next)

	allowed := httptest.NewRequest(http.MethodOptions, "/products/create", nil)
	allowed.Header.Set("Origin", scannerOrigin)
	allowed.Header.Set("Access-Control-Request-Method", http.MethodPost)
	allowed.Header.Set("Access-Control-Request-Headers", "content-type")
	allowedResponse := httptest.NewRecorder()
	handler.ServeHTTP(allowedResponse, allowed)
	if allowedResponse.Code != http.StatusNoContent ||
		allowedResponse.Header().Get("Access-Control-Allow-Origin") != scannerOrigin ||
		allowedResponse.Header().Get("Access-Control-Allow-Methods") == "" {
		t.Fatalf("unexpected allowed preflight response: status=%d headers=%v",
			allowedResponse.Code, allowedResponse.Header())
	}

	rejected := httptest.NewRequest(http.MethodOptions, "/products/create", nil)
	rejected.Header.Set("Origin", scannerOrigin+"/scanner")
	rejected.Header.Set("Access-Control-Request-Method", http.MethodPost)
	rejectedResponse := httptest.NewRecorder()
	handler.ServeHTTP(rejectedResponse, rejected)
	if rejectedResponse.Code != http.StatusForbidden ||
		rejectedResponse.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("unexpected rejected preflight response: status=%d headers=%v",
			rejectedResponse.Code, rejectedResponse.Header())
	}
}

func TestRateLimiterAppliesPerIPBurstAndRetryAfter(t *testing.T) {
	limiter, err := newRateLimiter(&structs.RateLimitConfig{
		RequestsPerMinute: 60,
		Burst:             2,
		MaxClients:        10,
		ClientIdleTimeout: time.Minute,
	})
	if err != nil {
		t.Fatalf("create rate limiter: %v", err)
	}
	handler := rateLimitMiddleware(limiter, testLogger(), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	for i := 0; i < 2; i++ {
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		request.RemoteAddr = "192.0.2.1:1234"
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusNoContent {
			t.Fatalf("request %d status=%d, want %d", i+1, response.Code, http.StatusNoContent)
		}
	}

	limited := httptest.NewRequest(http.MethodGet, "/", nil)
	limited.RemoteAddr = "192.0.2.1:4321"
	limitedResponse := httptest.NewRecorder()
	handler.ServeHTTP(limitedResponse, limited)
	if limitedResponse.Code != http.StatusTooManyRequests ||
		limitedResponse.Header().Get("Retry-After") == "" {
		t.Fatalf("unexpected limited response: status=%d headers=%v",
			limitedResponse.Code, limitedResponse.Header())
	}

	otherClient := httptest.NewRequest(http.MethodGet, "/", nil)
	otherClient.RemoteAddr = "192.0.2.2:1234"
	otherResponse := httptest.NewRecorder()
	handler.ServeHTTP(otherResponse, otherClient)
	if otherResponse.Code != http.StatusNoContent {
		t.Fatalf("another client status=%d, want %d", otherResponse.Code, http.StatusNoContent)
	}
}

func TestRateLimiterEvictsIdleClients(t *testing.T) {
	limiter, err := newRateLimiter(&structs.RateLimitConfig{
		RequestsPerMinute: 60,
		Burst:             1,
		MaxClients:        1,
		ClientIdleTimeout: 10 * time.Second,
	})
	if err != nil {
		t.Fatalf("create rate limiter: %v", err)
	}
	now := time.Now()
	if allowed, _ := limiter.allow("192.0.2.1", now); !allowed {
		t.Fatal("first client was limited")
	}
	if allowed, _ := limiter.allow("192.0.2.2", now.Add(11*time.Second)); !allowed {
		t.Fatal("new client was limited after idle client eviction")
	}
}

func TestSecurityHeadersAreSet(t *testing.T) {
	handler := securityHeaders(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))

	for name, want := range map[string]string{
		"Cache-Control":           "no-store",
		"Content-Security-Policy": "default-src 'none'; frame-ancestors 'none'",
		"Referrer-Policy":         "no-referrer",
		"X-Content-Type-Options":  "nosniff",
		"X-Frame-Options":         "DENY",
	} {
		if got := response.Header().Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}
