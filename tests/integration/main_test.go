//go:build integration

package integration

import (
	"fmt"
	"os"
	"testing"

	"diary-api/tests/testutil"
)

// TestMain manages the lifecycle of the shared
// integration test infrastructure.
func TestMain(m *testing.M) {
	exitCode := runIntegrationTests(m)

	os.Exit(exitCode)
}

func runIntegrationTests(m *testing.M) (exitCode int) {
	defer func() {
		if err := testutil.CloseSharedMySQLServer(); err != nil {
			fmt.Fprintf(
				os.Stderr,
				"shared MySQL cleanup failed: %v\n",
				err,
			)

			if exitCode == 0 {
				exitCode = 1
			}
		}
	}()

	return m.Run()
}
