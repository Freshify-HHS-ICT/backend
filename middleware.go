package main

import (
	"fmt"
	"math"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Freshify-HHS-ICT/backend/structs"
	"github.com/MonkyMars/gecho"
)

const (
	corsMethods        = "GET, POST, PATCH, DELETE, OPTIONS"
	corsAllowedHeaders = "Content-Type"
)

var allowedCORSMethods = map[string]struct{}{
	http.MethodGet:     {},
	http.MethodPost:    {},
	http.MethodPatch:   {},
	http.MethodDelete:  {},
	http.MethodOptions: {},
}

func validateAllowedOrigins(origins []string) error {
	if len(origins) == 0 {
		return fmt.Errorf("at least one allowed origin is required")
	}
	for _, origin := range origins {
		parsed, err := url.Parse(origin)
		if err != nil || parsed.Host == "" ||
			(parsed.Scheme != "https" && parsed.Scheme != "http") ||
			parsed.User != nil || parsed.Path != "" || parsed.RawQuery != "" ||
			parsed.ForceQuery || parsed.Fragment != "" || parsed.Opaque != "" {
			return fmt.Errorf("%q is not an origin URL (scheme and host only)", origin)
		}
	}
	return nil
}

type rateLimitBucket struct {
	tokens   float64
	refilled time.Time
	lastSeen time.Time
}

type rateLimiter struct {
	mu              sync.Mutex
	clients         map[string]*rateLimitBucket
	tokensPerSecond float64
	burst           float64
	maxClients      int
	idleTimeout     time.Duration
	lastCleanup     time.Time
}

func newRateLimiter(cfg *structs.RateLimitConfig) (*rateLimiter, error) {
	if cfg == nil || cfg.RequestsPerMinute < 1 || cfg.Burst < 1 ||
		cfg.MaxClients < 1 || cfg.ClientIdleTimeout <= 0 {
		return nil, fmt.Errorf("requests per minute, burst, client capacity, and client idle timeout must be positive")
	}
	return &rateLimiter{
		clients:         make(map[string]*rateLimitBucket),
		tokensPerSecond: float64(cfg.RequestsPerMinute) / 60,
		burst:           float64(cfg.Burst),
		maxClients:      cfg.MaxClients,
		idleTimeout:     cfg.ClientIdleTimeout,
	}, nil
}

func (l *rateLimiter) allow(client string, now time.Time) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.lastCleanup.IsZero() || now.Sub(l.lastCleanup) >= l.idleTimeout/2 {
		l.removeIdleClients(now)
		l.lastCleanup = now
	}

	bucket, exists := l.clients[client]
	if !exists {
		if len(l.clients) >= l.maxClients {
			return false, l.idleTimeout
		}
		bucket = &rateLimitBucket{tokens: l.burst, refilled: now}
		l.clients[client] = bucket
	}
	if elapsed := now.Sub(bucket.refilled).Seconds(); elapsed > 0 {
		bucket.tokens = math.Min(l.burst, bucket.tokens+elapsed*l.tokensPerSecond)
		bucket.refilled = now
	}
	bucket.lastSeen = now
	if bucket.tokens < 1 {
		seconds := math.Ceil((1 - bucket.tokens) / l.tokensPerSecond)
		return false, time.Duration(seconds) * time.Second
	}
	bucket.tokens--
	return true, 0
}

func (l *rateLimiter) removeIdleClients(now time.Time) {
	for client, bucket := range l.clients {
		if now.Sub(bucket.lastSeen) > l.idleTimeout {
			delete(l.clients, client)
		}
	}
}

func rateLimitMiddleware(limiter *rateLimiter, logger *gecho.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		allowed, retryAfter := limiter.allow(clientIP(r.RemoteAddr), time.Now())
		if !allowed {
			retrySeconds := int(math.Ceil(retryAfter.Seconds()))
			if retrySeconds < 1 {
				retrySeconds = 1
			}
			sendMiddlewareResponse(w, logger, gecho.TooManyRequests(w,
				gecho.WithMessage("Rate limit exceeded"),
				gecho.WithHeader("Retry-After", strconv.Itoa(retrySeconds)),
			))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func clientIP(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		return remoteAddr
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.String()
	}
	return host
}

func corsMiddleware(origins []string, logger *gecho.Logger, next http.Handler) http.Handler {
	allowedOrigins := make(map[string]struct{}, len(origins))
	for _, origin := range origins {
		allowedOrigins[origin] = struct{}{}
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		headers := w.Header()
		headers.Add("Vary", "Origin")
		origin := r.Header.Get("Origin")
		_, allowedOrigin := allowedOrigins[origin]
		if origin != "" && allowedOrigin {
			headers.Set("Access-Control-Allow-Origin", origin)
		}

		if r.Method != http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}

		headers.Add("Vary", "Access-Control-Request-Method")
		headers.Add("Vary", "Access-Control-Request-Headers")
		if !allowedOrigin || origin == "" {
			sendMiddlewareResponse(w, logger, gecho.Forbidden(w,
				gecho.WithMessage("Origin is not allowed"),
			))
			return
		}
		if _, ok := allowedCORSMethods[r.Header.Get("Access-Control-Request-Method")]; !ok {
			sendMiddlewareResponse(w, logger, gecho.MethodNotAllowed(w,
				gecho.WithMessage("Requested method is not allowed"),
			))
			return
		}
		if !corsHeadersAllowed(r.Header.Get("Access-Control-Request-Headers")) {
			sendMiddlewareResponse(w, logger, gecho.Forbidden(w,
				gecho.WithMessage("Requested headers are not allowed"),
			))
			return
		}

		headers.Set("Access-Control-Allow-Methods", corsMethods)
		headers.Set("Access-Control-Allow-Headers", corsAllowedHeaders)
		headers.Set("Access-Control-Max-Age", "600")
		sendMiddlewareResponse(w, logger, gecho.NoContent(w))
	})
}

func corsHeadersAllowed(requested string) bool {
	for _, header := range strings.Split(requested, ",") {
		header = strings.TrimSpace(header)
		if header != "" && !strings.EqualFold(header, "Content-Type") {
			return false
		}
	}
	return true
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		headers := w.Header()
		headers.Set("Cache-Control", "no-store")
		headers.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		headers.Set("Referrer-Policy", "no-referrer")
		headers.Set("X-Content-Type-Options", "nosniff")
		headers.Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}

func sendMiddlewareResponse(w http.ResponseWriter, logger *gecho.Logger, response *gecho.Response) {
	if err := response.Send(); err != nil {
		logger.Error("write middleware response", gecho.Field("error", err))
	}
}
