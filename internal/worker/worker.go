// Package worker runs the background follow-up dispatcher.
package worker

import (
	"context"
	"log/slog"
	"time"

	"contractorLeadGen/internal/models"
	"contractorLeadGen/internal/services"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Worker struct {
	Pool     *pgxpool.Pool
	Sender   services.MessageSender
	Log      *slog.Logger
	Interval time.Duration
}

// Run processes due follow-ups on a fixed interval until ctx is canceled.
func (w *Worker) Run(ctx context.Context) {
	interval := w.Interval
	if interval <= 0 {
		interval = time.Minute
	}
	w.Log.Info("follow-up worker started", "interval", interval.String())

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		if n, err := w.ProcessDue(ctx); err != nil {
			if ctx.Err() != nil {
				return
			}
			w.Log.Error("processing due follow-ups failed", "error", err)
		} else if n > 0 {
			w.Log.Info("processed due follow-ups", "count", n)
		}

		select {
		case <-ctx.Done():
			w.Log.Info("follow-up worker stopped")
			return
		case <-ticker.C:
		}
	}
}

type dueFollowUp struct {
	ID           int64
	LeadID       int64
	Body         string
	Lead         models.Lead
	BusinessName string
}

// ProcessDue claims and sends all pending follow-ups whose time has come.
// Rows are claimed with FOR UPDATE SKIP LOCKED and marked sent in the same
// transaction as the message/activity records, so a follow-up can never be
// dispatched twice — even with multiple app instances running.
func (w *Worker) ProcessDue(ctx context.Context) (int, error) {
	tx, err := w.Pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)

	rows, err := tx.Query(ctx,
		`SELECT f.id, f.lead_id, f.message_body,
			l.name, l.phone, l.email, l.preferred_contact_method,
			c.business_name
		 FROM followups f
		 JOIN leads l ON l.id = f.lead_id
		 JOIN contractors c ON c.id = l.contractor_id
		 WHERE f.status = 'pending' AND f.scheduled_for <= now()
		 ORDER BY f.scheduled_for
		 FOR UPDATE OF f SKIP LOCKED
		 LIMIT 25`)
	if err != nil {
		return 0, err
	}

	var due []dueFollowUp
	for rows.Next() {
		var d dueFollowUp
		if err := rows.Scan(&d.ID, &d.LeadID, &d.Body,
			&d.Lead.Name, &d.Lead.Phone, &d.Lead.Email, &d.Lead.PreferredContactMethod,
			&d.BusinessName); err != nil {
			rows.Close()
			return 0, err
		}
		due = append(due, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if len(due) == 0 {
		return 0, nil
	}

	type delivery struct {
		channel, to, subject, body string
	}
	var deliveries []delivery

	for _, d := range due {
		if _, err := tx.Exec(ctx,
			`UPDATE followups SET status = 'sent', sent_at = now() WHERE id = $1`, d.ID); err != nil {
			return 0, err
		}

		channel, to, chErr := services.PickChannel(&d.Lead)
		if chErr != nil {
			// No way to reach this lead; mark sent above so we don't retry
			// forever, and note it in the timeline.
			if _, err := tx.Exec(ctx,
				`INSERT INTO lead_activities (lead_id, type, body) VALUES ($1, $2, $3)`,
				d.LeadID, models.ActivityFollowUpSent,
				"Automatic follow-up skipped: lead has no contact info"); err != nil {
				return 0, err
			}
			continue
		}

		if _, err := tx.Exec(ctx,
			`INSERT INTO messages (lead_id, direction, channel, body, status, sent_at)
			 VALUES ($1, 'outbound', $2, $3, 'sent', now())`, d.LeadID, channel, d.Body); err != nil {
			return 0, err
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO lead_activities (lead_id, type, body) VALUES ($1, $2, $3)`,
			d.LeadID, models.ActivityFollowUpSent, "Automatic follow-up sent via "+channel); err != nil {
			return 0, err
		}
		if _, err := tx.Exec(ctx,
			`UPDATE leads SET last_contacted_at = now(),
				next_follow_up_at = (SELECT min(scheduled_for) FROM followups WHERE lead_id = $1 AND status = 'pending'),
				updated_at = now()
			 WHERE id = $1`, d.LeadID); err != nil {
			return 0, err
		}

		deliveries = append(deliveries, delivery{
			channel: channel,
			to:      to,
			subject: "Following up on your quote from " + d.BusinessName,
			body:    d.Body,
		})
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}

	// Dispatch after commit so a crash mid-batch can never double-send.
	for _, dl := range deliveries {
		var err error
		if dl.channel == "email" {
			err = w.Sender.SendEmail(dl.to, dl.subject, dl.body)
		} else {
			err = w.Sender.SendSMS(dl.to, dl.body)
		}
		if err != nil {
			w.Log.Error("follow-up delivery failed", "to", dl.to, "channel", dl.channel, "error", err)
		}
	}
	return len(due), nil
}
