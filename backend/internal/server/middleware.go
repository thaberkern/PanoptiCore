package server

import (
	"bytes"
	"compress/gzip"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"math"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

func generateRequestID() string {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "req_" + strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return "req_" + hex.EncodeToString(b[:])
}

func isValidRequestID(id string) bool {
	if id == "" || len(id) > 128 {
		return false
	}
	for _, r := range id {
		isAlphaNum := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
		if !isAlphaNum && r != '-' && r != '_' && r != '.' {
			return false
		}
	}
	return true
}

func withRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqID := strings.TrimSpace(r.Header.Get("X-Request-Id"))
		if !isValidRequestID(reqID) {
			reqID = generateRequestID()
		}
		w.Header().Set("X-Request-Id", reqID)
		ctx := ContextWithRequestID(r.Context(), reqID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// MiddlewareConfig controls edge security middlewares (CORS & rate limiting).
type MiddlewareConfig struct {
	CORSAllowedOrigins []string
	RateLimitRPS       float64
	RateLimitBurst     int
}

func middlewareConfigFromEnv() MiddlewareConfig {
	var origins []string
	if raw := strings.TrimSpace(os.Getenv("CORS_ALLOWED_ORIGINS")); raw != "" {
		for _, part := range strings.Split(raw, ",") {
			if trimmed := strings.TrimSpace(part); trimmed != "" {
				origins = append(origins, trimmed)
			}
		}
	}

	rps := 100.0
	if raw := strings.TrimSpace(os.Getenv("RATE_LIMIT_RPS")); raw != "" {
		if parsed, err := strconv.ParseFloat(raw, 64); err == nil && parsed >= 0 {
			rps = parsed
		}
	}

	burst := 200
	if raw := strings.TrimSpace(os.Getenv("RATE_LIMIT_BURST")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			burst = parsed
		}
	}

	return MiddlewareConfig{
		CORSAllowedOrigins: origins,
		RateLimitRPS:       rps,
		RateLimitBurst:     burst,
	}
}

func withCORS(allowedOrigins []string, next http.Handler) http.Handler {
	if len(allowedOrigins) == 0 {
		return next
	}
	allowAll := len(allowedOrigins) == 1 && allowedOrigins[0] == "*"

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" {
			allowed := allowAll
			if !allowed {
				for _, o := range allowedOrigins {
					if o == origin {
						allowed = true
						break
					}
				}
			}
			if allowed {
				if allowAll {
					w.Header().Set("Access-Control-Allow-Origin", "*")
				} else {
					w.Header().Set("Access-Control-Allow-Origin", origin)
					w.Header().Add("Vary", "Origin")
				}
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, If-Match, Idempotency-Key, X-Request-Id")
				w.Header().Set("Access-Control-Expose-Headers", "ETag, X-Request-Id, X-RateLimit-Limit, X-RateLimit-Remaining, X-RateLimit-Reset")
			}
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

type tokenBucket struct {
	tokens     float64
	lastRefill time.Time
}

type rateLimiter struct {
	mu      sync.Mutex
	rps     float64
	burst   float64
	buckets map[string]*tokenBucket
}

func newRateLimiter(rps float64, burst int) *rateLimiter {
	if burst <= 0 {
		burst = int(math.Max(1, rps))
	}
	return &rateLimiter{
		rps:     rps,
		burst:   float64(burst),
		buckets: make(map[string]*tokenBucket),
	}
}

func (rl *rateLimiter) allow(key string, now time.Time) (allowed bool, remaining int, resetUnix int64) {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	b, ok := rl.buckets[key]
	if !ok {
		b = &tokenBucket{
			tokens:     rl.burst,
			lastRefill: now,
		}
		rl.buckets[key] = b
	}

	elapsed := now.Sub(b.lastRefill).Seconds()
	if elapsed > 0 {
		b.tokens = math.Min(rl.burst, b.tokens+elapsed*rl.rps)
		b.lastRefill = now
	}

	resetUnix = now.Add(time.Second).Unix()
	if b.tokens < 1.0 {
		return false, 0, resetUnix
	}

	b.tokens -= 1.0
	return true, int(math.Floor(b.tokens)), resetUnix
}

func rateLimitKey(r *http.Request) string {
	if auth := r.Header.Get("Authorization"); strings.HasPrefix(auth, "Bearer ") {
		token := strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
		if len(token) > 16 {
			return "tok:" + token[:16]
		}
		if token != "" {
			return "tok:" + token
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil && host != "" {
		return "ip:" + host
	}
	if r.RemoteAddr != "" {
		return "ip:" + r.RemoteAddr
	}
	return "ip:unknown"
}

func withRateLimit(rps float64, burst int, next http.Handler) http.Handler {
	if rps <= 0 {
		return next
	}
	limiter := newRateLimiter(rps, burst)
	limitStr := strconv.Itoa(burst)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := rateLimitKey(r)
		allowed, remaining, resetUnix := limiter.allow(key, time.Now())

		w.Header().Set("X-RateLimit-Limit", limitStr)
		w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(remaining))
		w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(resetUnix, 10))

		if !allowed {
			w.Header().Set("Retry-After", "1")
			writeProblem(
				r.Context(),
				nil,
				w,
				http.StatusTooManyRequests,
				"RATE_LIMIT_EXCEEDED",
				"Rate Limit Exceeded",
				"too many requests, please retry later",
			)
			return
		}
		next.ServeHTTP(w, r)
	})
}

type idempotencyEntry struct {
	status      int
	contentType string
	etag        string
	body        []byte
	expiresAt   time.Time
}

type idempotencyRecorder struct {
	http.ResponseWriter
	status int
	buf    bytes.Buffer
}

func (rec *idempotencyRecorder) WriteHeader(code int) {
	rec.status = code
	rec.ResponseWriter.WriteHeader(code)
}

func (rec *idempotencyRecorder) Write(p []byte) (int, error) {
	if rec.status == 0 {
		rec.status = http.StatusOK
	}
	rec.buf.Write(p)
	return rec.ResponseWriter.Write(p)
}

func withIdempotency(next http.Handler) http.Handler {
	var mu sync.Mutex
	entries := make(map[string]idempotencyEntry)
	const ttl = 10 * time.Minute

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			next.ServeHTTP(w, r)
			return
		}
		key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
		if key == "" {
			next.ServeHTTP(w, r)
			return
		}

		// The caller is part of the key, so nobody can replay another user's response.
		caller := sha256.Sum256([]byte(r.Header.Get("Authorization")))
		cacheKey := r.URL.Path + "|" + hex.EncodeToString(caller[:]) + "|" + key
		now := time.Now()

		mu.Lock()
		if entry, ok := entries[cacheKey]; ok && entry.expiresAt.After(now) {
			mu.Unlock()
			if entry.contentType != "" {
				w.Header().Set("Content-Type", entry.contentType)
			}
			if entry.etag != "" {
				w.Header().Set("ETag", entry.etag)
			}
			w.Header().Set("X-Idempotency-Replayed", "true")
			w.WriteHeader(entry.status)
			_, _ = w.Write(entry.body)
			return
		}
		mu.Unlock()

		rec := &idempotencyRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)

		// Responses with secrets are marked no-store and must not be kept.
		if rec.status >= 200 && rec.status < 300 && w.Header().Get("Cache-Control") != "no-store" {
			mu.Lock()
			entries[cacheKey] = idempotencyEntry{
				status:      rec.status,
				contentType: w.Header().Get("Content-Type"),
				etag:        w.Header().Get("ETag"),
				body:        bytes.Clone(rec.buf.Bytes()),
				expiresAt:   now.Add(ttl),
			}
			mu.Unlock()
		}
	})
}

const defaultJSONMaxBodyBytes = 2 << 20 // 2 MB

// syncMaxBodyBytes leaves room for 5,000 employees in one request (SPEC-0024).
const syncMaxBodyBytes = 10 << 20

// withSecurityHeaders sets baseline HTTP security headers on every response.
func withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("Permissions-Policy", "geolocation=(), microphone=(), camera=()")
		next.ServeHTTP(w, r)
	})
}

// withMaxBodyBytes caps request body size on standard JSON routes (excluding SBOM & CSV bulk upload routes).
func withMaxBodyBytes(maxBytes int64, next http.Handler) http.Handler {
	if maxBytes <= 0 {
		maxBytes = defaultJSONMaxBodyBytes
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body != nil &&
			!strings.HasSuffix(r.URL.Path, "/bom/import") &&
			r.URL.Path != "/api/v1/admin/technology-sources/upload" &&
			!strings.HasSuffix(r.URL.Path, "/imports/csv/parse") {
			limit := maxBytes
			if r.URL.Path == "/api/v1/employees/bulk" || r.URL.Path == "/api/v1/employees/import/csv" {
				limit = max(limit, syncMaxBodyBytes)
			}
			r.Body = http.MaxBytesReader(w, r.Body, limit)
		}
		next.ServeHTTP(w, r)
	})
}

// withAuthRateLimit applies a strict per-IP brute-force rate limit to login and refresh endpoints.
func withAuthRateLimit(next http.HandlerFunc) http.Handler {
	rps := 1.0 // ~60 req/min sustained
	burst := 15
	if raw := strings.TrimSpace(os.Getenv("AUTH_RATE_LIMIT_RPS")); raw != "" {
		if parsed, err := strconv.ParseFloat(raw, 64); err == nil && parsed > 0 {
			rps = parsed
		}
	}
	if raw := strings.TrimSpace(os.Getenv("AUTH_RATE_LIMIT_BURST")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			burst = parsed
		}
	}
	return withRateLimit(rps, burst, next)
}

type gzipResponseWriter struct {
	io.Writer
	http.ResponseWriter
}

func (w *gzipResponseWriter) Write(b []byte) (int, error) {
	return w.Writer.Write(b)
}

// withGzip compresses HTTP responses when the client sends Accept-Encoding: gzip.
func withGzip(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") || r.URL.Path == "/mcp" {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Add("Vary", "Accept-Encoding")
		gz := gzip.NewWriter(w)
		defer func() { _ = gz.Close() }()
		next.ServeHTTP(&gzipResponseWriter{Writer: gz, ResponseWriter: w}, r)
	})
}

// withCacheInvalidation invalidates cached read hotspots after any mutating request (POST/PUT/PATCH/DELETE).
func withCacheInvalidation(c interface{ InvalidateAll() }, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
		if r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch || r.Method == http.MethodDelete {
			if strings.HasPrefix(r.URL.Path, "/api/v1/admin/") ||
				strings.HasPrefix(r.URL.Path, "/api/v1/components") ||
				strings.HasPrefix(r.URL.Path, "/api/v1/relations") ||
				strings.HasPrefix(r.URL.Path, "/api/v1/survey") ||
				strings.HasPrefix(r.URL.Path, "/api/v1/kpis") {
				c.InvalidateAll()
			}
		}
	})
}
