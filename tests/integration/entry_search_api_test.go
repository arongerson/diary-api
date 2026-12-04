//go:build integration

package integration

import (
	"database/sql"
	"diary-api/internal/modules/diary/dto"
	"diary-api/tests/testutil"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strconv"
	"testing"
	"time"
)

type searchAPIFixture struct {
	ownerToken    string
	writerToken   string
	readerToken   string
	strangerToken string

	ownerID    int64
	writerID   int64
	readerID   int64
	strangerID int64

	sharedDiaryID  int64
	privateDiaryID int64

	entries map[string]int64
	base    time.Time
}

func createSearchAPIFixture(
	t *testing.T,
	db *sql.DB,
) (http.Handler, searchAPIFixture) {

	t.Helper()

	router, manager := newDiaryTestRouter(t, db)

	ctx := t.Context()

	createUser := func(username string) (int64, string) {

		registerLoginTestUser(
			t,
			router,
			username,
		)

		recorder := loginRequest(
			router,
			username,
			loginTestPassword,
		)

		assertLoginStatus(
			t,
			recorder,
			http.StatusOK,
		)

		token := readRefreshTestTokens(
			t,
			recorder,
		).AccessToken

		identity, err := manager.ValidateAccessToken(token)

		if err != nil {
			t.Fatal(err)
		}

		return identity.UserID, token
	}

	fixture := searchAPIFixture{
		entries: make(map[string]int64),
		base: time.Date(
			2026, time.July, 1,
			12, 0, 0, 0,
			time.UTC,
		),
	}

	fixture.ownerID, fixture.ownerToken =
		createUser("searchapiowner")

	fixture.writerID, fixture.writerToken =
		createUser("searchapiwriter")

	fixture.readerID, fixture.readerToken =
		createUser("searchapireader")

	fixture.strangerID, fixture.strangerToken =
		createUser("searchapistranger")

	fixture.sharedDiaryID = insertSearchTestDiary(
		t,
		ctx,
		db,
		fixture.ownerID,
		"Travel Journal",
		false,
	)

	fixture.privateDiaryID = insertSearchTestDiary(
		t,
		ctx,
		db,
		fixture.ownerID,
		"Personal Journal",
		true,
	)

	insertSearchAuthorizationGrant(
		t,
		ctx,
		db,
		fixture.sharedDiaryID,
		fixture.writerID,
		fixture.ownerID,
		"READ_WRITE",
	)

	insertSearchAuthorizationGrant(
		t,
		ctx,
		db,
		fixture.sharedDiaryID,
		fixture.readerID,
		fixture.ownerID,
		"READ",
	)

	// A: Owner's shared entry.
	fixture.entries["A"] = insertSearchTestEntry(
		t,
		ctx,
		db,
		fixture.sharedDiaryID,
		fixture.ownerID,
		"Florida vacation",
		"We visited Miami.",
		fixture.base,
		false,
		`{"country":"USA","weather":"Sunny"}`,
	)

	// B: Writer's shared entry.
	fixture.entries["B"] = insertSearchTestEntry(
		t,
		ctx,
		db,
		fixture.sharedDiaryID,
		fixture.writerID,
		"Florida wildlife",
		"We saw alligators.",
		fixture.base.AddDate(0, 0, 1),
		false,
		`{"country":"USA","weather":"Cloudy"}`,
	)

	// C: Owner's private entry in a shared diary.
	fixture.entries["C"] = insertSearchTestEntry(
		t,
		ctx,
		db,
		fixture.sharedDiaryID,
		fixture.ownerID,
		"Private Florida plans",
		"Planning another trip.",
		fixture.base.AddDate(0, 0, 2),
		true,
		`{"country":"USA","weather":"Sunny"}`,
	)

	// D: Writer's private entry in a shared diary.
	fixture.entries["D"] = insertSearchTestEntry(
		t,
		ctx,
		db,
		fixture.sharedDiaryID,
		fixture.writerID,
		"Private Florida memories",
		"My personal memories.",
		fixture.base.AddDate(0, 0, 3),
		true,
		`{"country":"USA"}`,
	)

	// E: Entry belonging to the owner's private diary.
	fixture.entries["E"] = insertSearchTestEntry(
		t,
		ctx,
		db,
		fixture.privateDiaryID,
		fixture.ownerID,
		"Florida personal journal",
		"Personal travel notes.",
		fixture.base.AddDate(0, 0, 4),
		false,
		`{"country":"USA"}`,
	)

	// F: An entry that does not match Florida.
	fixture.entries["F"] = insertSearchTestEntry(
		t,
		ctx,
		db,
		fixture.sharedDiaryID,
		fixture.ownerID,
		"Tanzania safari",
		"We visited Serengeti.",
		fixture.base.AddDate(0, 0, 5),
		false,
		`{"country":"Tanzania","weather":"Sunny"}`,
	)

	return router, fixture
}

func entrySearchAPIRequest(
	router http.Handler,
	token string,
	query string,
) *httptest.ResponseRecorder {

	path := "/api/v1/entries/search"

	if query != "" {
		path += "?" + query
	}

	request := httptest.NewRequest(
		http.MethodGet,
		path,
		nil,
	)

	if token != "" {
		request.Header.Set(
			"Authorization",
			"Bearer "+token,
		)
	}

	recorder := httptest.NewRecorder()

	router.ServeHTTP(recorder, request)

	return recorder
}

func readEntrySearchAPIResponse(
	t *testing.T,
	recorder *httptest.ResponseRecorder,
) dto.EntrySearchResponse {

	t.Helper()

	if recorder.Code != http.StatusOK {
		t.Fatalf(
			"expected status 200, got %d: %s",
			recorder.Code,
			recorder.Body.String(),
		)
	}

	var envelope struct {
		Data dto.EntrySearchResponse `json:"data"`
	}

	if err := json.Unmarshal(
		recorder.Body.Bytes(),
		&envelope,
	); err != nil {
		t.Fatal(err)
	}

	if envelope.Data.Items == nil {
		t.Fatal("expected items array, got null")
	}

	if got := recorder.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf(
			"expected Cache-Control no-store, got %q",
			got,
		)
	}

	return envelope.Data
}

func assertEntrySearchAPIResults(
	t *testing.T,
	result dto.EntrySearchResponse,
	expectedIDs []int64,
	expectedPermission string,
) {

	t.Helper()

	actualIDs := make(
		[]int64,
		0,
		len(result.Items),
	)

	for _, item := range result.Items {

		actualIDs = append(actualIDs, item.ID)

		if item.EffectivePermission != expectedPermission {
			t.Errorf(
				"entry %d: expected permission %q, got %q",
				item.ID,
				expectedPermission,
				item.EffectivePermission,
			)
		}
	}

	if !reflect.DeepEqual(actualIDs, expectedIDs) {
		t.Errorf(
			"expected entry IDs %v, got %v",
			expectedIDs,
			actualIDs,
		)
	}
}

func assertEntrySearchAPIError(
	t *testing.T,
	recorder *httptest.ResponseRecorder,
	expectedStatus int,
	expectedCode string,
) {

	t.Helper()

	if recorder.Code != expectedStatus {
		t.Fatalf(
			"expected status %d, got %d: %s",
			expectedStatus,
			recorder.Code,
			recorder.Body.String(),
		)
	}

	var envelope struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}

	if err := json.Unmarshal(
		recorder.Body.Bytes(),
		&envelope,
	); err != nil {
		t.Fatal(err)
	}

	if envelope.Error.Code != expectedCode {
		t.Errorf(
			"expected error code %q, got %q",
			expectedCode,
			envelope.Error.Code,
		)
	}

	if envelope.Error.Message == "" {
		t.Error("expected a non-empty error message")
	}
}

func TestEntrySearchAPIIntegration(t *testing.T) {

	db := testutil.NewMySQL(t)

	router, fixture := createSearchAPIFixture(t, db)

	entries := fixture.entries

	sharedDiaryID := strconv.FormatInt(
		fixture.sharedDiaryID,
		10,
	)

	privateDiaryID := strconv.FormatInt(
		fixture.privateDiaryID,
		10,
	)

	tests := []struct {
		name       string
		token      string
		query      string
		expected   []int64
		permission string
	}{
		{
			name:  "owner_text_search",
			token: fixture.ownerToken,
			query: "q=Florida&sort=newest",
			expected: []int64{
				entries["E"],
				entries["C"],
				entries["B"],
				entries["A"],
			},
			permission: "OWNER",
		},
		{
			name:  "partial_word_search",
			token: fixture.ownerToken,
			query: "q=Florid&sort=newest",
			expected: []int64{
				entries["E"],
				entries["C"],
				entries["B"],
				entries["A"],
			},
			permission: "OWNER",
		},
		{
			name:  "writer_search",
			token: fixture.writerToken,
			query: "q=Florida&sort=newest",
			expected: []int64{
				entries["D"],
				entries["B"],
				entries["A"],
			},
			permission: "READ_WRITE",
		},
		{
			name:  "reader_search",
			token: fixture.readerToken,
			query: "q=Florida&sort=newest",
			expected: []int64{
				entries["B"],
				entries["A"],
			},
			permission: "READ",
		},
		{
			name:       "stranger_search",
			token:      fixture.strangerToken,
			query:      "q=Florida",
			expected:   []int64{},
			permission: "",
		},
		{
			name:  "specific_diary",
			token: fixture.ownerToken,
			query: "q=Florida&sort=newest&diaryId=" +
				sharedDiaryID,
			expected: []int64{
				entries["C"],
				entries["B"],
				entries["A"],
			},
			permission: "OWNER",
		},
		{
			name:  "diary_only_search",
			token: fixture.readerToken,
			query: "diaryId=" + sharedDiaryID,
			expected: []int64{
				entries["F"],
				entries["B"],
				entries["A"],
			},
			permission: "READ",
		},
		{
			name:     "inaccessible_private_diary",
			token:    fixture.readerToken,
			query:    "diaryId=" + privateDiaryID,
			expected: []int64{},
		},
		{
			name:  "metadata_key_exists",
			token: fixture.readerToken,
			query: "metadataKey=country",
			expected: []int64{
				entries["F"],
				entries["B"],
				entries["A"],
			},
			permission: "READ",
		},
		{
			name:  "exact_metadata_value",
			token: fixture.ownerToken,
			query: "metadataKey=weather&metadataValue=Sunny",
			expected: []int64{
				entries["F"],
				entries["C"],
				entries["A"],
			},
			permission: "OWNER",
		},
		{
			name:  "combined_text_and_metadata",
			token: fixture.ownerToken,
			query: "q=Florida&sort=newest" +
				"&metadataKey=weather&metadataValue=Sunny",
			expected: []int64{
				entries["C"],
				entries["A"],
			},
			permission: "OWNER",
		},
		{
			name:  "date_range",
			token: fixture.ownerToken,
			query: "fromDate=2026-07-02T00:00:00Z" +
				"&toDate=2026-07-04T00:00:00Z",
			expected: []int64{
				entries["C"],
				entries["B"],
			},
			permission: "OWNER",
		},
		{
			name:  "oldest_first",
			token: fixture.readerToken,
			query: "q=Florida&sort=oldest",
			expected: []int64{
				entries["A"],
				entries["B"],
			},
			permission: "READ",
		},
		{
			name:     "no_matching_entries",
			token:    fixture.ownerToken,
			query:    "q=zzzzzzzzzz",
			expected: []int64{},
		},
	}

	for _, tt := range tests {

		t.Run(tt.name, func(t *testing.T) {

			recorder := entrySearchAPIRequest(
				router,
				tt.token,
				tt.query,
			)

			result := readEntrySearchAPIResponse(
				t,
				recorder,
			)

			assertEntrySearchAPIResults(
				t,
				result,
				tt.expected,
				tt.permission,
			)

			if result.Pagination.Limit != 20 {
				t.Errorf(
					"expected default limit 20, got %d",
					result.Pagination.Limit,
				)
			}

			if result.Pagination.Offset != 0 {
				t.Error("expected default offset 0")
			}

			if result.Pagination.HasMore {
				t.Error("unexpected additional page")
			}
		})
	}
}

func TestEntrySearchAPIPagination(t *testing.T) {

	db := testutil.NewMySQL(t)

	router, fixture := createSearchAPIFixture(t, db)

	tests := []struct {
		name     string
		offset   int32
		expected []int64
		hasMore  bool
	}{
		{
			name:   "first_page",
			offset: 0,
			expected: []int64{
				fixture.entries["B"],
			},
			hasMore: true,
		},
		{
			name:   "second_page",
			offset: 1,
			expected: []int64{
				fixture.entries["A"],
			},
			hasMore: false,
		},
		{
			name:     "beyond_final_page",
			offset:   2,
			expected: []int64{},
			hasMore:  false,
		},
	}

	for _, tt := range tests {

		t.Run(tt.name, func(t *testing.T) {

			query := url.Values{}

			query.Set("q", "Florida")
			query.Set("sort", "newest")
			query.Set("limit", "1")
			query.Set(
				"offset",
				strconv.FormatInt(int64(tt.offset), 10),
			)

			recorder := entrySearchAPIRequest(
				router,
				fixture.readerToken,
				query.Encode(),
			)

			result := readEntrySearchAPIResponse(
				t,
				recorder,
			)

			assertEntrySearchAPIResults(
				t,
				result,
				tt.expected,
				"READ",
			)

			if result.Pagination.Limit != 1 {
				t.Error("expected limit 1")
			}

			if result.Pagination.Offset != tt.offset {
				t.Errorf(
					"expected offset %d, got %d",
					tt.offset,
					result.Pagination.Offset,
				)
			}

			if result.Pagination.HasMore != tt.hasMore {
				t.Errorf(
					"expected hasMore %t, got %t",
					tt.hasMore,
					result.Pagination.HasMore,
				)
			}
		})
	}
}

func TestEntrySearchAPIValidation(t *testing.T) {

	db := testutil.NewMySQL(t)

	router, fixture := createSearchAPIFixture(t, db)

	tests := []struct {
		name   string
		token  string
		query  string
		status int
		code   string
	}{
		{
			name:   "missing_authentication",
			query:  "q=Florida",
			status: http.StatusUnauthorized,
			code:   "UNAUTHORIZED",
		},
		{
			name:   "missing_search_criteria",
			token:  fixture.ownerToken,
			status: http.StatusBadRequest,
			code:   "INVALID_SEARCH_CRITERIA",
		},
		{
			name:   "empty_search_text",
			token:  fixture.ownerToken,
			query:  "q=",
			status: http.StatusBadRequest,
			code:   "INVALID_SEARCH_QUERY",
		},
		{
			name:   "short_search_text",
			token:  fixture.ownerToken,
			query:  "q=ab",
			status: http.StatusBadRequest,
			code:   "INVALID_SEARCH_QUERY",
		},
		{
			name:   "invalid_diary_id",
			token:  fixture.ownerToken,
			query:  "diaryId=-1",
			status: http.StatusBadRequest,
			code:   "INVALID_DIARY_ID",
		},
		{
			name:   "invalid_date",
			token:  fixture.ownerToken,
			query:  "fromDate=invalid",
			status: http.StatusBadRequest,
			code:   "INVALID_DATE_RANGE",
		},
		{
			name:  "reversed_date_range",
			token: fixture.ownerToken,
			query: "fromDate=2026-07-05T00:00:00Z" +
				"&toDate=2026-07-01T00:00:00Z",
			status: http.StatusBadRequest,
			code:   "INVALID_DATE_RANGE",
		},
		{
			name:   "metadata_value_without_key",
			token:  fixture.ownerToken,
			query:  "metadataValue=USA",
			status: http.StatusBadRequest,
			code:   "INVALID_METADATA_FILTER",
		},
		{
			name:   "invalid_sort",
			token:  fixture.ownerToken,
			query:  "q=Florida&sort=random",
			status: http.StatusBadRequest,
			code:   "INVALID_SEARCH_SORT",
		},
		{
			name:   "invalid_limit",
			token:  fixture.ownerToken,
			query:  "q=Florida&limit=101",
			status: http.StatusBadRequest,
			code:   "INVALID_PAGINATION",
		},
		{
			name:   "negative_offset",
			token:  fixture.ownerToken,
			query:  "q=Florida&offset=-1",
			status: http.StatusBadRequest,
			code:   "INVALID_PAGINATION",
		},
		{
			name:   "duplicate_parameter",
			token:  fixture.ownerToken,
			query:  "q=Florida&q=Miami",
			status: http.StatusBadRequest,
			code:   "INVALID_QUERY",
		},
	}

	for _, tt := range tests {

		t.Run(tt.name, func(t *testing.T) {

			recorder := entrySearchAPIRequest(
				router,
				tt.token,
				tt.query,
			)

			assertEntrySearchAPIError(
				t,
				recorder,
				tt.status,
				tt.code,
			)
		})
	}
}

func TestEntrySearchAPIResponseMapping(t *testing.T) {

	db := testutil.NewMySQL(t)

	router, fixture := createSearchAPIFixture(t, db)

	recorder := entrySearchAPIRequest(
		router,
		fixture.readerToken,
		"q=Florida+vacation",
	)

	result := readEntrySearchAPIResponse(
		t,
		recorder,
	)

	if len(result.Items) != 1 {
		t.Fatalf(
			"expected one result, got %d",
			len(result.Items),
		)
	}

	item := result.Items[0]

	if item.ID != fixture.entries["A"] {
		t.Errorf("unexpected entry ID: %d", item.ID)
	}

	if item.DiaryID != fixture.sharedDiaryID {
		t.Errorf("unexpected diary ID: %d", item.DiaryID)
	}

	if item.DiaryName != "Travel Journal" {
		t.Errorf("unexpected diary name: %q", item.DiaryName)
	}

	if item.OwnerID != fixture.ownerID {
		t.Errorf("unexpected owner ID: %d", item.OwnerID)
	}

	if item.Title != "Florida vacation" {
		t.Errorf("unexpected title: %q", item.Title)
	}

	if item.Description != "We visited Miami." {
		t.Errorf("unexpected description: %q", item.Description)
	}

	if !item.OccurredAt.Equal(fixture.base) {
		t.Errorf("unexpected occurredAt: %v", item.OccurredAt)
	}

	if item.IsPrivate {
		t.Error("expected a non-private entry")
	}

	if item.Version != 1 {
		t.Errorf("unexpected version: %d", item.Version)
	}

	if item.EffectivePermission != "READ" {
		t.Errorf(
			"unexpected permission: %q",
			item.EffectivePermission,
		)
	}

	expectedMetadata := map[string]string{
		"country": "USA",
		"weather": "Sunny",
	}

	if !reflect.DeepEqual(
		item.KeyValues,
		expectedMetadata,
	) {
		t.Errorf(
			"unexpected metadata: %v",
			item.KeyValues,
		)
	}
}

func TestEntrySearchAPIAccessRevocation(t *testing.T) {

	db := testutil.NewMySQL(t)

	router, fixture := createSearchAPIFixture(t, db)

	query := "q=Florida&sort=newest"

	// 1. Verify that the reader initially has access.
	before := readEntrySearchAPIResponse(
		t,
		entrySearchAPIRequest(
			router,
			fixture.readerToken,
			query,
		),
	)

	assertEntrySearchAPIResults(
		t,
		before,
		[]int64{
			fixture.entries["B"],
			fixture.entries["A"],
		},
		"READ",
	)

	// 2. Revoke the reader's access through the REST API.
	revokePath := "/api/v1/diaries/" +
		strconv.FormatInt(fixture.sharedDiaryID, 10) +
		"/access/" +
		strconv.FormatInt(fixture.readerID, 10)

	recorder := authenticatedRequest(
		router,
		http.MethodDelete,
		revokePath,
		fixture.ownerToken,
	)

	if recorder.Code != http.StatusNoContent {
		t.Fatalf(
			"expected revocation status 204, got %d: %s",
			recorder.Code,
			recorder.Body.String(),
		)
	}

	// 3. Search again using the same reader token.
	after := readEntrySearchAPIResponse(
		t,
		entrySearchAPIRequest(
			router,
			fixture.readerToken,
			query,
		),
	)

	assertEntrySearchAPIResults(
		t,
		after,
		[]int64{},
		"",
	)

	if after.Pagination.HasMore {
		t.Error("unexpected additional results after revocation")
	}

	// 4. Confirm the writer's access was unaffected.
	writerResult := readEntrySearchAPIResponse(
		t,
		entrySearchAPIRequest(
			router,
			fixture.writerToken,
			query,
		),
	)

	assertEntrySearchAPIResults(
		t,
		writerResult,
		[]int64{
			fixture.entries["D"],
			fixture.entries["B"],
			fixture.entries["A"],
		},
		"READ_WRITE",
	)
}
