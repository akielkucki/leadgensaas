// Package testdb boots a throwaway embedded PostgreSQL (random port, temp
// data dir) with migrations applied, for use in package-level TestMains.
package testdb

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"time"

	"contractorLeadGen/internal/db"

	embeddedpostgres "github.com/fergusstrange/embedded-postgres"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Start launches the test database. The returned cleanup must be called
// (typically via defer in TestMain) to stop PostgreSQL and remove temp files.
func Start() (*pgxpool.Pool, func(), error) {
	port, err := freePort()
	if err != nil {
		return nil, nil, err
	}
	dir, err := os.MkdirTemp("", "leadline-test-pg-")
	if err != nil {
		return nil, nil, err
	}

	pg := embeddedpostgres.NewDatabase(embeddedpostgres.DefaultConfig().
		Username("postgres").
		Password("postgres").
		Database("leadline_test").
		Port(uint32(port)).
		DataPath(filepath.Join(dir, "data")).
		RuntimePath(filepath.Join(dir, "runtime")).
		StartTimeout(90 * time.Second).
		Logger(io.Discard))

	if err := pg.Start(); err != nil {
		os.RemoveAll(dir)
		return nil, nil, fmt.Errorf("start test postgres: %w", err)
	}

	stopAll := func(pool *pgxpool.Pool) {
		if pool != nil {
			pool.Close()
		}
		_ = pg.Stop()
		_ = os.RemoveAll(dir)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	url := fmt.Sprintf("postgres://postgres:postgres@localhost:%d/leadline_test?sslmode=disable", port)
	pool, err := db.Connect(ctx, url)
	if err != nil {
		stopAll(nil)
		return nil, nil, err
	}
	if err := db.Migrate(ctx, pool); err != nil {
		stopAll(pool)
		return nil, nil, err
	}
	return pool, func() { stopAll(pool) }, nil
}

func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}
