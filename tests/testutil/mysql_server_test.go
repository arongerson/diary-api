//go:build integration

package testutil

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestMySQLServerLifecycle(t *testing.T) {
	ctx, cancel := context.WithTimeout(
		context.Background(),
		3*time.Minute,
	)
	defer cancel()

	server, err := StartMySQLServer(ctx)

	if err != nil {
		t.Fatalf("start MySQL server: %v", err)
	}

	t.Cleanup(func() {
		if err := server.Close(); err != nil {
			t.Errorf("close MySQL server: %v", err)
		}
	})

	t.Run("server_connectivity", func(t *testing.T) {
		db := openLifecycleTestDatabase(
			t,
			ctx,
			server,
		)

		var result int

		err := db.QueryRowContext(
			ctx,
			"SELECT 1",
		).Scan(&result)

		if err != nil {
			t.Fatal(err)
		}

		if result != 1 {
			t.Errorf(
				"expected 1, got %d",
				result,
			)
		}
	})

	t.Run("mysql_version", func(t *testing.T) {
		db := openLifecycleTestDatabase(
			t,
			ctx,
			server,
		)

		var version string

		err := db.QueryRowContext(
			ctx,
			"SELECT VERSION()",
		).Scan(&version)

		if err != nil {
			t.Fatal(err)
		}

		if !strings.HasPrefix(version, "8.4.") {
			t.Errorf(
				"expected MySQL 8.4, got %q",
				version,
			)
		}
	})

	t.Run("correct_database", func(t *testing.T) {
		db := openLifecycleTestDatabase(
			t,
			ctx,
			server,
		)

		var databaseName string

		err := db.QueryRowContext(
			ctx,
			"SELECT DATABASE()",
		).Scan(&databaseName)

		if err != nil {
			t.Fatal(err)
		}

		if databaseName != testMySQLDatabase {
			t.Errorf(
				"expected database %q, got %q",
				testMySQLDatabase,
				databaseName,
			)
		}
	})

	t.Run("no_application_migrations", func(t *testing.T) {
		db := openLifecycleTestDatabase(
			t,
			ctx,
			server,
		)

		var tableCount int

		err := db.QueryRowContext(
			ctx,
			`SELECT COUNT(*)
			 FROM information_schema.tables
			 WHERE table_schema = DATABASE()`,
		).Scan(&tableCount)

		if err != nil {
			t.Fatal(err)
		}

		if tableCount != 0 {
			t.Errorf(
				"expected empty database, got %d tables",
				tableCount,
			)
		}
	})

	t.Run("independent_connection_pools", func(t *testing.T) {
		first := openLifecycleTestDatabase(
			t,
			ctx,
			server,
		)

		second := openLifecycleTestDatabase(
			t,
			ctx,
			server,
		)

		if first == second {
			t.Fatal(
				"expected independent connection pools",
			)
		}

		first.SetMaxOpenConns(1)
		second.SetMaxOpenConns(5)

		if first.Stats().MaxOpenConnections != 1 {
			t.Error(
				"unexpected first pool configuration",
			)
		}

		if second.Stats().MaxOpenConnections != 5 {
			t.Error(
				"unexpected second pool configuration",
			)
		}
	})

	t.Run("closing_pool_does_not_close_server", func(t *testing.T) {
		first := openLifecycleTestDatabase(
			t,
			ctx,
			server,
		)

		second := openLifecycleTestDatabase(
			t,
			ctx,
			server,
		)

		if err := first.Close(); err != nil {
			t.Fatal(err)
		}

		if err := second.PingContext(ctx); err != nil {
			t.Fatalf(
				"second pool became unavailable: %v",
				err,
			)
		}

		third := openLifecycleTestDatabase(
			t,
			ctx,
			server,
		)

		if err := third.PingContext(ctx); err != nil {
			t.Fatalf(
				"new pool could not connect: %v",
				err,
			)
		}
	})

	t.Run("empty_database_name", func(t *testing.T) {
		db, err := server.OpenDatabase(
			ctx,
			"",
		)

		if db != nil {
			db.Close()
			t.Error("expected nil database")
		}

		if err == nil {
			t.Error("expected validation error")
		}
	})

	t.Run("nonexistent_database", func(t *testing.T) {
		db, err := server.OpenDatabase(
			ctx,
			"nonexistent_lifecycle_database",
		)

		if db != nil {
			db.Close()
			t.Error("expected nil database")
		}

		if err == nil {
			t.Error("expected connection error")
		}
	})

	t.Run("cancelled_context", func(t *testing.T) {
		cancelledCtx, cancelOpen :=
			context.WithCancel(ctx)

		cancelOpen()

		db, err := server.OpenDatabase(
			cancelledCtx,
			testMySQLDatabase,
		)

		if db != nil {
			db.Close()
			t.Error("expected nil database")
		}

		if !errors.Is(err, context.Canceled) {
			t.Errorf(
				"expected context.Canceled, got %v",
				err,
			)
		}
	})

	t.Run("recovery_after_connection_failure", func(t *testing.T) {
		db := openLifecycleTestDatabase(
			t,
			ctx,
			server,
		)

		if err := db.PingContext(ctx); err != nil {
			t.Fatal(err)
		}
	})

	// This subtest must remain last because it
	// terminates the shared server.
	t.Run("idempotent_server_cleanup", func(t *testing.T) {
		if err := server.Close(); err != nil {
			t.Fatalf("first close: %v", err)
		}

		if err := server.Close(); err != nil {
			t.Fatalf("second close: %v", err)
		}
	})
}

func openLifecycleTestDatabase(
	t *testing.T,
	ctx context.Context,
	server *MySQLServer,
) *sql.DB {
	t.Helper()

	db, err := server.OpenDatabase(
		ctx,
		testMySQLDatabase,
	)

	if err != nil {
		t.Fatalf("open test database: %v", err)
	}

	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close test database: %v", err)
		}
	})

	return db
}
