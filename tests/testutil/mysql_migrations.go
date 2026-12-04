package testutil

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var (
	ErrProjectRootNotFound = errors.New(
		"project root not found",
	)

	ErrNoUpMigrations = errors.New(
		"no upward migrations found",
	)

	ErrInvalidMigrationFilename = errors.New(
		"invalid migration filename",
	)

	ErrDuplicateMigrationVersion = errors.New(
		"duplicate migration version",
	)
)

var upMigrationFilenamePattern = regexp.MustCompile(
	`^([0-9]+)_(.+)\.up\.sql$`,
)

// MigrationFile represents an upward SQL migration.
type MigrationFile struct {
	Version uint64
	Name    string
	Path    string
}

// FindProjectRoot searches upward from startDir
// until it finds a go.mod file.
func FindProjectRoot(
	startDir string,
) (string, error) {
	current, err := filepath.Abs(startDir)

	if err != nil {
		return "", fmt.Errorf(
			"resolve starting directory: %w",
			err,
		)
	}

	for {
		info, err := os.Stat(
			filepath.Join(current, "go.mod"),
		)

		if err == nil {
			if info.Mode().IsRegular() {
				return current, nil
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf(
				"inspect go.mod: %w",
				err,
			)
		}

		parent := filepath.Dir(current)

		if parent == current {
			return "", fmt.Errorf(
				"%w: starting at %s",
				ErrProjectRootNotFound,
				startDir,
			)
		}

		current = parent
	}
}

// ResolveMigrationDirectory locates the migrations
// directory relative to the current Go module.
func ResolveMigrationDirectory() (string, error) {
	workingDir, err := os.Getwd()

	if err != nil {
		return "", fmt.Errorf(
			"get working directory: %w",
			err,
		)
	}

	root, err := FindProjectRoot(workingDir)

	if err != nil {
		return "", err
	}

	migrationDir := filepath.Join(
		root,
		"migrations",
	)

	info, err := os.Stat(migrationDir)

	if err != nil {
		return "", fmt.Errorf(
			"inspect migration directory: %w",
			err,
		)
	}

	if !info.IsDir() {
		return "", fmt.Errorf(
			"migration path is not a directory: %s",
			migrationDir,
		)
	}

	return migrationDir, nil
}

// DiscoverUpMigrations discovers upward migration
// files and sorts them by numerical version.
//
// Down migrations and unrelated files are ignored.
func DiscoverUpMigrations(
	migrationDir string,
) ([]MigrationFile, error) {
	absoluteDir, err := filepath.Abs(
		migrationDir,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"resolve migration directory: %w",
			err,
		)
	}

	entries, err := os.ReadDir(absoluteDir)

	if err != nil {
		return nil, fmt.Errorf(
			"read migration directory: %w",
			err,
		)
	}

	migrations := make(
		[]MigrationFile,
		0,
		len(entries),
	)

	versions := make(map[uint64]string)

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		filename := entry.Name()

		if !strings.HasSuffix(
			filename,
			".up.sql",
		) {
			continue
		}

		if !entry.Type().IsRegular() {
			return nil, fmt.Errorf(
				"%w: non-regular file %s",
				ErrInvalidMigrationFilename,
				filename,
			)
		}

		matches := upMigrationFilenamePattern.
			FindStringSubmatch(filename)

		if len(matches) != 3 {
			return nil, fmt.Errorf(
				"%w: %s",
				ErrInvalidMigrationFilename,
				filename,
			)
		}

		version, err := strconv.ParseUint(
			matches[1],
			10,
			64,
		)

		if err != nil {
			return nil, fmt.Errorf(
				"%w: %s: %v",
				ErrInvalidMigrationFilename,
				filename,
				err,
			)
		}

		if previous, exists := versions[version]; exists {
			return nil, fmt.Errorf(
				"%w: version %d in %s and %s",
				ErrDuplicateMigrationVersion,
				version,
				previous,
				filename,
			)
		}

		versions[version] = filename

		migrations = append(
			migrations,
			MigrationFile{
				Version: version,
				Name:    filename,
				Path: filepath.Join(
					absoluteDir,
					filename,
				),
			},
		)
	}

	if len(migrations) == 0 {
		return nil, fmt.Errorf(
			"%w: %s",
			ErrNoUpMigrations,
			absoluteDir,
		)
	}

	sort.Slice(migrations, func(i, j int) bool {
		return migrations[i].Version <
			migrations[j].Version
	})

	return migrations, nil
}
