package testutil

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"

	mysqlDriver "github.com/go-sql-driver/mysql"

	"github.com/testcontainers/testcontainers-go"
	mysqlContainer "github.com/testcontainers/testcontainers-go/modules/mysql"
)

const (
	testMySQLImage    = "mysql:8.4"
	testMySQLDatabase = "diary_test"
	testMySQLUsername = "testuser"
	testMySQLPassword = "testpassword"
)

// MySQLServer represents a disposable MySQL server
// used exclusively by integration tests.
//
// The server owns the container lifecycle but does not
// own the connection pools returned by OpenDatabase.
type MySQLServer struct {
	container *mysqlContainer.MySQLContainer
	config    *mysqlDriver.Config

	closeOnce sync.Once
	closeErr  error
}

// StartMySQLServer starts a disposable MySQL container.
//
// Database migrations are intentionally not executed
// here. Each isolated test database will receive its
// own migrations.
func StartMySQLServer(
	ctx context.Context,
) (*MySQLServer, error) {

	container, err := mysqlContainer.Run(
		ctx,
		testMySQLImage,

		mysqlContainer.WithDatabase(
			testMySQLDatabase,
		),

		mysqlContainer.WithUsername(
			testMySQLUsername,
		),

		mysqlContainer.WithPassword(
			testMySQLPassword,
		),
	)

	if err != nil {
		startErr := fmt.Errorf(
			"start shared MySQL container: %w",
			err,
		)

		if container != nil {
			cleanupErr :=
				testcontainers.TerminateContainer(
					container,
				)

			if cleanupErr != nil {
				return nil, errors.Join(
					startErr,
					fmt.Errorf(
						"clean up failed MySQL container: %w",
						cleanupErr,
					),
				)
			}
		}

		return nil, startErr
	}

	server := &MySQLServer{
		container: container,
	}

	dsn, err := container.ConnectionString(
		ctx,
		"parseTime=true",
		"loc=UTC",
	)

	if err != nil {
		return nil, errors.Join(
			fmt.Errorf(
				"get shared MySQL connection string: %w",
				err,
			),
			server.Close(),
		)
	}

	config, err := mysqlDriver.ParseDSN(dsn)

	if err != nil {
		return nil, errors.Join(
			fmt.Errorf(
				"parse shared MySQL connection string: %w",
				err,
			),
			server.Close(),
		)
	}

	server.config = config

	db, err := server.OpenDatabase(
		ctx,
		testMySQLDatabase,
	)

	if err != nil {
		return nil, errors.Join(
			fmt.Errorf(
				"verify shared MySQL connectivity: %w",
				err,
			),
			server.Close(),
		)
	}

	if err := db.Close(); err != nil {
		return nil, errors.Join(
			fmt.Errorf(
				"close MySQL verification connection: %w",
				err,
			),
			server.Close(),
		)
	}

	return server, nil
}

// OpenDatabase opens an independent connection pool
// for the specified database.
//
// The caller owns the returned connection pool and
// is responsible for closing it.
//
// This method does not create the database.
func (s *MySQLServer) OpenDatabase(
	ctx context.Context,
	databaseName string,
) (*sql.DB, error) {

	if databaseName == "" {
		return nil, errors.New(
			"database name is required",
		)
	}

	config := s.config.Clone()
	config.DBName = databaseName

	connector, err := mysqlDriver.NewConnector(
		config,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"create MySQL connector: %w",
			err,
		)
	}

	db := sql.OpenDB(connector)

	if err := db.PingContext(ctx); err != nil {
		return nil, errors.Join(
			fmt.Errorf(
				"ping MySQL database: %w",
				err,
			),
			db.Close(),
		)
	}

	return db, nil
}

// Close terminates the MySQL container.
//
// Repeated calls return the result of the first
// termination attempt.
func (s *MySQLServer) Close() error {
	s.closeOnce.Do(func() {
		if s.container == nil {
			return
		}

		if err := testcontainers.TerminateContainer(
			s.container,
		); err != nil {
			s.closeErr = fmt.Errorf(
				"terminate shared MySQL container: %w",
				err,
			)
		}
	})

	return s.closeErr
}
