package repository

import (
	"time"

	"diary-api/internal/modules/diary/domain"
	"diary-api/internal/modules/diary/search"
)

type filteredSearchParameters struct {
	NaturalQuery  string
	BooleanQuery  string
	PhrasePattern string

	UserID       int64
	PatternsJSON string

	DiaryID  *int64
	FromDate *time.Time
	ToDate   *time.Time

	Sort domain.SearchSort

	MetadataKey   *string
	MetadataValue *string

	Limit  int32
	Offset int32
}

func (p filteredSearchParameters) args() []any {
	return []any{
		p.NaturalQuery,
		p.BooleanQuery,
		p.PhrasePattern,
		p.PhrasePattern,
		p.UserID,
		p.PatternsJSON,
		p.DiaryID,
		p.FromDate,
		p.ToDate,
		string(p.Sort),
		p.MetadataKey,
		p.MetadataValue,
		p.Limit,
		p.Offset,
	}
}

func prepareFilteredSearchParameters(
	userID int64,
	criteria domain.EntrySearchCriteria,
) (filteredSearchParameters, error) {

	if userID <= 0 {
		return filteredSearchParameters{},
			domain.ErrInvalidOwner
	}

	criteria = criteria.Normalize()

	if criteria.Limit < 1 ||
		criteria.Limit > domain.MaxSearchLimit+1 ||
		criteria.Offset < 0 {

		return filteredSearchParameters{},
			domain.ErrInvalidPagination
	}

	validationCriteria := criteria

	if validationCriteria.Limit > domain.MaxSearchLimit {
		validationCriteria.Limit = domain.MaxSearchLimit
	}

	if err := validationCriteria.Validate(); err != nil {
		return filteredSearchParameters{}, err
	}

	prepared, err := search.Prepare(criteria.Query)

	if err != nil {
		return filteredSearchParameters{}, err
	}

	phrasePattern := ""

	if criteria.Query != "" {
		phrasePattern = search.ContainsPattern(
			criteria.Query,
		)
	}

	return filteredSearchParameters{
		NaturalQuery:  prepared.NaturalQuery,
		BooleanQuery:  prepared.BooleanQuery,
		PhrasePattern: phrasePattern,

		UserID:       userID,
		PatternsJSON: prepared.PatternsJSON,

		DiaryID:  criteria.DiaryID,
		FromDate: criteria.FromDate,
		ToDate:   criteria.ToDate,

		Sort: criteria.Sort,

		MetadataKey:   criteria.MetadataKey,
		MetadataValue: criteria.MetadataValue,

		Limit:  criteria.Limit,
		Offset: criteria.Offset,
	}, nil
}
