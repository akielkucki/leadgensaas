package db

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	embeddedpostgres "github.com/fergusstrange/embedded-postgres"
)

// DefaultEmbeddedPort is the port the development database listens on. It is
// deliberately not 5432 so it never collides with a system PostgreSQL.
const DefaultEmbeddedPort uint32 = 5433

// EmbeddedURL returns the connection string for the embedded dev database.
func EmbeddedURL(port uint32) string {
	return fmt.Sprintf("postgres://postgres:postgres@localhost:%d/leadline?sslmode=disable", port)
}

// StartEmbedded launches a local PostgreSQL instance for development so the
// app runs with zero database setup. Binaries are downloaded and cached on
// first run; data persists in dataDir across restarts.
func StartEmbedded(dataDir string, port uint32, logs io.Writer) (*embeddedpostgres.EmbeddedPostgres, string, error) {
	abs, err := filepath.Abs(dataDir)
	if err != nil {
		return nil, "", err
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return nil, "", err
	}
	if logs == nil {
		logs = io.Discard
	}

	pg := embeddedpostgres.NewDatabase(embeddedpostgres.DefaultConfig().
		Username("postgres").
		Password("postgres").
		Database("leadline").
		Port(port).
		DataPath(filepath.Join(abs, "data")).
		RuntimePath(filepath.Join(abs, "runtime")).
		StartTimeout(90 * time.Second).
		Logger(logs))

	if err := pg.Start(); err != nil {
		return nil, "", fmt.Errorf("start embedded postgres: %w", err)
	}
	return pg, EmbeddedURL(port), nil
}
