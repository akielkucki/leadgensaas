package models

import "time"

type User struct {
	ID           int64
	Email        string
	PasswordHash string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

type Contractor struct {
	ID           int64
	UserID       int64
	BusinessName string
	Slug         string
	OwnerName    string
	Phone        string
	Email        string
	WebsiteURL   string
	ReviewLink   string
	Trade        string
	ServiceArea  string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

type Lead struct {
	ID                     int64
	ContractorID           int64
	Name                   string
	Phone                  string
	Email                  string
	Service                string
	Description            string
	Address                string
	PreferredContactMethod string
	Urgency                string
	Source                 string
	Status                 string
	LastContactedAt        *time.Time
	NextFollowUpAt         *time.Time
	CreatedAt              time.Time
	UpdatedAt              time.Time
}

type LeadNote struct {
	ID        int64
	LeadID    int64
	Body      string
	CreatedAt time.Time
}

type LeadActivity struct {
	ID        int64
	LeadID    int64
	Type      string
	Body      string
	CreatedAt time.Time
	// LeadName is populated by joined queries (e.g. dashboard feed).
	LeadName string
}

type Message struct {
	ID        int64
	LeadID    int64
	Direction string
	Channel   string
	Body      string
	Status    string
	SentAt    *time.Time
	CreatedAt time.Time
}

type FollowUp struct {
	ID           int64
	LeadID       int64
	ScheduledFor time.Time
	Status       string
	MessageBody  string
	SentAt       *time.Time
	CanceledAt   *time.Time
	CreatedAt    time.Time
	// LeadName is populated by joined queries (e.g. dashboard due list).
	LeadName string
}

// Lead statuses.
const (
	StatusNew        = "new"
	StatusContacted  = "contacted"
	StatusQuoted     = "quoted"
	StatusFollowedUp = "followed_up"
	StatusBooked     = "booked"
	StatusCompleted  = "completed"
	StatusLost       = "lost"
)

var LeadStatuses = []string{
	StatusNew, StatusContacted, StatusQuoted, StatusFollowedUp,
	StatusBooked, StatusCompleted, StatusLost,
}

var statusLabels = map[string]string{
	StatusNew:        "New",
	StatusContacted:  "Contacted",
	StatusQuoted:     "Quoted",
	StatusFollowedUp: "Followed Up",
	StatusBooked:     "Booked",
	StatusCompleted:  "Completed",
	StatusLost:       "Lost",
}

func StatusLabel(s string) string { return labelOr(statusLabels, s) }

func ValidStatus(s string) bool { _, ok := statusLabels[s]; return ok }

// Urgency values.
const (
	UrgencyASAP        = "asap"
	UrgencyThisWeek    = "this_week"
	UrgencyThisMonth   = "this_month"
	UrgencyResearching = "researching"
)

var Urgencies = []string{UrgencyASAP, UrgencyThisWeek, UrgencyThisMonth, UrgencyResearching}

var urgencyLabels = map[string]string{
	UrgencyASAP:        "ASAP",
	UrgencyThisWeek:    "This week",
	UrgencyThisMonth:   "This month",
	UrgencyResearching: "Just researching",
}

func UrgencyLabel(s string) string { return labelOr(urgencyLabels, s) }

func ValidUrgency(s string) bool { _, ok := urgencyLabels[s]; return ok }

// Lead sources.
const (
	SourceWebsite  = "website"
	SourceManual   = "manual"
	SourcePhone    = "phone"
	SourceFacebook = "facebook"
	SourceGoogle   = "google"
	SourceReferral = "referral"
	SourceOther    = "other"
)

var Sources = []string{
	SourceWebsite, SourceManual, SourcePhone, SourceFacebook,
	SourceGoogle, SourceReferral, SourceOther,
}

var sourceLabels = map[string]string{
	SourceWebsite:  "Website form",
	SourceManual:   "Manual entry",
	SourcePhone:    "Phone call",
	SourceFacebook: "Facebook",
	SourceGoogle:   "Google Business Profile",
	SourceReferral: "Referral",
	SourceOther:    "Other",
}

func SourceLabel(s string) string { return labelOr(sourceLabels, s) }

func ValidSource(s string) bool { _, ok := sourceLabels[s]; return ok }

// Preferred contact methods.
const (
	ContactPhone = "phone"
	ContactText  = "text"
	ContactEmail = "email"
)

var ContactMethods = []string{ContactPhone, ContactText, ContactEmail}

var contactLabels = map[string]string{
	ContactPhone: "Phone call",
	ContactText:  "Text message",
	ContactEmail: "Email",
}

func ContactMethodLabel(s string) string { return labelOr(contactLabels, s) }

func ValidContactMethod(s string) bool { _, ok := contactLabels[s]; return ok }

// Activity types.
const (
	ActivityCreated           = "created"
	ActivityStatusChanged     = "status_changed"
	ActivityNoteAdded         = "note_added"
	ActivityFollowUpSent      = "followup_sent"
	ActivityFollowUpScheduled = "followup_scheduled"
	ActivityFollowUpCanceled  = "followup_canceled"
	ActivityReviewRequested   = "review_requested"
	ActivityMessageSent       = "message_sent"
)

var activityLabels = map[string]string{
	ActivityCreated:           "Lead created",
	ActivityStatusChanged:     "Status changed",
	ActivityNoteAdded:         "Note added",
	ActivityFollowUpSent:      "Follow-up sent",
	ActivityFollowUpScheduled: "Follow-ups scheduled",
	ActivityFollowUpCanceled:  "Follow-ups canceled",
	ActivityReviewRequested:   "Review requested",
	ActivityMessageSent:       "Message sent",
}

func ActivityLabel(s string) string { return labelOr(activityLabels, s) }

// Follow-up statuses.
const (
	FollowUpPending  = "pending"
	FollowUpSent     = "sent"
	FollowUpCanceled = "canceled"
)

// Common trades offered in the registration form.
var Trades = []string{
	"Roofing",
	"Windows & Doors",
	"HVAC",
	"Plumbing",
	"Electrical",
	"Landscaping",
	"Pressure Washing",
	"Auto Detailing",
	"Painting",
	"Flooring",
	"General Contracting",
	"Other",
}

func labelOr(m map[string]string, key string) string {
	if v, ok := m[key]; ok {
		return v
	}
	return key
}
