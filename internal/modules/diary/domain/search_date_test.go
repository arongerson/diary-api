package domain

import (
	"errors"
	"testing"
	"time"
)

func TestSearchDateRangeValidation(t *testing.T) {
	ptr := func(value time.Time) *time.Time {
		return &value
	}

	base := time.Date(
		2026, time.July, 1,
		12, 0, 0, 0,
		time.UTC,
	)

	minDate := time.Date(
		1000, time.January, 1,
		0, 0, 0, 0,
		time.UTC,
	)

	maxDate := time.Date(
		9999, time.December, 31,
		23, 59, 59, 999999000,
		time.UTC,
	)

	easternOffset := time.FixedZone(
		"UTC-04", -4*60*60,
	)

	eastAfricaOffset := time.FixedZone(
		"UTC+03", 3*60*60,
	)

	tests := []struct {
		name string
		from *time.Time
		to   *time.Time
		want error
	}{
		{
			name: "no_date_boundaries",
		},
		{
			name: "from_only",
			from: ptr(base),
		},
		{
			name: "to_only",
			to:   ptr(base),
		},
		{
			name: "valid_range",
			from: ptr(base),
			to:   ptr(base.Add(time.Hour)),
		},
		{
			name: "equal_boundaries",
			from: ptr(base),
			to:   ptr(base),
			want: ErrInvalidSearchDateRange,
		},
		{
			name: "reversed_boundaries",
			from: ptr(base),
			to:   ptr(base.Add(-time.Hour)),
			want: ErrInvalidSearchDateRange,
		},
		{
			name: "minimum_supported_date",
			from: ptr(minDate),
		},
		{
			name: "maximum_supported_date",
			to:   ptr(maxDate),
		},
		{
			name: "full_supported_date_range",
			from: ptr(minDate),
			to:   ptr(maxDate),
		},
		{
			name: "zero_time_from",
			from: ptr(time.Time{}),
			want: ErrInvalidSearchDateRange,
		},
		{
			name: "zero_time_to",
			to:   ptr(time.Time{}),
			want: ErrInvalidSearchDateRange,
		},
		{
			name: "non_utc_boundary",
			from: ptr(base.In(easternOffset)),
		},
		{
			name: "equal_instants_different_timezones",
			from: ptr(base.In(easternOffset)),
			to:   ptr(base.In(eastAfricaOffset)),
			want: ErrInvalidSearchDateRange,
		},
		{
			name: "valid_range_different_timezones",
			from: ptr(base.In(easternOffset)),
			to: ptr(
				base.Add(time.Hour).In(eastAfricaOffset),
			),
		},
		{
			name: "utc_conversion_below_minimum",
			from: ptr(time.Date(
				1000, time.January, 1,
				0, 0, 0, 0,
				eastAfricaOffset,
			)),
			want: ErrInvalidSearchDateRange,
		},
		{
			name: "utc_conversion_above_maximum",
			to: ptr(time.Date(
				9999, time.December, 31,
				23, 59, 59, 0,
				easternOffset,
			)),
			want: ErrInvalidSearchDateRange,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateSearchDateRange(
				tt.from,
				tt.to,
			)

			if !errors.Is(err, tt.want) {
				t.Errorf(
					"expected error %v, got %v",
					tt.want,
					err,
				)
			}
		})
	}
}

func TestSearchCriteriaDateNormalization(t *testing.T) {
	easternOffset := time.FixedZone(
		"UTC-04", -4*60*60,
	)

	eastAfricaOffset := time.FixedZone(
		"UTC+03", 3*60*60,
	)

	from := time.Date(
		2026, time.July, 1,
		8, 0, 0, 123456000,
		easternOffset,
	)

	to := time.Date(
		2026, time.July, 1,
		16, 0, 0, 123456000,
		eastAfricaOffset,
	)

	criteria := EntrySearchCriteria{
		FromDate: &from,
		ToDate:   &to,
		Limit:    DefaultSearchLimit,
	}

	normalized := criteria.Normalize()

	if normalized.FromDate == nil ||
		normalized.ToDate == nil {
		t.Fatal("expected both date boundaries")
	}

	if normalized.FromDate.Location() != time.UTC {
		t.Error("expected FromDate to be normalized to UTC")
	}

	if normalized.ToDate.Location() != time.UTC {
		t.Error("expected ToDate to be normalized to UTC")
	}

	if !normalized.FromDate.Equal(from) {
		t.Error("normalization changed the FromDate instant")
	}

	if !normalized.ToDate.Equal(to) {
		t.Error("normalization changed the ToDate instant")
	}

	if normalized.Sort != SearchSortNewest {
		t.Errorf(
			"expected default sort %q, got %q",
			SearchSortNewest,
			normalized.Sort,
		)
	}

	if err := normalized.Validate(); err != nil {
		t.Errorf(
			"normalized criteria should be valid: %v",
			err,
		)
	}

	// Normalization must not mutate the original values.
	if from.Location() != easternOffset {
		t.Error("original FromDate was mutated")
	}

	if to.Location() != eastAfricaOffset {
		t.Error("original ToDate was mutated")
	}
}

func TestSearchCriteriaDateValidationIntegration(t *testing.T) {
	ptr := func(value time.Time) *time.Time {
		return &value
	}

	base := time.Date(
		2026, time.July, 1,
		12, 0, 0, 0,
		time.UTC,
	)

	tests := []struct {
		name string
		from *time.Time
		to   *time.Time
		want error
	}{
		{
			name: "valid_from_only",
			from: ptr(base),
		},
		{
			name: "valid_to_only",
			to:   ptr(base),
		},
		{
			name: "valid_date_range",
			from: ptr(base),
			to:   ptr(base.Add(time.Hour)),
		},
		{
			name: "invalid_equal_range",
			from: ptr(base),
			to:   ptr(base),
			want: ErrInvalidSearchDateRange,
		},
		{
			name: "invalid_year",
			to: ptr(time.Date(
				999, time.January, 1,
				0, 0, 0, 0,
				time.UTC,
			)),
			want: ErrInvalidSearchDateRange,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			criteria := EntrySearchCriteria{
				FromDate: tt.from,
				ToDate:   tt.to,
				Limit:    DefaultSearchLimit,
			}.Normalize()

			err := criteria.Validate()

			if !errors.Is(err, tt.want) {
				t.Errorf(
					"expected error %v, got %v",
					tt.want,
					err,
				)
			}
		})
	}
}
