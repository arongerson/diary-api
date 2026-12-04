package testutil

import (
	"context"
	"database/sql"
	"testing"
	"time"
)

const testDatabaseSetupTimeout = 2 * time.Minute

// NewMySQL provisions a fresh, isolated MySQL
// database for the calling test.
//
// All tests within the same test process share
// one MySQL server, but each call receives:
//
//   - A unique database
//   - The complete application schema
//   - An independent connection pool
//
// The database and connection pool are automatically
// cleaned up when the calling test finishes.
func NewMySQL(t *testing.T) *sql.DB {
	t.Helper()

	server, err := getSharedMySQLServer()

	if err != nil {
		t.Fatalf(
			"get shared MySQL server: %v",
			err,
		)
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		testDatabaseSetupTimeout,
	)
	defer cancel()

	name, db, err := server.NewIsolatedDatabase(
		ctx,
	)

	if err != nil {
		t.Fatalf(
			"provision isolated MySQL database: %v",
			err,
		)
	}

	// Register cleanup before applying migrations.
	// This guarantees cleanup even when a migration
	// fails and t.Fatalf terminates the test.
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf(
				"close isolated MySQL database %s: %v",
				name,
				err,
			)
		}

		cleanupCtx, cancelCleanup :=
			context.WithTimeout(
				context.Background(),
				testDatabaseCleanupTimeout,
			)
		defer cancelCleanup()

		if err := server.DropDatabase(
			cleanupCtx,
			name,
		); err != nil {
			t.Errorf(
				"drop isolated MySQL database %s: %v",
				name,
				err,
			)
		}
	})

	if err := server.ApplyProjectMigrations(
		ctx,
		name,
	); err != nil {
		t.Fatalf(
			"apply migrations to database %s: %v",
			name,
			err,
		)
	}

	return db
}
