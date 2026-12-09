package handler

import (
	"diary-api/internal/platform/response"
	"diary-api/internal/platform/security"
	"errors"
	"net/http"
)

func writePasswordBusy(w http.ResponseWriter, err error) bool {
	if !errors.Is(err, security.ErrPasswordBusy) {
		return false
	}
	w.Header().Set("Retry-After", "5")
	response.Error(w, http.StatusServiceUnavailable, "AUTH_BUSY", "Authentication temporarily busy; retry shortly", nil)
	return true
}
