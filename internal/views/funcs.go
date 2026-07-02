package views

import (
	"fmt"
	"html/template"
	"time"

	"contractorLeadGen/internal/models"
)

func Funcs() template.FuncMap {
	return template.FuncMap{
		"statusLabel":   models.StatusLabel,
		"statusBadge":   StatusBadgeClass,
		"urgencyLabel":  models.UrgencyLabel,
		"urgencyBadge":  UrgencyBadgeClass,
		"sourceLabel":   models.SourceLabel,
		"contactLabel":  models.ContactMethodLabel,
		"activityDot":   ActivityDotClass,
		"activityLabel": models.ActivityLabel,
		// actionStatuses drives the "Mark …" buttons on the lead detail page.
		"actionStatuses": func() []string {
			return []string{
				models.StatusContacted, models.StatusQuoted, models.StatusBooked,
				models.StatusCompleted, models.StatusLost,
			}
		},
		"timeago":  TimeAgo,
		"date":     func(t time.Time) string { return t.Local().Format("Jan 2, 2006") },
		"datetime": func(t time.Time) string { return t.Local().Format("Jan 2, 3:04 PM") },
		"deref": func(t *time.Time) time.Time {
			if t == nil {
				return time.Time{}
			}
			return *t
		},
		"dict":      Dict,
		"statuses":  func() []string { return models.LeadStatuses },
		"urgencies": func() []string { return models.Urgencies },
		"sources":   func() []string { return models.Sources },
		"contacts":  func() []string { return models.ContactMethods },
		"trades":    func() []string { return models.Trades },
	}
}

// StatusBadgeClass returns Tailwind classes for a lead status badge.
func StatusBadgeClass(status string) string {
	switch status {
	case models.StatusNew:
		return "bg-blue-50 text-blue-700 ring-1 ring-inset ring-blue-600/20"
	case models.StatusContacted:
		return "bg-violet-50 text-violet-700 ring-1 ring-inset ring-violet-600/20"
	case models.StatusQuoted:
		return "bg-amber-50 text-amber-700 ring-1 ring-inset ring-amber-600/20"
	case models.StatusFollowedUp:
		return "bg-sky-50 text-sky-700 ring-1 ring-inset ring-sky-600/20"
	case models.StatusBooked:
		return "bg-green-50 text-green-700 ring-1 ring-inset ring-green-600/20"
	case models.StatusCompleted:
		return "bg-emerald-50 text-emerald-700 ring-1 ring-inset ring-emerald-600/20"
	case models.StatusLost:
		return "bg-slate-100 text-slate-500 ring-1 ring-inset ring-slate-500/20"
	default:
		return "bg-slate-100 text-slate-600 ring-1 ring-inset ring-slate-500/20"
	}
}

// UrgencyBadgeClass returns Tailwind classes for an urgency badge.
func UrgencyBadgeClass(urgency string) string {
	switch urgency {
	case models.UrgencyASAP:
		return "bg-red-50 text-red-700 ring-1 ring-inset ring-red-600/20"
	case models.UrgencyThisWeek:
		return "bg-amber-50 text-amber-700 ring-1 ring-inset ring-amber-600/20"
	case models.UrgencyThisMonth:
		return "bg-sky-50 text-sky-700 ring-1 ring-inset ring-sky-600/20"
	default:
		return "bg-slate-100 text-slate-600 ring-1 ring-inset ring-slate-500/20"
	}
}

// ActivityDotClass returns the timeline dot color for an activity type.
func ActivityDotClass(typ string) string {
	switch typ {
	case models.ActivityCreated:
		return "bg-blue-500"
	case models.ActivityStatusChanged:
		return "bg-violet-500"
	case models.ActivityNoteAdded:
		return "bg-slate-400"
	case models.ActivityFollowUpSent, models.ActivityMessageSent:
		return "bg-green-500"
	case models.ActivityFollowUpScheduled:
		return "bg-amber-500"
	case models.ActivityFollowUpCanceled:
		return "bg-slate-300"
	case models.ActivityReviewRequested:
		return "bg-emerald-500"
	default:
		return "bg-slate-400"
	}
}

// TimeAgo renders a compact human duration, past ("2h ago") or future
// ("in 3 days").
func TimeAgo(t time.Time) string {
	d := time.Since(t)
	future := d < 0
	if future {
		d = -d
	}

	var s string
	switch {
	case d < time.Minute:
		s = "moments"
	case d < time.Hour:
		s = fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		s = fmt.Sprintf("%dh", int(d.Hours()))
	case d < 48*time.Hour:
		s = "1 day"
	case d < 30*24*time.Hour:
		s = fmt.Sprintf("%d days", int(d.Hours()/24))
	default:
		return t.Local().Format("Jan 2, 2006")
	}

	if future {
		return "in " + s
	}
	if s == "moments" {
		return "just now"
	}
	return s + " ago"
}

// Dict builds a map from alternating key/value pairs for passing multiple
// values into a partial.
func Dict(pairs ...any) (map[string]any, error) {
	if len(pairs)%2 != 0 {
		return nil, fmt.Errorf("dict requires an even number of arguments")
	}
	m := make(map[string]any, len(pairs)/2)
	for i := 0; i < len(pairs); i += 2 {
		key, ok := pairs[i].(string)
		if !ok {
			return nil, fmt.Errorf("dict keys must be strings")
		}
		m[key] = pairs[i+1]
	}
	return m, nil
}
