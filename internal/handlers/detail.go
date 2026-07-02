package handlers

import (
	"errors"
	"net/http"
	"strings"

	"contractorLeadGen/internal/middleware"
	"contractorLeadGen/internal/models"
	"contractorLeadGen/internal/services"
)

// detailData feeds the lead_detail_content partial (and the full page).
type detailData struct {
	Lead          *models.Lead
	Activities    []models.LeadActivity
	Messages      []models.Message
	Pending       []models.FollowUp
	HasReviewLink bool
	Flash         string
	FlashError    string
}

func (h *Handlers) loadDetailData(r *http.Request, contractor *models.Contractor, leadID int64) (*detailData, error) {
	ctx := r.Context()
	lead, err := h.Svcs.Leads.Get(ctx, contractor.ID, leadID)
	if err != nil {
		return nil, err
	}
	activities, err := h.Svcs.Leads.Activities(ctx, contractor.ID, leadID)
	if err != nil {
		return nil, err
	}
	messages, err := h.Svcs.Leads.Messages(ctx, contractor.ID, leadID)
	if err != nil {
		return nil, err
	}
	followups, err := h.Svcs.Leads.FollowUps(ctx, contractor.ID, leadID)
	if err != nil {
		return nil, err
	}
	var pending []models.FollowUp
	for _, f := range followups {
		if f.Status == models.FollowUpPending {
			pending = append(pending, f)
		}
	}
	return &detailData{
		Lead:          lead,
		Activities:    activities,
		Messages:      messages,
		Pending:       pending,
		HasReviewLink: strings.TrimSpace(contractor.ReviewLink) != "",
	}, nil
}

func (h *Handlers) leadDetail(w http.ResponseWriter, r *http.Request) {
	c := middleware.ContractorFrom(r.Context())
	id, ok := urlID(r)
	if !ok {
		h.renderError(w, r, http.StatusNotFound, "Lead not found")
		return
	}
	data, err := h.loadDetailData(r, c, id)
	if err != nil {
		h.leadActionError(w, r, err)
		return
	}
	h.Views.Render(w, http.StatusOK, "lead_detail", h.page(r, data.Lead.Name, "leads", data))
}

// renderDetailContent re-renders the detail fragment after an HTMX action.
func (h *Handlers) renderDetailContent(w http.ResponseWriter, r *http.Request, c *models.Contractor, leadID int64, flash, flashError string) {
	data, err := h.loadDetailData(r, c, leadID)
	if err != nil {
		h.leadActionError(w, r, err)
		return
	}
	data.Flash = flash
	data.FlashError = flashError
	h.Views.RenderPartial(w, http.StatusOK, "lead_detail_content", data)
}

func (h *Handlers) leadAddNote(w http.ResponseWriter, r *http.Request) {
	c := middleware.ContractorFrom(r.Context())
	id, ok := urlID(r)
	if !ok {
		h.renderError(w, r, http.StatusNotFound, "Lead not found")
		return
	}
	body := strings.TrimSpace(r.PostFormValue("body"))
	if body == "" {
		h.renderDetailContent(w, r, c, id, "", "Note cannot be empty.")
		return
	}
	if err := h.Svcs.Leads.AddNote(r.Context(), c.ID, id, body); err != nil {
		h.leadActionError(w, r, err)
		return
	}
	h.renderDetailContent(w, r, c, id, "Note added.", "")
}

func (h *Handlers) leadManualFollowUp(w http.ResponseWriter, r *http.Request) {
	c := middleware.ContractorFrom(r.Context())
	id, ok := urlID(r)
	if !ok {
		h.renderError(w, r, http.StatusNotFound, "Lead not found")
		return
	}
	lead, err := h.Svcs.Leads.SendManualFollowUp(r.Context(), c, id, h.Sender)
	if err != nil {
		if errors.Is(err, services.ErrNoContactInfo) {
			h.renderDetailContent(w, r, c, id, "", "This lead has no phone number or email to contact.")
			return
		}
		h.leadActionError(w, r, err)
		return
	}
	h.renderDetailContent(w, r, c, lead.ID, "Follow-up sent to "+lead.Name+".", "")
}

func (h *Handlers) leadRequestReview(w http.ResponseWriter, r *http.Request) {
	c := middleware.ContractorFrom(r.Context())
	id, ok := urlID(r)
	if !ok {
		h.renderError(w, r, http.StatusNotFound, "Lead not found")
		return
	}
	lead, err := h.Svcs.Leads.RequestReview(r.Context(), c, id, h.Sender)
	if err != nil {
		switch {
		case errors.Is(err, services.ErrNoReviewLink):
			h.renderDetailContent(w, r, c, id, "", "Add a review link in Settings before requesting reviews.")
		case errors.Is(err, services.ErrNoContactInfo):
			h.renderDetailContent(w, r, c, id, "", "This lead has no phone number or email to contact.")
		default:
			h.leadActionError(w, r, err)
		}
		return
	}
	h.renderDetailContent(w, r, c, lead.ID, "Review request sent to "+lead.Name+".", "")
}

func (h *Handlers) followUpCancel(w http.ResponseWriter, r *http.Request) {
	c := middleware.ContractorFrom(r.Context())
	id, ok := urlID(r)
	if !ok {
		h.renderError(w, r, http.StatusNotFound, "Follow-up not found")
		return
	}
	leadID, err := h.Svcs.Leads.CancelFollowUp(r.Context(), c.ID, id)
	if err != nil {
		h.leadActionError(w, r, err)
		return
	}
	h.renderDetailContent(w, r, c, leadID, "Follow-up canceled.", "")
}

// leadActionError maps service errors to responses.
func (h *Handlers) leadActionError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, services.ErrNotFound) {
		h.renderError(w, r, http.StatusNotFound, "Lead not found")
		return
	}
	h.serverError(w, r, err)
}
