package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDeliverRefreshTokenNative(t *testing.T) {
	r := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/auth/login",
		nil,
	)

	w := httptest.NewRecorder()

	token := deliverRefreshToken(
		w,
		r,
		"test-refresh-token",
	)

	if token != "test-refresh-token" {
		t.Fatal("native client must receive refresh token")
	}

	if len(w.Result().Cookies()) != 0 {
		t.Fatal("native client must not receive cookie")
	}
}

func TestDeliverRefreshTokenBrowser(t *testing.T) {
	t.Setenv("AUTH_COOKIE_INSECURE_DEV", "false")

	r := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/auth/login",
		nil,
	)

	r.Header.Set("X-Auth-Mode", "cookie")

	w := httptest.NewRecorder()

	token := deliverRefreshToken(
		w,
		r,
		"test-refresh-token",
	)

	if token != "" {
		t.Fatal("browser must not receive JSON refresh token")
	}

	cookies := w.Result().Cookies()

	if len(cookies) != 1 {
		t.Fatal("expected exactly one refresh cookie")
	}

	cookie := cookies[0]

	if cookie.Name != refreshCookieName {
		t.Fatal("incorrect cookie name")
	}

	if cookie.Value != "test-refresh-token" {
		t.Fatal("incorrect cookie value")
	}

	if !cookie.HttpOnly || !cookie.Secure {
		t.Fatal("cookie must be HttpOnly and Secure")
	}

	if cookie.SameSite != http.SameSiteStrictMode {
		t.Fatal("cookie must use SameSite Strict")
	}

	if cookie.Path != refreshCookiePath {
		t.Fatal("incorrect cookie path")
	}

	if cookie.Domain != "" {
		t.Fatal("cookie must be host-specific")
	}
}

func TestClearRefreshCookie(t *testing.T) {
	w := httptest.NewRecorder()

	clearRefreshCookie(w)

	cookies := w.Result().Cookies()

	if len(cookies) != 1 {
		t.Fatal("expected one deletion cookie")
	}

	cookie := cookies[0]

	if cookie.MaxAge >= 0 {
		t.Fatal("cookie must be expired")
	}

	if cookie.Value != "" {
		t.Fatal("cookie value must be empty")
	}

	if cookie.Path != refreshCookiePath {
		t.Fatal("cookie deletion path must match")
	}
}

func TestReadRefreshCookie(t *testing.T) {
	r := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/auth/refresh",
		nil,
	)

	r.AddCookie(&http.Cookie{
		Name:  refreshCookieName,
		Value: "test-refresh-token",
	})

	if readRefreshCookie(r) != "test-refresh-token" {
		t.Fatal("incorrect refresh token")
	}
}
