package search

import (
	"encoding/json"
	"errors"
	"strings"
	"unicode"
)

const MaxSearchTerms = 10

var ErrTooManySearchTerms = errors.New(
	"too many search terms",
)

type PreparedQuery struct {
	NaturalQuery string
	BooleanQuery string
	PatternsJSON string
}

// Prepare converts user search text into parameter
// values suitable for our static SQL search query.
//
// The input must already have passed domain validation.
func Prepare(value string) (PreparedQuery, error) {
	value = strings.TrimSpace(value)

	terms := strings.Fields(value)

	if len(terms) > MaxSearchTerms {
		return PreparedQuery{}, ErrTooManySearchTerms
	}

	patterns := make([]string, 0, len(terms))

	for _, term := range terms {
		patterns = append(
			patterns,
			ContainsPattern(term),
		)
	}

	patternsJSON, err := json.Marshal(patterns)
	if err != nil {
		return PreparedQuery{}, err
	}

	return PreparedQuery{
		NaturalQuery: value,
		BooleanQuery: buildBooleanQuery(value),
		PatternsJSON: string(patternsJSON),
	}, nil
}

// buildBooleanQuery constructs a controlled Boolean
// FULLTEXT expression.
//
// User-supplied Boolean operators are not preserved.
func buildBooleanQuery(value string) string {
	words := strings.FieldsFunc(
		value,
		func(r rune) bool {
			return !unicode.IsLetter(r) &&
				!unicode.IsNumber(r)
		},
	)

	prefixes := make([]string, 0, len(words))

	for _, word := range words {
		prefixes = append(
			prefixes,
			word+"*",
		)
	}

	return strings.Join(prefixes, " ")
}
