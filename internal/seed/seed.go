// Package seed populates the database with a demo contractor and leads so the
// dashboard looks alive during development.
package seed

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"contractorLeadGen/internal/auth"
	"contractorLeadGen/internal/models"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	DemoEmail    = "demo@keystonewindowpros.com"
	DemoPassword = "password123"
	demoSlug     = "keystone-window-pros"
)

type seedLead struct {
	name, phone, email, service, description, address string
	contact, urgency, source, status                  string
	daysAgo                                           int
	note                                              string
	lastContactedDaysAgo                              int // 0 = never
}

// Run wipes any previous demo data and inserts a fresh demo contractor
// (Keystone Window Pros) with a spread of leads, notes, messages, and
// follow-ups.
func Run(ctx context.Context, pool *pgxpool.Pool, log *slog.Logger) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// Re-seeding should be idempotent: drop the previous demo user (cascades
	// through contractor -> leads -> everything).
	if _, err := tx.Exec(ctx, `DELETE FROM users WHERE email = $1`, DemoEmail); err != nil {
		return err
	}

	hash, err := auth.HashPassword(DemoPassword)
	if err != nil {
		return err
	}
	var userID int64
	if err := tx.QueryRow(ctx,
		`INSERT INTO users (email, password_hash) VALUES ($1, $2) RETURNING id`,
		DemoEmail, hash).Scan(&userID); err != nil {
		return err
	}

	var contractorID int64
	if err := tx.QueryRow(ctx,
		`INSERT INTO contractors (user_id, business_name, slug, owner_name, phone, email,
			website_url, review_link, trade, service_area)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) RETURNING id`,
		userID, "Keystone Window Pros", demoSlug, "Sam Keller", "(215) 555-0148", DemoEmail,
		"https://keystonewindowpros.example.com",
		"https://g.page/r/keystone-window-pros/review",
		"Windows & Doors", "Greater Philadelphia").Scan(&contractorID); err != nil {
		return err
	}

	leads := []seedLead{
		{
			name: "Rachel Donovan", phone: "(215) 555-0192", email: "rachel.donovan@example.com",
			service: "Full window replacement (12 windows)", description: "Two-story colonial, original 1980s windows. Lots of drafts in winter, wants energy-efficient double-hung.",
			address: "412 Birchwood Ln, Media, PA", contact: models.ContactPhone,
			urgency: models.UrgencyASAP, source: models.SourceWebsite, status: models.StatusNew, daysAgo: 0,
		},
		{
			name: "Tom Alvarez", phone: "(610) 555-0135", email: "",
			service: "Bay window install", description: "Wants to convert the living room picture window into a bay window.",
			address: "88 Grant Ave, Springfield, PA", contact: models.ContactText,
			urgency: models.UrgencyThisWeek, source: models.SourceGoogle, status: models.StatusNew, daysAgo: 1,
		},
		{
			name: "Priya Natarajan", phone: "(267) 555-0170", email: "priya.n@example.com",
			service: "Sliding patio door replacement", description: "Existing slider sticks badly and the glass is fogged between panes.",
			address: "1523 Fernwood Dr, Wayne, PA", contact: models.ContactEmail,
			urgency: models.UrgencyThisMonth, source: models.SourceFacebook, status: models.StatusContacted,
			daysAgo: 2, lastContactedDaysAgo: 1,
			note: "Spoke on the phone — measuring visit booked for Thursday morning.",
		},
		{
			name: "Mike Brennan", phone: "(484) 555-0122", email: "mbrennan@example.com",
			service: "Basement egress window", description: "Finishing the basement, needs a code-compliant egress window and well.",
			address: "301 Sycamore St, West Chester, PA", contact: models.ContactPhone,
			urgency: models.UrgencyThisMonth, source: models.SourceReferral, status: models.StatusQuoted,
			daysAgo: 3, lastContactedDaysAgo: 2,
			note: "Quoted $3,850 including excavation. Referred by the Hendersons.",
		},
		{
			name: "Dana White", phone: "(215) 555-0104", email: "dana.white@example.com",
			service: "Replace 6 windows, front of house", description: "Wood frames rotting on the south side. Interested in fiberglass.",
			address: "77 Lakeview Rd, Ardmore, PA", contact: models.ContactEmail,
			urgency: models.UrgencyThisWeek, source: models.SourceWebsite, status: models.StatusQuoted,
			daysAgo: 5, lastContactedDaysAgo: 4,
			note: "Emailed the quote: $7,200 for fiberglass, $5,900 vinyl option.",
		},
		{
			name: "Jim & Carol Fisher", phone: "(610) 555-0187", email: "",
			service: "Storm door + 2 window repairs", description: "Storm door latch broken, two double-hungs won't stay open.",
			address: "9 Quarry Ln, Broomall, PA", contact: models.ContactPhone,
			urgency: models.UrgencyResearching, source: models.SourcePhone, status: models.StatusFollowedUp,
			daysAgo: 8, lastContactedDaysAgo: 3,
			note: "Left voicemail on the 2nd follow-up. They said they'd decide after vacation.",
		},
		{
			name: "Angela Osei", phone: "(267) 555-0141", email: "a.osei@example.com",
			service: "Whole-house window replacement (18 windows)", description: "New homeowner, wants everything replaced before winter. Asked about financing.",
			address: "2204 Holly Ct, Newtown Square, PA", contact: models.ContactPhone,
			urgency: models.UrgencyThisMonth, source: models.SourceWebsite, status: models.StatusBooked,
			daysAgo: 12, lastContactedDaysAgo: 5,
			note: "Booked! Install scheduled for the 15th. 50% deposit received.",
		},
		{
			name: "Steve Kowalski", phone: "(215) 555-0166", email: "steve.k@example.com",
			service: "Garden window for kitchen", description: "Replace kitchen sink window with a garden window.",
			address: "640 Chester Pike, Ridley Park, PA", contact: models.ContactText,
			urgency: models.UrgencyThisMonth, source: models.SourceGoogle, status: models.StatusCompleted,
			daysAgo: 20, lastContactedDaysAgo: 6,
			note: "Job finished and paid in full. Great customer — ask for a review.",
		},
		{
			name: "Beth Nguyen", phone: "(484) 555-0158", email: "beth.nguyen@example.com",
			service: "Replace 4 casement windows", description: "Cranks stripped on all four, frames in good shape.",
			address: "15 Colonial Dr, Malvern, PA", contact: models.ContactEmail,
			urgency: models.UrgencyResearching, source: models.SourceFacebook, status: models.StatusLost,
			daysAgo: 15, lastContactedDaysAgo: 10,
			note: "Went with a cheaper quote from a big-box installer.",
		},
		{
			name: "Harold Grimes", phone: "(610) 555-0113", email: "",
			service: "Front door + sidelites", description: "Wants a new fiberglass entry door with sidelites, black finish.",
			address: "530 Providence Rd, Wallingford, PA", contact: models.ContactPhone,
			urgency: models.UrgencyThisWeek, source: models.SourceManual, status: models.StatusContacted,
			daysAgo: 1, lastContactedDaysAgo: 0,
			note: "Called back same day. Sending brochure options tomorrow.",
		},
	}

	now := time.Now()
	for _, sl := range leads {
		createdAt := now.AddDate(0, 0, -sl.daysAgo).Add(-90 * time.Minute)
		var lastContacted *time.Time
		if sl.lastContactedDaysAgo > 0 || (sl.lastContactedDaysAgo == 0 && sl.status != models.StatusNew && sl.daysAgo == 1) {
			t := now.AddDate(0, 0, -sl.lastContactedDaysAgo).Add(-time.Hour)
			lastContacted = &t
		}

		var leadID int64
		if err := tx.QueryRow(ctx,
			`INSERT INTO leads (contractor_id, name, phone, email, service, description, address,
				preferred_contact_method, urgency, source, status, last_contacted_at, created_at, updated_at)
			 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$13) RETURNING id`,
			contractorID, sl.name, sl.phone, sl.email, sl.service, sl.description, sl.address,
			sl.contact, sl.urgency, sl.source, sl.status, lastContacted, createdAt).Scan(&leadID); err != nil {
			return fmt.Errorf("seed lead %s: %w", sl.name, err)
		}

		if err := seedActivity(ctx, tx, leadID, models.ActivityCreated,
			"Lead created via "+models.SourceLabel(sl.source), createdAt); err != nil {
			return err
		}
		if sl.status != models.StatusNew {
			if err := seedActivity(ctx, tx, leadID, models.ActivityStatusChanged,
				"Status changed from New to "+models.StatusLabel(sl.status),
				createdAt.Add(4*time.Hour)); err != nil {
				return err
			}
		}
		if sl.note != "" {
			if _, err := tx.Exec(ctx,
				`INSERT INTO lead_notes (lead_id, body, created_at) VALUES ($1, $2, $3)`,
				leadID, sl.note, createdAt.Add(5*time.Hour)); err != nil {
				return err
			}
			if err := seedActivity(ctx, tx, leadID, models.ActivityNoteAdded, sl.note,
				createdAt.Add(5*time.Hour)); err != nil {
				return err
			}
		}

		// Quoted leads get the automatic follow-up sequence; make one of them
		// already due so the worker has something to do on `make dev`.
		if sl.status == models.StatusQuoted {
			offsets := []time.Duration{24 * time.Hour, 3 * 24 * time.Hour, 7 * 24 * time.Hour}
			bodies := []string{
				fmt.Sprintf("Hey %s, just checking if you had any questions about the quote from Keystone Window Pros.", firstName(sl.name)),
				fmt.Sprintf("Hey %s, wanted to follow up again. Are you still interested in moving forward?", firstName(sl.name)),
				fmt.Sprintf("Hey %s, no pressure, just wanted to see if you still needed help with %s.", firstName(sl.name), sl.service),
			}
			quotedAt := createdAt.Add(4 * time.Hour)
			for i, off := range offsets {
				scheduledFor := quotedAt.Add(off)
				status := models.FollowUpPending
				var sentAt *time.Time
				// Anything already past becomes "sent" history, except the
				// first past-due one for Mike, kept pending for the worker demo.
				if scheduledFor.Before(now) && !(sl.name == "Mike Brennan" && i == 1) {
					status = models.FollowUpSent
					t := scheduledFor
					sentAt = &t
				}
				if _, err := tx.Exec(ctx,
					`INSERT INTO followups (lead_id, scheduled_for, status, message_body, sent_at, created_at)
					 VALUES ($1, $2, $3, $4, $5, $6)`,
					leadID, scheduledFor, status, bodies[i], sentAt, quotedAt); err != nil {
					return err
				}
				if status == models.FollowUpSent {
					if _, err := tx.Exec(ctx,
						`INSERT INTO messages (lead_id, direction, channel, body, status, sent_at, created_at)
						 VALUES ($1, 'outbound', 'sms', $2, 'sent', $3, $3)`,
						leadID, bodies[i], scheduledFor); err != nil {
						return err
					}
					if err := seedActivity(ctx, tx, leadID, models.ActivityFollowUpSent,
						"Automatic follow-up sent via sms", scheduledFor); err != nil {
						return err
					}
				}
			}
			if err := seedActivity(ctx, tx, leadID, models.ActivityFollowUpScheduled,
				"3 automatic follow-ups scheduled (24 hours, 3 days, 7 days)", quotedAt); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx,
				`UPDATE leads SET next_follow_up_at = (
					SELECT min(scheduled_for) FROM followups WHERE lead_id = $1 AND status = 'pending'
				) WHERE id = $1`, leadID); err != nil {
				return err
			}
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}
	if log != nil {
		log.Info("seeded demo data",
			"login", DemoEmail, "password", DemoPassword,
			"quote_form", "/c/"+demoSlug+"/quote")
	}
	return nil
}

func seedActivity(ctx context.Context, tx pgx.Tx, leadID int64, typ, body string, at time.Time) error {
	_, err := tx.Exec(ctx,
		`INSERT INTO lead_activities (lead_id, type, body, created_at) VALUES ($1, $2, $3, $4)`,
		leadID, typ, body, at)
	return err
}

func firstName(full string) string {
	for i := 0; i < len(full); i++ {
		if full[i] == ' ' {
			return full[:i]
		}
	}
	return full
}
