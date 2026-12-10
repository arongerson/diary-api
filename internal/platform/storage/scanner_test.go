package storage

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
)

type scannerFunc func(context.Context, string) error

func (f scannerFunc) Scan(ctx context.Context, path string) error { return f(ctx, path) }
func TestScanBeforePublication(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
	}{{"clean", nil}, {"infected", ErrMalwareDetected}, {"unavailable", ErrScannerUnavailable}} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			s, err := NewLocalStorage(root)
			if err != nil {
				t.Fatal(err)
			}
			key, err := GenerateKey()
			if err != nil {
				t.Fatal(err)
			}
			called := false
			s.WithScanner(scannerFunc(func(ctx context.Context, path string) error {
				called = true
				b, e := os.ReadFile(path)
				if e != nil || string(b) != "payload" {
					t.Fatalf("incorrect staged content: %q %v", b, e)
				}
				if _, e = s.Open(ctx, key); !errors.Is(e, ErrObjectNotFound) {
					t.Fatalf("published before scan: %v", e)
				}
				return tc.err
			}))
			_, err = s.Save(context.Background(), key, strings.NewReader("payload"), 100)
			if !called || !errors.Is(err, tc.err) {
				t.Fatalf("scan=%v error=%v", called, err)
			}
			files, e := os.ReadDir(root)
			if e != nil {
				t.Fatal(e)
			}
			want := 0
			if tc.err == nil {
				want = 1
			}
			if len(files) != want {
				t.Fatalf("files=%d want=%d", len(files), want)
			}
		})
	}
}
