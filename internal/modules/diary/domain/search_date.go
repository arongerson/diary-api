package domain

import "time"

const (
	minSearchDateYear = 1000
	maxSearchDateYear = 9999
)

func validateSearchDateRange(
	fromDate, toDate *time.Time,
) error {
	if fromDate != nil && !isValidSearchDate(*fromDate) {
		return ErrInvalidSearchDateRange
	}

	if toDate != nil && !isValidSearchDate(*toDate) {
		return ErrInvalidSearchDateRange
	}

	if fromDate != nil && toDate != nil {
		if !fromDate.Before(*toDate) {
			return ErrInvalidSearchDateRange
		}
	}

	return nil
}

func isValidSearchDate(value time.Time) bool {
	year := value.UTC().Year()

	return year >= minSearchDateYear &&
		year <= maxSearchDateYear
}
