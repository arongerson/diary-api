package repository

import (
	"reflect"
	"testing"
)

func TestDecodeSearchKeyValues(t *testing.T) {
	tests := []struct {
		name    string
		input   []byte
		want    map[string]string
		wantErr bool
	}{
		{
			name:  "empty_object",
			input: []byte(`{}`),
			want:  map[string]string{},
		},
		{
			name:  "single_value",
			input: []byte(`{"weather":"sunny"}`),
			want: map[string]string{
				"weather": "sunny",
			},
		},
		{
			name: "multiple_values",
			input: []byte(
				`{"weather":"sunny","mood":"happy"}`,
			),
			want: map[string]string{
				"weather": "sunny",
				"mood":    "happy",
			},
		},
		{
			name:  "empty_string_value",
			input: []byte(`{"note":""}`),
			want: map[string]string{
				"note": "",
			},
		},
		{
			name:  "unicode_values",
			input: []byte(`{"place":"Tanzania café"}`),
			want: map[string]string{
				"place": "Tanzania café",
			},
		},
		{
			name:  "case_sensitive_keys",
			input: []byte(`{"Mood":"Happy","mood":"calm"}`),
			want: map[string]string{
				"Mood": "Happy",
				"mood": "calm",
			},
		},
		{
			name:    "nil_input",
			input:   nil,
			wantErr: true,
		},
		{
			name:    "empty_input",
			input:   []byte{},
			wantErr: true,
		},
		{
			name:    "null_object",
			input:   []byte(`null`),
			wantErr: true,
		},
		{
			name:    "array",
			input:   []byte(`[]`),
			wantErr: true,
		},
		{
			name:    "string_instead_of_object",
			input:   []byte(`"sunny"`),
			wantErr: true,
		},
		{
			name:    "numeric_value",
			input:   []byte(`{"temperature":30}`),
			wantErr: true,
		},
		{
			name:    "boolean_value",
			input:   []byte(`{"private":true}`),
			wantErr: true,
		},
		{
			name:    "null_value",
			input:   []byte(`{"weather":null}`),
			wantErr: true,
		},
		{
			name:    "nested_object",
			input:   []byte(`{"place":{"city":"Muncie"}}`),
			wantErr: true,
		},
		{
			name:    "nested_array",
			input:   []byte(`{"places":["Florida"]}`),
			wantErr: true,
		},
		{
			name:    "malformed_json",
			input:   []byte(`{"weather":`),
			wantErr: true,
		},
		{
			name:    "trailing_json",
			input:   []byte(`{} {}`),
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := decodeSearchKeyValues(tt.input)

			if tt.wantErr {
				if err == nil {
					t.Fatal("expected an error")
				}

				return
			}

			if err != nil {
				t.Fatalf(
					"unexpected error: %v",
					err,
				)
			}

			if got == nil {
				t.Fatal("expected a non-nil map")
			}

			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf(
					"got %+v, want %+v",
					got,
					tt.want,
				)
			}
		})
	}
}
