package nativequeries

import (
	"strings"
	"testing"
)

func TestSearchAccessibleEntries(t *testing.T) {
	t.Run("query_is_embedded", func(t *testing.T) {
		if strings.TrimSpace(SearchAccessibleEntries) == "" {
			t.Fatal("embedded search query is empty")
		}
	})

	t.Run("parameter_count", func(t *testing.T) {
		got := strings.Count(
			SearchAccessibleEntries,
			"?",
		)

		const want = 8

		if got != want {
			t.Errorf(
				"expected %d placeholders, got %d",
				want,
				got,
			)
		}
	})

	t.Run("no_sqlc_macros", func(t *testing.T) {
		if strings.Contains(
			strings.ToLower(SearchAccessibleEntries),
			"sqlc.arg(",
		) {
			t.Fatal("unexpected sqlc macro")
		}
	})
}
