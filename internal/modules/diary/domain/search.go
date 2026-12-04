package domain

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

type SearchSort string

const (
	SearchSortRelevance SearchSort = "relevance"
	SearchSortNewest    SearchSort = "newest"
	SearchSortOldest    SearchSort = "oldest"
)

const (
	MinSearchQueryLength         = 3
	MaxSearchQueryLength         = 200
	MaxMetadataKeyLength         = 100
	MaxMetadataValueLength       = 1000
	DefaultSearchLimit     int32 = 20
	MaxSearchLimit         int32 = 100
)

var (
	ErrInvalidSearchCriteria = errors.New(
		"at least one search criterion is required",
	)

	ErrInvalidSearchQuery = errors.New(
		"invalid search query",
	)

	ErrInvalidSearchDateRange = errors.New(
		"invalid search date range",
	)

	ErrInvalidMetadataFilter = errors.New(
		"invalid metadata filter",
	)

	ErrInvalidSearchSort = errors.New(
		"invalid search sort",
	)
)

type EntrySearchCriteria struct {
	Query         string
	DiaryID       *int64
	FromDate      *time.Time
	ToDate        *time.Time
	MetadataKey   *string
	MetadataValue *string
	Sort          SearchSort
	Limit         int32
	Offset        int32
}

// Normalize prepares search criteria for validation
// and subsequent repository execution.
func (c EntrySearchCriteria) Normalize() EntrySearchCriteria {

	c.Query = strings.TrimSpace(c.Query)

	if c.FromDate != nil {
		value := c.FromDate.UTC()
		c.FromDate = &value
	}

	if c.ToDate != nil {
		value := c.ToDate.UTC()
		c.ToDate = &value
	}

	if c.Sort == "" {
		if c.Query != "" {
			c.Sort = SearchSortRelevance
		} else {
			c.Sort = SearchSortNewest
		}
	}

	return c
}

// HasCriteria reports whether an actual search
// restriction has been supplied.
func (c EntrySearchCriteria) HasCriteria() bool {

	return c.Query != "" ||
		c.DiaryID != nil ||
		c.FromDate != nil ||
		c.ToDate != nil ||
		c.MetadataKey != nil
}

// Validate verifies normalized search criteria.
func (c EntrySearchCriteria) Validate() error {

	if !utf8.ValidString(c.Query) {
		return ErrInvalidSearchQuery
	}

	if c.Query != "" {
		queryLength := utf8.RuneCountInString(c.Query)

		if queryLength < MinSearchQueryLength ||
			queryLength > MaxSearchQueryLength {

			return ErrInvalidSearchQuery
		}
	}

	if c.DiaryID != nil && *c.DiaryID <= 0 {
		return ErrInvalidDiaryID
	}

	if err := validateSearchDateRange(
		c.FromDate,
		c.ToDate,
	); err != nil {
		return err
	}

	if c.MetadataKey != nil {

		key := *c.MetadataKey

		if !utf8.ValidString(key) ||
			key == "" ||
			utf8.RuneCountInString(key) >
				MaxMetadataKeyLength {

			return ErrInvalidMetadataFilter
		}
	}

	if c.MetadataValue != nil {

		if c.MetadataKey == nil {
			return ErrInvalidMetadataFilter
		}

		value := *c.MetadataValue

		if !utf8.ValidString(value) ||
			utf8.RuneCountInString(value) >
				MaxMetadataValueLength {

			return ErrInvalidMetadataFilter
		}
	}

	switch c.Sort {

	case SearchSortRelevance:
		if c.Query == "" {
			return ErrInvalidSearchSort
		}

	case SearchSortNewest, SearchSortOldest:
		// Valid chronological sorting.

	default:
		return ErrInvalidSearchSort
	}

	if c.Limit < 1 ||
		c.Limit > MaxSearchLimit ||
		c.Offset < 0 {

		return ErrInvalidPagination
	}

	if !c.HasCriteria() {
		return ErrInvalidSearchCriteria
	}

	return nil
}
