package testutil

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func writeMigrationTestFile(
	t *testing.T,
	dir string,
	name string,
	content string,
) {
	t.Helper()

	err := os.WriteFile(
		filepath.Join(dir, name),
		[]byte(content),
		0600,
	)

	if err != nil {
		t.Fatal(err)
	}
}

func TestFindProjectRoot(t *testing.T) {
	root := t.TempDir()

	writeMigrationTestFile(
		t,
		root,
		"go.mod",
		"module testproject\n",
	)

	nested := filepath.Join(
		root,
		"tests",
		"integration",
		"nested",
	)

	if err := os.MkdirAll(nested, 0755); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name  string
		start string
	}{
		{
			name:  "project_root",
			start: root,
		},
		{
			name: "one_level_below_root",
			start: filepath.Join(
				root,
				"tests",
			),
		},
		{
			name:  "deeply_nested_directory",
			start: nested,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			actual, err := FindProjectRoot(
				tt.start,
			)

			if err != nil {
				t.Fatal(err)
			}

			if actual != root {
				t.Errorf(
					"expected %q, got %q",
					root,
					actual,
				)
			}
		})
	}

	t.Run("missing_project_root", func(t *testing.T) {
		volume := filepath.VolumeName(root)

		filesystemRoot := volume +
			string(os.PathSeparator)

		// Avoid assuming the filesystem root
		// never contains a go.mod file.
		_, statErr := os.Stat(
			filepath.Join(
				filesystemRoot,
				"go.mod",
			),
		)

		if !errors.Is(statErr, os.ErrNotExist) {
			t.Skip(
				"cannot guarantee absence of root go.mod",
			)
		}

		_, err := FindProjectRoot(
			filesystemRoot,
		)

		if !errors.Is(
			err,
			ErrProjectRootNotFound,
		) {
			t.Errorf(
				"expected ErrProjectRootNotFound, got %v",
				err,
			)
		}
	})
}

func TestDiscoverUpMigrations(t *testing.T) {
	tests := []struct {
		name         string
		files        []string
		wantVersions []uint64
		wantErr      error
	}{
		{
			name: "single_migration",
			files: []string{
				"000001_identity.up.sql",
			},
			wantVersions: []uint64{1},
		},
		{
			name: "numerical_order",
			files: []string{
				"10_media.up.sql",
				"2_diary.up.sql",
				"1_identity.up.sql",
			},
			wantVersions: []uint64{1, 2, 10},
		},
		{
			name: "zero_padded_versions",
			files: []string{
				"000003_media.up.sql",
				"000001_identity.up.sql",
				"000002_diary.up.sql",
			},
			wantVersions: []uint64{1, 2, 3},
		},
		{
			name: "ignore_down_migrations",
			files: []string{
				"1_identity.up.sql",
				"1_identity.down.sql",
				"2_diary.down.sql",
			},
			wantVersions: []uint64{1},
		},
		{
			name: "ignore_unrelated_files",
			files: []string{
				"1_identity.up.sql",
				"README.md",
				"notes.txt",
				"schema.sql",
			},
			wantVersions: []uint64{1},
		},
		{
			name: "nonconsecutive_versions",
			files: []string{
				"1_identity.up.sql",
				"5_diary.up.sql",
				"20_media.up.sql",
			},
			wantVersions: []uint64{1, 5, 20},
		},
		{
			name: "future_migration",
			files: []string{
				"1_identity.up.sql",
				"2_diary.up.sql",
				"100_future.up.sql",
			},
			wantVersions: []uint64{1, 2, 100},
		},
		{
			name:    "empty_directory",
			wantErr: ErrNoUpMigrations,
		},
		{
			name: "down_migrations_only",
			files: []string{
				"1_identity.down.sql",
			},
			wantErr: ErrNoUpMigrations,
		},
		{
			name: "invalid_version",
			files: []string{
				"abc_identity.up.sql",
			},
			wantErr: ErrInvalidMigrationFilename,
		},
		{
			name: "missing_description",
			files: []string{
				"1_.up.sql",
			},
			wantErr: ErrInvalidMigrationFilename,
		},
		{
			name: "missing_separator",
			files: []string{
				"1identity.up.sql",
			},
			wantErr: ErrInvalidMigrationFilename,
		},
		{
			name: "negative_version",
			files: []string{
				"-1_identity.up.sql",
			},
			wantErr: ErrInvalidMigrationFilename,
		},
		{
			name: "version_overflow",
			files: []string{
				"18446744073709551616_identity.up.sql",
			},
			wantErr: ErrInvalidMigrationFilename,
		},
		{
			name: "duplicate_versions",
			files: []string{
				"1_identity.up.sql",
				"1_users.up.sql",
			},
			wantErr: ErrDuplicateMigrationVersion,
		},
		{
			name: "duplicate_padded_versions",
			files: []string{
				"000001_identity.up.sql",
				"1_users.up.sql",
			},
			wantErr: ErrDuplicateMigrationVersion,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()

			for _, filename := range tt.files {
				writeMigrationTestFile(
					t,
					dir,
					filename,
					"SELECT 1;",
				)
			}

			migrations, err :=
				DiscoverUpMigrations(dir)

			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Errorf(
						"expected %v, got %v",
						tt.wantErr,
						err,
					)
				}

				if migrations != nil {
					t.Error(
						"expected nil migrations on failure",
					)
				}

				return
			}

			if err != nil {
				t.Fatal(err)
			}

			versions := make(
				[]uint64,
				0,
				len(migrations),
			)

			for _, migration := range migrations {
				versions = append(
					versions,
					migration.Version,
				)

				if !filepath.IsAbs(migration.Path) {
					t.Errorf(
						"expected absolute path: %s",
						migration.Path,
					)
				}

				if filepath.Base(migration.Path) !=
					migration.Name {

					t.Errorf(
						"unexpected migration path: %s",
						migration.Path,
					)
				}
			}

			if !reflect.DeepEqual(
				versions,
				tt.wantVersions,
			) {
				t.Errorf(
					"expected %v, got %v",
					tt.wantVersions,
					versions,
				)
			}
		})
	}

	t.Run("ignore_subdirectories", func(t *testing.T) {
		dir := t.TempDir()

		err := os.Mkdir(
			filepath.Join(
				dir,
				"2_nested.up.sql",
			),
			0755,
		)

		if err != nil {
			t.Fatal(err)
		}

		writeMigrationTestFile(
			t,
			dir,
			"1_identity.up.sql",
			"SELECT 1;",
		)

		migrations, err :=
			DiscoverUpMigrations(dir)

		if err != nil {
			t.Fatal(err)
		}

		if len(migrations) != 1 {
			t.Errorf(
				"expected one migration, got %d",
				len(migrations),
			)
		}
	})

	t.Run("missing_directory", func(t *testing.T) {
		dir := filepath.Join(
			t.TempDir(),
			"missing",
		)

		migrations, err :=
			DiscoverUpMigrations(dir)

		if err == nil {
			t.Error("expected directory error")
		}

		if migrations != nil {
			t.Error("expected nil migrations")
		}
	})

	t.Run("reject_symbolic_link", func(t *testing.T) {
		dir := t.TempDir()

		target := filepath.Join(
			t.TempDir(),
			"external.sql",
		)

		if err := os.WriteFile(
			target,
			[]byte("SELECT 1;"),
			0600,
		); err != nil {
			t.Fatal(err)
		}

		err := os.Symlink(
			target,
			filepath.Join(
				dir,
				"1_external.up.sql",
			),
		)

		if err != nil {
			t.Fatal(err)
		}

		_, err = DiscoverUpMigrations(dir)

		if !errors.Is(
			err,
			ErrInvalidMigrationFilename,
		) {
			t.Errorf(
				"expected invalid migration error, got %v",
				err,
			)
		}
	})
}

func TestResolveMigrationDirectory(t *testing.T) {
	dir, err := ResolveMigrationDirectory()

	if err != nil {
		t.Fatal(err)
	}

	if filepath.Base(dir) != "migrations" {
		t.Errorf(
			"unexpected migration directory: %s",
			dir,
		)
	}

	migrations, err := DiscoverUpMigrations(dir)

	if err != nil {
		t.Fatal(err)
	}

	// The project currently has four migrations.
	// Future migrations must not break this test.
	if len(migrations) < 4 {
		t.Errorf(
			"expected at least four migrations, got %d",
			len(migrations),
		)
	}
}
