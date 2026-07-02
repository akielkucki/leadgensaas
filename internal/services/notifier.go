package services

import (
	"fmt"
	"log/slog"

	"contractorLeadGen/internal/models"
)

// Notifier sends transactional notifications around new leads: a confirmation
// to the customer and an alert to the contractor.
type Notifier struct {
	Sender MessageSender
	AppURL string
	Log    *slog.Logger
}

// ConfirmLead sends the "we got your request" message to the customer and
// returns the channel and body used so the caller can record it.
func (n *Notifier) ConfirmLead(contractor *models.Contractor, lead *models.Lead) (channel, body string, err error) {
	channel, to, err := PickChannel(lead)
	if err != nil {
		return "", "", err
	}
	service := lead.Service
	if service == "" {
		service = "your project"
	}
	body = fmt.Sprintf("Hi %s, thanks for reaching out to %s! We received your request for %s and will get back to you shortly.",
		firstName(lead.Name), contractor.BusinessName, service)

	if channel == "email" {
		err = n.Sender.SendEmail(to, "We received your quote request — "+contractor.BusinessName, body)
	} else {
		err = n.Sender.SendSMS(to, body)
	}
	return channel, body, err
}

// AlertContractor notifies the contractor that a new lead came in.
func (n *Notifier) AlertContractor(contractor *models.Contractor, lead *models.Lead) {
	leadURL := fmt.Sprintf("%s/leads/%d", n.AppURL, lead.ID)
	body := fmt.Sprintf("New lead: %s needs %s (%s). Contact: %s %s. View: %s",
		lead.Name, lead.Service, models.UrgencyLabel(lead.Urgency), lead.Phone, lead.Email, leadURL)

	var err error
	if contractor.Email != "" {
		err = n.Sender.SendEmail(contractor.Email, "New lead: "+lead.Name+" — "+lead.Service, body)
	} else if contractor.Phone != "" {
		err = n.Sender.SendSMS(contractor.Phone, body)
	}
	if err != nil && n.Log != nil {
		n.Log.Error("failed to alert contractor of new lead", "lead_id", lead.ID, "error", err)
	}
}
