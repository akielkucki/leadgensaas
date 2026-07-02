package handlers

import (
	"net/http"
	"strings"

	"contractorLeadGen/internal/middleware"
	"contractorLeadGen/internal/services"
)

func (h *Handlers) settingsForm(w http.ResponseWriter, r *http.Request) {
	c := middleware.ContractorFrom(r.Context())
	h.Views.Render(w, http.StatusOK, "settings", h.page(r, "Settings", "settings", map[string]any{
		"QuoteURL": h.quoteURL(c),
		"Saved":    r.URL.Query().Get("saved") == "1",
		"Errors":   map[string]string{},
	}))
}

func (h *Handlers) settingsSave(w http.ResponseWriter, r *http.Request) {
	c := middleware.ContractorFrom(r.Context())

	update := services.ContractorUpdate{
		BusinessName: r.PostFormValue("business_name"),
		OwnerName:    r.PostFormValue("owner_name"),
		Phone:        r.PostFormValue("phone"),
		Email:        r.PostFormValue("email"),
		WebsiteURL:   r.PostFormValue("website_url"),
		ReviewLink:   r.PostFormValue("review_link"),
		Trade:        r.PostFormValue("trade"),
		ServiceArea:  r.PostFormValue("service_area"),
	}

	if strings.TrimSpace(update.BusinessName) == "" {
		h.Views.Render(w, http.StatusUnprocessableEntity, "settings", h.page(r, "Settings", "settings", map[string]any{
			"QuoteURL": h.quoteURL(c),
			"Errors":   map[string]string{"business_name": "Business name is required."},
		}))
		return
	}

	if err := h.Svcs.Contractors.Update(r.Context(), c.ID, update); err != nil {
		h.serverError(w, r, err)
		return
	}
	http.Redirect(w, r, "/settings?saved=1", http.StatusSeeOther)
}
