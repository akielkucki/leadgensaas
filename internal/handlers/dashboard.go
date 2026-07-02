package handlers

import (
	"net/http"

	"contractorLeadGen/internal/middleware"
)

func (h *Handlers) dashboard(w http.ResponseWriter, r *http.Request) {
	c := middleware.ContractorFrom(r.Context())

	stats, err := h.Svcs.Leads.Stats(r.Context(), c.ID)
	if err != nil {
		h.serverError(w, r, err)
		return
	}
	due, err := h.Svcs.Leads.DueToday(r.Context(), c.ID, 8)
	if err != nil {
		h.serverError(w, r, err)
		return
	}
	recent, err := h.Svcs.Leads.RecentActivities(r.Context(), c.ID, 10)
	if err != nil {
		h.serverError(w, r, err)
		return
	}

	h.Views.Render(w, http.StatusOK, "dashboard", h.page(r, "Dashboard", "dashboard", map[string]any{
		"Stats":    stats,
		"Due":      due,
		"Recent":   recent,
		"QuoteURL": h.quoteURL(c),
	}))
}
