//go:build integration

package integration

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
	"time"

	"diary-api/internal/modules/identity"
	"diary-api/internal/platform/notification"
	"diary-api/internal/platform/security"
	"diary-api/tests/testutil"
	"github.com/go-chi/chi/v5"
	"github.com/pquerna/otp/totp"
)

const phase76Password = "AnotherSecurePassword456!"

type phase76Mailbox struct{ messages []notification.EmailMessage }

func (m *phase76Mailbox) Send(_ context.Context, msg notification.EmailMessage) error {
	m.messages = append(m.messages, msg)
	return nil
}
func (m *phase76Mailbox) code(t *testing.T, recipient string) string {
	t.Helper()
	if len(m.messages) == 0 {
		t.Fatal("no email delivered")
	}
	msg := m.messages[len(m.messages)-1]
	if msg.To != recipient {
		t.Fatal("unexpected email recipient")
	}
	code := regexp.MustCompile(`\b[0-9]{6}\b`).FindString(msg.Body)
	if code == "" {
		t.Fatal("verification code missing from email")
	}
	return code
}
func phase76Router(t *testing.T, db *sql.DB) (http.Handler, *phase76Mailbox) {
	t.Setenv("RECOVERY_CODE_SECRET", "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	t.Helper()
	tokens, err := security.NewTokenManager("integration-test-secret-at-least-32-bytes", "diary-api", "diary-client", 15*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	m, err := identity.NewModule(db, tokens, 30*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	codes, err := security.NewVerificationCodeManager(bytes.Repeat([]byte{1}, 32))
	if err != nil {
		t.Fatal(err)
	}
	mailbox := &phase76Mailbox{}
	if err = m.ConfigurePasswordManagement(codes, mailbox); err != nil {
		t.Fatal(err)
	}
	cipher, err := security.NewSecretCipher(bytes.Repeat([]byte{2}, 32))
	if err != nil {
		t.Fatal(err)
	}
	manager, err := security.NewTOTPManager("Diary Test")
	if err != nil {
		t.Fatal(err)
	}
	if err = m.ConfigureTOTP(cipher, manager); err != nil {
		t.Fatal(err)
	}
	r := chi.NewRouter()
	r.Route("/api/v1", m.RegisterRoutes)
	return r, mailbox
}
func phase76Request(t *testing.T, r http.Handler, method, path, token string, body any, status int) *httptest.ResponseRecorder {
	t.Helper()
	var b []byte
	var err error
	if body != nil {
		b, err = json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, "/api/v1"+path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	assertLoginStatus(t, w, status)
	return w
}
func phase76Data[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var result struct {
		Data T `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result.Data
}
func phase76Error(t *testing.T, w *httptest.ResponseRecorder, want string) {
	t.Helper()
	var result struct {
		Error struct{ Code string } `json:"error"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Error.Code != want {
		t.Fatalf("expected %s, got %s", want, result.Error.Code)
	}
}
func phase76Login(t *testing.T, r http.Handler, user, password string) string {
	t.Helper()
	return readRefreshTestTokens(t, loginRequest(r, user, password)).AccessToken
}
func phase76Profile(t *testing.T, r http.Handler, token string) map[string]any {
	t.Helper()
	return phase76Data[map[string]any](t, phase76Request(t, r, "GET", "/users/me", token, nil, 200))
}
func TestPhase76Account(t *testing.T) {
	r, _ := phase76Router(t, testutil.NewMySQL(t))
	const user = "accountsecurity"
	registerLoginTestUser(t, r, user)
	token := phase76Login(t, r, user, loginTestPassword)
	phase76Request(t, r, "PATCH", "/users/me", token, map[string]any{"phoneNumber": "+12025550123"}, 200)
	if phase76Profile(t, r, token)["phoneNumber"] != "+12025550123" {
		t.Fatal("phone not updated")
	}
	phase76Request(t, r, "PATCH", "/users/me", token, map[string]any{"phoneNumber": nil}, 200)
	if phase76Profile(t, r, token)["phoneNumber"] != nil {
		t.Fatal("phone not removed")
	}
	phase76Request(t, r, "PATCH", "/users/me", token, map[string]string{"username": "changed"}, 400)
	phase76Request(t, r, "DELETE", "/users/me", token, map[string]string{"currentPassword": "wrong"}, 403)
	phase76Request(t, r, "DELETE", "/users/me", token, map[string]string{"currentPassword": loginTestPassword}, 204)
	phase76Request(t, r, "GET", "/users/me", token, nil, 401)
	assertLoginStatus(t, loginRequest(r, user, loginTestPassword), 401)
}
func TestPhase76Password(t *testing.T) {
	r, _ := phase76Router(t, testutil.NewMySQL(t))
	const user = "passwordsecurity"
	registerLoginTestUser(t, r, user)
	first := readRefreshTestTokens(t, loginRequest(r, user, loginTestPassword))
	second := phase76Login(t, r, user, loginTestPassword)
	phase76Request(t, r, "PUT", "/users/me/password", first.AccessToken, map[string]string{"currentPassword": "wrong", "newPassword": phase76Password}, 403)
	phase76Request(t, r, "PUT", "/users/me/password", first.AccessToken, map[string]string{"currentPassword": loginTestPassword, "newPassword": phase76Password}, 204)
	for _, token := range []string{first.AccessToken, second} {
		phase76Request(t, r, "GET", "/users/me", token, nil, 401)
	}
	phase76Request(t, r, "POST", "/auth/refresh", "", map[string]string{"refreshToken": first.RefreshToken}, 401)
	assertLoginStatus(t, loginRequest(r, user, loginTestPassword), 401)
	phase76Login(t, r, user, phase76Password)
}
func phase76VerifyEmail(t *testing.T, r http.Handler, m *phase76Mailbox, token, email string) {
	t.Helper()
	phase76Request(t, r, "POST", "/auth/request-email-verification", token, nil, 202)
	phase76Request(t, r, "POST", "/auth/verify-email", token, map[string]string{"code": m.code(t, email)}, 204)
	if phase76Profile(t, r, token)["emailVerified"] != true {
		t.Fatal("email not verified")
	}
}
func TestPhase76Email(t *testing.T) {
	r, m := phase76Router(t, testutil.NewMySQL(t))
	const user = "emailsecurity"
	registerLoginTestUser(t, r, user)
	token := phase76Login(t, r, user, loginTestPassword)
	phase76VerifyEmail(t, r, m, token, user+"@example.com")
	phase76Request(t, r, "PATCH", "/users/me", token, map[string]string{"email": "changed@example.com", "currentPassword": loginTestPassword}, 200)
	p := phase76Profile(t, r, token)
	if p["emailVerified"] != false || p["email"] != "changed@example.com" {
		t.Fatal("email change did not clear verification")
	}
}
func TestPhase76PasswordReset(t *testing.T) {
	r, m := phase76Router(t, testutil.NewMySQL(t))
	const user = "resetsecurity"
	email := user + "@example.com"
	registerLoginTestUser(t, r, user)
	token := phase76Login(t, r, user, loginTestPassword)
	phase76Request(t, r, "POST", "/auth/forgot-password", "", map[string]string{"email": email}, 202)
	if len(m.messages) != 0 {
		t.Fatal("reset sent to unverified account")
	}
	phase76VerifyEmail(t, r, m, token, email)
	phase76Request(t, r, "POST", "/auth/forgot-password", "", map[string]string{"email": email}, 202)
	code := m.code(t, email)
	body := map[string]string{"email": email, "code": code, "newPassword": phase76Password}
	phase76Request(t, r, "POST", "/auth/reset-password", "", body, 204)
	phase76Request(t, r, "GET", "/users/me", token, nil, 401)
	phase76Request(t, r, "POST", "/auth/reset-password", "", body, 400)
	assertLoginStatus(t, loginRequest(r, user, loginTestPassword), 401)
	phase76Login(t, r, user, phase76Password)
}
func phase76Code(t *testing.T, secret string) string {
	t.Helper()
	code, err := totp.GenerateCode(secret, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	return code
}

// Simulate a later authenticator step without waiting. Only used in isolated test databases, never in replay assertions.
func phase76Advance(t *testing.T, db *sql.DB, user string) {
	t.Helper()
	_, err := db.ExecContext(t.Context(), `UPDATE user_two_factor SET last_used_step = NULL WHERE user_id = (SELECT id FROM users WHERE username = ?)`, user)
	if err != nil {
		t.Fatal(err)
	}
}
func phase76Enable(t *testing.T, r http.Handler, user string) (string, []string) {
	t.Helper()
	registerLoginTestUser(t, r, user)
	token := phase76Login(t, r, user, loginTestPassword)
	setup := phase76Data[struct{ Secret string }](t, phase76Request(t, r, "POST", "/users/me/2fa/setup", token, map[string]string{"currentPassword": loginTestPassword}, 200))
	if setup.Secret == "" {
		t.Fatal("missing TOTP secret")
	}
	codes := phase76Data[struct{ RecoveryCodes []string }](t, phase76Request(t, r, "POST", "/users/me/2fa/enable", token, map[string]string{"currentPassword": loginTestPassword, "code": phase76Code(t, setup.Secret)}, 200)).RecoveryCodes
	if len(codes) != 10 {
		t.Fatal("expected ten recovery codes")
	}
	phase76Request(t, r, "GET", "/users/me", token, nil, 401)
	return setup.Secret, codes
}
func phase76Challenge(t *testing.T, r http.Handler, user string) string {
	t.Helper()
	w := loginRequest(r, user, loginTestPassword)
	assertLoginStatus(t, w, 202)
	d := phase76Data[struct {
		ChallengeToken, AccessToken, RefreshToken string
		TwoFactorRequired                         bool
	}](t, w)
	if !d.TwoFactorRequired || d.ChallengeToken == "" || d.AccessToken != "" || d.RefreshToken != "" {
		t.Fatal("invalid challenge response")
	}
	return d.ChallengeToken
}
func phase76Factor(t *testing.T, r http.Handler, challenge, field, code string, status int) *httptest.ResponseRecorder {
	t.Helper()
	return phase76Request(t, r, "POST", "/auth/login/2fa", "", map[string]string{"challengeToken": challenge, field: code}, status)
}
func phase76Count(t *testing.T, r http.Handler, token string, want int) {
	t.Helper()
	d := phase76Data[struct{ Remaining int }](t, phase76Request(t, r, "GET", "/users/me/2fa/recovery-codes", token, nil, 200))
	if d.Remaining != want {
		t.Fatalf("remaining codes: want %d got %d", want, d.Remaining)
	}
}
func TestPhase76TOTP(t *testing.T) {
	db := testutil.NewMySQL(t)
	r, _ := phase76Router(t, db)
	const user = "totpsecurity"
	secret, _ := phase76Enable(t, r, user)
	phase76Advance(t, db, user)
	challenge := phase76Challenge(t, r, user)
	code := phase76Code(t, secret)
	token := readRefreshTestTokens(t, phase76Factor(t, r, challenge, "code", code, 200)).AccessToken
	phase76Factor(t, r, challenge, "code", code, 401)
	challenge = phase76Challenge(t, r, user)
	phase76Error(t, phase76Factor(t, r, challenge, "code", code, 400), "INVALID_TOTP_CODE")
	if phase76Profile(t, r, token)["twoFactorEnabled"] != true {
		t.Fatal("TOTP not enabled")
	}
	phase76Advance(t, db, user)
	phase76Request(t, r, "POST", "/users/me/2fa/disable", token, map[string]string{"currentPassword": loginTestPassword, "code": phase76Code(t, secret)}, 204)
	phase76Request(t, r, "GET", "/users/me", token, nil, 401)
	phase76Login(t, r, user, loginTestPassword)
}
func TestPhase76Recovery(t *testing.T) {
	db := testutil.NewMySQL(t)
	r, _ := phase76Router(t, db)
	const user = "recoverysecurity"
	secret, codes := phase76Enable(t, r, user)
	token := readRefreshTestTokens(t, phase76Factor(t, r, phase76Challenge(t, r, user), "recoveryCode", codes[0], 200)).AccessToken
	phase76Count(t, r, token, 9)
	challenge := phase76Challenge(t, r, user)
	phase76Error(t, phase76Factor(t, r, challenge, "recoveryCode", codes[0], 400), "INVALID_RECOVERY_CODE")
	phase76Count(t, r, token, 9)
	phase76Advance(t, db, user)
	fresh := phase76Data[struct{ RecoveryCodes []string }](t, phase76Request(t, r, "POST", "/users/me/2fa/recovery-codes/regenerate", token, map[string]string{"currentPassword": loginTestPassword, "totpCode": phase76Code(t, secret)}, 200)).RecoveryCodes
	if len(fresh) != 10 {
		t.Fatal("expected ten regenerated codes")
	}
	phase76Count(t, r, token, 10)
	challenge = phase76Challenge(t, r, user)
	phase76Error(t, phase76Factor(t, r, challenge, "recoveryCode", codes[1], 400), "INVALID_RECOVERY_CODE")
	token = readRefreshTestTokens(t, phase76Factor(t, r, challenge, "recoveryCode", fresh[0], 200)).AccessToken
	phase76Request(t, r, "POST", "/users/me/2fa/disable", token, map[string]string{"currentPassword": loginTestPassword, "recoveryCode": fresh[1]}, 204)
	phase76Request(t, r, "GET", "/users/me", token, nil, 401)
	var count int
	if err := db.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM recovery_codes`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("recovery codes not removed: count=%d err=%v", count, err)
	}
	phase76Login(t, r, user, loginTestPassword)
}
func TestPhase76SensitiveOperations(t *testing.T) {
	db := testutil.NewMySQL(t)
	r, _ := phase76Router(t, db)
	const user = "sensitivesecurity"
	secret, codes := phase76Enable(t, r, user)
	token := readRefreshTestTokens(t, phase76Factor(t, r, phase76Challenge(t, r, user), "recoveryCode", codes[0], 200)).AccessToken
	for _, op := range []struct {
		method, path string
		body         map[string]string
	}{{"PATCH", "/users/me", map[string]string{"email": "new@example.com", "currentPassword": loginTestPassword}}, {"PUT", "/users/me/password", map[string]string{"currentPassword": loginTestPassword, "newPassword": phase76Password}}, {"DELETE", "/users/me", map[string]string{"currentPassword": loginTestPassword}}} {
		phase76Error(t, phase76Request(t, r, op.method, op.path, token, op.body, 403), "TOTP_REQUIRED")
	}
	if phase76Profile(t, r, token)["email"] != user+"@example.com" {
		t.Fatal("unauthorized email change")
	}
	phase76Advance(t, db, user)
	phase76Request(t, r, "PUT", "/users/me/password", token, map[string]string{"currentPassword": loginTestPassword, "newPassword": phase76Password, "totpCode": phase76Code(t, secret)}, 204)
	phase76Request(t, r, "GET", "/users/me", token, nil, 401)
	assertLoginStatus(t, loginRequest(r, user, phase76Password), 202)
}
