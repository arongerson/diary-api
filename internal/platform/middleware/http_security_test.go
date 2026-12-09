package middleware

import (
	"diary-api/internal/platform/security"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestPhase81Headers(t *testing.T) {
	w := httptest.NewRecorder()
	SecurityHeaders(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })).ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	for k, v := range map[string]string{"X-Content-Type-Options": "nosniff", "X-Frame-Options": "DENY", "Referrer-Policy": "no-referrer", "Cache-Control": "no-store", "Content-Security-Policy": "default-src 'none'; frame-ancestors 'none'; sandbox"} {
		if w.Header().Get(k) != v {
			t.Errorf("%s = %q, want %q", k, w.Header().Get(k), v)
		}
	}
}
func TestPhase81CORS(t *testing.T) {
	for _, tc := range []struct {
		name, method, origin string
		status               int
		called               bool
	}{
		{"allowed", "GET", "http://localhost:4200", 200, true}, {"denied", "GET", "https://evil.example", 403, false}, {"preflight", "OPTIONS", "http://localhost:4200", 204, false}, {"denied preflight", "OPTIONS", "https://evil.example", 403, false}, {"native client", "GET", "", 200, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			h := CORS([]string{"http://localhost:4200"})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called = true; w.WriteHeader(200) }))
			r := httptest.NewRequest(tc.method, "/", nil)
			r.Header.Set("Origin", tc.origin)
			if tc.method == "OPTIONS" {
				r.Header.Set("Access-Control-Request-Method", "POST")
				r.Header.Set("Access-Control-Request-Headers", "Authorization, Content-Type")
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tc.status || called != tc.called {
				t.Fatalf("status=%d called=%v", w.Code, called)
			}
			want := ""
			if tc.origin == "http://localhost:4200" {
				want = tc.origin
			}
			if w.Header().Get("Access-Control-Allow-Origin") != want || w.Header().Get("Access-Control-Allow-Credentials") != "" {
				t.Fatal("unexpected CORS headers")
			}
			if tc.status == 204 && !strings.Contains(w.Header().Get("Access-Control-Allow-Headers"), "Authorization") {
				t.Fatal("missing authorization allowance")
			}
		})
	}
}
func TestPhase81ClientIP(t *testing.T) {
	for _, tc := range []struct{ name, peer, forwarded, want string }{
		{"untrusted", "192.0.2.10:1234", "198.51.100.1", "192.0.2.10:0"}, {"trusted chain", "10.0.0.2:1234", "198.51.100.99, 192.0.2.20, 10.0.0.3", "192.0.2.20:0"}, {"malformed", "10.0.0.2:1234", "invalid", "10.0.0.2:0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/", nil)
			r.RemoteAddr = tc.peer
			r.Header.Set("X-Forwarded-For", tc.forwarded)
			ClientIP([]netip.Prefix{netip.MustParsePrefix("10.0.0.0/24")})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.RemoteAddr != tc.want {
					t.Errorf("got %s want %s", r.RemoteAddr, tc.want)
				}
			})).ServeHTTP(httptest.NewRecorder(), r)
		})
	}
}
func TestPhase81RateLimit(t *testing.T) {
	h := ClientIP(nil)(NewRateLimiter(2, time.Hour, 100).Middleware(false)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })))
	for _, tc := range []struct {
		ip, forwarded string
		status        int
	}{{"192.0.2.1:1", "198.51.100.1", 200}, {"192.0.2.1:2", "198.51.100.2", 200}, {"192.0.2.1:3", "198.51.100.3", 429}, {"192.0.2.2:1", "", 200}, {"[2001:db8::1]:1", "", 200}, {"[2001:db8::2]:1", "", 200}, {"[2001:db8::3]:1", "", 429}} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = tc.ip
		r.Header.Set("X-Forwarded-For", tc.forwarded)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Fatalf("%s: got %d want %d", tc.ip, w.Code, tc.status)
		}
		if w.Code == 429 && w.Header().Get("Retry-After") == "" {
			t.Fatal("missing Retry-After")
		}
	}
}
func TestPhase81UserRateLimit(t *testing.T) {
	h := NewRateLimiter(1, time.Hour, 100).Middleware(true)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }))
	for _, tc := range []struct {
		id     int64
		status int
	}{{0, 401}, {1, 200}, {1, 429}, {2, 200}} {
		r := httptest.NewRequest("POST", "/", nil)
		if tc.id > 0 {
			r = r.WithContext(security.WithUserID(r.Context(), tc.id))
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Fatalf("user %d: got %d want %d", tc.id, w.Code, tc.status)
		}
	}
}
func TestPhase81BucketRefillAndCapacity(t *testing.T) {
	l := NewRateLimiter(2, time.Minute, 1)
	now := time.Now()
	if !l.allow("a", now) || !l.allow("a", now) || l.allow("a", now) || l.allow("b", now) {
		t.Fatal("unexpected initial bucket behavior")
	}
	if !l.allow("a", now.Add(30*time.Second)) {
		t.Fatal("token did not refill")
	}
	if !l.allow("b", now.Add(2*time.Minute)) {
		t.Fatal("inactive bucket not removed")
	}
}
func TestPhase81RequestLimit(t *testing.T) {
	const limit = 128 * 1024
	for _, tc := range []struct {
		name, path string
		size       int
		unknown    bool
		status     int
		called     bool
	}{{"normal", "/api/v1/auth/login", 10, false, 200, true}, {"boundary", "/api/v1/auth/login", limit, false, 200, true}, {"oversized", "/api/v1/auth/login", limit + 1, false, 413, false}, {"unknown length", "/api/v1/auth/login", limit + 1, true, 413, true}, {"upload exemption", "/api/v1/diaries/1/entries/2/attachments", limit + 1, false, 200, true}} {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			h := RequestLimit(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				called = true
				_, err := io.Copy(io.Discard, r.Body)
				if err != nil {
					w.WriteHeader(413)
					return
				}
				w.WriteHeader(200)
			}))
			r := httptest.NewRequest("POST", tc.path, strings.NewReader(strings.Repeat("a", tc.size)))
			if tc.unknown {
				r.ContentLength = -1
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tc.status || called != tc.called {
				t.Fatalf("got status %d called %v", w.Code, called)
			}
		})
	}
}

func TestRateLimiterOutOfOrderTimestamps(t *testing.T) {
	l := NewRateLimiter(5, time.Hour, 100)

	now := time.Now()

	// Simulate five concurrent requests acquiring
	// the mutex in reverse timestamp order.
	for i := 0; i < 5; i++ {
		requestTime := now.Add(
			-time.Duration(i) * time.Millisecond,
		)

		if !l.allow("client", requestTime) {
			t.Fatalf(
				"request %d rejected: expected all five requests to be allowed",
				i+1,
			)
		}
	}

	// The sixth request must be rejected.
	if l.allow("client", now) {
		t.Fatal("sixth request should be rejected")
	}
}
