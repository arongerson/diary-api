package repository

import (
	"context"
	"fmt"

	"diary-api/internal/modules/diary/domain"
	"diary-api/internal/modules/diary/repository/nativequeries"
)

// Search searches accessible diary entries using
// optional text, diary and date filters.
//
// Search criteria are normalized and validated before
// database execution.
//
// The repository accepts one additional result beyond
// the public maximum for pagination lookahead.
//
// Metadata filtering is not supported yet.
func (r *EntrySearchRepository) Search(
	ctx context.Context,
	userID int64,
	criteria domain.EntrySearchCriteria,
) ([]*domain.EntrySearchResult, error) {

	params, err := prepareFilteredSearchParameters(
		userID,
		criteria,
	)

	if err != nil {
		return nil, err
	}

	rows, err := r.db.QueryContext(
		ctx,
		nativequeries.SearchAccessibleEntriesFiltered,
		params.args()...,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"execute accessible entry search: %w",
			err,
		)
	}

	defer rows.Close()

	results := make(
		[]*domain.EntrySearchResult,
		0,
		params.Limit,
	)

	for rows.Next() {
		result, err := scanEntrySearchResult(rows)

		if err != nil {
			return nil, fmt.Errorf(
				"scan entry search result: %w",
				err,
			)
		}

		results = append(results, result)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf(
			"iterate entry search results: %w",
			err,
		)
	}

	return results, nil
}
