//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
	"time"

	"diary-api/internal/modules/diary/authorization"
	"diary-api/internal/modules/diary/domain"
	"diary-api/internal/modules/diary/repository"
	"diary-api/tests/testutil"
)

func TestEntrySearchResultMappingIntegration(t *testing.T) {
	db := testutil.NewMySQL(t)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		2*time.Minute,
	)
	defer cancel()

	ownerID := insertSearchTestUser(
		t, ctx, db, "searchmappingowner",
	)

	writerID := insertSearchTestUser(
		t, ctx, db, "searchmappingwriter",
	)

	readerID := insertSearchTestUser(
		t, ctx, db, "searchmappingreader",
	)

	diaryName := "Mapping Journal — Tanzania"

	diaryID := insertSearchTestDiary(
		t, ctx, db,
		ownerID, diaryName, false,
	)

	insertSearchAuthorizationGrant(
		t, ctx, db,
		diaryID, writerID, ownerID,
		"READ_WRITE",
	)

	insertSearchAuthorizationGrant(
		t, ctx, db,
		diaryID, readerID, ownerID,
		"READ",
	)

	repo := repository.NewEntrySearchRepository(db)

	occurredAt := time.Date(
		2026, time.July, 15,
		14, 25, 36, 123456000,
		time.UTC,
	)

	title := "Maple — Safari ya Tanzania 🌍"

	description := "First line\nSecond line\tTabbed text\n" +
		"Visited Arusha and enjoyed café.\n" +
		"She said \"Karibu!\""

	metadata := map[string]string{
		"city":        "Arusha",
		"country":     "Tanzania",
		"temperature": "25",
		"mood":        "😊",
		"completed":   "true",
	}

	metadataJSON, err := json.Marshal(metadata)
	if err != nil {
		t.Fatalf("marshal metadata: %v", err)
	}

	entryID := insertSearchTestEntry(
		t,
		ctx,
		db,
		diaryID,
		writerID,
		title,
		description,
		occurredAt,
		false,
		string(metadataJSON),
	)

	const version int64 = 7

	executeSearchAuthorizationSQL(
		t, ctx, db,
		`UPDATE diary_entries
		 SET version = ?
		 WHERE id = ?`,
		version,
		entryID,
	)

	tests := []struct {
		name       string
		actorID    int64
		permission authorization.Permission
	}{
		{
			"diary_owner",
			ownerID,
			authorization.PermissionOwner,
		},
		{
			"entry_creator",
			writerID,
			authorization.PermissionReadWrite,
		},
		{
			"read_collaborator",
			readerID,
			authorization.PermissionRead,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			results := executeAuthorizationSearch(
				t, ctx, repo, tt.actorID,
				"Maple", 100, 0,
			)

			got := requireSingleMappedSearchResult(
				t, results,
			)

			want := domain.EntrySearchResult{
				ID:                  entryID,
				DiaryID:             diaryID,
				DiaryName:           diaryName,
				OwnerID:             writerID,
				Title:               title,
				Description:         description,
				OccurredAt:          occurredAt,
				IsPrivate:           false,
				Version:             version,
				KeyValues:           metadata,
				EffectivePermission: tt.permission,
			}

			assertMappedSearchResult(
				t, got, want,
			)
		})
	}

	t.Run("current_diary_name", func(t *testing.T) {
		newName := "Renamed Mapping Journal"

		executeSearchAuthorizationSQL(
			t, ctx, db,
			`UPDATE diaries
			 SET name = ?
			 WHERE id = ?`,
			newName,
			diaryID,
		)

		results := executeAuthorizationSearch(
			t, ctx, repo, readerID,
			"Maple", 100, 0,
		)

		got := requireSingleMappedSearchResult(
			t, results,
		)

		if got.DiaryName != newName {
			t.Errorf(
				"DiaryName: expected %q, got %q",
				newName,
				got.DiaryName,
			)
		}
	})

	t.Run("current_entry_version", func(t *testing.T) {
		const newVersion int64 = 12

		executeSearchAuthorizationSQL(
			t, ctx, db,
			`UPDATE diary_entries
			 SET version = ?
			 WHERE id = ?`,
			newVersion,
			entryID,
		)

		results := executeAuthorizationSearch(
			t, ctx, repo, writerID,
			"Maple", 100, 0,
		)

		got := requireSingleMappedSearchResult(
			t, results,
		)

		if got.Version != newVersion {
			t.Errorf(
				"Version: expected %d, got %d",
				newVersion,
				got.Version,
			)
		}
	})

	t.Run("private_entry_mapping", func(t *testing.T) {
		privateID := insertSearchTestEntry(
			t,
			ctx,
			db,
			diaryID,
			writerID,
			"Redwood private memory",
			"Personal notes",
			occurredAt,
			true,
			`{"visibility":"private"}`,
		)

		results := executeAuthorizationSearch(
			t, ctx, repo, writerID,
			"Redwood", 100, 0,
		)

		got := requireSingleMappedSearchResult(
			t, results,
		)

		want := domain.EntrySearchResult{
			ID:          privateID,
			DiaryID:     diaryID,
			DiaryName:   "Renamed Mapping Journal",
			OwnerID:     writerID,
			Title:       "Redwood private memory",
			Description: "Personal notes",
			OccurredAt:  occurredAt,
			IsPrivate:   true,
			Version:     1,
			KeyValues: map[string]string{
				"visibility": "private",
			},
			EffectivePermission: authorization.PermissionReadWrite,
		}

		assertMappedSearchResult(
			t, got, want,
		)
	})

	t.Run("empty_description", func(t *testing.T) {
		emptyDescriptionID := insertSearchTestEntry(
			t,
			ctx,
			db,
			diaryID,
			ownerID,
			"Willow memory",
			"",
			occurredAt,
			false,
			`{}`,
		)

		results := executeAuthorizationSearch(
			t, ctx, repo, ownerID,
			"Willow", 100, 0,
		)

		got := requireSingleMappedSearchResult(
			t, results,
		)

		want := domain.EntrySearchResult{
			ID:                  emptyDescriptionID,
			DiaryID:             diaryID,
			DiaryName:           "Renamed Mapping Journal",
			OwnerID:             ownerID,
			Title:               "Willow memory",
			Description:         "",
			OccurredAt:          occurredAt,
			IsPrivate:           false,
			Version:             1,
			KeyValues:           map[string]string{},
			EffectivePermission: authorization.PermissionOwner,
		}

		assertMappedSearchResult(
			t, got, want,
		)
	})
}

func TestEntrySearchMetadataIntegration(t *testing.T) {
	db := testutil.NewMySQL(t)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		2*time.Minute,
	)
	defer cancel()

	ownerID := insertSearchTestUser(
		t, ctx, db, "searchmetadataowner",
	)

	diaryID := insertSearchTestDiary(
		t, ctx, db,
		ownerID, "Metadata Journal", true,
	)

	repo := repository.NewEntrySearchRepository(db)

	occurredAt := time.Date(
		2026, time.July, 15,
		12, 0, 0, 0,
		time.UTC,
	)

	tests := []struct {
		name     string
		metadata map[string]string
	}{
		{
			name:     "empty_object",
			metadata: map[string]string{},
		},
		{
			name: "single_pair",
			metadata: map[string]string{
				"weather": "sunny",
			},
		},
		{
			name: "multiple_pairs",
			metadata: map[string]string{
				"weather": "sunny",
				"city":    "Muncie",
				"country": "USA",
			},
		},
		{
			name: "empty_string_value",
			metadata: map[string]string{
				"notes": "",
			},
		},
		{
			name: "numeric_strings",
			metadata: map[string]string{
				"integer":  "25",
				"decimal":  "25.75",
				"negative": "-10",
				"zero":     "0",
				"leading":  "00123",
			},
		},
		{
			name: "boolean_and_null_strings",
			metadata: map[string]string{
				"completed": "true",
				"archived":  "false",
				"unknown":   "null",
			},
		},
		{
			name: "unicode_values",
			metadata: map[string]string{
				"greeting": "你好",
				"coffee":   "café",
				"city":     "Dar es Salaam",
				"message":  "Habari za asubuhi",
			},
		},
		{
			name: "unicode_keys",
			metadata: map[string]string{
				"場所":   "Arusha",
				"café": "coffee",
			},
		},
		{
			name: "emoji",
			metadata: map[string]string{
				"mood":   "😊",
				"travel": "🌍✈️",
			},
		},
		{
			name: "escaped_characters",
			metadata: map[string]string{
				"quote":     `She said "Hello"`,
				"backslash": `C:\Users\Diary`,
				"newline":   "line1\nline2",
				"tab":       "left\tright",
			},
		},
		{
			name: "special_characters_in_keys",
			metadata: map[string]string{
				"weather.temp": "25",
				"items[0]":     "first",
				"$location":    "Arusha",
				`quoted"key`:   "value",
				`path\key`:     "path",
			},
		},
		{
			name: "case_sensitive_keys",
			metadata: map[string]string{
				"City": "Muncie",
				"city": "Arusha",
				"CITY": "Nairobi",
			},
		},
		{
			name: "whitespace_preservation",
			metadata: map[string]string{
				"notes":        "  hello  ",
				" spaced key ": "  value  ",
				"spaces":       "   ",
			},
		},
		{
			name: "json_looking_strings",
			metadata: map[string]string{
				"object": `{"city":"Arusha"}`,
				"array":  `["one","two"]`,
			},
		},
		{
			name: "wildcard_characters",
			metadata: map[string]string{
				"progress": "100%",
				"user":     "user_name",
				"message":  "Important!!!",
			},
		},
	}

	for i, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			metadataJSON, err := json.Marshal(
				tt.metadata,
			)

			if err != nil {
				t.Fatalf(
					"marshal metadata: %v",
					err,
				)
			}

			// Unique search token for each fixture.
			query := fmt.Sprintf(
				"metadatacase%03d",
				i,
			)

			title := query + " journal entry"

			entryID := insertSearchTestEntry(
				t,
				ctx,
				db,
				diaryID,
				ownerID,
				title,
				"Metadata round-trip fixture",
				occurredAt,
				false,
				string(metadataJSON),
			)

			results := executeAuthorizationSearch(
				t, ctx, repo, ownerID,
				query, 100, 0,
			)

			got := requireSingleMappedSearchResult(
				t, results,
			)

			want := domain.EntrySearchResult{
				ID:                  entryID,
				DiaryID:             diaryID,
				DiaryName:           "Metadata Journal",
				OwnerID:             ownerID,
				Title:               title,
				Description:         "Metadata round-trip fixture",
				OccurredAt:          occurredAt,
				IsPrivate:           false,
				Version:             1,
				KeyValues:           tt.metadata,
				EffectivePermission: authorization.PermissionOwner,
			}

			assertMappedSearchResult(
				t, got, want,
			)
		})
	}
}

func requireSingleMappedSearchResult(
	t *testing.T,
	results []*domain.EntrySearchResult,
) *domain.EntrySearchResult {
	t.Helper()

	if len(results) != 1 {
		t.Fatalf(
			"expected exactly one search result, got %d",
			len(results),
		)
	}

	if results[0] == nil {
		t.Fatal("unexpected nil search result")
	}

	return results[0]
}

func assertMappedSearchResult(
	t *testing.T,
	got *domain.EntrySearchResult,
	want domain.EntrySearchResult,
) {
	t.Helper()

	if got == nil {
		t.Fatal("unexpected nil search result")
	}

	if got.ID != want.ID {
		t.Errorf(
			"ID: expected %d, got %d",
			want.ID, got.ID,
		)
	}

	if got.DiaryID != want.DiaryID {
		t.Errorf(
			"DiaryID: expected %d, got %d",
			want.DiaryID, got.DiaryID,
		)
	}

	if got.DiaryName != want.DiaryName {
		t.Errorf(
			"DiaryName: expected %q, got %q",
			want.DiaryName, got.DiaryName,
		)
	}

	if got.OwnerID != want.OwnerID {
		t.Errorf(
			"OwnerID: expected %d, got %d",
			want.OwnerID, got.OwnerID,
		)
	}

	if got.Title != want.Title {
		t.Errorf(
			"Title: expected %q, got %q",
			want.Title, got.Title,
		)
	}

	if got.Description != want.Description {
		t.Errorf(
			"Description: expected %q, got %q",
			want.Description, got.Description,
		)
	}

	if !got.OccurredAt.Equal(want.OccurredAt) {
		t.Errorf(
			"OccurredAt: expected %s, got %s",
			want.OccurredAt.Format(time.RFC3339Nano),
			got.OccurredAt.Format(time.RFC3339Nano),
		)
	}

	if got.OccurredAt.Location() != time.UTC {
		t.Errorf(
			"OccurredAt: expected UTC location, got %v",
			got.OccurredAt.Location(),
		)
	}

	if got.IsPrivate != want.IsPrivate {
		t.Errorf(
			"IsPrivate: expected %t, got %t",
			want.IsPrivate, got.IsPrivate,
		)
	}

	if got.Version != want.Version {
		t.Errorf(
			"Version: expected %d, got %d",
			want.Version, got.Version,
		)
	}

	if got.KeyValues == nil {
		t.Error("KeyValues: expected non-nil map")
	}

	if !reflect.DeepEqual(
		got.KeyValues,
		want.KeyValues,
	) {
		t.Errorf(
			"KeyValues: expected %#v, got %#v",
			want.KeyValues,
			got.KeyValues,
		)
	}

	if got.EffectivePermission !=
		want.EffectivePermission {
		t.Errorf(
			"EffectivePermission: expected %s, got %s",
			want.EffectivePermission,
			got.EffectivePermission,
		)
	}
}
