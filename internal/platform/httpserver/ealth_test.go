package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

type mockDatabase struct {
	err error
}

func (m mockDatabase) PingContext(ctx context.Context) error {
	return m.err
}

func TestReadinessHandler(t *testing.T) {
	tests := []struct {
		name           string
		dbError        error
		expectedCode   int
		expectedStatus string
	}{
		{
			name:           "database available",
			dbError:        nil,
			expectedCode:   http.StatusOK,
			expectedStatus: "UP",
		},
		{
			name:           "database unavailable",
			dbError:        errors.New("connection refused"),
			expectedCode:   http.StatusServiceUnavailable,
			expectedStatus: "DOWN",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := mockDatabase{err: tt.dbError}
			handler := ReadinessHandler(db)

			req := httptest.NewRequest(
				http.MethodGet,
				"/api/v1/ready",
				nil,
			)

			recorder := httptest.NewRecorder()

			handler.ServeHTTP(recorder, req)

			if recorder.Code != tt.expectedCode {
				t.Fatalf(
					"expected status code %d, got %d",
					tt.expectedCode,
					recorder.Code,
				)
			}

			var response map[string]string

			if err := json.NewDecoder(recorder.Body).Decode(&response); err != nil {
				t.Fatalf("decode response: %v", err)
			}

			if response["status"] != tt.expectedStatus {
				t.Errorf(
					"expected status %s, got %s",
					tt.expectedStatus,
					response["status"],
				)
			}

			if response["database"] != tt.expectedStatus {
				t.Errorf(
					"expected database %s, got %s",
					tt.expectedStatus,
					response["database"],
				)
			}
		})
	}
}
