//go:build integration

package integration

import (
	"diary-api/internal/modules/diary/dto"
	"diary-api/tests/testutil"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func statisticsRequest(
	router http.Handler,
	token string,
	path string,
) *httptest.ResponseRecorder {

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

func readStatisticsResponse[T any](
	t *testing.T,
	recorder *httptest.ResponseRecorder,
) T {

	t.Helper()

	if recorder.Code != http.StatusOK {

		t.Fatalf(
			"expected status 200, got %d: %s",
			recorder.Code,
			recorder.Body.String(),
		)
	}

	var response struct {
		Data T `json:"data"`
	}

	if err := json.Unmarshal(
		recorder.Body.Bytes(),
		&response,
	); err != nil {

		t.Fatal(err)
	}

	return response.Data
}

func assertStatisticsStatus(
	t *testing.T,
	recorder *httptest.ResponseRecorder,
	expected int,
) {

	t.Helper()

	if recorder.Code != expected {

		t.Fatalf(
			"expected status %d, got %d: %s",
			expected,
			recorder.Code,
			recorder.Body.String(),
		)
	}
}

func TestStatisticsIntegration(t *testing.T) {

	db := testutil.NewMySQL(t)

	router, manager := newDiaryTestRouter(t, db)

	ctx := t.Context()

	usernames := []string{
		"statsowner",
		"statswriter",
		"statsreader",
		"statsstranger",
	}

	tokens := make(map[string]string)

	userIDs := make(map[string]int64)

	for _, username := range usernames {

		registerLoginTestUser(
			t,
			router,
			username,
		)

		token := readRefreshTestTokens(
			t,
			loginRequest(
				router,
				username,
				loginTestPassword,
			),
		).AccessToken

		identity, err :=
			manager.ValidateAccessToken(token)

		if err != nil {
			t.Fatal(err)
		}

		tokens[username] = token

		userIDs[username] = identity.UserID
	}

	ownerToken := tokens["statsowner"]

	writerToken := tokens["statswriter"]

	readerToken := tokens["statsreader"]

	strangerToken := tokens["statsstranger"]

	dashboardPath := "/api/v1/statistics/dashboard"

	now := time.Now().UTC()

	currentMonth := time.Date(
		now.Year(),
		now.Month(),
		1,
		0, 0, 0, 0,
		time.UTC,
	)

	previousMonth := currentMonth.AddDate(
		0, -1, 0,
	)

	olderMonth := currentMonth.AddDate(
		0, -3, 0,
	)

	t.Run("empty_dashboard", func(t *testing.T) {

		result := readStatisticsResponse[dto.DashboardStatistics](
			t,
			statisticsRequest(
				router,
				ownerToken,
				dashboardPath,
			),
		)

		if result.OwnedDiaries != 0 ||
			result.SharedDiaries != 0 ||
			result.TotalEntries != 0 ||
			result.EntriesThisMonth != 0 {

			t.Fatalf(
				"unexpected dashboard: %+v",
				result,
			)
		}

		if len(result.MonthlyActivity) != 6 {

			t.Fatalf(
				"expected six months, got %d",
				len(result.MonthlyActivity),
			)
		}

		for i, month := range result.MonthlyActivity {

			expectedMonth := currentMonth.
				AddDate(0, i-5, 0).
				Format("2006-01")

			if month.Month != expectedMonth ||
				month.Count != 0 {

				t.Fatalf(
					"unexpected monthly activity: %+v",
					month,
				)
			}
		}

		if result.RecentEntries == nil ||
			len(result.RecentEntries) != 0 {

			t.Fatal(
				"expected an empty recent entries array",
			)
		}
	})

	diary := readCreatedDiary(
		t,
		createDiaryRequest(
			router,
			ownerToken,
			`{
				"name": "Statistics Diary",
				"isPrivate": false
			}`,
		),
	)

	diaryPath := fmt.Sprintf(
		"/api/v1/diaries/%d/statistics",
		diary.ID,
	)

	exec := func(
		query string,
		args ...any,
	) {

		t.Helper()

		_, err := db.ExecContext(
			ctx,
			query,
			args...,
		)

		if err != nil {
			t.Fatal(err)
		}
	}

	for username, permission := range map[string]string{
		"statswriter": "READ_WRITE",
		"statsreader": "READ",
	} {

		exec(
			`INSERT INTO diary_access (
				diary_id,
				user_id,
				permission,
				granted_by
			) VALUES (?, ?, ?, ?)`,
			diary.ID,
			userIDs[username],
			permission,
			userIDs["statsowner"],
		)
	}

	t.Run("empty_diary", func(t *testing.T) {

		for _, token := range []string{
			ownerToken,
			writerToken,
			readerToken,
		} {

			result := readStatisticsResponse[dto.DiaryStatistics](
				t,
				statisticsRequest(
					router,
					token,
					diaryPath,
				),
			)

			if result.DiaryID != diary.ID ||
				result.TotalEntries != 0 ||
				result.EntriesThisMonth != 0 ||
				result.FirstEntryAt != nil ||
				result.LatestEntryAt != nil {

				t.Fatalf(
					"unexpected empty diary: %+v",
					result,
				)
			}
		}
	})

	type fixture struct {
		title      string
		token      string
		isPrivate  bool
		isDeleted  bool
		occurredAt string
		createdAt  time.Time
	}

	fixtures := []fixture{
		{
			title:      "Owner shared",
			token:      ownerToken,
			occurredAt: "2000-01-01T12:00:00Z",
			createdAt:  currentMonth,
		},
		{
			title:      "Owner private",
			token:      ownerToken,
			isPrivate:  true,
			occurredAt: "1990-01-01T12:00:00Z",
			createdAt:  previousMonth,
		},
		{
			title:      "Writer shared",
			token:      writerToken,
			occurredAt: "2020-01-01T12:00:00Z",
			createdAt:  currentMonth,
		},
		{
			title:      "Writer private",
			token:      writerToken,
			isPrivate:  true,
			occurredAt: "2025-01-01T12:00:00Z",
			createdAt:  olderMonth,
		},
		{
			title:      "Deleted entry",
			token:      ownerToken,
			isDeleted:  true,
			occurredAt: "1980-01-01T12:00:00Z",
			createdAt:  currentMonth,
		},
	}

	entryIDs := make(map[string]int64)

	for _, item := range fixtures {

		body, err := json.Marshal(
			map[string]any{
				"title":       item.title,
				"description": "Statistics fixture",
				"occurredAt":  item.occurredAt,
				"isPrivate":   item.isPrivate,
			},
		)

		if err != nil {
			t.Fatal(err)
		}

		entry := readCreatedEntry(
			t,
			createEntryRequest(
				router,
				item.token,
				diary.ID,
				string(body),
			),
		)

		entryIDs[item.title] = entry.ID

		exec(
			`UPDATE diary_entries
			 SET created_at = ?
			 WHERE id = ?`,
			item.createdAt,
			entry.ID,
		)

		if item.isDeleted {

			exec(
				`UPDATE diary_entries
				 SET deleted_at = CURRENT_TIMESTAMP(6)
				 WHERE id = ?`,
				entry.ID,
			)
		}
	}

	t.Run("diary_visibility", func(t *testing.T) {

		tests := []struct {
			name       string
			token      string
			total      int64
			thisMonth  int64
			firstDate  string
			latestDate string
		}{
			{
				name:       "owner",
				token:      ownerToken,
				total:      3,
				thisMonth:  2,
				firstDate:  "1990-01-01T12:00:00Z",
				latestDate: "2020-01-01T12:00:00Z",
			},
			{
				name:       "writer",
				token:      writerToken,
				total:      3,
				thisMonth:  2,
				firstDate:  "2000-01-01T12:00:00Z",
				latestDate: "2025-01-01T12:00:00Z",
			},
			{
				name:       "reader",
				token:      readerToken,
				total:      2,
				thisMonth:  2,
				firstDate:  "2000-01-01T12:00:00Z",
				latestDate: "2020-01-01T12:00:00Z",
			},
		}

		for _, tt := range tests {

			t.Run(tt.name, func(t *testing.T) {

				result := readStatisticsResponse[dto.DiaryStatistics](
					t,
					statisticsRequest(
						router,
						tt.token,
						diaryPath,
					),
				)

				if result.TotalEntries != tt.total ||
					result.EntriesThisMonth != tt.thisMonth {

					t.Fatalf(
						"unexpected counts: %+v",
						result,
					)
				}

				if result.FirstEntryAt == nil ||
					result.LatestEntryAt == nil {

					t.Fatal("missing entry dates")
				}

				if result.FirstEntryAt.UTC().
					Format(time.RFC3339) != tt.firstDate {

					t.Fatalf(
						"unexpected first entry: %v",
						result.FirstEntryAt,
					)
				}

				if result.LatestEntryAt.UTC().
					Format(time.RFC3339) != tt.latestDate {

					t.Fatalf(
						"unexpected latest entry: %v",
						result.LatestEntryAt,
					)
				}
			})
		}
	})

	t.Run("dashboard_visibility", func(t *testing.T) {

		tests := []struct {
			name        string
			token       string
			owned       int64
			shared      int64
			total       int64
			thisMonth   int64
			monthly     []int64
			recentNames []string
		}{
			{
				name:      "owner",
				token:     ownerToken,
				owned:     1,
				total:     2,
				thisMonth: 1,
				monthly:   []int64{0, 0, 0, 0, 1, 1},
				recentNames: []string{
					"Writer shared",
					"Owner shared",
					"Owner private",
				},
			},
			{
				name:      "writer",
				token:     writerToken,
				shared:    1,
				total:     2,
				thisMonth: 1,
				monthly:   []int64{0, 0, 1, 0, 0, 1},
				recentNames: []string{
					"Writer shared",
					"Owner shared",
					"Writer private",
				},
			},
			{
				name:    "reader",
				token:   readerToken,
				shared:  1,
				monthly: []int64{0, 0, 0, 0, 0, 0},
				recentNames: []string{
					"Writer shared",
					"Owner shared",
				},
			},
			{
				name:    "stranger",
				token:   strangerToken,
				monthly: []int64{0, 0, 0, 0, 0, 0},
			},
		}

		for _, tt := range tests {

			t.Run(tt.name, func(t *testing.T) {

				result := readStatisticsResponse[dto.DashboardStatistics](
					t,
					statisticsRequest(
						router,
						tt.token,
						dashboardPath,
					),
				)

				if result.OwnedDiaries != tt.owned ||
					result.SharedDiaries != tt.shared ||
					result.TotalEntries != tt.total ||
					result.EntriesThisMonth != tt.thisMonth {

					t.Fatalf(
						"unexpected dashboard: %+v",
						result,
					)
				}

				if len(result.MonthlyActivity) != 6 {

					t.Fatal(
						"expected six activity months",
					)
				}

				for i, month := range result.MonthlyActivity {

					expectedMonth := currentMonth.
						AddDate(0, i-5, 0).
						Format("2006-01")

					if month.Month != expectedMonth ||
						month.Count != tt.monthly[i] {

						t.Fatalf(
							"unexpected month %d: %+v",
							i,
							month,
						)
					}
				}

				if len(result.RecentEntries) !=
					len(tt.recentNames) {

					t.Fatalf(
						"unexpected recent entries: %+v",
						result.RecentEntries,
					)
				}

				for i, recent := range result.RecentEntries {

					expectedTitle := tt.recentNames[i]

					if recent.Title != expectedTitle ||
						recent.ID != entryIDs[expectedTitle] ||
						recent.DiaryID != diary.ID ||
						recent.DiaryName != "Statistics Diary" {

						t.Fatalf(
							"unexpected recent entry %d: %+v",
							i,
							recent,
						)
					}
				}
			})
		}
	})

	t.Run("http_errors", func(t *testing.T) {

		tests := []struct {
			name   string
			token  string
			path   string
			status int
		}{
			{
				"unauthenticated_dashboard",
				"",
				dashboardPath,
				http.StatusUnauthorized,
			},
			{
				"unauthenticated_diary",
				"",
				diaryPath,
				http.StatusUnauthorized,
			},
			{
				"unauthorized_diary",
				strangerToken,
				diaryPath,
				http.StatusNotFound,
			},
			{
				"invalid_diary_id",
				ownerToken,
				"/api/v1/diaries/0/statistics",
				http.StatusBadRequest,
			},
			{
				"malformed_diary_id",
				ownerToken,
				"/api/v1/diaries/abc/statistics",
				http.StatusBadRequest,
			},
			{
				"nonexistent_diary",
				ownerToken,
				"/api/v1/diaries/9223372036854775807/statistics",
				http.StatusNotFound,
			},
		}

		for _, tt := range tests {

			t.Run(tt.name, func(t *testing.T) {

				assertStatisticsStatus(
					t,
					statisticsRequest(
						router,
						tt.token,
						tt.path,
					),
					tt.status,
				)
			})
		}
	})

	t.Run("entry_becomes_private", func(t *testing.T) {

		exec(
			`UPDATE diary_entries
			 SET is_private = TRUE
			 WHERE id = ?`,
			entryIDs["Owner shared"],
		)

		defer exec(
			`UPDATE diary_entries
			 SET is_private = FALSE
			 WHERE id = ?`,
			entryIDs["Owner shared"],
		)

		result := readStatisticsResponse[dto.DiaryStatistics](
			t,
			statisticsRequest(
				router,
				readerToken,
				diaryPath,
			),
		)

		if result.TotalEntries != 1 ||
			result.EntriesThisMonth != 1 {

			t.Fatalf(
				"unexpected reader statistics: %+v",
				result,
			)
		}

		dashboard := readStatisticsResponse[dto.DashboardStatistics](
			t,
			statisticsRequest(
				router,
				readerToken,
				dashboardPath,
			),
		)

		if len(dashboard.RecentEntries) != 1 ||
			dashboard.RecentEntries[0].Title != "Writer shared" {

			t.Fatal(
				"private entry leaked into dashboard",
			)
		}
	})

	t.Run("no_visible_entries", func(t *testing.T) {

		exec(
			`UPDATE diary_entries
			 SET is_private = TRUE
			 WHERE diary_id = ?`,
			diary.ID,
		)

		defer exec(
			`UPDATE diary_entries
			 SET is_private = FALSE
			 WHERE id IN (?, ?)`,
			entryIDs["Owner shared"],
			entryIDs["Writer shared"],
		)

		result := readStatisticsResponse[dto.DiaryStatistics](
			t,
			statisticsRequest(
				router,
				readerToken,
				diaryPath,
			),
		)

		if result.TotalEntries != 0 ||
			result.EntriesThisMonth != 0 ||
			result.FirstEntryAt != nil ||
			result.LatestEntryAt != nil {

			t.Fatalf(
				"invisible entries affected statistics: %+v",
				result,
			)
		}
	})

	t.Run("diary_becomes_private", func(t *testing.T) {

		exec(
			`UPDATE diaries
			 SET is_private = TRUE
			 WHERE id = ?`,
			diary.ID,
		)

		defer exec(
			`UPDATE diaries
			 SET is_private = FALSE
			 WHERE id = ?`,
			diary.ID,
		)

		for _, token := range []string{
			writerToken,
			readerToken,
		} {

			assertStatisticsStatus(
				t,
				statisticsRequest(
					router,
					token,
					diaryPath,
				),
				http.StatusNotFound,
			)

			result := readStatisticsResponse[dto.DashboardStatistics](
				t,
				statisticsRequest(
					router,
					token,
					dashboardPath,
				),
			)

			if result.SharedDiaries != 0 ||
				result.TotalEntries != 0 ||
				result.EntriesThisMonth != 0 ||
				len(result.RecentEntries) != 0 {

				t.Fatalf(
					"private diary leaked: %+v",
					result,
				)
			}

			for _, month := range result.MonthlyActivity {

				if month.Count != 0 {

					t.Fatal(
						"private diary affected monthly activity",
					)
				}
			}
		}

		ownerResult := readStatisticsResponse[dto.DiaryStatistics](
			t,
			statisticsRequest(
				router,
				ownerToken,
				diaryPath,
			),
		)

		if ownerResult.TotalEntries != 3 {

			t.Fatal(
				"owner unexpectedly lost access",
			)
		}
	})

	t.Run("collaborator_access_revoked", func(t *testing.T) {

		exec(
			`DELETE FROM diary_access
			 WHERE diary_id = ?
			   AND user_id = ?`,
			diary.ID,
			userIDs["statswriter"],
		)

		defer exec(
			`INSERT INTO diary_access (
				diary_id,
				user_id,
				permission,
				granted_by
			) VALUES (?, ?, 'READ_WRITE', ?)`,
			diary.ID,
			userIDs["statswriter"],
			userIDs["statsowner"],
		)

		assertStatisticsStatus(
			t,
			statisticsRequest(
				router,
				writerToken,
				diaryPath,
			),
			http.StatusNotFound,
		)

		result := readStatisticsResponse[dto.DashboardStatistics](
			t,
			statisticsRequest(
				router,
				writerToken,
				dashboardPath,
			),
		)

		if result.SharedDiaries != 0 ||
			result.TotalEntries != 0 ||
			result.EntriesThisMonth != 0 ||
			len(result.RecentEntries) != 0 {

			t.Fatalf(
				"revoked diary leaked: %+v",
				result,
			)
		}

		for _, month := range result.MonthlyActivity {

			if month.Count != 0 {
				t.Fatal("revoked diary affected activity")
			}
		}
	})

	t.Run("diary_soft_deleted", func(t *testing.T) {

		exec(
			`UPDATE diaries
			 SET deleted_at = CURRENT_TIMESTAMP(6)
			 WHERE id = ?`,
			diary.ID,
		)

		defer exec(
			`UPDATE diaries
			 SET deleted_at = NULL
			 WHERE id = ?`,
			diary.ID,
		)

		for _, token := range []string{
			ownerToken,
			writerToken,
			readerToken,
		} {

			assertStatisticsStatus(
				t,
				statisticsRequest(
					router,
					token,
					diaryPath,
				),
				http.StatusNotFound,
			)

			result := readStatisticsResponse[dto.DashboardStatistics](
				t,
				statisticsRequest(
					router,
					token,
					dashboardPath,
				),
			)

			if result.OwnedDiaries != 0 ||
				result.SharedDiaries != 0 ||
				result.TotalEntries != 0 ||
				result.EntriesThisMonth != 0 ||
				len(result.RecentEntries) != 0 {

				t.Fatalf(
					"deleted diary leaked: %+v",
					result,
				)
			}

			for _, month := range result.MonthlyActivity {

				if month.Count != 0 {
					t.Fatal("deleted diary affected activity")
				}
			}
		}
	})

	t.Run("exact_diary_counts", func(t *testing.T) {

		for i := 0; i < 15; i++ {

			extraDiary := readCreatedDiary(
				t,
				createDiaryRequest(
					router,
					ownerToken,
					fmt.Sprintf(
						`{
							"name": "Extra diary %d",
							"isPrivate": false
						}`,
						i+1,
					),
				),
			)

			exec(
				`INSERT INTO diary_access (
					diary_id,
					user_id,
					permission,
					granted_by
				) VALUES (?, ?, 'READ', ?)`,
				extraDiary.ID,
				userIDs["statsreader"],
				userIDs["statsowner"],
			)
		}

		owner := readStatisticsResponse[dto.DashboardStatistics](
			t,
			statisticsRequest(
				router,
				ownerToken,
				dashboardPath,
			),
		)

		if owner.OwnedDiaries != 16 {

			t.Fatalf(
				"expected 16 owned diaries, got %d",
				owner.OwnedDiaries,
			)
		}

		reader := readStatisticsResponse[dto.DashboardStatistics](
			t,
			statisticsRequest(
				router,
				readerToken,
				dashboardPath,
			),
		)

		if reader.SharedDiaries != 16 {

			t.Fatalf(
				"expected 16 shared diaries, got %d",
				reader.SharedDiaries,
			)
		}
	})
}
