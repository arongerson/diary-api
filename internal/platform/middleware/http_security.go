package middleware

import (
	"diary-api/internal/platform/response"
	"diary-api/internal/platform/security"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"
)

func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; sandbox")
		h.Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}
func CORS(origins []string) func(http.Handler) http.Handler {
	allowed := map[string]bool{}
	for _, o := range origins {
		allowed[o] = true
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			h.Add("Vary", "Origin")
			o := r.Header.Get("Origin")
			preflight := r.Method == "OPTIONS" && r.Header.Get("Access-Control-Request-Method") != ""
			if o != "" && !allowed[o] {
				response.Error(w, 403, "ORIGIN_NOT_ALLOWED", "Origin not allowed", nil)
				return
			}
			if r.Header.Get("X-Auth-Mode") == "cookie" {
				if o == "" || !allowed[o] {
					response.Error(
						w,
						http.StatusForbidden,
						"ORIGIN_NOT_ALLOWED",
						"Browser authentication requires an allowed origin",
						nil,
					)
					return
				}
			}
			if allowed[o] {
				h.Set("Access-Control-Allow-Origin", o)
				h.Set("Access-Control-Expose-Headers", "Retry-After, Content-Disposition, Content-Range, Accept-Ranges")
			}
			if preflight {
				h.Add("Vary", "Access-Control-Request-Method")
				h.Add("Vary", "Access-Control-Request-Headers")
				h.Set("Access-Control-Allow-Methods", "GET, HEAD, POST, PUT, PATCH, DELETE, OPTIONS")
				h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Range, X-Auth-Mode")
				h.Set("Access-Control-Max-Age", "600")
				w.WriteHeader(204)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// Only trusted immediate peers may supply X-Forwarded-For. Walk from right to left.
func ClientIP(trusted []netip.Prefix) func(http.Handler) http.Handler {
	isTrusted := func(a netip.Addr) bool {
		for _, p := range trusted {
			if p.Contains(a) {
				return true
			}
		}
		return false
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			peer, e := netip.ParseAddrPort(r.RemoteAddr)
			if e != nil {
				next.ServeHTTP(w, r)
				return
			}
			ip := peer.Addr().Unmap()
			if isTrusted(ip) {
				parts := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
				for i := len(parts) - 1; i >= 0 && isTrusted(ip); i-- {
					a, e := netip.ParseAddr(strings.TrimSpace(parts[i]))
					if e != nil || a.Zone() != "" {
						ip = peer.Addr().Unmap()
						break
					}
					ip = a.Unmap()
				}
			}
			r = r.Clone(r.Context())
			r.RemoteAddr = netip.AddrPortFrom(ip, 0).String()
			next.ServeHTTP(w, r)
		})
	}
}

type bucket struct {
	tokens  float64
	updated time.Time
}
type RateLimiter struct {
	mu        sync.Mutex
	records   map[string]bucket
	limit     int
	period    time.Duration
	capacity  int
	lastSweep time.Time
}

func NewRateLimiter(limit int, period time.Duration, capacity int) *RateLimiter {
	return &RateLimiter{records: make(map[string]bucket), limit: limit, period: period, capacity: capacity}
}

func (l *RateLimiter) allow(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	if now.Sub(l.lastSweep) >= time.Minute {
		for k, b := range l.records {
			if now.Sub(b.updated) >= l.period {
				delete(l.records, k)
			}
		}

		l.lastSweep = now
	}

	b, ok := l.records[key]

	if !ok {
		if len(l.records) >= l.capacity {
			return false
		}

		b = bucket{
			tokens:  float64(l.limit),
			updated: now,
		}
	}

	// Refill only when time moves forward.
	// Concurrent requests may acquire the mutex
	// in a different order from their timestamps.
	if now.After(b.updated) {
		elapsed := now.Sub(b.updated).Seconds()

		b.tokens = min(
			float64(l.limit),
			b.tokens+elapsed*float64(l.limit)/l.period.Seconds(),
		)

		b.updated = now
	}

	allowed := b.tokens >= 1

	if allowed {
		b.tokens--
	}

	l.records[key] = b

	return allowed
}

func (l *RateLimiter) Middleware(byUser bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := "unknown"
			if a, e := netip.ParseAddrPort(r.RemoteAddr); e == nil {
				ip := a.Addr().Unmap()
				if ip.Is6() {
					key = netip.PrefixFrom(ip, 64).Masked().String()
				} else {
					key = ip.String()
				}
			}
			if byUser {
				id, ok := security.UserIDFromContext(r.Context())
				if !ok {
					response.Error(w, 401, "UNAUTHORIZED", "Authentication required", nil)
					return
				}
				key = strconv.FormatInt(id, 10)
			}
			if !l.allow(key, time.Now()) {
				w.Header().Set("Retry-After", strconv.Itoa(int(l.period/time.Second)))
				response.Error(w, 429, "RATE_LIMIT_EXCEEDED", "Too many requests. Please try again later.", nil)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
func RequestLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Existing media handler retains its own multipart limit.
		if r.Method == "POST" && strings.HasPrefix(r.URL.Path, "/api/v1/diaries/") && strings.HasSuffix(r.URL.Path, "/attachments") {
			next.ServeHTTP(w, r)
			return
		}
		const limit = 128 * 1024
		if r.ContentLength > limit {
			response.Error(w, 413, "REQUEST_TOO_LARGE", "Request body too large", nil)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		next.ServeHTTP(w, r)
	})
}
func TransferDeadlines(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		duration := 30 * time.Second
		if strings.HasPrefix(r.URL.Path, "/api/v1/diaries/") && (strings.HasSuffix(r.URL.Path, "/attachments") || strings.HasSuffix(r.URL.Path, "/content") || strings.HasSuffix(r.URL.Path, "/download")) {
			duration = 10 * time.Minute
		}
		c := http.NewResponseController(w)
		_ = c.SetReadDeadline(time.Now().Add(duration))
		_ = c.SetWriteDeadline(time.Now().Add(duration))
		next.ServeHTTP(w, r)
	})
}
