package testutil

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/mysql"
)

func NewMySQL(t *testing.T) *sql.DB {
	t.Helper()

	ctx, cancel := context.WithTimeout(
		context.Background(),
		3*time.Minute,
	)
	defer cancel()

	migrationDir, err := filepath.Abs("../../migrations")
	if err != nil {
		t.Fatalf("resolve migration directory: %v", err)
	}

	container, err := mysql.Run(
		ctx,
		"mysql:8.4",

		mysql.WithDatabase("diary_test"),
		mysql.WithUsername("testuser"),
		mysql.WithPassword("testpassword"),

		mysql.WithScripts(
			filepath.Join(
				migrationDir,
				"000001_create_identity_tables.up.sql",
			),
			filepath.Join(
				migrationDir,
				"000002_create_diary_tables.up.sql",
			),
			filepath.Join(
				migrationDir,
				"000003_create_attachment_tables.up.sql",
			),
			filepath.Join(
				migrationDir,
				"000004_create_session_families.up.sql",
			),
		),
	)

	if container != nil {
		t.Cleanup(func() {
			if err := testcontainers.TerminateContainer(
				container,
			); err != nil {
				t.Errorf("terminate container: %v", err)
			}
		})
	}

	if err != nil {
		t.Fatalf("start MySQL container: %v", err)
	}

	dsn, err := container.ConnectionString(
		ctx,
		"parseTime=true",
		"loc=UTC",
	)

	if err != nil {
		t.Fatalf("get MySQL connection string: %v", err)
	}

	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}

	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close database: %v", err)
		}
	})

	if err := db.PingContext(ctx); err != nil {
		t.Fatalf("ping database: %v", err)
	}

	return db
}
