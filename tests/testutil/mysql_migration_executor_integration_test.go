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

func TestMySQLMigrationExecution(t *testing.T) {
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

	t.Run("single_migration", func(t *testing.T) {
		name, db := provisionTestDatabase(
			t, ctx, server,
		)

		dir := t.TempDir()

		writeMigrationTestFile(
			t, dir,
			"1_create_items.up.sql",
			`CREATE TABLE items (
				id BIGINT PRIMARY KEY
			);`,
		)

		if err := server.ApplyMigrations(
			ctx, name, dir,
		); err != nil {
			t.Fatal(err)
		}

		assertMigrationTableExists(
			t, ctx, db, "items", true,
		)
	})

	t.Run("multiple_statements", func(t *testing.T) {
		name, db := provisionTestDatabase(
			t, ctx, server,
		)

		dir := t.TempDir()

		writeMigrationTestFile(
			t, dir,
			"1_create_tables.up.sql",
			`
			CREATE TABLE items (
				id BIGINT PRIMARY KEY,
				name VARCHAR(100)
			);

			CREATE TABLE categories (
				id BIGINT PRIMARY KEY
			);

			INSERT INTO items (id, name)
			VALUES (1, 'example; value');
			`,
		)

		if err := server.ApplyMigrations(
			ctx, name, dir,
		); err != nil {
			t.Fatal(err)
		}

		assertMigrationTableExists(
			t, ctx, db, "items", true,
		)

		assertMigrationTableExists(
			t, ctx, db, "categories", true,
		)

		var value string

		err := db.QueryRowContext(
			ctx,
			"SELECT name FROM items WHERE id = 1",
		).Scan(&value)

		if err != nil {
			t.Fatal(err)
		}

		if value != "example; value" {
			t.Errorf(
				"unexpected value: %q",
				value,
			)
		}
	})

	t.Run("numerical_execution_order", func(t *testing.T) {
		name, db := provisionTestDatabase(
			t, ctx, server,
		)

		dir := t.TempDir()

		writeMigrationTestFile(
			t, dir,
			"10_insert_item.up.sql",
			`INSERT INTO items (id, name)
			 VALUES (1, 'ordered');`,
		)

		writeMigrationTestFile(
			t, dir,
			"2_add_name.up.sql",
			`ALTER TABLE items
			 ADD COLUMN name VARCHAR(100);`,
		)

		writeMigrationTestFile(
			t, dir,
			"1_create_items.up.sql",
			`CREATE TABLE items (
				id BIGINT PRIMARY KEY
			);`,
		)

		if err := server.ApplyMigrations(
			ctx, name, dir,
		); err != nil {
			t.Fatal(err)
		}

		var value string

		err := db.QueryRowContext(
			ctx,
			"SELECT name FROM items WHERE id = 1",
		).Scan(&value)

		if err != nil {
			t.Fatal(err)
		}

		if value != "ordered" {
			t.Errorf(
				"unexpected value: %q",
				value,
			)
		}
	})

	t.Run("down_migrations_not_executed", func(t *testing.T) {
		name, db := provisionTestDatabase(
			t, ctx, server,
		)

		dir := t.TempDir()

		writeMigrationTestFile(
			t, dir,
			"1_items.up.sql",
			`CREATE TABLE items (
				id BIGINT PRIMARY KEY
			);`,
		)

		writeMigrationTestFile(
			t, dir,
			"1_items.down.sql",
			"DROP TABLE items;",
		)

		if err := server.ApplyMigrations(
			ctx, name, dir,
		); err != nil {
			t.Fatal(err)
		}

		assertMigrationTableExists(
			t, ctx, db, "items", true,
		)
	})

	t.Run("session_settings_preserved", func(t *testing.T) {
		name, db := provisionTestDatabase(
			t, ctx, server,
		)

		dir := t.TempDir()

		writeMigrationTestFile(
			t, dir,
			"1_set_variable.up.sql",
			"SET @migration_value = 42;",
		)

		writeMigrationTestFile(
			t, dir,
			"2_use_variable.up.sql",
			`
			CREATE TABLE items (
				value INT NOT NULL
			);

			INSERT INTO items (value)
			VALUES (@migration_value);
			`,
		)

		if err := server.ApplyMigrations(
			ctx, name, dir,
		); err != nil {
			t.Fatal(err)
		}

		var value int

		err := db.QueryRowContext(
			ctx,
			"SELECT value FROM items",
		).Scan(&value)

		if err != nil {
			t.Fatal(err)
		}

		if value != 42 {
			t.Errorf(
				"expected 42, got %d",
				value,
			)
		}
	})

	t.Run("empty_migration_rejected", func(t *testing.T) {
		name, _ := provisionTestDatabase(
			t, ctx, server,
		)

		dir := t.TempDir()

		writeMigrationTestFile(
			t, dir,
			"1_empty.up.sql",
			" \n\t ",
		)

		err := server.ApplyMigrations(
			ctx, name, dir,
		)

		if !errors.Is(err, ErrEmptyMigration) {
			t.Errorf(
				"expected ErrEmptyMigration, got %v",
				err,
			)
		}
	})

	t.Run("invalid_sql_reports_filename", func(t *testing.T) {
		name, _ := provisionTestDatabase(
			t, ctx, server,
		)

		dir := t.TempDir()

		writeMigrationTestFile(
			t, dir,
			"1_invalid.up.sql",
			"THIS IS NOT VALID SQL;",
		)

		err := server.ApplyMigrations(
			ctx, name, dir,
		)

		if err == nil {
			t.Fatal("expected migration failure")
		}

		if !strings.Contains(
			err.Error(),
			"1_invalid.up.sql",
		) {
			t.Errorf(
				"error does not identify migration: %v",
				err,
			)
		}
	})

	t.Run("stop_after_failed_migration", func(t *testing.T) {
		name, db := provisionTestDatabase(
			t, ctx, server,
		)

		dir := t.TempDir()

		writeMigrationTestFile(
			t, dir,
			"1_first.up.sql",
			`CREATE TABLE first_table (
				id BIGINT PRIMARY KEY
			);`,
		)

		writeMigrationTestFile(
			t, dir,
			"2_invalid.up.sql",
			"INVALID SQL;",
		)

		writeMigrationTestFile(
			t, dir,
			"3_last.up.sql",
			`CREATE TABLE last_table (
				id BIGINT PRIMARY KEY
			);`,
		)

		err := server.ApplyMigrations(
			ctx, name, dir,
		)

		if err == nil {
			t.Fatal("expected migration failure")
		}

		assertMigrationTableExists(
			t, ctx, db, "first_table", true,
		)

		assertMigrationTableExists(
			t, ctx, db, "last_table", false,
		)
	})

	t.Run("failure_inside_multi_statement_file", func(t *testing.T) {
		name, db := provisionTestDatabase(
			t, ctx, server,
		)

		dir := t.TempDir()

		writeMigrationTestFile(
			t, dir,
			"1_partial.up.sql",
			`
			CREATE TABLE first_table (
				id BIGINT PRIMARY KEY
			);

			INVALID SQL;

			CREATE TABLE last_table (
				id BIGINT PRIMARY KEY
			);
			`,
		)

		err := server.ApplyMigrations(
			ctx, name, dir,
		)

		if err == nil {
			t.Fatal("expected migration failure")
		}

		assertMigrationTableExists(
			t, ctx, db, "first_table", true,
		)

		assertMigrationTableExists(
			t, ctx, db, "last_table", false,
		)
	})

	t.Run("cancelled_context", func(t *testing.T) {
		name, db := provisionTestDatabase(
			t, ctx, server,
		)

		dir := t.TempDir()

		writeMigrationTestFile(
			t, dir,
			"1_items.up.sql",
			`CREATE TABLE items (
				id BIGINT PRIMARY KEY
			);`,
		)

		cancelledCtx, cancelMigration :=
			context.WithCancel(ctx)

		cancelMigration()

		err := server.ApplyMigrations(
			cancelledCtx,
			name,
			dir,
		)

		if !errors.Is(err, context.Canceled) {
			t.Errorf(
				"expected context.Canceled, got %v",
				err,
			)
		}

		assertMigrationTableExists(
			t, ctx, db, "items", false,
		)
	})

	t.Run("reject_unsafe_database_name", func(t *testing.T) {
		dir := t.TempDir()

		writeMigrationTestFile(
			t, dir,
			"1_items.up.sql",
			`CREATE TABLE items (
				id BIGINT PRIMARY KEY
			);`,
		)

		err := server.ApplyMigrations(
			ctx,
			testMySQLDatabase,
			dir,
		)

		if err == nil {
			t.Fatal(
				"expected unsafe database name rejection",
			)
		}

		db := openLifecycleTestDatabase(
			t, ctx, server,
		)

		assertMigrationTableExists(
			t, ctx, db, "items", false,
		)
	})

	t.Run("ordinary_pool_disallows_multiple_statements", func(t *testing.T) {
		name, db := provisionTestDatabase(
			t, ctx, server,
		)

		dir := t.TempDir()

		writeMigrationTestFile(
			t, dir,
			"1_items.up.sql",
			`CREATE TABLE items (
				id BIGINT PRIMARY KEY
			);`,
		)

		if err := server.ApplyMigrations(
			ctx, name, dir,
		); err != nil {
			t.Fatal(err)
		}

		_, err := db.ExecContext(
			ctx,
			"SELECT 1; SELECT 2;",
		)

		if err == nil {
			t.Error(
				"ordinary pool accepted multiple statements",
			)
		}

		if err := db.PingContext(ctx); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("project_migrations", func(t *testing.T) {
		name, db := provisionTestDatabase(
			t, ctx, server,
		)

		if err := server.ApplyProjectMigrations(
			ctx, name,
		); err != nil {
			t.Fatal(err)
		}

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

		for _, table := range tables {
			assertMigrationTableExists(
				t, ctx, db, table, true,
			)
		}
	})

	t.Run("project_schema_isolation", func(t *testing.T) {
		firstName, first := provisionTestDatabase(
			t, ctx, server,
		)

		secondName, second := provisionTestDatabase(
			t, ctx, server,
		)

		if err := server.ApplyProjectMigrations(
			ctx, firstName,
		); err != nil {
			t.Fatal(err)
		}

		assertMigrationTableExists(
			t, ctx, first, "users", true,
		)

		assertMigrationTableExists(
			t, ctx, second, "users", false,
		)

		if err := server.ApplyProjectMigrations(
			ctx, secondName,
		); err != nil {
			t.Fatal(err)
		}

		assertMigrationTableExists(
			t, ctx, second, "users", true,
		)

		_, err := first.ExecContext(
			ctx,
			`INSERT INTO users (
				username,
				email,
				password_hash
			) VALUES (?, ?, ?)`,
			"migrationuser",
			"migration@example.com",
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
			t.Error(
				"application data leaked between databases",
			)
		}
	})
}

func assertMigrationTableExists(
	t *testing.T,
	ctx context.Context,
	db *sql.DB,
	table string,
	wantExists bool,
) {
	t.Helper()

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

	exists := count > 0

	if exists != wantExists {
		t.Errorf(
			"table %q: expected exists=%t, got %t",
			table,
			wantExists,
			exists,
		)
	}
}
