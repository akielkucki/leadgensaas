package handlers

import (
	"fmt"
	"net/http"
	"strings"

	"contractorLeadGen/internal/middleware"
	"contractorLeadGen/internal/models"
	"contractorLeadGen/internal/services"
)

// leadsTableData feeds the leads_table partial.
type leadsTableData struct {
	Leads    []models.Lead
	Filtered bool
}

func (h *Handlers) leadsIndex(w http.ResponseWriter, r *http.Request) {
	c := middleware.ContractorFrom(r.Context())
	q := r.URL.Query()
	filter := services.LeadFilter{
		Query:   q.Get("q"),
		Status:  q.Get("status"),
		Urgency: q.Get("urgency"),
		Source:  q.Get("source"),
		Sort:    q.Get("sort"),
	}
	if filter.Sort == "" {
		filter.Sort = "newest"
	}

	leads, err := h.Svcs.Leads.List(r.Context(), c.ID, filter)
	if err != nil {
		h.serverError(w, r, err)
		return
	}

	table := leadsTableData{
		Leads:    leads,
		Filtered: filter.Query != "" || filter.Status != "" || filter.Urgency != "" || filter.Source != "",
	}

	// HTMX filter/search requests only need the table fragment.
	if isHTMX(r) {
		h.Views.RenderPartial(w, http.StatusOK, "leads_table", table)
		return
	}

	h.Views.Render(w, http.StatusOK, "leads", h.page(r, "Leads", "leads", map[string]any{
		"Table":  table,
		"Filter": filter,
	}))
}

func (h *Handlers) leadNewForm(w http.ResponseWriter, r *http.Request) {
	h.Views.Render(w, http.StatusOK, "lead_new", h.page(r, "Add lead", "leads", map[string]any{
		"Errors": map[string]string{},
		"Form":   map[string]string{"source": models.SourceManual, "preferred_contact_method": models.ContactPhone},
	}))
}

func (h *Handlers) leadCreate(w http.ResponseWriter, r *http.Request) {
	c := middleware.ContractorFrom(r.Context())

	form := map[string]string{
		"name":                     strings.TrimSpace(r.PostFormValue("name")),
		"phone":                    strings.TrimSpace(r.PostFormValue("phone")),
		"email":                    strings.TrimSpace(r.PostFormValue("email")),
		"service":                  strings.TrimSpace(r.PostFormValue("service")),
		"description":              strings.TrimSpace(r.PostFormValue("description")),
		"address":                  strings.TrimSpace(r.PostFormValue("address")),
		"preferred_contact_method": r.PostFormValue("preferred_contact_method"),
		"urgency":                  r.PostFormValue("urgency"),
		"source":                   r.PostFormValue("source"),
	}

	errs := map[string]string{}
	if form["name"] == "" {
		errs["name"] = "Customer name is required."
	}
	if len(errs) > 0 {
		h.Views.Render(w, http.StatusUnprocessableEntity, "lead_new", h.page(r, "Add lead", "leads", map[string]any{
			"Errors": errs,
			"Form":   form,
		}))
		return
	}

	source := form["source"]
	if !models.ValidSource(source) {
		source = models.SourceManual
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
		Source:                 source,
	})
	if err != nil {
		h.serverError(w, r, err)
		return
	}

	http.Redirect(w, r, fmt.Sprintf("/leads/%d", lead.ID), http.StatusSeeOther)
}

// leadStatus handles inline status changes from both the leads table
// (view=row) and the detail page (view=detail).
func (h *Handlers) leadStatus(w http.ResponseWriter, r *http.Request) {
	c := middleware.ContractorFrom(r.Context())
	id, ok := urlID(r)
	if !ok {
		h.renderError(w, r, http.StatusNotFound, "Lead not found")
		return
	}
	status := r.PostFormValue("status")
	if !models.ValidStatus(status) {
		h.renderError(w, r, http.StatusBadRequest, "Invalid status")
		return
	}

	lead, err := h.Svcs.Leads.ChangeStatus(r.Context(), c.ID, id, status)
	if err != nil {
		h.leadActionError(w, r, err)
		return
	}

	if r.PostFormValue("view") == "row" {
		h.Views.RenderPartial(w, http.StatusOK, "lead_row", lead)
		return
	}
	h.renderDetailContent(w, r, c, lead.ID, "Status updated to "+models.StatusLabel(lead.Status)+".", "")
}
