package patch

import (
	"bytes"
	"encoding/json"
)

type Field[T any] struct {
	Present bool
	Null    bool
	Value   T
}

func (f *Field[T]) UnmarshalJSON(data []byte) error {
	var zero T

	f.Present = true
	f.Null = false
	f.Value = zero

	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		f.Null = true
		return nil
	}

	return json.Unmarshal(data, &f.Value)
}
