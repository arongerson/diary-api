package testutil

import (
	"strings"
	"testing"
)

func TestGenerateTestDatabaseName(t *testing.T) {
	t.Run("valid_name", func(t *testing.T) {
		name, err := generateTestDatabaseName()

		if err != nil {
			t.Fatal(err)
		}

		if err := validateTestDatabaseName(name); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("expected_prefix", func(t *testing.T) {
		name, err := generateTestDatabaseName()

		if err != nil {
			t.Fatal(err)
		}

		if !strings.HasPrefix(
			name,
			testDatabasePrefix,
		) {
			t.Errorf(
				"unexpected database name: %q",
				name,
			)
		}
	})

	t.Run("expected_length", func(t *testing.T) {
		name, err := generateTestDatabaseName()

		if err != nil {
			t.Fatal(err)
		}

		if len(name) != 33 {
			t.Errorf(
				"expected length 33, got %d",
				len(name),
			)
		}
	})

	t.Run("unique_names", func(t *testing.T) {
		const count = 10000

		seen := make(map[string]struct{}, count)

		for i := 0; i < count; i++ {
			name, err := generateTestDatabaseName()

			if err != nil {
				t.Fatal(err)
			}

			if _, exists := seen[name]; exists {
				t.Fatalf(
					"duplicate database name: %q",
					name,
				)
			}

			seen[name] = struct{}{}
		}
	})
}

func TestValidateTestDatabaseName(t *testing.T) {
	validName := testDatabasePrefix +
		strings.Repeat("a", 24)

	tests := []struct {
		name  string
		value string
		valid bool
	}{
		{
			name:  "valid_hexadecimal",
			value: "diarytest0123456789abcdef01234567",
			valid: true,
		},
		{
			name:  "valid_letters",
			value: validName,
			valid: true,
		},
		{
			name: "valid_digits",
			value: testDatabasePrefix +
				strings.Repeat("0", 24),
			valid: true,
		},
		{
			name:  "empty",
			value: "",
		},
		{
			name:  "development_database",
			value: "diary_db",
		},
		{
			name:  "original_test_database",
			value: "diary_test",
		},
		{
			name:  "mysql_system_database",
			value: "mysql",
		},
		{
			name:  "information_schema",
			value: "information_schema",
		},
		{
			name:  "performance_schema",
			value: "performance_schema",
		},
		{
			name:  "production_database",
			value: "production",
		},
		{
			name:  "missing_prefix",
			value: strings.Repeat("a", 24),
		},
		{
			name: "short_suffix",
			value: testDatabasePrefix +
				strings.Repeat("a", 23),
		},
		{
			name: "long_suffix",
			value: testDatabasePrefix +
				strings.Repeat("a", 25),
		},
		{
			name: "uppercase_suffix",
			value: testDatabasePrefix +
				strings.Repeat("A", 24),
		},
		{
			name: "non_hexadecimal",
			value: testDatabasePrefix +
				strings.Repeat("g", 24),
		},
		{
			name:  "leading_whitespace",
			value: " " + validName,
		},
		{
			name:  "trailing_whitespace",
			value: validName + " ",
		},
		{
			name: "sql_injection",
			value: validName +
				"`; DROP DATABASE mysql; --",
		},
		{
			name: "underscore",
			value: "diarytest_" +
				strings.Repeat("a", 24),
		},
		{
			name:  "percent_wildcard",
			value: validName + "%",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateTestDatabaseName(
				tt.value,
			)

			if tt.valid && err != nil {
				t.Errorf(
					"expected valid name, got %v",
					err,
				)
			}

			if !tt.valid && err == nil {
				t.Errorf(
					"expected rejection of %q",
					tt.value,
				)
			}
		})
	}
}
