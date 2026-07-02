package services

import (
	"context"
	"fmt"
	"time"

	"contractorLeadGen/internal/models"

	"github.com/jackc/pgx/v5"
)

// quoteFollowUpStep describes one message in the automatic post-quote
// follow-up sequence.
type quoteFollowUpStep struct {
	After time.Duration
	Body  string
}

func quoteFollowUpSteps(leadName, businessName, service string) []quoteFollowUpStep {
	name := firstName(leadName)
	if service == "" {
		service = "your project"
	}
	return []quoteFollowUpStep{
		{
			After: 24 * time.Hour,
			Body:  fmt.Sprintf("Hey %s, just checking if you had any questions about the quote from %s.", name, businessName),
		},
		{
			After: 3 * 24 * time.Hour,
			Body:  fmt.Sprintf("Hey %s, wanted to follow up again. Are you still interested in moving forward?", name),
		},
		{
			After: 7 * 24 * time.Hour,
			Body:  fmt.Sprintf("Hey %s, no pressure, just wanted to see if you still needed help with %s.", name, service),
		},
	}
}

// scheduleQuoteFollowUps cancels any prior pending follow-ups (a re-quote
// restarts the sequence) and schedules the 24h / 3d / 7d messages.
func scheduleQuoteFollowUps(ctx context.Context, tx pgx.Tx, lead *models.Lead, businessName string) error {
	if _, err := tx.Exec(ctx,
		`UPDATE followups SET status = 'canceled', canceled_at = now()
		 WHERE lead_id = $1 AND status = 'pending'`, lead.ID); err != nil {
		return err
	}

	now := time.Now()
	for _, step := range quoteFollowUpSteps(lead.Name, businessName, lead.Service) {
		if _, err := tx.Exec(ctx,
			`INSERT INTO followups (lead_id, scheduled_for, message_body) VALUES ($1, $2, $3)`,
			lead.ID, now.Add(step.After), step.Body); err != nil {
			return err
		}
	}

	if err := recomputeNextFollowUp(ctx, tx, lead.ID); err != nil {
		return err
	}
	return addActivity(ctx, tx, lead.ID, models.ActivityFollowUpScheduled,
		"3 automatic follow-ups scheduled (24 hours, 3 days, 7 days)")
}

// cancelPendingFollowUps cancels all pending follow-ups for a lead, used when
// a lead reaches a terminal status.
func cancelPendingFollowUps(ctx context.Context, tx pgx.Tx, leadID int64) error {
	tag, err := tx.Exec(ctx,
		`UPDATE followups SET status = 'canceled', canceled_at = now()
		 WHERE lead_id = $1 AND status = 'pending'`, leadID)
	if err != nil {
		return err
	}
	if err := recomputeNextFollowUp(ctx, tx, leadID); err != nil {
		return err
	}
	if tag.RowsAffected() > 0 {
		return addActivity(ctx, tx, leadID, models.ActivityFollowUpCanceled,
			fmt.Sprintf("%d pending follow-up(s) canceled", tag.RowsAffected()))
	}
	return nil
}
