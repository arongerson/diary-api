//go:build integration

package integration

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"diary-api/tests/testutil"
)

func authenticatedRequest(
	router http.Handler,
	method string,
	path string,
	token string,
) *httptest.ResponseRecorder {
	req := httptest.NewRequest(
		method,
		path,
		nil,
	)

	req.Header.Set(
		"Authorization",
		"Bearer "+token,
	)

	recorder := httptest.NewRecorder()

	router.ServeHTTP(recorder, req)

	return recorder
}

func TestSessionManagement(t *testing.T) {
	db := testutil.NewMySQL(t)
	router, manager := newIdentityTestRouter(t, db)

	const username = "sessionuser"

	registerLoginTestUser(t, router, username)

	login := func() refreshTestTokens {
		return readRefreshTestTokens(
			t,
			loginRequest(
				router,
				username,
				loginTestPassword,
			),
		)
	}

	deviceA := login()
	deviceB := login()
	deviceC := login()

	t.Run("logout_current_device", func(t *testing.T) {
		recorder := authenticatedRequest(
			router,
			http.MethodPost,
			"/api/v1/auth/logout",
			deviceA.AccessToken,
		)

		assertLoginStatus(
			t,
			recorder,
			http.StatusNoContent,
		)

		assertLoginStatus(
			t,
			profileRequest(
				router,
				deviceA.AccessToken,
			),
			http.StatusUnauthorized,
		)

		assertLoginStatus(
			t,
			refreshRequest(
				router,
				deviceA.RefreshToken,
			),
			http.StatusUnauthorized,
		)

		assertLoginStatus(
			t,
			profileRequest(
				router,
				deviceB.AccessToken,
			),
			http.StatusOK,
		)
	})

	t.Run("revoke_specific_device", func(t *testing.T) {
		identity, err := manager.ValidateAccessToken(
			deviceC.AccessToken,
		)

		if err != nil {
			t.Fatal(err)
		}

		path := "/api/v1/users/me/sessions/" +
			strconv.FormatInt(
				identity.SessionID,
				10,
			)

		recorder := authenticatedRequest(
			router,
			http.MethodDelete,
			path,
			deviceB.AccessToken,
		)

		assertLoginStatus(
			t,
			recorder,
			http.StatusNoContent,
		)

		assertLoginStatus(
			t,
			profileRequest(
				router,
				deviceC.AccessToken,
			),
			http.StatusUnauthorized,
		)
	})

	t.Run("cannot_revoke_another_users_session", func(t *testing.T) {
		registerLoginTestUser(
			t,
			router,
			"anotheruser",
		)

		other := readRefreshTestTokens(
			t,
			loginRequest(
				router,
				"anotheruser",
				loginTestPassword,
			),
		)

		identity, err := manager.ValidateAccessToken(
			other.AccessToken,
		)

		if err != nil {
			t.Fatal(err)
		}

		path := "/api/v1/users/me/sessions/" +
			strconv.FormatInt(
				identity.SessionID,
				10,
			)

		recorder := authenticatedRequest(
			router,
			http.MethodDelete,
			path,
			deviceB.AccessToken,
		)

		assertLoginStatus(
			t,
			recorder,
			http.StatusNotFound,
		)

		assertLoginStatus(
			t,
			profileRequest(
				router,
				other.AccessToken,
			),
			http.StatusOK,
		)
	})

	t.Run("logout_all_devices", func(t *testing.T) {
		deviceD := login()

		recorder := authenticatedRequest(
			router,
			http.MethodPost,
			"/api/v1/auth/logout-all",
			deviceB.AccessToken,
		)

		assertLoginStatus(
			t,
			recorder,
			http.StatusNoContent,
		)

		for _, device := range []refreshTestTokens{
			deviceB,
			deviceD,
		} {
			assertLoginStatus(
				t,
				profileRequest(
					router,
					device.AccessToken,
				),
				http.StatusUnauthorized,
			)

			assertLoginStatus(
				t,
				refreshRequest(
					router,
					device.RefreshToken,
				),
				http.StatusUnauthorized,
			)
		}
	})
}
