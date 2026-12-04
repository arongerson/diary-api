package testutil

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"

	mysqlDriver "github.com/go-sql-driver/mysql"
)

var ErrEmptyMigration = errors.New(
	"empty migration file",
)

// openMigrationDatabase creates a dedicated connection
// pool that supports multiple SQL statements.
//
// Ordinary test connection pools are unaffected.
func (s *MySQLServer) openMigrationDatabase(
	ctx context.Context,
	databaseName string,
) (*sql.DB, error) {
	if err := validateTestDatabaseName(
		databaseName,
	); err != nil {
		return nil, err
	}

	config := s.config.Clone()

	config.DBName = databaseName
	config.MultiStatements = true

	connector, err := mysqlDriver.NewConnector(
		config,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"create migration connector: %w",
			err,
		)
	}

	db := sql.OpenDB(connector)

	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	if err := db.PingContext(ctx); err != nil {
		return nil, errors.Join(
			fmt.Errorf(
				"ping migration database: %w",
				err,
			),
			db.Close(),
		)
	}

	return db, nil
}

// ApplyMigrations discovers and executes all upward
// migrations against an isolated test database.
//
// This method is intended for newly created databases.
// It does not maintain migration version history.
func (s *MySQLServer) ApplyMigrations(
	ctx context.Context,
	databaseName string,
	migrationDir string,
) (resultErr error) {
	if err := validateTestDatabaseName(
		databaseName,
	); err != nil {
		return err
	}

	migrations, err := DiscoverUpMigrations(
		migrationDir,
	)

	if err != nil {
		return err
	}

	db, err := s.openMigrationDatabase(
		ctx,
		databaseName,
	)

	if err != nil {
		return err
	}

	defer func() {
		if err := db.Close(); err != nil {
			resultErr = errors.Join(
				resultErr,
				fmt.Errorf(
					"close migration database: %w",
					err,
				),
			)
		}
	}()

	conn, err := db.Conn(ctx)

	if err != nil {
		return fmt.Errorf(
			"acquire migration connection: %w",
			err,
		)
	}

	defer func() {
		if err := conn.Close(); err != nil {
			resultErr = errors.Join(
				resultErr,
				fmt.Errorf(
					"release migration connection: %w",
					err,
				),
			)
		}
	}()

	for _, migration := range migrations {
		if err := ctx.Err(); err != nil {
			return err
		}

		content, err := os.ReadFile(
			migration.Path,
		)

		if err != nil {
			return fmt.Errorf(
				"read migration %s: %w",
				migration.Name,
				err,
			)
		}

		statement := strings.TrimSpace(
			string(content),
		)

		if statement == "" {
			return fmt.Errorf(
				"%w: %s",
				ErrEmptyMigration,
				migration.Name,
			)
		}

		if _, err := conn.ExecContext(
			ctx,
			statement,
		); err != nil {
			return fmt.Errorf(
				"execute migration %s "+
					"(version %d): %w",
				migration.Name,
				migration.Version,
				err,
			)
		}
	}

	return nil
}

// ApplyProjectMigrations locates the project's
// migration directory and applies its migrations.
func (s *MySQLServer) ApplyProjectMigrations(
	ctx context.Context,
	databaseName string,
) error {
	migrationDir, err :=
		ResolveMigrationDirectory()

	if err != nil {
		return err
	}

	return s.ApplyMigrations(
		ctx,
		databaseName,
		migrationDir,
	)
}
