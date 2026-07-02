package handlers

import (
	"errors"
	"net/http"
	"strings"

	"contractorLeadGen/internal/models"
	"contractorLeadGen/internal/services"
	"contractorLeadGen/internal/views"

	"github.com/go-chi/chi/v5"
)

func (h *Handlers) publicContractor(w http.ResponseWriter, r *http.Request) *models.Contractor {
	slug := chi.URLParam(r, "slug")
	c, err := h.Svcs.Contractors.GetBySlug(r.Context(), slug)
	if err != nil {
		if errors.Is(err, services.ErrNotFound) {
			h.renderError(w, r, http.StatusNotFound, "This quote form doesn't exist")
		} else {
			h.serverError(w, r, err)
		}
		return nil
	}
	return c
}

func (h *Handlers) quoteForm(w http.ResponseWriter, r *http.Request) {
	c := h.publicContractor(w, r)
	if c == nil {
		return
	}
	h.Views.Render(w, http.StatusOK, "quote", &views.Page{
		Title: "Request a quote — " + c.BusinessName,
		Data: map[string]any{
			"C":      c,
			"Errors": map[string]string{},
			"Form":   map[string]string{},
		},
	})
}

func (h *Handlers) quoteSubmit(w http.ResponseWriter, r *http.Request) {
	c := h.publicContractor(w, r)
	if c == nil {
		return
	}

	form := map[string]string{
		"name":                     strings.TrimSpace(r.PostFormValue("name")),
		"phone":                    strings.TrimSpace(r.PostFormValue("phone")),
		"email":                    strings.TrimSpace(r.PostFormValue("email")),
		"service":                  strings.TrimSpace(r.PostFormValue("service")),
		"description":              strings.TrimSpace(r.PostFormValue("description")),
		"address":                  strings.TrimSpace(r.PostFormValue("address")),
		"preferred_contact_method": r.PostFormValue("preferred_contact_method"),
		"urgency":                  r.PostFormValue("urgency"),
	}

	errs := map[string]string{}
	if form["name"] == "" {
		errs["name"] = "Please tell us your name."
	}
	if form["phone"] == "" && form["email"] == "" {
		errs["contact"] = "Please provide a phone number or an email."
	}
	if form["service"] == "" {
		errs["service"] = "Please tell us what you need."
	}
	if len(errs) > 0 {
		h.Views.Render(w, http.StatusUnprocessableEntity, "quote", &views.Page{
			Title: "Request a quote — " + c.BusinessName,
			Data:  map[string]any{"C": c, "Errors": errs, "Form": form},
		})
		return
	}

	lead, err := h.Svcs.Leads.Create(r.Context(), c.ID, services.LeadInput{
		Name:                   form["name"],
		Phone:                  form["phone"],
		Email:                  form["email"],
		Service:                form["service"],
		Description:            form["description"],
		Address:                form["address"],
		PreferredContactMethod: form["preferred_contact_method"],
		Urgency:                form["urgency"],
		Source:                 models.SourceWebsite,
	})
	if err != nil {
		h.serverError(w, r, err)
		return
	}

	// Confirmation to the customer + alert to the contractor. Failures here
	// are logged but never block the lead from being captured.
	if channel, body, err := h.Notifier.ConfirmLead(c, lead); err == nil {
		if err := h.Svcs.Leads.RecordMessage(r.Context(), lead.ID, channel, body); err != nil {
			h.Log.Error("recording confirmation message failed", "lead_id", lead.ID, "error", err)
		}
	} else {
		h.Log.Error("sending lead confirmation failed", "lead_id", lead.ID, "error", err)
	}
	h.Notifier.AlertContractor(c, lead)

	h.Views.Render(w, http.StatusOK, "quote_done", &views.Page{
		Title: "Request received — " + c.BusinessName,
		Data:  map[string]any{"C": c, "Name": firstWord(form["name"])},
	})
}

func firstWord(s string) string {
	if i := strings.IndexByte(s, ' '); i > 0 {
		return s[:i]
	}
	return s
}
