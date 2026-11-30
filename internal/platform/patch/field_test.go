package patch

import (
	"encoding/json"
	"testing"
)

func TestStringField(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		present bool
		null    bool
		value   string
		wantErr bool
	}{
		{
			name: "omitted",
			body: `{}`,
		},
		{
			name:    "explicit_null",
			body:    `{"name":null}`,
			present: true,
			null:    true,
		},
		{
			name:    "string_value",
			body:    `{"name":"Diary"}`,
			present: true,
			value:   "Diary",
		},
		{
			name:    "empty_string",
			body:    `{"name":""}`,
			present: true,
		},
		{
			name:    "invalid_type",
			body:    `{"name":123}`,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var request struct {
				Name Field[string] `json:"name"`
			}

			err := json.Unmarshal(
				[]byte(tt.body),
				&request,
			)

			if (err != nil) != tt.wantErr {
				t.Fatalf("unexpected error: %v", err)
			}

			if tt.wantErr {
				return
			}

			if request.Name.Present != tt.present {
				t.Error("incorrect Present value")
			}

			if request.Name.Null != tt.null {
				t.Error("incorrect Null value")
			}

			if request.Name.Value != tt.value {
				t.Error("incorrect field value")
			}
		})
	}
}

func TestBooleanField(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		present bool
		null    bool
		value   bool
	}{
		{
			name: "omitted",
			body: `{}`,
		},
		{
			name:    "explicit_false",
			body:    `{"private":false}`,
			present: true,
		},
		{
			name:    "explicit_true",
			body:    `{"private":true}`,
			present: true,
			value:   true,
		},
		{
			name:    "explicit_null",
			body:    `{"private":null}`,
			present: true,
			null:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var request struct {
				Private Field[bool] `json:"private"`
			}

			if err := json.Unmarshal(
				[]byte(tt.body),
				&request,
			); err != nil {
				t.Fatal(err)
			}

			if request.Private.Present != tt.present ||
				request.Private.Null != tt.null ||
				request.Private.Value != tt.value {
				t.Errorf(
					"unexpected field: %+v",
					request.Private,
				)
			}
		})
	}
}
