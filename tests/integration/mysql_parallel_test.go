//go:build integration

package integration

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
	"testing"
	"time"

	"diary-api/tests/testutil"
)

const parallelInfrastructureWorkers = 8

type parallelDatabaseResult struct {
	workerID   int
	database   string
	serverUUID string
}

// TestMySQLParallelProvisioningIntegration verifies
// that concurrent tests can initialize independent
// databases using the same MySQL server.
func TestMySQLParallelProvisioningIntegration(t *testing.T) {
	var mu sync.Mutex

	results := make(
		[]parallelDatabaseResult,
		0,
		parallelInfrastructureWorkers,
	)

	// This group ensures that all parallel children
	// finish before the parent validates their results.
	t.Run("workers", func(t *testing.T) {
		for i := 0; i < parallelInfrastructureWorkers; i++ {
			workerID := i + 1

			t.Run(
				fmt.Sprintf("worker_%02d", workerID),
				func(t *testing.T) {
					t.Parallel()

					db := testutil.NewMySQL(t)

					ctx, cancel := context.WithTimeout(
						context.Background(),
						30*time.Second,
					)
					defer cancel()

					databaseName :=
						infrastructureDatabaseName(
							t, ctx, db,
						)

					serverUUID :=
						infrastructureServerUUID(
							t, ctx, db,
						)

					assertParallelApplicationSchema(
						t, ctx, db,
					)

					assertParallelDatabaseEmpty(
						t, ctx, db,
					)

					// Every worker deliberately inserts
					// the same username and email.
					//
					// This must succeed because each
					// worker has its own database.
					result, err := db.ExecContext(
						ctx,
						`INSERT INTO users (
							username,
							email,
							password_hash
						) VALUES (?, ?, ?)`,
						"paralleluser",
						"parallel@example.com",
						fmt.Sprintf(
							"worker-%02d",
							workerID,
						),
					)

					if err != nil {
						t.Fatal(err)
					}

					id, err := result.LastInsertId()

					if err != nil {
						t.Fatal(err)
					}

					if id != 1 {
						t.Fatalf(
							"expected first user ID 1, got %d",
							id,
						)
					}

					assertParallelWorkerData(
						t, ctx, db, workerID,
					)

					mu.Lock()

					results = append(
						results,
						parallelDatabaseResult{
							workerID:   workerID,
							database:   databaseName,
							serverUUID: serverUUID,
						},
					)

					mu.Unlock()
				},
			)
		}
	})

	// All workers and their cleanup functions have
	// completed by the time execution reaches here.
	if len(results) != parallelInfrastructureWorkers {
		t.Fatalf(
			"expected %d worker results, got %d",
			parallelInfrastructureWorkers,
			len(results),
		)
	}

	databases := make(map[string]struct{})
	workers := make(map[int]struct{})

	expectedUUID := results[0].serverUUID

	if expectedUUID == "" {
		t.Fatal("expected nonempty server UUID")
	}

	for _, result := range results {
		if result.database == "" {
			t.Error("empty database name")
		}

		if _, exists := databases[result.database]; exists {
			t.Errorf(
				"duplicate database name: %s",
				result.database,
			)
		}

		databases[result.database] = struct{}{}

		if _, exists := workers[result.workerID]; exists {
			t.Errorf(
				"duplicate worker ID: %d",
				result.workerID,
			)
		}

		workers[result.workerID] = struct{}{}

		if result.serverUUID != expectedUUID {
			t.Errorf(
				"worker %d used a different MySQL server",
				result.workerID,
			)
		}
	}

	// Provision another database after every worker
	// has completed its cleanup.
	db := testutil.NewMySQL(t)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		30*time.Second,
	)
	defer cancel()

	if infrastructureServerUUID(t, ctx, db) != expectedUUID {
		t.Fatal(
			"shared MySQL server was unexpectedly replaced",
		)
	}

	assertParallelDatabaseEmpty(t, ctx, db)

	for _, result := range results {
		assertParallelDatabaseNotVisible(
			t, ctx, db, result.database,
		)
	}

	t.Logf(
		"verified %d isolated worker databases on MySQL server %s",
		len(results),
		expectedUUID,
	)
}

// TestMySQLParallelCleanupIntegration verifies that
// concurrent database cleanup does not affect another
// database that remains active.
func TestMySQLParallelCleanupIntegration(t *testing.T) {
	anchor := testutil.NewMySQL(t)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		2*time.Minute,
	)
	defer cancel()

	anchorName := infrastructureDatabaseName(
		t, ctx, anchor,
	)

	anchorUUID := infrastructureServerUUID(
		t, ctx, anchor,
	)

	_, err := anchor.ExecContext(
		ctx,
		`INSERT INTO users (
			username,
			email,
			password_hash
		) VALUES (?, ?, ?)`,
		"anchoruser",
		"anchor@example.com",
		"anchor-password-hash",
	)

	if err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex

	temporaryNames := make(
		[]string,
		0,
		parallelInfrastructureWorkers,
	)

	t.Run("temporary_databases", func(t *testing.T) {
		for i := 0; i < parallelInfrastructureWorkers; i++ {
			workerID := i + 1

			t.Run(
				fmt.Sprintf("cleanup_%02d", workerID),
				func(t *testing.T) {
					t.Parallel()

					db := testutil.NewMySQL(t)

					workerCtx, cancelWorker :=
						context.WithTimeout(
							context.Background(),
							30*time.Second,
						)
					defer cancelWorker()

					name := infrastructureDatabaseName(
						t, workerCtx, db,
					)

					if name == anchorName {
						t.Fatal(
							"worker received anchor database",
						)
					}

					if infrastructureServerUUID(
						t, workerCtx, db,
					) != anchorUUID {
						t.Fatal(
							"worker used a different server",
						)
					}

					_, err := db.ExecContext(
						workerCtx,
						`INSERT INTO users (
							username,
							email,
							password_hash
						) VALUES (?, ?, ?)`,
						"temporaryuser",
						"temporary@example.com",
						"temporary-password-hash",
					)

					if err != nil {
						t.Fatal(err)
					}

					// Exercise explicit connection-pool
					// closure before t.Cleanup executes.
					if err := db.Close(); err != nil {
						t.Fatal(err)
					}

					assertParallelAnchorData(
						t, workerCtx, anchor,
					)

					mu.Lock()
					temporaryNames = append(
						temporaryNames,
						name,
					)
					mu.Unlock()
				},
			)
		}
	})

	if len(temporaryNames) != parallelInfrastructureWorkers {
		t.Fatalf(
			"expected %d temporary databases, got %d",
			parallelInfrastructureWorkers,
			len(temporaryNames),
		)
	}

	// Every temporary database has now completed
	// its registered cleanup.
	for _, name := range temporaryNames {
		assertParallelDatabaseNotVisible(
			t, ctx, anchor, name,
		)
	}

	// The anchor database must still be operational
	// and its original data must remain unchanged.
	assertParallelAnchorData(t, ctx, anchor)

	if err := anchor.PingContext(ctx); err != nil {
		t.Fatal(err)
	}
}

// TestMySQLParallelConnectionPoolsIntegration verifies
// that pool configuration remains independent while
// multiple tests use the shared MySQL server.
func TestMySQLParallelConnectionPoolsIntegration(t *testing.T) {
	t.Run("connection_pools", func(t *testing.T) {
		for i := 0; i < parallelInfrastructureWorkers; i++ {
			workerID := i + 1

			t.Run(
				fmt.Sprintf("pool_%02d", workerID),
				func(t *testing.T) {
					t.Parallel()

					db := testutil.NewMySQL(t)

					ctx, cancel := context.WithTimeout(
						context.Background(),
						30*time.Second,
					)
					defer cancel()

					maxConnections := workerID

					db.SetMaxOpenConns(maxConnections)
					db.SetMaxIdleConns(maxConnections)

					if db.Stats().MaxOpenConnections !=
						maxConnections {
						t.Fatalf(
							"expected pool limit %d, got %d",
							maxConnections,
							db.Stats().MaxOpenConnections,
						)
					}

					conn, err := db.Conn(ctx)

					if err != nil {
						t.Fatal(err)
					}

					defer conn.Close()

					var value int

					err = conn.QueryRowContext(
						ctx,
						"SELECT 1",
					).Scan(&value)

					if err != nil {
						t.Fatal(err)
					}

					if value != 1 {
						t.Errorf(
							"expected 1, got %d",
							value,
						)
					}

					if db.Stats().MaxOpenConnections !=
						maxConnections {
						t.Error(
							"connection pool configuration changed",
						)
					}
				},
			)
		}
	})
}

func assertParallelApplicationSchema(
	t *testing.T,
	ctx context.Context,
	db *sql.DB,
) {
	t.Helper()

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
				"expected application table %q",
				table,
			)
		}
	}
}

func assertParallelDatabaseEmpty(
	t *testing.T,
	ctx context.Context,
	db *sql.DB,
) {
	t.Helper()

	var count int

	err := db.QueryRowContext(
		ctx,
		"SELECT COUNT(*) FROM users",
	).Scan(&count)

	if err != nil {
		t.Fatal(err)
	}

	if count != 0 {
		t.Fatalf(
			"expected empty users table, got %d rows",
			count,
		)
	}
}

func assertParallelWorkerData(
	t *testing.T,
	ctx context.Context,
	db *sql.DB,
	workerID int,
) {
	t.Helper()

	var count int

	err := db.QueryRowContext(
		ctx,
		"SELECT COUNT(*) FROM users",
	).Scan(&count)

	if err != nil {
		t.Fatal(err)
	}

	if count != 1 {
		t.Fatalf(
			"expected one user, got %d",
			count,
		)
	}

	var passwordHash string

	err = db.QueryRowContext(
		ctx,
		`SELECT password_hash
		 FROM users
		 WHERE username = ?`,
		"paralleluser",
	).Scan(&passwordHash)

	if err != nil {
		t.Fatal(err)
	}

	expected := fmt.Sprintf(
		"worker-%02d",
		workerID,
	)

	if passwordHash != expected {
		t.Errorf(
			"expected worker data %q, got %q",
			expected,
			passwordHash,
		)
	}
}

func assertParallelDatabaseNotVisible(
	t *testing.T,
	ctx context.Context,
	db *sql.DB,
	databaseName string,
) {
	t.Helper()

	var count int

	err := db.QueryRowContext(
		ctx,
		`SELECT COUNT(*)
		 FROM information_schema.schemata
		 WHERE schema_name = ?`,
		databaseName,
	).Scan(&count)

	if err != nil {
		t.Fatal(err)
	}

	if count != 0 {
		t.Errorf(
			"cleaned database remains visible: %s",
			databaseName,
		)
	}
}

func assertParallelAnchorData(
	t *testing.T,
	ctx context.Context,
	db *sql.DB,
) {
	t.Helper()

	var count int

	err := db.QueryRowContext(
		ctx,
		"SELECT COUNT(*) FROM users",
	).Scan(&count)

	if err != nil {
		t.Fatal(err)
	}

	if count != 1 {
		t.Fatalf(
			"expected one anchor user, got %d",
			count,
		)
	}

	var passwordHash string

	err = db.QueryRowContext(
		ctx,
		`SELECT password_hash
		 FROM users
		 WHERE username = ?`,
		"anchoruser",
	).Scan(&passwordHash)

	if err != nil {
		t.Fatal(err)
	}

	if passwordHash != "anchor-password-hash" {
		t.Errorf(
			"anchor data changed: %q",
			passwordHash,
		)
	}
}
