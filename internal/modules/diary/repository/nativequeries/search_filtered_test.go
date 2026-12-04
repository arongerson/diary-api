package nativequeries

import (
	"strings"
	"testing"
)

func TestSearchAccessibleEntriesFilteredEmbedded(
	t *testing.T,
) {
	if strings.TrimSpace(
		SearchAccessibleEntriesFiltered,
	) == "" {
		t.Fatal("filtered search query is empty")
	}
}

func TestSearchAccessibleEntriesFilteredParameterCount(
	t *testing.T,
) {
	const expected = 14

	actual := strings.Count(
		SearchAccessibleEntriesFiltered,
		"?",
	)

	if actual != expected {
		t.Errorf(
			"expected %d SQL parameters, got %d",
			expected,
			actual,
		)
	}
}

func TestSearchAccessibleEntriesFilteredNativeSQL(
	t *testing.T,
) {
	if strings.Contains(
		SearchAccessibleEntriesFiltered,
		"sqlc.arg",
	) {
		t.Error(
			"native search query must not contain sqlc.arg",
		)
	}
}

func TestSearchAccessibleEntriesFilteredContract(
	t *testing.T,
) {
	tests := []struct {
		name     string
		fragment string
	}{
		{
			"diary_id_parameter",
			"CAST(? AS SIGNED) AS diary_id",
		},
		{
			"from_date_parameter",
			"CAST(? AS DATETIME(6)) AS from_date",
		},
		{
			"to_date_parameter",
			"CAST(? AS DATETIME(6)) AS to_date",
		},
		{
			"sort_parameter",
			"CAST(? AS CHAR(10)) AS sort_mode",
		},
		{
			"optional_diary_filter",
			"actor.diary_id IS NULL",
		},
		{
			"inclusive_lower_boundary",
			"e.occurred_at >= actor.from_date",
		},
		{
			"exclusive_upper_boundary",
			"e.occurred_at < actor.to_date",
		},
		{
			"diary_soft_deletion",
			"d.deleted_at IS NULL",
		},
		{
			"entry_soft_deletion",
			"e.deleted_at IS NULL",
		},
		{
			"diary_privacy",
			"d.is_private = FALSE",
		},
		{
			"entry_privacy",
			"e.is_private = FALSE",
		},
		{
			"search_pattern_array",
			"JSON_TYPE(actor.search_patterns) = 'ARRAY'",
		},
		{
			"optional_text",
			"JSON_LENGTH(actor.search_patterns) = 0",
		},
		{
			"substring_matching",
			"JSON_TABLE(",
		},
		{
			"natural_language_search",
			"IN NATURAL LANGUAGE MODE",
		},
		{
			"boolean_search",
			"IN BOOLEAN MODE",
		},
		{
			"pagination",
			"LIMIT ? OFFSET ?",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !strings.Contains(
				SearchAccessibleEntriesFiltered,
				tt.fragment,
			) {
				t.Errorf(
					"missing SQL fragment: %q",
					tt.fragment,
				)
			}
		})
	}
}

func TestOriginalSearchQueryPreserved(t *testing.T) {
	if strings.TrimSpace(
		SearchAccessibleEntries,
	) == "" {
		t.Fatal("original search query is empty")
	}

	const expected = 8

	actual := strings.Count(
		SearchAccessibleEntries,
		"?",
	)

	if actual != expected {
		t.Errorf(
			"original search query: expected %d parameters, got %d",
			expected,
			actual,
		)
	}
}
