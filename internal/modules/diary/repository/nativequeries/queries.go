package nativequeries

import _ "embed"

// SearchAccessibleEntries contains the original
// authorization-aware hybrid text-search query.
//
//go:embed search.sql
var SearchAccessibleEntries string

// SearchAccessibleEntriesFiltered contains the
// authorization-aware hybrid search query with
// optional diary and date filters.
//
//go:embed search_filtered.sql
var SearchAccessibleEntriesFiltered string
