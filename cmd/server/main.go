package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"contractorLeadGen/internal/auth"
	"contractorLeadGen/internal/config"
	"contractorLeadGen/internal/db"
	"contractorLeadGen/internal/handlers"
	"contractorLeadGen/internal/seed"
	"contractorLeadGen/internal/services"
	"contractorLeadGen/internal/views"
	"contractorLeadGen/internal/worker"
	"contractorLeadGen/static"

	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	migrateOnly := flag.Bool("migrate", false, "apply migrations and exit")
	seedData := flag.Bool("seed", false, "apply migrations, insert demo data, and exit")
	flag.Parse()

	if err := run(*migrateOnly, *seedData); err != nil {
		slog.Error("fatal", "error", err)
		os.Exit(1)
	}
}

func run(migrateOnly, seedData bool) error {
	log := slog.New(slog.NewTextHandler(os.Stdout, nil))
	slog.SetDefault(log)

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Resolve the database. With no DATABASE_URL in development we run an
	// embedded PostgreSQL so `make dev` needs zero setup.
	dbURL := cfg.DatabaseURL
	if dbURL == "" {
		embeddedURL := db.EmbeddedURL(db.DefaultEmbeddedPort)
		if migrateOnly || seedData {
			// If the dev server is already running its embedded Postgres,
			// just connect to it instead of fighting over the data directory.
			if pool, err := db.Connect(ctx, embeddedURL); err == nil {
				log.Info("using already-running embedded postgres", "url", embeddedURL)
				defer pool.Close()
				return runTasks(ctx, log, pool, migrateOnly, seedData)
			}
		}
		log.Info("no DATABASE_URL set; starting embedded postgres (first run downloads binaries)")
		pg, url, err := db.StartEmbedded(".data/postgres", db.DefaultEmbeddedPort, nil)
		if err != nil {
			return fmt.Errorf("embedded postgres (is another instance already running?): %w", err)
		}
		defer func() {
			if err := pg.Stop(); err != nil {
				log.Error("stopping embedded postgres failed", "error", err)
			}
		}()
		dbURL = url
		log.Info("embedded postgres running", "url", dbURL)
	}

	pool, err := db.Connect(ctx, dbURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	if migrateOnly || seedData {
		return runTasks(ctx, log, pool, migrateOnly, seedData)
	}

	if err := db.Migrate(ctx, pool); err != nil {
		return err
	}
	log.Info("migrations applied")

	v, err := views.New(log)
	if err != nil {
		return err
	}

	svcs := services.New(pool)
	sessions := auth.NewSessions(cfg.SessionSecret, cfg.SecureCookies())
	sender := buildSender(cfg, log)
	notifier := &services.Notifier{Sender: sender, AppURL: cfg.AppURL, Log: log}

	h := &handlers.Handlers{
		Cfg:      cfg,
		Views:    v,
		Sessions: sessions,
		Svcs:     svcs,
		Sender:   sender,
		Notifier: notifier,
		Log:      log,
	}

	// Follow-up dispatcher runs inside the server process.
	wrk := &worker.Worker{Pool: pool, Sender: sender, Log: log, Interval: time.Minute}
	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		wrk.Run(ctx)
	}()

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           h.Router(static.FS),
		ReadHeaderTimeout: 10 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		log.Info("server listening", "addr", "http://localhost:"+cfg.Port)
		serverErr <- srv.ListenAndServe()
	}()

	select {
	case err := <-serverErr:
		return err
	case <-ctx.Done():
	}

	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, context.DeadlineExceeded) {
		log.Error("server shutdown failed", "error", err)
	}
	<-workerDone
	return nil
}

// runTasks handles the -migrate and -seed one-shot modes.
func runTasks(ctx context.Context, log *slog.Logger, pool *pgxpool.Pool, migrateOnly, seedData bool) error {
	if err := db.Migrate(ctx, pool); err != nil {
		return err
	}
	log.Info("migrations applied")
	if seedData {
		if err := seed.Run(ctx, pool, log); err != nil {
			return err
		}
	}
	return nil
}

// buildSender picks the message sender based on configuration. Twilio and
// Resend are stubbed; the dev sender logs everything it "sends".
func buildSender(cfg *config.Config, log *slog.Logger) services.MessageSender {
	// TODO: when the Twilio/Resend senders are implemented, return a composite
	// sender here when TWILIO_* / RESEND_API_KEY are configured.
	return services.NewDevSender(log)
}
