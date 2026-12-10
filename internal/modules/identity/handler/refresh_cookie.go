package handler

import (
	"net/http"
	"os"
)

const (
	refreshCookieName = "diary_refresh"
	refreshCookiePath = "/api/v1/auth"
	authModeHeader    = "X-Auth-Mode"
)

func usesCookieAuth(r *http.Request) bool {
	return r.Header.Get(authModeHeader) == "cookie"
}

func secureRefreshCookie() bool {
	return os.Getenv("AUTH_COOKIE_INSECURE_DEV") != "true"
}

func setRefreshCookie(
	w http.ResponseWriter,
	token string,
) {
	http.SetCookie(w, &http.Cookie{
		Name:     refreshCookieName,
		Value:    token,
		Path:     refreshCookiePath,
		HttpOnly: true,
		Secure:   secureRefreshCookie(),
		SameSite: http.SameSiteStrictMode,
		MaxAge:   30 * 24 * 60 * 60,
	})
}

func clearRefreshCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     refreshCookieName,
		Value:    "",
		Path:     refreshCookiePath,
		HttpOnly: true,
		Secure:   secureRefreshCookie(),
		SameSite: http.SameSiteStrictMode,
		MaxAge:   -1,
	})
}

func readRefreshCookie(
	r *http.Request,
) string {
	cookie, err := r.Cookie(refreshCookieName)

	if err != nil {
		return ""
	}

	return cookie.Value
}

func deliverRefreshToken(
	w http.ResponseWriter,
	r *http.Request,
	token string,
) string {
	if !usesCookieAuth(r) {
		return token
	}

	setRefreshCookie(w, token)

	return ""
}
