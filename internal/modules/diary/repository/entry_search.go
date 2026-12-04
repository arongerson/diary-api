package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"diary-api/internal/modules/diary/domain"
	"diary-api/internal/modules/diary/repository/nativequeries"
	"diary-api/internal/modules/diary/search"
)

type EntrySearchRepository struct {
	db *sql.DB
}

func NewEntrySearchRepository(
	db *sql.DB,
) *EntrySearchRepository {
	return &EntrySearchRepository{
		db: db,
	}
}

// SearchText searches accessible diary entries using
// the embedded hybrid text-search query.
//
// The criteria must already have been normalized and
// validated by the caller.
//
// This method currently supports text search ordered
// by relevance. Additional filters and sorting will
// be introduced in subsequent checkpoints.
func (r *EntrySearchRepository) SearchText(
	ctx context.Context,
	userID int64,
	criteria domain.EntrySearchCriteria,
) ([]*domain.EntrySearchResult, error) {

	if userID <= 0 {
		return nil, domain.ErrInvalidOwner
	}

	if criteria.Query == "" {
		return nil, domain.ErrInvalidSearchQuery
	}

	if criteria.Sort != domain.SearchSortRelevance {
		return nil, domain.ErrInvalidSearchSort
	}

	// Prevent unsupported filters from being silently
	// ignored until their implementation is complete.
	if criteria.DiaryID != nil ||
		criteria.FromDate != nil ||
		criteria.ToDate != nil ||
		criteria.MetadataKey != nil ||
		criteria.MetadataValue != nil {

		return nil, errors.New(
			"additional search filters are not implemented",
		)
	}

	// The service will request one additional result
	// to determine whether another page exists.
	if criteria.Limit < 1 ||
		criteria.Limit > domain.MaxSearchLimit+1 ||
		criteria.Offset < 0 {

		return nil, domain.ErrInvalidPagination
	}

	prepared, err := search.Prepare(criteria.Query)
	if err != nil {
		return nil, fmt.Errorf(
			"prepare entry search: %w",
			err,
		)
	}

	if prepared.NaturalQuery == "" {
		return nil, domain.ErrInvalidSearchQuery
	}

	phrasePattern := search.ContainsPattern(
		prepared.NaturalQuery,
	)

	rows, err := r.db.QueryContext(
		ctx,
		nativequeries.SearchAccessibleEntries,

		prepared.NaturalQuery,
		prepared.BooleanQuery,
		phrasePattern,
		phrasePattern,
		userID,
		prepared.PatternsJSON,
		criteria.Limit,
		criteria.Offset,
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
		criteria.Limit,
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

// entrySearchRowScanner allows the row mapping
// function to be tested independently of MySQL.
type entrySearchRowScanner interface {
	Scan(dest ...any) error
}

func scanEntrySearchResult(
	row entrySearchRowScanner,
) (*domain.EntrySearchResult, error) {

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
		keyValuesJSON       []byte
		effectivePermission string
		relevance           int64
	)

	err := row.Scan(
		&id,
		&diaryID,
		&diaryName,
		&ownerID,
		&title,
		&description,
		&occurredAt,
		&isPrivate,
		&version,
		&keyValuesJSON,
		&effectivePermission,
		&relevance,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"read search columns: %w",
			err,
		)
	}

	permission, err := decodeEffectivePermission(
		effectivePermission,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"decode search permission: %w",
			err,
		)
	}

	keyValues, err := decodeSearchKeyValues(
		keyValuesJSON,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"decode search metadata: %w",
			err,
		)
	}

	return &domain.EntrySearchResult{
		ID:                  id,
		DiaryID:             diaryID,
		DiaryName:           diaryName,
		OwnerID:             ownerID,
		Title:               title,
		Description:         description.String,
		OccurredAt:          occurredAt.UTC(),
		IsPrivate:           isPrivate,
		Version:             version,
		KeyValues:           keyValues,
		EffectivePermission: permission,
	}, nil
}

func decodeSearchKeyValues(
	data []byte,
) (map[string]string, error) {

	if len(data) == 0 {
		return nil, errors.New(
			"search metadata is missing",
		)
	}

	// Decode into pointers so that JSON null values
	// can be distinguished from empty strings.
	var decoded map[string]*string

	if err := json.Unmarshal(data, &decoded); err != nil {
		return nil, fmt.Errorf(
			"invalid search metadata JSON: %w",
			err,
		)
	}

	if decoded == nil {
		return nil, errors.New(
			"search metadata must be a JSON object",
		)
	}

	result := make(
		map[string]string,
		len(decoded),
	)

	for key, value := range decoded {
		if value == nil {
			return nil, errors.New(
				"search metadata values must be strings",
			)
		}

		result[key] = *value
	}

	return result, nil
}
