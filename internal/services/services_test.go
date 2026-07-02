package services_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"testing"
	"time"

	"contractorLeadGen/internal/models"
	"contractorLeadGen/internal/services"
	"contractorLeadGen/internal/testdb"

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

var contractorSeq int

// newContractor registers a fresh contractor for a test.
func newContractor(t *testing.T) *models.Contractor {
	t.Helper()
	contractorSeq++
	user, err := svcs.Auth.Register(context.Background(), services.RegisterInput{
		Email:        fmt.Sprintf("test%d@example.com", contractorSeq),
		Password:     "password123",
		BusinessName: fmt.Sprintf("Test Contracting %d", contractorSeq),
		Trade:        "Roofing",
	})
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	c, err := svcs.Contractors.GetByUserID(context.Background(), user.ID)
	if err != nil {
		t.Fatalf("GetByUserID: %v", err)
	}
	return c
}

func TestRegisterAndAuthenticate(t *testing.T) {
	ctx := context.Background()
	c := newContractor(t)
	if c.Slug == "" {
		t.Error("contractor slug is empty")
	}

	if _, err := svcs.Auth.Authenticate(ctx, c.Email, "password123"); err != nil {
		t.Errorf("Authenticate with correct password: %v", err)
	}
	if _, err := svcs.Auth.Authenticate(ctx, c.Email, "wrongpass"); !errors.Is(err, services.ErrInvalidCredentials) {
		t.Errorf("Authenticate with wrong password: got %v, want ErrInvalidCredentials", err)
	}
}

func TestCreateLead(t *testing.T) {
	ctx := context.Background()
	c := newContractor(t)

	lead, err := svcs.Leads.Create(ctx, c.ID, services.LeadInput{
		Name:    "Jane Miller",
		Phone:   "(555) 010-2233",
		Service: "Roof repair",
		Urgency: models.UrgencyASAP,
		Source:  models.SourceWebsite,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if lead.Status != models.StatusNew {
		t.Errorf("status = %q, want new", lead.Status)
	}

	acts, err := svcs.Leads.Activities(ctx, c.ID, lead.ID)
	if err != nil {
		t.Fatalf("Activities: %v", err)
	}
	if len(acts) != 1 || acts[0].Type != models.ActivityCreated {
		t.Errorf("expected one 'created' activity, got %+v", acts)
	}
}

func TestChangeStatusQuotedSchedulesFollowUps(t *testing.T) {
	ctx := context.Background()
	c := newContractor(t)
	lead, err := svcs.Leads.Create(ctx, c.ID, services.LeadInput{
		Name: "Bob Fixit", Phone: "(555) 010-9999", Service: "Gutter cleaning",
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	updated, err := svcs.Leads.ChangeStatus(ctx, c.ID, lead.ID, models.StatusQuoted)
	if err != nil {
		t.Fatalf("ChangeStatus: %v", err)
	}
	if updated.Status != models.StatusQuoted {
		t.Errorf("status = %q, want quoted", updated.Status)
	}

	fups, err := svcs.Leads.FollowUps(ctx, c.ID, lead.ID)
	if err != nil {
		t.Fatalf("FollowUps: %v", err)
	}
	var pending []time.Time
	for _, f := range fups {
		if f.Status == models.FollowUpPending {
			pending = append(pending, f.ScheduledFor)
		}
	}
	if len(pending) != 3 {
		t.Fatalf("pending follow-ups = %d, want 3", len(pending))
	}

	// next_follow_up_at should point at the ~24h follow-up.
	if updated.NextFollowUpAt == nil {
		t.Fatal("NextFollowUpAt is nil")
	}
	wantFirst := time.Now().Add(24 * time.Hour)
	if diff := updated.NextFollowUpAt.Sub(wantFirst); diff < -time.Minute || diff > time.Minute {
		t.Errorf("NextFollowUpAt = %v, want ~%v", updated.NextFollowUpAt, wantFirst)
	}

	// Terminal status cancels the pending sequence.
	updated, err = svcs.Leads.ChangeStatus(ctx, c.ID, lead.ID, models.StatusLost)
	if err != nil {
		t.Fatalf("ChangeStatus lost: %v", err)
	}
	if updated.NextFollowUpAt != nil {
		t.Error("NextFollowUpAt should be nil after losing the lead")
	}
	fups, _ = svcs.Leads.FollowUps(ctx, c.ID, lead.ID)
	for _, f := range fups {
		if f.Status == models.FollowUpPending {
			t.Errorf("follow-up %d still pending after lead lost", f.ID)
		}
	}
}

func TestAddNote(t *testing.T) {
	ctx := context.Background()
	c := newContractor(t)
	lead, _ := svcs.Leads.Create(ctx, c.ID, services.LeadInput{Name: "Note Target"})

	if err := svcs.Leads.AddNote(ctx, c.ID, lead.ID, "Called and left a voicemail"); err != nil {
		t.Fatalf("AddNote: %v", err)
	}
	acts, _ := svcs.Leads.Activities(ctx, c.ID, lead.ID)
	found := false
	for _, a := range acts {
		if a.Type == models.ActivityNoteAdded && a.Body == "Called and left a voicemail" {
			found = true
		}
	}
	if !found {
		t.Error("note_added activity not found")
	}
}

func TestContractorIsolation(t *testing.T) {
	ctx := context.Background()
	a := newContractor(t)
	b := newContractor(t)

	lead, err := svcs.Leads.Create(ctx, a.ID, services.LeadInput{Name: "Private Lead"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if _, err := svcs.Leads.Get(ctx, b.ID, lead.ID); !errors.Is(err, services.ErrNotFound) {
		t.Errorf("contractor B read contractor A's lead: err = %v, want ErrNotFound", err)
	}
	if _, err := svcs.Leads.ChangeStatus(ctx, b.ID, lead.ID, models.StatusLost); !errors.Is(err, services.ErrNotFound) {
		t.Errorf("contractor B changed contractor A's lead status: err = %v, want ErrNotFound", err)
	}
	if err := svcs.Leads.AddNote(ctx, b.ID, lead.ID, "sneaky"); !errors.Is(err, services.ErrNotFound) {
		t.Errorf("contractor B added a note to contractor A's lead: err = %v, want ErrNotFound", err)
	}
}

func TestManualFollowUp(t *testing.T) {
	ctx := context.Background()
	c := newContractor(t)
	lead, _ := svcs.Leads.Create(ctx, c.ID, services.LeadInput{
		Name: "Manny Follow", Phone: "(555) 010-8888",
	})

	sender := services.NewDevSender(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})))
	updated, err := svcs.Leads.SendManualFollowUp(ctx, c, lead.ID, sender)
	if err != nil {
		t.Fatalf("SendManualFollowUp: %v", err)
	}
	if updated.LastContactedAt == nil {
		t.Error("LastContactedAt not set")
	}
	msgs, _ := svcs.Leads.Messages(ctx, c.ID, lead.ID)
	if len(msgs) != 1 {
		t.Fatalf("messages = %d, want 1", len(msgs))
	}
	if msgs[0].Channel != "sms" {
		t.Errorf("channel = %q, want sms", msgs[0].Channel)
	}
}
