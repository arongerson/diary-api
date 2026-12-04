//go:build integration

package integration

import (
	"context"
	"database/sql"
	"reflect"
	"testing"
	"time"

	"diary-api/internal/modules/diary/repository/nativequeries"
	"diary-api/tests/testutil"
)

func TestEntrySearchFilteredSQLIntegration(t *testing.T) {
	db := testutil.NewMySQL(t)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		2*time.Minute,
	)
	defer cancel()

	ownerID := insertSearchTestUser(
		t, ctx, db, "filteredsearchowner",
	)

	otherID := insertSearchTestUser(
		t, ctx, db, "filteredsearchother",
	)

	diaryA := insertSearchTestDiary(
		t, ctx, db,
		ownerID, "Travel Journal", true,
	)

	diaryB := insertSearchTestDiary(
		t, ctx, db,
		ownerID, "Personal Journal", true,
	)

	inaccessibleDiary := insertSearchTestDiary(
		t, ctx, db,
		otherID, "Inaccessible Journal", true,
	)

	base := time.Date(
		2026, time.July, 1,
		12, 0, 0, 0, time.UTC,
	)

	insert := func(
		diaryID int64,
		userID int64,
		title string,
		occurredAt time.Time,
	) int64 {
		t.Helper()

		return insertSearchTestEntry(
			t,
			ctx,
			db,
			diaryID,
			userID,
			title,
			"Filtered search SQL fixture",
			occurredAt,
			false,
			`{}`,
		)
	}

	e1 := insert(
		diaryA, ownerID,
		"Florida vacation",
		base.Add(-time.Microsecond),
	)

	e2 := insert(
		diaryA, ownerID,
		"Florida beach",
		base,
	)

	e3 := insert(
		diaryA, ownerID,
		"Tanzania safari",
		base.Add(time.Hour),
	)

	e4 := insert(
		diaryA, ownerID,
		"Florida memories",
		base.Add(2*time.Hour-time.Microsecond),
	)

	e5 := insert(
		diaryA, ownerID,
		"Florida travel guide",
		base.Add(2*time.Hour),
	)

	e6 := insert(
		diaryB, ownerID,
		"Florida photographs",
		base.Add(time.Hour),
	)

	insert(
		inaccessibleDiary, otherID,
		"Florida private journal",
		base.Add(time.Hour),
	)

	from := base
	to := base.Add(2 * time.Hour)

	missingDiaryID := int64(999999999)

	tests := []struct {
		name    string
		text    bool
		diaryID *int64
		from    *time.Time
		to      *time.Time
		sort    string
		want    []int64
	}{
		{
			name: "text_only",
			text: true,
			sort: "newest",
			want: []int64{
				e5, e4, e6, e2, e1,
			},
		},
		{
			name:    "diary_only_newest",
			diaryID: &diaryA,
			sort:    "newest",
			want: []int64{
				e5, e4, e3, e2, e1,
			},
		},
		{
			name:    "diary_only_oldest",
			diaryID: &diaryA,
			sort:    "oldest",
			want: []int64{
				e1, e2, e3, e4, e5,
			},
		},
		{
			name:    "second_diary_only",
			diaryID: &diaryB,
			sort:    "newest",
			want:    []int64{e6},
		},
		{
			name: "from_date_only",
			from: &from,
			sort: "newest",
			want: []int64{
				e5, e4, e6, e3, e2,
			},
		},
		{
			name: "to_date_only",
			to:   &to,
			sort: "newest",
			want: []int64{
				e4, e6, e3, e2, e1,
			},
		},
		{
			name: "date_range_only",
			from: &from,
			to:   &to,
			sort: "newest",
			want: []int64{
				e4, e6, e3, e2,
			},
		},
		{
			name: "date_range_oldest",
			from: &from,
			to:   &to,
			sort: "oldest",
			want: []int64{
				e2, e3, e6, e4,
			},
		},
		{
			name:    "text_and_diary",
			text:    true,
			diaryID: &diaryA,
			sort:    "newest",
			want: []int64{
				e5, e4, e2, e1,
			},
		},
		{
			name: "text_and_dates",
			text: true,
			from: &from,
			to:   &to,
			sort: "newest",
			want: []int64{
				e4, e6, e2,
			},
		},
		{
			name:    "diary_and_dates",
			diaryID: &diaryA,
			from:    &from,
			to:      &to,
			sort:    "newest",
			want: []int64{
				e4, e3, e2,
			},
		},
		{
			name:    "text_diary_and_dates",
			text:    true,
			diaryID: &diaryA,
			from:    &from,
			to:      &to,
			sort:    "newest",
			want:    []int64{e4, e2},
		},
		{
			name:    "text_diary_and_dates_oldest",
			text:    true,
			diaryID: &diaryA,
			from:    &from,
			to:      &to,
			sort:    "oldest",
			want:    []int64{e2, e4},
		},
		{
			name:    "inaccessible_diary",
			diaryID: &inaccessibleDiary,
			sort:    "newest",
			want:    []int64{},
		},
		{
			name:    "inaccessible_diary_with_text",
			text:    true,
			diaryID: &inaccessibleDiary,
			sort:    "newest",
			want:    []int64{},
		},
		{
			name:    "nonexistent_diary",
			diaryID: &missingDiaryID,
			sort:    "newest",
			want:    []int64{},
		},
		{
			name: "no_search_criteria",
			sort: "newest",
			want: []int64{},
		},
		{
			name:    "relevance_without_text",
			diaryID: &diaryA,
			sort:    "relevance",
			want:    []int64{},
		},
		{
			name:    "unsupported_sort",
			diaryID: &diaryA,
			sort:    "unsupported",
			want:    []int64{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			naturalQuery := ""
			booleanQuery := ""
			phrasePattern := ""
			patternsJSON := `[]`

			if tt.text {
				naturalQuery = "Florida"
				booleanQuery = "Florida*"
				phrasePattern = "%Florida%"
				patternsJSON = `["%Florida%"]`
			}

			rows, err := db.QueryContext(
				ctx,
				nativequeries.SearchAccessibleEntriesFiltered,
				naturalQuery,
				booleanQuery,
				phrasePattern,
				phrasePattern,
				ownerID,
				patternsJSON,
				tt.diaryID,
				tt.from,
				tt.to,
				tt.sort,
				nil,
				nil,
				int32(100),
				int32(0),
			)

			if err != nil {
				t.Fatalf(
					"execute filtered search SQL: %v",
					err,
				)
			}
			defer rows.Close()

			actual := make([]int64, 0)

			for rows.Next() {
				id, relevance := scanFilteredSearchSQLRow(
					t, rows,
				)

				actual = append(actual, id)

				if !tt.text && relevance != 0 {
					t.Errorf(
						"entry %d: expected zero relevance without text, got %d",
						id,
						relevance,
					)
				}
			}

			if err := rows.Err(); err != nil {
				t.Fatalf(
					"iterate filtered search rows: %v",
					err,
				)
			}

			if !reflect.DeepEqual(actual, tt.want) {
				t.Errorf(
					"expected ordered IDs %v, got %v",
					tt.want,
					actual,
				)
			}
		})
	}
}

func scanFilteredSearchSQLRow(
	t *testing.T,
	rows *sql.Rows,
) (int64, int64) {
	t.Helper()

	var (
		id                  int64
		diaryID             int64
		diaryName           string
		ownerID             int64
		title               string
		description         sql.NullString
		occurredAt          time.Time
		isPrivate           bool
		version             int64
		keyValues           []byte
		effectivePermission string
		relevance           int64
	)

	err := rows.Scan(
		&id,
		&diaryID,
		&diaryName,
		&ownerID,
		&title,
		&description,
		&occurredAt,
		&isPrivate,
		&version,
		&keyValues,
		&effectivePermission,
		&relevance,
	)

	if err != nil {
		t.Fatalf(
			"scan filtered search SQL row: %v",
			err,
		)
	}

	if effectivePermission != "OWNER" {
		t.Errorf(
			"entry %d: expected OWNER permission, got %q",
			id,
			effectivePermission,
		)
	}

	return id, relevance
}
