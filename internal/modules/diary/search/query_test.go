package search

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestPrepare(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  PreparedQuery
	}{
		{
			name:  "complete_word",
			input: "Florida",
			want: PreparedQuery{
				NaturalQuery: "Florida",
				BooleanQuery: "Florida*",
				PatternsJSON: `["%Florida%"]`,
			},
		},
		{
			name:  "partial_word",
			input: "Florid",
			want: PreparedQuery{
				NaturalQuery: "Florid",
				BooleanQuery: "Florid*",
				PatternsJSON: `["%Florid%"]`,
			},
		},
		{
			name:  "multiple_terms",
			input: "Flor vac",
			want: PreparedQuery{
				NaturalQuery: "Flor vac",
				BooleanQuery: "Flor* vac*",
				PatternsJSON: `["%Flor%","%vac%"]`,
			},
		},
		{
			name:  "internal_substrings",
			input: "orid cation",
			want: PreparedQuery{
				NaturalQuery: "orid cation",
				BooleanQuery: "orid* cation*",
				PatternsJSON: `["%orid%","%cation%"]`,
			},
		},
		{
			name:  "percent_character",
			input: "100%",
			want: PreparedQuery{
				NaturalQuery: "100%",
				BooleanQuery: "100*",
				PatternsJSON: `["%100!%%"]`,
			},
		},
		{
			name:  "underscore_character",
			input: "user_name",
			want: PreparedQuery{
				NaturalQuery: "user_name",
				BooleanQuery: "user* name*",
				PatternsJSON: `["%user!_name%"]`,
			},
		},
		{
			name:  "boolean_operators",
			input: "+Florida -beach",
			want: PreparedQuery{
				NaturalQuery: "+Florida -beach",
				BooleanQuery: "Florida* beach*",
				PatternsJSON: `["%+Florida%","%-beach%"]`,
			},
		},
		{
			name:  "unicode",
			input: "Tanzania café",
			want: PreparedQuery{
				NaturalQuery: "Tanzania café",
				BooleanQuery: "Tanzania* café*",
				PatternsJSON: `["%Tanzania%","%café%"]`,
			},
		},
		{
			name:  "extra_whitespace",
			input: "  Flor   vac  ",
			want: PreparedQuery{
				NaturalQuery: "Flor   vac",
				BooleanQuery: "Flor* vac*",
				PatternsJSON: `["%Flor%","%vac%"]`,
			},
		},
		{
			name:  "punctuation_only",
			input: "!!!",
			want: PreparedQuery{
				NaturalQuery: "!!!",
				BooleanQuery: "",
				PatternsJSON: `["%!!!!!!%"]`,
			},
		},
		{
			name:  "empty_query",
			input: "",
			want: PreparedQuery{
				NaturalQuery: "",
				BooleanQuery: "",
				PatternsJSON: `[]`,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Prepare(tt.input)

			if err != nil {
				t.Fatalf(
					"unexpected error: %v",
					err,
				)
			}

			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf(
					"got %+v, want %+v",
					got,
					tt.want,
				)
			}
		})
	}
}

func TestPrepareTermLimit(t *testing.T) {
	t.Run("maximum_terms", func(t *testing.T) {
		input := strings.TrimSpace(
			strings.Repeat("word ", MaxSearchTerms),
		)

		_, err := Prepare(input)

		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("too_many_terms", func(t *testing.T) {
		input := strings.TrimSpace(
			strings.Repeat("word ", MaxSearchTerms+1),
		)

		_, err := Prepare(input)

		if !errors.Is(err, ErrTooManySearchTerms) {
			t.Errorf(
				"expected ErrTooManySearchTerms, got %v",
				err,
			)
		}
	})
}
