package search

import "testing"

func TestContainsPattern(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "ordinary_word",
			input: "Florida",
			want:  "%Florida%",
		},
		{
			name:  "partial_word",
			input: "orid",
			want:  "%orid%",
		},
		{
			name:  "percent_character",
			input: "100%",
			want:  "%100!%%",
		},
		{
			name:  "underscore_character",
			input: "user_name",
			want:  "%user!_name%",
		},
		{
			name:  "escape_character",
			input: "hello!",
			want:  "%hello!!%",
		},
		{
			name:  "multiple_special_characters",
			input: "a!b%c_d",
			want:  "%a!!b!%c!_d%",
		},
		{
			name:  "unicode_text",
			input: "Tanzania café",
			want:  "%Tanzania café%",
		},
		{
			name:  "empty_input",
			input: "",
			want:  "%%",
		},
		{
			name:  "single_quote",
			input: "it's",
			want:  "%it's%",
		},
		{
			name:  "sql_injection_like_input",
			input: "' OR 1=1 --",
			want:  "%' OR 1=1 --%",
		},
		{
			name:  "backslash",
			input: `a\b`,
			want:  `%a\b%`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ContainsPattern(tt.input)

			if got != tt.want {
				t.Errorf(
					"ContainsPattern(%q) = %q, want %q",
					tt.input,
					got,
					tt.want,
				)
			}
		})
	}
}
