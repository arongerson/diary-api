package repository

import (
	"strings"
	"testing"
	"time"
)

func TestMonthStart(t *testing.T) {

	tests := []struct {
		name  string
		input time.Time
		want  time.Time
	}{
		{
			name: "middle of month",

			input: time.Date(
				2026, 12, 11,
				15, 30, 45, 123,
				time.UTC,
			),

			want: time.Date(
				2026, 12, 1,
				0, 0, 0, 0,
				time.UTC,
			),
		},
		{
			name: "year boundary",

			input: time.Date(
				2027, 1, 15,
				12, 0, 0, 0,
				time.UTC,
			),

			want: time.Date(
				2027, 1, 1,
				0, 0, 0, 0,
				time.UTC,
			),
		},
		{
			name: "leap year",

			input: time.Date(
				2028, 2, 29,
				23, 59, 59, 0,
				time.UTC,
			),

			want: time.Date(
				2028, 2, 1,
				0, 0, 0, 0,
				time.UTC,
			),
		},
		{
			name: "convert to UTC first",

			input: time.Date(
				2026, 12, 31,
				23, 30, 0, 0,
				time.FixedZone(
					"EST",
					-5*60*60,
				),
			),

			want: time.Date(
				2027, 1, 1,
				0, 0, 0, 0,
				time.UTC,
			),
		},
	}

	for _, tt := range tests {

		t.Run(tt.name, func(t *testing.T) {

			got := monthStart(tt.input)

			if !got.Equal(tt.want) {

				t.Fatalf(
					"monthStart() = %v, want %v",
					got,
					tt.want,
				)
			}
		})
	}
}

func TestStatisticsQueryParameterCounts(
	t *testing.T,
) {

	tests := []struct {
		name  string
		query string
		want  int
	}{
		{
			"dashboard diary counts",
			dashboardDiaryCountsSQL,
			4,
		},
		{
			"dashboard entry counts",
			dashboardEntryCountsSQL,
			6,
		},
		{
			"monthly activity",
			monthlyActivitySQL,
			6,
		},
		{
			"recent entries",
			recentEntriesSQL,
			3,
		},
		{
			"diary statistics",
			diaryStatisticsSQL,
			6,
		},
	}

	for _, tt := range tests {

		t.Run(tt.name, func(t *testing.T) {

			got := strings.Count(
				tt.query,
				"?",
			)

			if got != tt.want {

				t.Fatalf(
					"parameter count = %d, want %d",
					got,
					tt.want,
				)
			}
		})
	}
}
