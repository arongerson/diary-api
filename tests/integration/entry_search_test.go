//go:build integration

package integration

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"testing"
	"time"

	"diary-api/internal/modules/diary/domain"
	"diary-api/internal/modules/diary/repository"
	"diary-api/tests/testutil"
)

type searchIntegrationFixture struct {
	actorID    int64
	otherID    int64
	diaryID    int64
	otherDiary int64
	entries    map[string]int64
}

func TestEntrySearchRepositoryIntegration(t *testing.T) {
	db := testutil.NewMySQL(t)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		2*time.Minute,
	)
	defer cancel()

	fixture := createSearchIntegrationFixture(
		t,
		ctx,
		db,
	)

	repo := repository.NewEntrySearchRepository(db)

	tests := []struct {
		name    string
		query   string
		want    []string
		wantErr error
	}{
		{
			name:  "complete_word",
			query: "Florida",
			want:  []string{"E1", "E2", "E5"},
		},
		{
			name:  "partial_word",
			query: "Florid",
			want:  []string{"E1", "E2", "E3", "E5"},
		},
		{
			name:  "internal_substring",
			query: "orid",
			want:  []string{"E1", "E2", "E3", "E5"},
		},
		{
			name:  "suffix_substring",
			query: "cation",
			want:  []string{"E1", "E4", "E5"},
		},
		{
			name:  "case_insensitive",
			query: "FLORIDA",
			want:  []string{"E1", "E2", "E5"},
		},
		{
			name:  "lowercase_query",
			query: "florida",
			want:  []string{"E1", "E2", "E5"},
		},
		{
			name:  "description_only",
			query: "Miami",
			want:  []string{"E1"},
		},
		{
			name:  "title_only",
			query: "Floridian",
			want:  []string{"E3"},
		},
		{
			name:  "multiple_complete_terms",
			query: "Florida vacation",
			want:  []string{"E1", "E5"},
		},
		{
			name:  "multiple_partial_terms",
			query: "Flor vac",
			want:  []string{"E1", "E5"},
		},
		{
			name:  "multiple_internal_substrings",
			query: "orid cation",
			want:  []string{"E1", "E5"},
		},
		{
			name:  "terms_across_fields",
			query: "Florida Miami",
			want:  []string{"E1"},
		},
		{
			name:  "reversed_term_order",
			query: "vacation Florida",
			want:  []string{"E1", "E5"},
		},
		{
			name:  "missing_required_term",
			query: "Florida nonexistent",
			want:  []string{},
		},
		{
			name:  "duplicate_terms",
			query: "Florida Florida",
			want:  []string{"E1", "E2", "E5"},
		},
		{
			name:  "extra_whitespace",
			query: "  Florida   vacation  ",
			want:  []string{"E1", "E5"},
		},
		{
			name:  "literal_percent",
			query: "100%",
			want:  []string{"E6"},
		},
		{
			name:  "literal_underscore",
			query: "user_name",
			want:  []string{"E7"},
		},
		{
			name:    "percent_only",
			query:   "%",
			wantErr: domain.ErrInvalidSearchQuery,
		},
		{
			name:    "underscore_only",
			query:   "_",
			wantErr: domain.ErrInvalidSearchQuery,
		},
		{
			name:    "literal_escape_character",
			query:   "!",
			wantErr: domain.ErrInvalidSearchQuery,
		},
		{
			name:  "repeated_escape_character",
			query: "!!!",
			want:  []string{"E14"},
		},
		{
			name:  "unicode_text",
			query: "café",
			want:  []string{"E11"},
		},
		{
			name:  "accent_insensitive",
			query: "CAFE",
			want:  []string{"E11"},
		},
		{
			name:    "short_search_term",
			query:   "la",
			wantErr: domain.ErrInvalidSearchQuery,
		},
		{
			name:  "stopword_search",
			query: "the",
			want:  []string{"E6", "E12"},
		},
		{
			name:    "literal_asterisk",
			query:   "*",
			wantErr: domain.ErrInvalidSearchQuery,
		},
		{
			name:  "sql_like_input",
			query: "SELECT * FROM users",
			want:  []string{"E13"},
		},
		{
			name:  "boolean_operator_is_literal",
			query: "+Florida",
			want:  []string{},
		},
		{
			name:  "misspelled_word",
			query: "Florda",
			want:  []string{},
		},
		{
			name:  "no_matches",
			query: "zzzzzzzz",
			want:  []string{},
		},
		{
			name:  "injection_like_input",
			query: "' OR 1=1 --",
			want:  []string{},
		},
		{
			name:  "minimum_length_prefix",
			query: "Flo",
			want:  []string{"E1", "E2", "E3", "E5"},
		},
		{
			name:  "minimum_length_internal_substring",
			query: "rid",
			want:  []string{"E1", "E2", "E3", "E5"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			criteria := domain.EntrySearchCriteria{
				Query: tt.query,
				Limit: domain.MaxSearchLimit,
			}.Normalize()

			validationErr := criteria.Validate()

			if tt.wantErr != nil {
				if !errors.Is(validationErr, tt.wantErr) {
					t.Fatalf(
						"expected validation error %v, got %v",
						tt.wantErr,
						validationErr,
					)
				}

				return
			}

			if validationErr != nil {
				t.Fatalf(
					"invalid test criteria: %v",
					validationErr,
				)
			}

			results, err := repo.SearchText(
				ctx,
				fixture.actorID,
				criteria,
			)

			if err != nil {
				t.Fatalf(
					"search failed: %v",
					err,
				)
			}

			assertSearchIntegrationResults(
				t,
				results,
				fixture,
				tt.want,
			)
		})
	}

}

func createSearchIntegrationFixture(
	t *testing.T,
	ctx context.Context,
	db *sql.DB,
) searchIntegrationFixture {
	t.Helper()

	fixture := searchIntegrationFixture{
		entries: make(map[string]int64),
	}

	fixture.actorID = insertSearchTestUser(
		t,
		ctx,
		db,
		"searchactor",
	)

	fixture.otherID = insertSearchTestUser(
		t,
		ctx,
		db,
		"searchother",
	)

	fixture.diaryID = insertSearchTestDiary(
		t,
		ctx,
		db,
		fixture.actorID,
		"Travel Journal",
		true,
	)

	fixture.otherDiary = insertSearchTestDiary(
		t,
		ctx,
		db,
		fixture.otherID,
		"Other Journal",
		true,
	)

	entries := []struct {
		ref         string
		title       string
		description string
	}{
		{
			"E1",
			"Florida vacation",
			"We visited Miami.",
		},
		{
			"E2",
			"Summer memories",
			"Our trip to Florida.",
		},
		{
			"E3",
			"Floridian wildlife",
			"We saw alligators.",
		},
		{
			"E4",
			"California vacation",
			"We visited Los Angeles.",
		},
		{
			"E5",
			"Florida travel guide",
			"Planning our next vacation.",
		},
		{
			"E6",
			"Work progress",
			"Completed 100% of the project.",
		},
		{
			"E7",
			"Software development",
			"Updated user_name validation.",
		},
		{
			"E8",
			"Work notes",
			"Completed 1000 tasks.",
		},
		{
			"E9",
			"Account settings",
			"Updated userXname validation.",
		},
		{
			"E10",
			"Important reminder",
			"Remember this!",
		},
		{
			"E11",
			"Tanzania café",
			"Enjoyed coffee in Arusha.",
		},
		{
			"E12",
			"Beach holiday",
			"We enjoyed the ocean.",
		},
		{
			"E13",
			"Database notes",
			"SELECT * FROM users",
		},
		{
			"E14",
			"Project milestone",
			"Great!!!",
		},
	}

	baseTime := time.Date(
		2026,
		time.July,
		1,
		12,
		0,
		0,
		0,
		time.UTC,
	)

	for i, entry := range entries {
		occurredAt := baseTime.Add(
			time.Duration(i) * time.Hour,
		)

		id := insertSearchTestEntry(
			t,
			ctx,
			db,
			fixture.diaryID,
			fixture.actorID,
			entry.title,
			entry.description,
			occurredAt,
			false,
			`{"source":"integration-test"}`,
		)

		fixture.entries[entry.ref] = id
	}

	fixture.entries["E15"] = insertSearchTestEntry(
		t,
		ctx,
		db,
		fixture.otherDiary,
		fixture.otherID,
		"Florida vacation",
		"Another user's private entry.",
		baseTime,
		true,
		`{}`,
	)

	return fixture
}

func insertSearchTestUser(
	t *testing.T,
	ctx context.Context,
	db *sql.DB,
	username string,
) int64 {
	t.Helper()

	result, err := db.ExecContext(
		ctx,
		`
		INSERT INTO users (
			username,
			email,
			password_hash
		)
		VALUES (?, ?, ?)
		`,
		username,
		username+"@example.com",
		"integration-test-placeholder-hash",
	)

	if err != nil {
		t.Fatalf(
			"insert search test user: %v",
			err,
		)
	}

	id, err := result.LastInsertId()
	if err != nil {
		t.Fatalf("read user ID: %v", err)
	}

	return id
}

func insertSearchTestDiary(
	t *testing.T,
	ctx context.Context,
	db *sql.DB,
	ownerID int64,
	name string,
	isPrivate bool,
) int64 {
	t.Helper()

	result, err := db.ExecContext(
		ctx,
		`
		INSERT INTO diaries (
			name,
			owner_id,
			is_private
		)
		VALUES (?, ?, ?)
		`,
		name,
		ownerID,
		isPrivate,
	)

	if err != nil {
		t.Fatalf(
			"insert search test diary: %v",
			err,
		)
	}

	id, err := result.LastInsertId()
	if err != nil {
		t.Fatalf("read diary ID: %v", err)
	}

	return id
}

func insertSearchTestEntry(
	t *testing.T,
	ctx context.Context,
	db *sql.DB,
	diaryID int64,
	ownerID int64,
	title string,
	description string,
	occurredAt time.Time,
	isPrivate bool,
	keyValues string,
) int64 {
	t.Helper()

	result, err := db.ExecContext(
		ctx,
		`
		INSERT INTO diary_entries (
			diary_id,
			owner_id,
			title,
			description,
			occurred_at,
			is_private,
			key_values,
			updated_by
		)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		`,
		diaryID,
		ownerID,
		title,
		description,
		occurredAt.UTC(),
		isPrivate,
		keyValues,
		ownerID,
	)

	if err != nil {
		t.Fatalf(
			"insert search test entry %q: %v",
			title,
			err,
		)
	}

	id, err := result.LastInsertId()
	if err != nil {
		t.Fatalf("read entry ID: %v", err)
	}

	return id
}

func assertSearchIntegrationResults(
	t *testing.T,
	results []*domain.EntrySearchResult,
	fixture searchIntegrationFixture,
	expectedRefs []string,
) {
	t.Helper()

	if results == nil {
		t.Fatal("expected a non-nil result slice")
	}

	gotIDs := make([]int64, 0, len(results))
	wantIDs := make([]int64, 0, len(expectedRefs))

	for _, ref := range expectedRefs {
		id, exists := fixture.entries[ref]

		if !exists {
			t.Fatalf(
				"unknown fixture reference: %s",
				ref,
			)
		}

		wantIDs = append(wantIDs, id)
	}

	for _, result := range results {
		if result == nil {
			t.Fatal("unexpected nil search result")
		}

		gotIDs = append(gotIDs, result.ID)

		if result.DiaryID != fixture.diaryID {
			t.Errorf(
				"unexpected diary ID: %d",
				result.DiaryID,
			)
		}

		if result.OwnerID != fixture.actorID {
			t.Errorf(
				"unexpected owner ID: %d",
				result.OwnerID,
			)
		}

		if string(result.EffectivePermission) != "OWNER" {
			t.Errorf(
				"unexpected permission: %s",
				result.EffectivePermission,
			)
		}
	}

	sort.Slice(gotIDs, func(i, j int) bool {
		return gotIDs[i] < gotIDs[j]
	})

	sort.Slice(wantIDs, func(i, j int) bool {
		return wantIDs[i] < wantIDs[j]
	})

	if !reflect.DeepEqual(gotIDs, wantIDs) {
		actual := make([]string, 0, len(results))

		for _, result := range results {
			actual = append(
				actual,
				fmt.Sprintf(
					"%d: %s",
					result.ID,
					result.Title,
				),
			)
		}

		t.Errorf(
			"expected IDs %v, got %v; results: %v",
			wantIDs,
			gotIDs,
			actual,
		)
	}
}
