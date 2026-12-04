package testutil

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

const sharedMySQLStartupTimeout = 3 * time.Minute

var sharedMySQLState struct {
	mu sync.Mutex

	server   *MySQLServer
	startErr error
	started  bool
	closed   bool
}

// getSharedMySQLServer returns the MySQL server
// associated with the current test process.
//
// The server is initialized lazily and only once.
// Concurrent callers wait for initialization to finish.
func getSharedMySQLServer() (*MySQLServer, error) {
	sharedMySQLState.mu.Lock()
	defer sharedMySQLState.mu.Unlock()

	if sharedMySQLState.closed {
		return nil, errors.New(
			"shared MySQL server has been closed",
		)
	}

	if sharedMySQLState.started {
		return sharedMySQLState.server,
			sharedMySQLState.startErr
	}

	sharedMySQLState.started = true

	ctx, cancel := context.WithTimeout(
		context.Background(),
		sharedMySQLStartupTimeout,
	)
	defer cancel()

	server, err := StartMySQLServer(ctx)

	if err != nil {
		sharedMySQLState.startErr = fmt.Errorf(
			"initialize shared MySQL server: %w",
			err,
		)

		return nil, sharedMySQLState.startErr
	}

	sharedMySQLState.server = server

	return server, nil
}

// CloseSharedMySQLServer terminates the shared
// MySQL container.
//
// It must be called after all integration tests
// and their cleanup functions have finished.
//
// If no test requested a database, there is
// no container to terminate.
func CloseSharedMySQLServer() error {
	sharedMySQLState.mu.Lock()
	defer sharedMySQLState.mu.Unlock()

	sharedMySQLState.closed = true

	if sharedMySQLState.server == nil {
		return nil
	}

	return sharedMySQLState.server.Close()
}
