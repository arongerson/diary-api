//go:build integration

package testutil

import (
	"context"
	"database/sql"
	"testing"
	"time"
)

func TestMySQLDatabaseProvisioning(t *testing.T) {
	ctx, cancel := context.WithTimeout(
		context.Background(),
		3*time.Minute,
	)
	defer cancel()

	server, err := StartMySQLServer(ctx)

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := server.Close(); err != nil {
			t.Errorf("close server: %v", err)
		}
	})

	t.Run("create_and_connect", func(t *testing.T) {
		name, db := provisionTestDatabase(
			t, ctx, server,
		)

		var actualName string

		err := db.QueryRowContext(
			ctx,
			"SELECT DATABASE()",
		).Scan(&actualName)

		if err != nil {
			t.Fatal(err)
		}

		if actualName != name {
			t.Errorf(
				"expected %q, got %q",
				name,
				actualName,
			)
		}
	})

	t.Run("database_initially_empty", func(t *testing.T) {
		_, db := provisionTestDatabase(
			t, ctx, server,
		)

		var count int

		err := db.QueryRowContext(
			ctx,
			`SELECT COUNT(*)
			 FROM information_schema.tables
			 WHERE table_schema = DATABASE()`,
		).Scan(&count)

		if err != nil {
			t.Fatal(err)
		}

		if count != 0 {
			t.Errorf(
				"expected empty database, got %d tables",
				count,
			)
		}
	})

	t.Run("correct_charset_and_collation", func(t *testing.T) {
		name, db := provisionTestDatabase(
			t, ctx, server,
		)

		var charset string
		var collation string

		err := db.QueryRowContext(
			ctx,
			`SELECT
				DEFAULT_CHARACTER_SET_NAME,
				DEFAULT_COLLATION_NAME
			 FROM information_schema.schemata
			 WHERE schema_name = ?`,
			name,
		).Scan(&charset, &collation)

		if err != nil {
			t.Fatal(err)
		}

		if charset != "utf8mb4" {
			t.Errorf(
				"unexpected charset: %q",
				charset,
			)
		}

		if collation != "utf8mb4_0900_ai_ci" {
			t.Errorf(
				"unexpected collation: %q",
				collation,
			)
		}
	})

	t.Run("ordinary_user_can_create_tables", func(t *testing.T) {
		_, db := provisionTestDatabase(
			t, ctx, server,
		)

		createProvisioningTestTable(
			t, ctx, db,
		)

		_, err := db.ExecContext(
			ctx,
			"INSERT INTO test_items (name) VALUES (?)",
			"test value",
		)

		if err != nil {
			t.Fatal(err)
		}

		var value string

		err = db.QueryRowContext(
			ctx,
			"SELECT name FROM test_items",
		).Scan(&value)

		if err != nil {
			t.Fatal(err)
		}

		if value != "test value" {
			t.Errorf(
				"unexpected value: %q",
				value,
			)
		}
	})

	t.Run("independent_database_names", func(t *testing.T) {
		firstName, _ := provisionTestDatabase(
			t, ctx, server,
		)

		secondName, _ := provisionTestDatabase(
			t, ctx, server,
		)

		if firstName == secondName {
			t.Fatal("database names must be unique")
		}
	})

	t.Run("table_isolation", func(t *testing.T) {
		_, first := provisionTestDatabase(
			t, ctx, server,
		)

		_, second := provisionTestDatabase(
			t, ctx, server,
		)

		createProvisioningTestTable(
			t, ctx, first,
		)

		var count int

		err := second.QueryRowContext(
			ctx,
			`SELECT COUNT(*)
			 FROM information_schema.tables
			 WHERE table_schema = DATABASE()
			   AND table_name = 'test_items'`,
		).Scan(&count)

		if err != nil {
			t.Fatal(err)
		}

		if count != 0 {
			t.Error(
				"table leaked into another database",
			)
		}
	})

	t.Run("row_isolation", func(t *testing.T) {
		_, first := provisionTestDatabase(
			t, ctx, server,
		)

		_, second := provisionTestDatabase(
			t, ctx, server,
		)

		createProvisioningTestTable(
			t, ctx, first,
		)

		createProvisioningTestTable(
			t, ctx, second,
		)

		_, err := first.ExecContext(
			ctx,
			"INSERT INTO test_items (name) VALUES (?)",
			"first database",
		)

		if err != nil {
			t.Fatal(err)
		}

		var count int

		err = second.QueryRowContext(
			ctx,
			"SELECT COUNT(*) FROM test_items",
		).Scan(&count)

		if err != nil {
			t.Fatal(err)
		}

		if count != 0 {
			t.Error(
				"rows leaked into another database",
			)
		}
	})

	t.Run("independent_auto_increment", func(t *testing.T) {
		_, first := provisionTestDatabase(
			t, ctx, server,
		)

		_, second := provisionTestDatabase(
			t, ctx, server,
		)

		for _, db := range []*sql.DB{
			first, second,
		} {
			createProvisioningTestTable(
				t, ctx, db,
			)

			result, err := db.ExecContext(
				ctx,
				"INSERT INTO test_items (name) VALUES (?)",
				"first item",
			)

			if err != nil {
				t.Fatal(err)
			}

			id, err := result.LastInsertId()

			if err != nil {
				t.Fatal(err)
			}

			if id != 1 {
				t.Errorf(
					"expected first ID to be 1, got %d",
					id,
				)
			}
		}
	})

	t.Run("independent_connection_pools", func(t *testing.T) {
		_, first := provisionTestDatabase(
			t, ctx, server,
		)

		_, second := provisionTestDatabase(
			t, ctx, server,
		)

		first.SetMaxOpenConns(1)
		second.SetMaxOpenConns(5)

		if first.Stats().MaxOpenConnections != 1 {
			t.Error("unexpected first pool limit")
		}

		if second.Stats().MaxOpenConnections != 5 {
			t.Error("unexpected second pool limit")
		}

		if err := first.Close(); err != nil {
			t.Fatal(err)
		}

		if err := second.PingContext(ctx); err != nil {
			t.Fatalf(
				"second database unavailable: %v",
				err,
			)
		}
	})

	t.Run("reject_unsafe_database_deletion", func(t *testing.T) {
		names := []string{
			"",
			"diary_db",
			"diary_test",
			"mysql",
			"information_schema",
			"performance_schema",
			"production",
		}

		for _, name := range names {
			if err := server.DropDatabase(
				ctx,
				name,
			); err == nil {
				t.Errorf(
					"expected rejection of %q",
					name,
				)
			}
		}

		db, err := server.OpenDatabase(
			ctx,
			testMySQLDatabase,
		)

		if err != nil {
			t.Fatalf(
				"original database unavailable: %v",
				err,
			)
		}

		defer db.Close()
	})

	t.Run("database_cleanup", func(t *testing.T) {
		name, db, err := server.NewIsolatedDatabase(
			ctx,
		)

		if err != nil {
			t.Fatal(err)
		}

		dropped := false

		t.Cleanup(func() {
			_ = db.Close()

			if dropped {
				return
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
					"cleanup database: %v",
					err,
				)
			}
		})

		createProvisioningTestTable(
			t, ctx, db,
		)

		if err := db.Close(); err != nil {
			t.Fatal(err)
		}

		if err := server.DropDatabase(
			ctx,
			name,
		); err != nil {
			t.Fatal(err)
		}

		dropped = true

		// Verify that the database is actually absent,
		// not merely inaccessible to the test account.
		err = server.executeAdminSQL(
			ctx,
			"USE `"+name+"`",
		)

		if err == nil {
			t.Fatal(
				"dropped database still exists",
			)
		}

		reopened, err := server.OpenDatabase(
			ctx,
			name,
		)

		if reopened != nil {
			reopened.Close()
			t.Error("expected nil connection pool")
		}

		if err == nil {
			t.Error(
				"expected connection failure",
			)
		}
	})

	t.Run("dropping_one_database_preserves_another", func(t *testing.T) {
		_, second := provisionTestDatabase(
			t, ctx, server,
		)

		createProvisioningTestTable(
			t, ctx, second,
		)

		_, err := second.ExecContext(
			ctx,
			"INSERT INTO test_items (name) VALUES (?)",
			"preserved value",
		)

		if err != nil {
			t.Fatal(err)
		}

		// The nested test's cleanup runs before
		// t.Run returns to this parent test.
		t.Run("temporary_database", func(t *testing.T) {
			_, first := provisionTestDatabase(
				t, ctx, server,
			)

			createProvisioningTestTable(
				t, ctx, first,
			)
		})

		var value string

		err = second.QueryRowContext(
			ctx,
			"SELECT name FROM test_items",
		).Scan(&value)

		if err != nil {
			t.Fatal(err)
		}

		if value != "preserved value" {
			t.Errorf(
				"unexpected value: %q",
				value,
			)
		}
	})

	t.Run("recovery_after_provisioning_failure", func(t *testing.T) {
		cancelledCtx, cancelCreate :=
			context.WithCancel(ctx)

		cancelCreate()

		name, db, err := server.NewIsolatedDatabase(
			cancelledCtx,
		)

		if err == nil {
			t.Error("expected provisioning failure")
		}

		if name != "" {
			t.Errorf(
				"unexpected database name: %q",
				name,
			)
		}

		if db != nil {
			db.Close()
			t.Error("expected nil database")
		}

		_, recovered := provisionTestDatabase(
			t, ctx, server,
		)

		if err := recovered.PingContext(ctx); err != nil {
			t.Fatal(err)
		}
	})
}

func provisionTestDatabase(
	t *testing.T,
	ctx context.Context,
	server *MySQLServer,
) (string, *sql.DB) {
	t.Helper()

	name, db, err := server.NewIsolatedDatabase(
		ctx,
	)

	if err != nil {
		t.Fatalf(
			"provision isolated database: %v",
			err,
		)
	}

	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf(
				"close isolated database: %v",
				err,
			)
		}

		cleanupCtx, cancel :=
			context.WithTimeout(
				context.Background(),
				testDatabaseCleanupTimeout,
			)
		defer cancel()

		if err := server.DropDatabase(
			cleanupCtx,
			name,
		); err != nil {
			t.Errorf(
				"drop isolated database: %v",
				err,
			)
		}
	})

	return name, db
}

func createProvisioningTestTable(
	t *testing.T,
	ctx context.Context,
	db *sql.DB,
) {
	t.Helper()

	_, err := db.ExecContext(
		ctx,
		`CREATE TABLE test_items (
			id BIGINT AUTO_INCREMENT PRIMARY KEY,
			name VARCHAR(100) NOT NULL
		)`,
	)

	if err != nil {
		t.Fatalf(
			"create provisioning test table: %v",
			err,
		)
	}
}
