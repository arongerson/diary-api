package repository

import (
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"diary-api/internal/modules/diary/authorization"
)

type searchTestRow struct {
	values []any
	err    error
}

func (r searchTestRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}

	if len(dest) != len(r.values) {
		return fmt.Errorf(
			"expected %d destinations, got %d",
			len(r.values),
			len(dest),
		)
	}

	for i, value := range r.values {
		target := reflect.ValueOf(dest[i])

		if target.Kind() != reflect.Pointer ||
			target.IsNil() {

			return fmt.Errorf(
				"destination %d is not a valid pointer",
				i,
			)
		}

		source := reflect.ValueOf(value)

		if !source.IsValid() ||
			!source.Type().AssignableTo(
				target.Elem().Type(),
			) {

			return fmt.Errorf(
				"incompatible destination at column %d",
				i,
			)
		}

		target.Elem().Set(source)
	}

	return nil
}

func newSearchTestRow() searchTestRow {
	return searchTestRow{
		values: []any{
			int64(100), // id
			int64(20),  // diary_id
			"Travel",   // diary_name
			int64(42),  // owner_id

			"Florida vacation",

			sql.NullString{
				String: "We visited Florida.",
				Valid:  true,
			},

			time.Date(
				2026,
				time.July,
				15,
				12,
				0,
				0,
				0,
				time.UTC,
			),

			false,    // is_private
			int64(3), // version

			[]byte(`{"weather":"sunny"}`),

			"OWNER",    // effective_permission
			int64(170), // relevance
		},
	}
}

func TestScanEntrySearchResult(t *testing.T) {
	t.Run("successful_mapping", func(t *testing.T) {
		row := newSearchTestRow()

		result, err := scanEntrySearchResult(row)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if result.ID != 100 ||
			result.DiaryID != 20 ||
			result.OwnerID != 42 ||
			result.Version != 3 {

			t.Errorf(
				"unexpected identifiers: %+v",
				result,
			)
		}

		if result.DiaryName != "Travel" {
			t.Errorf(
				"unexpected diary name: %q",
				result.DiaryName,
			)
		}

		if result.Title != "Florida vacation" {
			t.Errorf(
				"unexpected title: %q",
				result.Title,
			)
		}

		if result.Description != "We visited Florida." {
			t.Errorf(
				"unexpected description: %q",
				result.Description,
			)
		}

		if result.IsPrivate {
			t.Error("expected a shared entry")
		}

		wantTime := time.Date(
			2026,
			time.July,
			15,
			12,
			0,
			0,
			0,
			time.UTC,
		)

		if !result.OccurredAt.Equal(wantTime) {
			t.Errorf(
				"unexpected occurredAt: %v",
				result.OccurredAt,
			)
		}

		if result.EffectivePermission !=
			authorization.PermissionOwner {

			t.Errorf(
				"unexpected permission: %v",
				result.EffectivePermission,
			)
		}

		if result.KeyValues["weather"] != "sunny" {
			t.Errorf(
				"unexpected metadata: %+v",
				result.KeyValues,
			)
		}
	})

	t.Run("read_permission", func(t *testing.T) {
		row := newSearchTestRow()
		row.values[10] = "READ"

		result, err := scanEntrySearchResult(row)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if result.EffectivePermission !=
			authorization.PermissionRead {

			t.Errorf(
				"unexpected permission: %v",
				result.EffectivePermission,
			)
		}
	})

	t.Run("read_write_permission", func(t *testing.T) {
		row := newSearchTestRow()
		row.values[10] = "READ_WRITE"

		result, err := scanEntrySearchResult(row)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if result.EffectivePermission !=
			authorization.PermissionReadWrite {

			t.Errorf(
				"unexpected permission: %v",
				result.EffectivePermission,
			)
		}
	})

	t.Run("private_entry", func(t *testing.T) {
		row := newSearchTestRow()
		row.values[7] = true

		result, err := scanEntrySearchResult(row)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if !result.IsPrivate {
			t.Error("expected private entry")
		}
	})

	t.Run("null_description", func(t *testing.T) {
		row := newSearchTestRow()
		row.values[5] = sql.NullString{}

		result, err := scanEntrySearchResult(row)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if result.Description != "" {
			t.Errorf(
				"expected empty description, got %q",
				result.Description,
			)
		}
	})

	t.Run("empty_metadata", func(t *testing.T) {
		row := newSearchTestRow()
		row.values[9] = []byte(`{}`)

		result, err := scanEntrySearchResult(row)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if result.KeyValues == nil {
			t.Fatal("expected non-nil metadata map")
		}

		if len(result.KeyValues) != 0 {
			t.Error("expected empty metadata")
		}
	})

	t.Run("zero_relevance", func(t *testing.T) {
		row := newSearchTestRow()
		row.values[11] = int64(0)

		result, err := scanEntrySearchResult(row)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if result == nil {
			t.Fatal("expected a search result")
		}
	})

	t.Run("normalize_time_to_utc", func(t *testing.T) {
		row := newSearchTestRow()

		zone := time.FixedZone("UTC-5", -5*60*60)

		original := time.Date(
			2026,
			time.July,
			15,
			12,
			0,
			0,
			0,
			zone,
		)

		row.values[6] = original

		result, err := scanEntrySearchResult(row)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if result.OccurredAt.Location() != time.UTC {
			t.Error("expected UTC location")
		}

		if !result.OccurredAt.Equal(original) {
			t.Error("timestamp instant changed")
		}

		if result.OccurredAt.Hour() != 17 {
			t.Error("incorrect UTC conversion")
		}
	})

	t.Run("invalid_permission", func(t *testing.T) {
		row := newSearchTestRow()
		row.values[10] = "ADMIN"

		result, err := scanEntrySearchResult(row)

		if err == nil {
			t.Fatal("expected permission error")
		}

		if result != nil {
			t.Error("expected nil result")
		}
	})

	t.Run("none_permission", func(t *testing.T) {
		row := newSearchTestRow()
		row.values[10] = "NONE"

		result, err := scanEntrySearchResult(row)

		if err == nil {
			t.Fatal("expected permission error")
		}

		if result != nil {
			t.Error("expected nil result")
		}
	})

	t.Run("invalid_metadata", func(t *testing.T) {
		row := newSearchTestRow()
		row.values[9] = []byte(`{"weather":123}`)

		result, err := scanEntrySearchResult(row)

		if err == nil {
			t.Fatal("expected metadata error")
		}

		if result != nil {
			t.Error("expected nil result")
		}
	})

	t.Run("scan_failure", func(t *testing.T) {
		expected := errors.New("database scan failed")

		row := searchTestRow{
			err: expected,
		}

		result, err := scanEntrySearchResult(row)

		if !errors.Is(err, expected) {
			t.Errorf(
				"expected %v, got %v",
				expected,
				err,
			)
		}

		if result != nil {
			t.Error("expected nil result")
		}
	})

	t.Run("column_count_mismatch", func(t *testing.T) {
		row := newSearchTestRow()

		row.values = row.values[:11]

		result, err := scanEntrySearchResult(row)

		if err == nil {
			t.Fatal("expected column count error")
		}

		if result != nil {
			t.Error("expected nil result")
		}
	})
}
