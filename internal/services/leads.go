package services

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"contractorLeadGen/internal/models"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type LeadService struct {
	pool *pgxpool.Pool
}

const leadCols = `id, contractor_id, name, phone, email, service, description, address,
	preferred_contact_method, urgency, source, status, last_contacted_at, next_follow_up_at,
	created_at, updated_at`

func scanLead(row pgx.Row) (*models.Lead, error) {
	l := &models.Lead{}
	err := row.Scan(&l.ID, &l.ContractorID, &l.Name, &l.Phone, &l.Email, &l.Service,
		&l.Description, &l.Address, &l.PreferredContactMethod, &l.Urgency, &l.Source,
		&l.Status, &l.LastContactedAt, &l.NextFollowUpAt, &l.CreatedAt, &l.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return l, nil
}

type LeadInput struct {
	Name                   string
	Phone                  string
	Email                  string
	Service                string
	Description            string
	Address                string
	PreferredContactMethod string
	Urgency                string
	Source                 string
}

func (in *LeadInput) normalize() {
	in.Name = strings.TrimSpace(in.Name)
	in.Phone = strings.TrimSpace(in.Phone)
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	in.Service = strings.TrimSpace(in.Service)
	in.Description = strings.TrimSpace(in.Description)
	in.Address = strings.TrimSpace(in.Address)
	if !models.ValidContactMethod(in.PreferredContactMethod) {
		in.PreferredContactMethod = models.ContactPhone
	}
	if !models.ValidUrgency(in.Urgency) {
		in.Urgency = models.UrgencyResearching
	}
	if !models.ValidSource(in.Source) {
		in.Source = models.SourceOther
	}
}

// Create inserts a new lead with status "new" and logs the creation activity.
func (s *LeadService) Create(ctx context.Context, contractorID int64, in LeadInput) (*models.Lead, error) {
	in.normalize()

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	lead, err := scanLead(tx.QueryRow(ctx,
		`INSERT INTO leads (contractor_id, name, phone, email, service, description, address,
			preferred_contact_method, urgency, source)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		 RETURNING `+leadCols,
		contractorID, in.Name, in.Phone, in.Email, in.Service, in.Description, in.Address,
		in.PreferredContactMethod, in.Urgency, in.Source))
	if err != nil {
		return nil, err
	}

	if err := addActivity(ctx, tx, lead.ID, models.ActivityCreated,
		"Lead created via "+strings.ToLower(models.SourceLabel(in.Source))); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return lead, nil
}

// Get fetches a lead, scoped to the contractor so tenants cannot read each
// other's data.
func (s *LeadService) Get(ctx context.Context, contractorID, id int64) (*models.Lead, error) {
	return scanLead(s.pool.QueryRow(ctx,
		`SELECT `+leadCols+` FROM leads WHERE id = $1 AND contractor_id = $2`, id, contractorID))
}

type LeadFilter struct {
	Query   string
	Status  string
	Urgency string
	Source  string
	Sort    string // newest | oldest | followup
}

// List returns leads for the contractor matching the filter.
func (s *LeadService) List(ctx context.Context, contractorID int64, f LeadFilter) ([]models.Lead, error) {
	q := `SELECT ` + leadCols + ` FROM leads WHERE contractor_id = $1`
	args := []any{contractorID}

	if term := strings.TrimSpace(f.Query); term != "" {
		args = append(args, "%"+term+"%")
		n := len(args)
		q += fmt.Sprintf(` AND (name ILIKE $%d OR email ILIKE $%d OR phone ILIKE $%d OR service ILIKE $%d)`, n, n, n, n)
	}
	if models.ValidStatus(f.Status) {
		args = append(args, f.Status)
		q += fmt.Sprintf(` AND status = $%d`, len(args))
	}
	if models.ValidUrgency(f.Urgency) {
		args = append(args, f.Urgency)
		q += fmt.Sprintf(` AND urgency = $%d`, len(args))
	}
	if models.ValidSource(f.Source) {
		args = append(args, f.Source)
		q += fmt.Sprintf(` AND source = $%d`, len(args))
	}

	switch f.Sort {
	case "oldest":
		q += ` ORDER BY created_at ASC`
	case "followup":
		q += ` ORDER BY next_follow_up_at ASC NULLS LAST, created_at DESC`
	default:
		q += ` ORDER BY created_at DESC`
	}
	q += ` LIMIT 200`

	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var leads []models.Lead
	for rows.Next() {
		l, err := scanLead(rows)
		if err != nil {
			return nil, err
		}
		leads = append(leads, *l)
	}
	return leads, rows.Err()
}

type Stats struct {
	Total    int
	New      int
	Quoted   int
	Booked   int
	Lost     int
	DueToday int
}

func (s *LeadService) Stats(ctx context.Context, contractorID int64) (Stats, error) {
	var st Stats
	err := s.pool.QueryRow(ctx,
		`SELECT count(*),
			count(*) FILTER (WHERE status = 'new'),
			count(*) FILTER (WHERE status = 'quoted'),
			count(*) FILTER (WHERE status = 'booked'),
			count(*) FILTER (WHERE status = 'lost')
		 FROM leads WHERE contractor_id = $1`, contractorID,
	).Scan(&st.Total, &st.New, &st.Quoted, &st.Booked, &st.Lost)
	if err != nil {
		return st, err
	}
	err = s.pool.QueryRow(ctx,
		`SELECT count(*) FROM followups f
		 JOIN leads l ON l.id = f.lead_id
		 WHERE l.contractor_id = $1 AND f.status = 'pending'
		   AND f.scheduled_for < date_trunc('day', now()) + interval '1 day'`, contractorID,
	).Scan(&st.DueToday)
	return st, err
}

// RecentActivities returns the latest activity across all of a contractor's
// leads, with lead names attached.
func (s *LeadService) RecentActivities(ctx context.Context, contractorID int64, limit int) ([]models.LeadActivity, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT a.id, a.lead_id, a.type, a.body, a.created_at, l.name
		 FROM lead_activities a
		 JOIN leads l ON l.id = a.lead_id
		 WHERE l.contractor_id = $1
		 ORDER BY a.created_at DESC, a.id DESC
		 LIMIT $2`, contractorID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var acts []models.LeadActivity
	for rows.Next() {
		var a models.LeadActivity
		if err := rows.Scan(&a.ID, &a.LeadID, &a.Type, &a.Body, &a.CreatedAt, &a.LeadName); err != nil {
			return nil, err
		}
		acts = append(acts, a)
	}
	return acts, rows.Err()
}

// DueToday returns pending follow-ups due before end of today (including
// overdue ones), with lead names attached.
func (s *LeadService) DueToday(ctx context.Context, contractorID int64, limit int) ([]models.FollowUp, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT f.id, f.lead_id, f.scheduled_for, f.status, f.message_body, f.sent_at,
			f.canceled_at, f.created_at, l.name
		 FROM followups f
		 JOIN leads l ON l.id = f.lead_id
		 WHERE l.contractor_id = $1 AND f.status = 'pending'
		   AND f.scheduled_for < date_trunc('day', now()) + interval '1 day'
		 ORDER BY f.scheduled_for ASC
		 LIMIT $2`, contractorID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var fups []models.FollowUp
	for rows.Next() {
		var f models.FollowUp
		if err := rows.Scan(&f.ID, &f.LeadID, &f.ScheduledFor, &f.Status, &f.MessageBody,
			&f.SentAt, &f.CanceledAt, &f.CreatedAt, &f.LeadName); err != nil {
			return nil, err
		}
		fups = append(fups, f)
	}
	return fups, rows.Err()
}

// ChangeStatus updates a lead's status and applies side effects: marking
// contacted stamps last_contacted_at, quoting schedules the automatic
// follow-up sequence, and terminal statuses cancel pending follow-ups.
func (s *LeadService) ChangeStatus(ctx context.Context, contractorID, id int64, status string) (*models.Lead, error) {
	if !models.ValidStatus(status) {
		return nil, fmt.Errorf("invalid status %q", status)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	lead, err := scanLead(tx.QueryRow(ctx,
		`SELECT `+leadCols+` FROM leads WHERE id = $1 AND contractor_id = $2 FOR UPDATE`,
		id, contractorID))
	if err != nil {
		return nil, err
	}
	if lead.Status == status {
		return lead, nil
	}
	oldStatus := lead.Status

	if _, err := tx.Exec(ctx,
		`UPDATE leads SET status = $2, updated_at = now() WHERE id = $1`, id, status); err != nil {
		return nil, err
	}
	if status == models.StatusContacted {
		if _, err := tx.Exec(ctx,
			`UPDATE leads SET last_contacted_at = now() WHERE id = $1`, id); err != nil {
			return nil, err
		}
	}

	if err := addActivity(ctx, tx, id, models.ActivityStatusChanged,
		fmt.Sprintf("Status changed from %s to %s", models.StatusLabel(oldStatus), models.StatusLabel(status))); err != nil {
		return nil, err
	}

	switch status {
	case models.StatusQuoted:
		var businessName string
		if err := tx.QueryRow(ctx,
			`SELECT business_name FROM contractors WHERE id = $1`, contractorID,
		).Scan(&businessName); err != nil {
			return nil, err
		}
		if err := scheduleQuoteFollowUps(ctx, tx, lead, businessName); err != nil {
			return nil, err
		}
	case models.StatusBooked, models.StatusCompleted, models.StatusLost:
		if err := cancelPendingFollowUps(ctx, tx, id); err != nil {
			return nil, err
		}
	}

	updated, err := scanLead(tx.QueryRow(ctx,
		`SELECT `+leadCols+` FROM leads WHERE id = $1`, id))
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return updated, nil
}

// AddNote stores an internal note and mirrors it into the activity timeline.
func (s *LeadService) AddNote(ctx context.Context, contractorID, leadID int64, body string) error {
	body = strings.TrimSpace(body)
	if body == "" {
		return errors.New("note cannot be empty")
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if err := lockLead(ctx, tx, contractorID, leadID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO lead_notes (lead_id, body) VALUES ($1, $2)`, leadID, body); err != nil {
		return err
	}
	if err := addActivity(ctx, tx, leadID, models.ActivityNoteAdded, body); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *LeadService) Activities(ctx context.Context, contractorID, leadID int64) ([]models.LeadActivity, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT a.id, a.lead_id, a.type, a.body, a.created_at
		 FROM lead_activities a
		 JOIN leads l ON l.id = a.lead_id
		 WHERE a.lead_id = $1 AND l.contractor_id = $2
		 ORDER BY a.created_at DESC, a.id DESC`, leadID, contractorID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var acts []models.LeadActivity
	for rows.Next() {
		var a models.LeadActivity
		if err := rows.Scan(&a.ID, &a.LeadID, &a.Type, &a.Body, &a.CreatedAt); err != nil {
			return nil, err
		}
		acts = append(acts, a)
	}
	return acts, rows.Err()
}

func (s *LeadService) Messages(ctx context.Context, contractorID, leadID int64) ([]models.Message, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT m.id, m.lead_id, m.direction, m.channel, m.body, m.status, m.sent_at, m.created_at
		 FROM messages m
		 JOIN leads l ON l.id = m.lead_id
		 WHERE m.lead_id = $1 AND l.contractor_id = $2
		 ORDER BY m.created_at DESC, m.id DESC`, leadID, contractorID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var msgs []models.Message
	for rows.Next() {
		var m models.Message
		if err := rows.Scan(&m.ID, &m.LeadID, &m.Direction, &m.Channel, &m.Body, &m.Status,
			&m.SentAt, &m.CreatedAt); err != nil {
			return nil, err
		}
		msgs = append(msgs, m)
	}
	return msgs, rows.Err()
}

// FollowUps returns all follow-ups for a lead, soonest pending first.
func (s *LeadService) FollowUps(ctx context.Context, contractorID, leadID int64) ([]models.FollowUp, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT f.id, f.lead_id, f.scheduled_for, f.status, f.message_body, f.sent_at,
			f.canceled_at, f.created_at
		 FROM followups f
		 JOIN leads l ON l.id = f.lead_id
		 WHERE f.lead_id = $1 AND l.contractor_id = $2
		 ORDER BY f.scheduled_for ASC`, leadID, contractorID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var fups []models.FollowUp
	for rows.Next() {
		var f models.FollowUp
		if err := rows.Scan(&f.ID, &f.LeadID, &f.ScheduledFor, &f.Status, &f.MessageBody,
			&f.SentAt, &f.CanceledAt, &f.CreatedAt); err != nil {
			return nil, err
		}
		fups = append(fups, f)
	}
	return fups, rows.Err()
}

// SendManualFollowUp records an on-demand follow-up message, logs the
// activity, stamps last_contacted_at, then dispatches through the sender.
func (s *LeadService) SendManualFollowUp(ctx context.Context, contractor *models.Contractor, leadID int64, sender MessageSender) (*models.Lead, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	lead, err := scanLead(tx.QueryRow(ctx,
		`SELECT `+leadCols+` FROM leads WHERE id = $1 AND contractor_id = $2 FOR UPDATE`,
		leadID, contractor.ID))
	if err != nil {
		return nil, err
	}

	channel, to, err := PickChannel(lead)
	if err != nil {
		return nil, err
	}
	body := fmt.Sprintf("Hey %s, just following up from %s. Let us know if you have any questions or if you're ready to move forward!",
		firstName(lead.Name), contractor.BusinessName)

	if err := recordMessage(ctx, tx, leadID, channel, body); err != nil {
		return nil, err
	}
	if err := addActivity(ctx, tx, leadID, models.ActivityFollowUpSent,
		"Manual follow-up sent via "+channel); err != nil {
		return nil, err
	}
	lead, err = scanLead(tx.QueryRow(ctx,
		`UPDATE leads SET last_contacted_at = now(), updated_at = now() WHERE id = $1 RETURNING `+leadCols, leadID))
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	deliver(sender, channel, to, "Following up on your quote from "+contractor.BusinessName, body)
	return lead, nil
}

// RequestReview sends the review request message for a completed job.
func (s *LeadService) RequestReview(ctx context.Context, contractor *models.Contractor, leadID int64, sender MessageSender) (*models.Lead, error) {
	if strings.TrimSpace(contractor.ReviewLink) == "" {
		return nil, ErrNoReviewLink
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	lead, err := scanLead(tx.QueryRow(ctx,
		`SELECT `+leadCols+` FROM leads WHERE id = $1 AND contractor_id = $2 FOR UPDATE`,
		leadID, contractor.ID))
	if err != nil {
		return nil, err
	}

	channel, to, err := PickChannel(lead)
	if err != nil {
		return nil, err
	}
	body := fmt.Sprintf("Thanks for choosing %s. If you were happy with the work, would you mind leaving us a quick review here: %s",
		contractor.BusinessName, contractor.ReviewLink)

	if err := recordMessage(ctx, tx, leadID, channel, body); err != nil {
		return nil, err
	}
	if err := addActivity(ctx, tx, leadID, models.ActivityReviewRequested,
		"Review request sent via "+channel); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	deliver(sender, channel, to, "How was your experience with "+contractor.BusinessName+"?", body)
	return lead, nil
}

// CancelFollowUp cancels a pending follow-up and returns the lead it belonged
// to. It also recomputes the lead's next_follow_up_at.
func (s *LeadService) CancelFollowUp(ctx context.Context, contractorID, followUpID int64) (int64, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)

	var leadID int64
	err = tx.QueryRow(ctx,
		`UPDATE followups f SET status = 'canceled', canceled_at = now()
		 FROM leads l
		 WHERE f.id = $1 AND f.lead_id = l.id AND l.contractor_id = $2 AND f.status = 'pending'
		 RETURNING f.lead_id`, followUpID, contractorID,
	).Scan(&leadID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}

	if err := recomputeNextFollowUp(ctx, tx, leadID); err != nil {
		return 0, err
	}
	if err := addActivity(ctx, tx, leadID, models.ActivityFollowUpCanceled,
		"Scheduled follow-up canceled"); err != nil {
		return 0, err
	}
	return leadID, tx.Commit(ctx)
}

// RecordMessage inserts an outbound message record (used for the public form
// confirmation message).
func (s *LeadService) RecordMessage(ctx context.Context, leadID int64, channel, body string) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO messages (lead_id, direction, channel, body, status, sent_at)
		 VALUES ($1, 'outbound', $2, $3, 'sent', now())`, leadID, channel, body)
	return err
}

// PickChannel chooses the delivery channel and destination for a lead based
// on their preferred contact method, falling back to whatever exists.
func PickChannel(lead *models.Lead) (channel, to string, err error) {
	switch {
	case lead.PreferredContactMethod == models.ContactEmail && lead.Email != "":
		return "email", lead.Email, nil
	case lead.Phone != "":
		return "sms", lead.Phone, nil
	case lead.Email != "":
		return "email", lead.Email, nil
	default:
		return "", "", ErrNoContactInfo
	}
}

func firstName(full string) string {
	if i := strings.IndexByte(strings.TrimSpace(full), ' '); i > 0 {
		return strings.TrimSpace(full)[:i]
	}
	return strings.TrimSpace(full)
}

func lockLead(ctx context.Context, tx pgx.Tx, contractorID, leadID int64) error {
	var id int64
	err := tx.QueryRow(ctx,
		`SELECT id FROM leads WHERE id = $1 AND contractor_id = $2 FOR UPDATE`,
		leadID, contractorID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func addActivity(ctx context.Context, tx pgx.Tx, leadID int64, typ, body string) error {
	_, err := tx.Exec(ctx,
		`INSERT INTO lead_activities (lead_id, type, body) VALUES ($1, $2, $3)`, leadID, typ, body)
	return err
}

func recordMessage(ctx context.Context, tx pgx.Tx, leadID int64, channel, body string) error {
	_, err := tx.Exec(ctx,
		`INSERT INTO messages (lead_id, direction, channel, body, status, sent_at)
		 VALUES ($1, 'outbound', $2, $3, 'sent', now())`, leadID, channel, body)
	return err
}

func recomputeNextFollowUp(ctx context.Context, tx pgx.Tx, leadID int64) error {
	_, err := tx.Exec(ctx,
		`UPDATE leads SET next_follow_up_at = (
			SELECT min(scheduled_for) FROM followups WHERE lead_id = $1 AND status = 'pending'
		), updated_at = now() WHERE id = $1`, leadID)
	return err
}

// deliver sends through the MessageSender. Delivery failures are logged by
// the sender implementations; the database records remain the source of truth.
func deliver(sender MessageSender, channel, to, subject, body string) {
	if sender == nil {
		return
	}
	var err error
	if channel == "email" {
		err = sender.SendEmail(to, subject, body)
	} else {
		err = sender.SendSMS(to, body)
	}
	_ = err // Dev sender never fails; real providers should add retry/queueing.
}
