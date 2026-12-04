//go:build integration

package integration

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"diary-api/tests/testutil"
)

func TestMySQLInfrastructureIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(
		context.Background(),
		2*time.Minute,
	)
	defer cancel()

	first := testutil.NewMySQL(t)
	second := testutil.NewMySQL(t)

	firstName := infrastructureDatabaseName(
		t, ctx, first,
	)

	secondName := infrastructureDatabaseName(
		t, ctx, second,
	)

	t.Run("unique_database_names", func(t *testing.T) {
		if firstName == secondName {
			t.Fatalf(
				"expected unique database names, got %q",
				firstName,
			)
		}
	})

	t.Run("same_mysql_server", func(t *testing.T) {
		firstUUID := infrastructureServerUUID(
			t, ctx, first,
		)

		secondUUID := infrastructureServerUUID(
			t, ctx, second,
		)

		if firstUUID == "" {
			t.Fatal("expected nonempty server UUID")
		}

		if firstUUID != secondUUID {
			t.Fatalf(
				"expected same MySQL server, got %q and %q",
				firstUUID,
				secondUUID,
			)
		}
	})

	t.Run("complete_application_schema", func(t *testing.T) {
		tables := []string{
			"users",
			"auth_sessions",
			"verification_codes",
			"user_two_factor",
			"recovery_codes",
			"diaries",
			"diary_entries",
			"diary_access",
			"entry_attachments",
		}

		for _, db := range []*sql.DB{
			first,
			second,
		} {
			for _, table := range tables {
				var count int

				err := db.QueryRowContext(
					ctx,
					`SELECT COUNT(*)
					 FROM information_schema.tables
					 WHERE table_schema = DATABASE()
					   AND table_name = ?`,
					table,
				).Scan(&count)

				if err != nil {
					t.Fatal(err)
				}

				if count != 1 {
					t.Errorf(
						"missing application table %q",
						table,
					)
				}
			}
		}
	})

	t.Run("application_data_isolation", func(t *testing.T) {
		_, err := first.ExecContext(
			ctx,
			`INSERT INTO users (
				username,
				email,
				password_hash
			) VALUES (?, ?, ?)`,
			"infrastructureuser",
			"infrastructure@example.com",
			"placeholder-password-hash",
		)

		if err != nil {
			t.Fatal(err)
		}

		var count int

		err = second.QueryRowContext(
			ctx,
			"SELECT COUNT(*) FROM users",
		).Scan(&count)

		if err != nil {
			t.Fatal(err)
		}

		if count != 0 {
			t.Errorf(
				"expected empty second database, got %d users",
				count,
			)
		}
	})

	t.Run("independent_unique_constraints", func(t *testing.T) {
		// The first database already contains this
		// username and email.
		//
		// Inserting the same values into the second
		// database must succeed.
		_, err := second.ExecContext(
			ctx,
			`INSERT INTO users (
				username,
				email,
				password_hash
			) VALUES (?, ?, ?)`,
			"infrastructureuser",
			"infrastructure@example.com",
			"placeholder-password-hash",
		)

		if err != nil {
			t.Fatal(err)
		}
	})

	t.Run("independent_connection_pools", func(t *testing.T) {
		if first == second {
			t.Fatal(
				"expected independent connection pools",
			)
		}

		first.SetMaxOpenConns(1)
		second.SetMaxOpenConns(5)

		if first.Stats().MaxOpenConnections != 1 {
			t.Error("unexpected first pool limit")
		}

		if second.Stats().MaxOpenConnections != 5 {
			t.Error("unexpected second pool limit")
		}
	})

	t.Run("nested_test_database_cleanup", func(t *testing.T) {
		var temporaryName string

		t.Run("create_temporary_database", func(t *testing.T) {
			temporary := testutil.NewMySQL(t)

			temporaryName = infrastructureDatabaseName(
				t, ctx, temporary,
			)

			if temporaryName == firstName ||
				temporaryName == secondName {
				t.Fatal(
					"temporary database name collision",
				)
			}

			if err := temporary.PingContext(ctx); err != nil {
				t.Fatal(err)
			}
		})

		// The nested test's cleanup has now run.
		var count int

		err := first.QueryRowContext(
			ctx,
			`SELECT COUNT(*)
			 FROM information_schema.schemata
			 WHERE schema_name = ?`,
			temporaryName,
		).Scan(&count)

		if err != nil {
			t.Fatal(err)
		}

		if count != 0 {
			t.Errorf(
				"temporary database is still visible: %s",
				temporaryName,
			)
		}

		if err := first.PingContext(ctx); err != nil {
			t.Fatal(err)
		}

		if err := second.PingContext(ctx); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("closing_one_pool_preserves_other_pool", func(t *testing.T) {
		if err := first.Close(); err != nil {
			t.Fatal(err)
		}

		if err := second.PingContext(ctx); err != nil {
			t.Fatalf(
				"second pool became unavailable: %v",
				err,
			)
		}
	})

	t.Run("server_available_after_pool_close", func(t *testing.T) {
		third := testutil.NewMySQL(t)

		thirdUUID := infrastructureServerUUID(
			t, ctx, third,
		)

		secondUUID := infrastructureServerUUID(
			t, ctx, second,
		)

		if thirdUUID != secondUUID {
			t.Fatal(
				"unexpected replacement MySQL server",
			)
		}

		var count int

		err := third.QueryRowContext(
			ctx,
			"SELECT COUNT(*) FROM users",
		).Scan(&count)

		if err != nil {
			t.Fatal(err)
		}

		if count != 0 {
			t.Errorf(
				"expected fresh database, got %d users",
				count,
			)
		}
	})
}

// This separate top-level test verifies that the
// shared server remains available after another
// top-level test has completed its cleanup.
func TestMySQLInfrastructureReuseIntegration(t *testing.T) {
	db := testutil.NewMySQL(t)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		30*time.Second,
	)
	defer cancel()

	var count int

	err := db.QueryRowContext(
		ctx,
		"SELECT COUNT(*) FROM users",
	).Scan(&count)

	if err != nil {
		t.Fatal(err)
	}

	if count != 0 {
		t.Errorf(
			"expected fresh database, got %d users",
			count,
		)
	}

	if infrastructureServerUUID(t, ctx, db) == "" {
		t.Error("expected nonempty server UUID")
	}
}

func infrastructureDatabaseName(
	t *testing.T,
	ctx context.Context,
	db *sql.DB,
) string {
	t.Helper()

	var name string

	err := db.QueryRowContext(
		ctx,
		"SELECT DATABASE()",
	).Scan(&name)

	if err != nil {
		t.Fatal(err)
	}

	return name
}

func infrastructureServerUUID(
	t *testing.T,
	ctx context.Context,
	db *sql.DB,
) string {
	t.Helper()

	var uuid string

	err := db.QueryRowContext(
		ctx,
		"SELECT @@server_uuid",
	).Scan(&uuid)

	if err != nil {
		t.Fatal(err)
	}

	return uuid
}
