package testutil

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"
)

const (
	testDatabasePrefix         = "diarytest"
	testDatabaseCleanupTimeout = 30 * time.Second
)

var testDatabaseNamePattern = regexp.MustCompile(
	`^diarytest[0-9a-f]{24}$`,
)

// generateTestDatabaseName creates a unique,
// MySQL-compatible database identifier.
func generateTestDatabaseName() (string, error) {
	var randomBytes [12]byte

	if _, err := rand.Read(randomBytes[:]); err != nil {
		return "", fmt.Errorf(
			"generate test database name: %w",
			err,
		)
	}

	return testDatabasePrefix +
		hex.EncodeToString(randomBytes[:]), nil
}

// validateTestDatabaseName restricts administrative
// operations to databases created by this component.
func validateTestDatabaseName(name string) error {
	if !testDatabaseNamePattern.MatchString(name) {
		return fmt.Errorf(
			"invalid test database name: %q",
			name,
		)
	}

	return nil
}

// executeAdminSQL executes SQL using the root account
// from inside the disposable MySQL container.
//
// The root password is read from the container's
// environment rather than hardcoded in Go.
func (s *MySQLServer) executeAdminSQL(
	ctx context.Context,
	statement string,
) error {
	exitCode, output, err := s.container.Exec(
		ctx,
		[]string{
			"sh",
			"-c",
			`MYSQL_PWD="$MYSQL_ROOT_PASSWORD" exec mysql --protocol=socket --user=root --batch --execute="$1"`,
			"mysql-admin",
			statement,
		},
	)

	if err != nil {
		return fmt.Errorf(
			"execute MySQL administrative command: %w",
			err,
		)
	}

	var message string

	if output != nil {
		data, err := io.ReadAll(output)

		if err != nil {
			return fmt.Errorf(
				"read MySQL administrative output: %w",
				err,
			)
		}

		message = strings.TrimSpace(string(data))
	}

	if exitCode != 0 {
		return fmt.Errorf(
			"MySQL administrative command failed "+
				"with exit code %d: %s",
			exitCode,
			message,
		)
	}

	return nil
}

// CreateDatabase creates an isolated database and
// grants the ordinary test account access to it.
//
// The database is initially empty. Migrations are
// applied by a separate infrastructure component.
func (s *MySQLServer) CreateDatabase(
	ctx context.Context,
) (string, error) {
	name, err := generateTestDatabaseName()

	if err != nil {
		return "", err
	}

	if err := validateTestDatabaseName(name); err != nil {
		return "", err
	}

	createStatement := fmt.Sprintf(
		"CREATE DATABASE `%s` "+
			"CHARACTER SET utf8mb4 "+
			"COLLATE utf8mb4_0900_ai_ci",
		name,
	)

	if err := s.executeAdminSQL(
		ctx,
		createStatement,
	); err != nil {
		return "", fmt.Errorf(
			"create isolated database: %w",
			err,
		)
	}

	grantStatement := fmt.Sprintf(
		"GRANT ALL PRIVILEGES ON `%s`.* "+
			"TO '%s'@'%%'",
		name,
		testMySQLUsername,
	)

	if err := s.executeAdminSQL(
		ctx,
		grantStatement,
	); err != nil {
		cleanupCtx, cancel := context.WithTimeout(
			context.Background(),
			testDatabaseCleanupTimeout,
		)
		defer cancel()

		cleanupErr := s.DropDatabase(
			cleanupCtx,
			name,
		)

		return "", errors.Join(
			fmt.Errorf(
				"grant test database privileges: %w",
				err,
			),
			cleanupErr,
		)
	}

	return name, nil
}

// DropDatabase removes an isolated test database
// and its associated database-level privileges.
//
// The caller must close all connection pools
// associated with the database before calling this.
func (s *MySQLServer) DropDatabase(
	ctx context.Context,
	name string,
) error {
	if err := validateTestDatabaseName(name); err != nil {
		return err
	}

	revokeStatement := fmt.Sprintf(
		"REVOKE ALL PRIVILEGES ON `%s`.* "+
			"FROM '%s'@'%%'",
		name,
		testMySQLUsername,
	)

	revokeErr := s.executeAdminSQL(
		ctx,
		revokeStatement,
	)

	dropStatement := fmt.Sprintf(
		"DROP DATABASE IF EXISTS `%s`",
		name,
	)

	dropErr := s.executeAdminSQL(
		ctx,
		dropStatement,
	)

	if revokeErr != nil {
		revokeErr = fmt.Errorf(
			"revoke test database privileges: %w",
			revokeErr,
		)
	}

	if dropErr != nil {
		dropErr = fmt.Errorf(
			"drop isolated database: %w",
			dropErr,
		)
	}

	return errors.Join(revokeErr, dropErr)
}

// NewIsolatedDatabase provisions an empty database
// and opens an independent connection pool.
//
// The caller owns the returned connection pool
// and database lifecycle.
func (s *MySQLServer) NewIsolatedDatabase(
	ctx context.Context,
) (string, *sql.DB, error) {
	name, err := s.CreateDatabase(ctx)

	if err != nil {
		return "", nil, err
	}

	db, err := s.OpenDatabase(ctx, name)

	if err != nil {
		cleanupCtx, cancel := context.WithTimeout(
			context.Background(),
			testDatabaseCleanupTimeout,
		)
		defer cancel()

		cleanupErr := s.DropDatabase(
			cleanupCtx,
			name,
		)

		return "", nil, errors.Join(
			fmt.Errorf(
				"open isolated database: %w",
				err,
			),
			cleanupErr,
		)
	}

	return name, db, nil
}
