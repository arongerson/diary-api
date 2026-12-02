//go:build integration

package integration

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"diary-api/internal/modules/diary/dto"
	"diary-api/tests/testutil"
)

func createEntryRequest(
	router http.Handler,
	token string,
	diaryID int64,
	body string,
) *httptest.ResponseRecorder {
	path := "/api/v1/diaries/" +
		strconv.FormatInt(diaryID, 10) +
		"/entries"

	req := httptest.NewRequest(
		http.MethodPost,
		path,
		strings.NewReader(body),
	)

	req.Header.Set(
		"Content-Type",
		"application/json",
	)

	if token != "" {
		req.Header.Set(
			"Authorization",
			"Bearer "+token,
		)
	}

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	return recorder
}

func readCreatedEntry(
	t *testing.T,
	recorder *httptest.ResponseRecorder,
) dto.EntryResponse {
	t.Helper()

	assertLoginStatus(
		t,
		recorder,
		http.StatusCreated,
	)

	var result struct {
		Data dto.EntryResponse `json:"data"`
	}

	if err := json.Unmarshal(
		recorder.Body.Bytes(),
		&result,
	); err != nil {
		t.Fatal(err)
	}

	return result.Data
}

func TestCreateEntryIntegration(t *testing.T) {
	db := testutil.NewMySQL(t)

	router, manager := newDiaryTestRouter(t, db)

	usernames := []string{
		"entryowner",
		"entrywriter",
		"entryreader",
		"entrystranger",
	}

	tokens := make(map[string]string)
	userIDs := make(map[string]int64)

	for _, username := range usernames {
		registerLoginTestUser(t, router, username)

		token := readRefreshTestTokens(
			t,
			loginRequest(
				router,
				username,
				loginTestPassword,
			),
		).AccessToken

		identity, err := manager.ValidateAccessToken(
			token,
		)

		if err != nil {
			t.Fatal(err)
		}

		tokens[username] = token
		userIDs[username] = identity.UserID
	}

	ownerToken := tokens["entryowner"]
	ownerID := userIDs["entryowner"]

	diary := readCreatedDiary(
		t,
		createDiaryRequest(
			router,
			ownerToken,
			`{
                "name":"Entry Integration Diary",
                "isPrivate":false
            }`,
		),
	)

	privateDiary := readCreatedDiary(
		t,
		createDiaryRequest(
			router,
			ownerToken,
			`{
                "name":"Private Entry Diary",
                "isPrivate":true
            }`,
		),
	)

	deletedDiary := readCreatedDiary(
		t,
		createDiaryRequest(
			router,
			ownerToken,
			`{
                "name":"Deleted Entry Diary",
                "isPrivate":false
            }`,
		),
	)

	for _, diaryID := range []int64{
		diary.ID,
		privateDiary.ID,
		deletedDiary.ID,
	} {
		for _, grant := range []struct {
			username   string
			permission string
		}{
			{"entrywriter", "READ_WRITE"},
			{"entryreader", "READ"},
		} {
			_, err := db.ExecContext(
				t.Context(),
				`INSERT INTO diary_access (
                    diary_id,
                    user_id,
                    permission,
                    granted_by
                )
                VALUES (?, ?, ?, ?)`,
				diaryID,
				userIDs[grant.username],
				grant.permission,
				ownerID,
			)

			if err != nil {
				t.Fatal(err)
			}
		}
	}

	assertLoginStatus(
		t,
		mutateDiaryRequest(
			router,
			http.MethodDelete,
			ownerToken,
			deletedDiary.ID,
			"",
		),
		http.StatusNoContent,
	)

	const minimalBody = `{
        "title":"Test entry",
        "description":"",
        "occurredAt":"2026-11-29T14:30:00-05:00"
    }`

	t.Run("owner_creates_full_entry", func(t *testing.T) {
		result := readCreatedEntry(
			t,
			createEntryRequest(
				router,
				ownerToken,
				diary.ID,
				`{
                    "title":"  Family memories  ",
                    "description":"Wonderful afternoon",
                    "occurredAt":"2026-11-29T14:30:00-05:00",
                    "location":{
                        "latitude":40.1934,
                        "longitude":-85.3864
                    },
                    "keyValues":{
                        "mood":"Happy",
                        "weather":"Sunny"
                    },
                    "isPrivate":false
                }`,
			),
		)

		if result.ID <= 0 ||
			result.DiaryID != diary.ID ||
			result.OwnerID != ownerID ||
			result.UpdatedBy != ownerID {
			t.Error("incorrect entry ownership")
		}

		if result.Title != "Family memories" {
			t.Error("incorrect title")
		}

		if result.Version != 1 || result.IsPrivate {
			t.Error("incorrect version or privacy")
		}

		expectedTime := time.Date(
			2026, 11, 29,
			19, 30, 0, 0,
			time.UTC,
		)

		if !result.OccurredAt.Equal(expectedTime) {
			t.Error("incorrect UTC timestamp")
		}

		if result.Location == nil {
			t.Fatal("missing location")
		}

		if result.Location.Latitude != 40.1934 ||
			result.Location.Longitude != -85.3864 {
			t.Error("incorrect coordinates")
		}

		if result.KeyValues["mood"] != "Happy" ||
			result.KeyValues["weather"] != "Sunny" {
			t.Error("incorrect metadata")
		}

		if result.CreatedAt.IsZero() ||
			result.UpdatedAt.IsZero() {
			t.Error("missing database timestamps")
		}

		var (
			storedOwner   int64
			storedVersion int64
			storedPrivate bool
			storedTime    time.Time
			storedJSON    []byte
		)

		err := db.QueryRowContext(
			t.Context(),
			`SELECT
                owner_id,
                version,
                is_private,
                occurred_at,
                key_values
             FROM diary_entries
             WHERE id = ?`,
			result.ID,
		).Scan(
			&storedOwner,
			&storedVersion,
			&storedPrivate,
			&storedTime,
			&storedJSON,
		)

		if err != nil {
			t.Fatal(err)
		}

		if storedOwner != ownerID ||
			storedVersion != 1 ||
			storedPrivate {
			t.Error("incorrect persisted entry")
		}

		if !storedTime.Equal(expectedTime) {
			t.Error("incorrect persisted timestamp")
		}

		var metadata map[string]string

		if err := json.Unmarshal(
			storedJSON,
			&metadata,
		); err != nil {
			t.Fatal(err)
		}

		if metadata["mood"] != "Happy" {
			t.Error("metadata was not persisted")
		}
	})

	t.Run("default_private_and_optional_fields", func(t *testing.T) {
		result := readCreatedEntry(
			t,
			createEntryRequest(
				router,
				ownerToken,
				diary.ID,
				minimalBody,
			),
		)

		if !result.IsPrivate {
			t.Error("entry must default to private")
		}

		if result.Location != nil {
			t.Error("unexpected location")
		}

		if result.KeyValues == nil ||
			len(result.KeyValues) != 0 {
			t.Error("expected empty metadata object")
		}

		var latitude, longitude sql.NullString

		err := db.QueryRowContext(
			t.Context(),
			`SELECT latitude, longitude
             FROM diary_entries
             WHERE id = ?`,
			result.ID,
		).Scan(&latitude, &longitude)

		if err != nil {
			t.Fatal(err)
		}

		if latitude.Valid || longitude.Valid {
			t.Error("coordinates must be NULL")
		}
	})

	t.Run("shared_writer_owns_created_entry", func(t *testing.T) {
		result := readCreatedEntry(
			t,
			createEntryRequest(
				router,
				tokens["entrywriter"],
				diary.ID,
				minimalBody,
			),
		)

		if result.OwnerID != userIDs["entrywriter"] {
			t.Error("entry must belong to its creator")
		}

		if result.UpdatedBy != userIDs["entrywriter"] {
			t.Error("incorrect updatedBy")
		}

		if !result.IsPrivate {
			t.Error("shared entry must default to private")
		}
	})

	t.Run("authorization_matrix", func(t *testing.T) {
		tests := []struct {
			name     string
			diaryID  int64
			username string
			status   int
		}{
			{
				"owner_shareable",
				diary.ID,
				"entryowner",
				201,
			},
			{
				"writer_shareable",
				diary.ID,
				"entrywriter",
				201,
			},
			{
				"reader_shareable",
				diary.ID,
				"entryreader",
				403,
			},
			{
				"stranger_shareable",
				diary.ID,
				"entrystranger",
				404,
			},
			{
				"owner_private",
				privateDiary.ID,
				"entryowner",
				201,
			},
			{
				"writer_private",
				privateDiary.ID,
				"entrywriter",
				404,
			},
			{
				"reader_private",
				privateDiary.ID,
				"entryreader",
				404,
			},
			{
				"stranger_private",
				privateDiary.ID,
				"entrystranger",
				404,
			},
			{
				"owner_deleted",
				deletedDiary.ID,
				"entryowner",
				404,
			},
			{
				"writer_deleted",
				deletedDiary.ID,
				"entrywriter",
				404,
			},
			{
				"reader_deleted",
				deletedDiary.ID,
				"entryreader",
				404,
			},
			{
				"stranger_deleted",
				deletedDiary.ID,
				"entrystranger",
				404,
			},
			{
				"missing_diary",
				999999999,
				"entryowner",
				404,
			},
			{
				"unauthenticated",
				diary.ID,
				"",
				401,
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				assertLoginStatus(
					t,
					createEntryRequest(
						router,
						tokens[tt.username],
						tt.diaryID,
						minimalBody,
					),
					tt.status,
				)
			})
		}
	})

	t.Run("invalid_requests", func(t *testing.T) {
		bodies := []string{
			`{
                "title":" ",
                "description":"",
                "occurredAt":"2026-11-29T19:30:00Z"
            }`,
			`{
                "title":"Test",
                "description":"",
                "occurredAt":"2026-11-29T19:30:00Z",
                "location":{
                    "latitude":91,
                    "longitude":0
                }
            }`,
			`{
                "title":"Test",
                "description":"",
                "occurredAt":"2026-11-29T19:30:00Z",
                "location":{"latitude":10}
            }`,
			`{
                "title":"Test",
                "description":"",
                "occurredAt":"2026-11-29T19:30:00Z",
                "keyValues":{"rating":5}
            }`,
			`{
                "title":"Test",
                "description":"",
                "occurredAt":"2026-11-29T19:30:00Z",
                "ownerId":999
            }`,
			`{
                "title":"Test",
                "description":""
            }`,
		}

		for _, body := range bodies {
			assertLoginStatus(
				t,
				createEntryRequest(
					router,
					ownerToken,
					diary.ID,
					body,
				),
				http.StatusBadRequest,
			)
		}
	})

	t.Run("only_authorized_entries_persisted", func(t *testing.T) {
		var count int

		err := db.QueryRowContext(
			t.Context(),
			`SELECT COUNT(*)
             FROM diary_entries`,
		).Scan(&count)

		if err != nil {
			t.Fatal(err)
		}

		if count != 6 {
			t.Fatalf(
				"expected 6 entries, got %d",
				count,
			)
		}
	})
}
