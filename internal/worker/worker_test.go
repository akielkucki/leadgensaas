package worker_test

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"testing"
	"time"

	"contractorLeadGen/internal/services"
	"contractorLeadGen/internal/testdb"
	"contractorLeadGen/internal/worker"

	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	pool *pgxpool.Pool
	svcs *services.Services
)

func TestMain(m *testing.M) {
	var cleanup func()
	var err error
	pool, cleanup, err = testdb.Start()
	if err != nil {
		fmt.Fprintln(os.Stderr, "test database:", err)
		os.Exit(1)
	}
	svcs = services.New(pool)

	code := m.Run()
	cleanup()
	os.Exit(code)
}

func quietLog() *slog.Logger {
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
}

func TestWorkerSendsDueFollowUps(t *testing.T) {
	ctx := context.Background()

	user, err := svcs.Auth.Register(ctx, services.RegisterInput{
		Email: "worker-test@example.com", Password: "password123", BusinessName: "Worker Test Co",
	})
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	c, _ := svcs.Contractors.GetByUserID(ctx, user.ID)

	lead, err := svcs.Leads.Create(ctx, c.ID, services.LeadInput{
		Name: "Due Customer", Phone: "(555) 010-7777", Service: "Deck staining",
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	// One follow-up already due, one still in the future.
	if _, err := pool.Exec(ctx,
		`INSERT INTO followups (lead_id, scheduled_for, message_body)
		 VALUES ($1, now() - interval '5 minutes', 'Due follow-up body'),
		        ($1, now() + interval '3 days', 'Future follow-up body')`, lead.ID); err != nil {
		t.Fatalf("insert followups: %v", err)
	}

	w := &worker.Worker{Pool: pool, Sender: services.NewDevSender(quietLog()), Log: quietLog()}

	n, err := w.ProcessDue(ctx)
	if err != nil {
		t.Fatalf("ProcessDue: %v", err)
	}
	if n != 1 {
		t.Fatalf("processed = %d, want 1", n)
	}

	// The due follow-up is now sent; the future one is untouched.
	var sent, pending int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FILTER (WHERE status = 'sent'), count(*) FILTER (WHERE status = 'pending')
		 FROM followups WHERE lead_id = $1`, lead.ID).Scan(&sent, &pending); err != nil {
		t.Fatalf("count followups: %v", err)
	}
	if sent != 1 || pending != 1 {
		t.Errorf("sent = %d pending = %d, want 1 and 1", sent, pending)
	}

	msgs, _ := svcs.Leads.Messages(ctx, c.ID, lead.ID)
	if len(msgs) != 1 || msgs[0].Body != "Due follow-up body" {
		t.Errorf("expected one message with the follow-up body, got %+v", msgs)
	}

	updated, _ := svcs.Leads.Get(ctx, c.ID, lead.ID)
	if updated.LastContactedAt == nil {
		t.Error("LastContactedAt not set by worker")
	}
	if updated.NextFollowUpAt == nil {
		t.Error("NextFollowUpAt should point at the remaining future follow-up")
	} else if until := time.Until(*updated.NextFollowUpAt); until < 2*24*time.Hour {
		t.Errorf("NextFollowUpAt = %v, want ~3 days out", updated.NextFollowUpAt)
	}

	// Running again must not double-send.
	n, err = w.ProcessDue(ctx)
	if err != nil {
		t.Fatalf("ProcessDue (2nd run): %v", err)
	}
	if n != 0 {
		t.Errorf("second run processed = %d, want 0", n)
	}
	msgs, _ = svcs.Leads.Messages(ctx, c.ID, lead.ID)
	if len(msgs) != 1 {
		t.Errorf("messages after second run = %d, want 1 (no double-send)", len(msgs))
	}
}
