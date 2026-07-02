// Package handlers wires HTTP routes to the domain services and views.
package handlers

import (
	"io/fs"
	"log/slog"
	"net/http"
	"strconv"

	"contractorLeadGen/internal/auth"
	"contractorLeadGen/internal/config"
	"contractorLeadGen/internal/middleware"
	"contractorLeadGen/internal/models"
	"contractorLeadGen/internal/services"
	"contractorLeadGen/internal/views"

	"github.com/go-chi/chi/v5"
)

type Handlers struct {
	Cfg      *config.Config
	Views    *views.Views
	Sessions *auth.Sessions
	Svcs     *services.Services
	Sender   services.MessageSender
	Notifier *services.Notifier
	Log      *slog.Logger
}

// Router builds the full application router.
func (h *Handlers) Router(staticFS fs.FS) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Logger(h.Log))

	r.Handle("/static/*", http.StripPrefix("/static/", http.FileServer(http.FS(staticFS))))

	r.Get("/", h.root)
	r.Get("/login", h.loginForm)
	r.Post("/login", h.login)
	r.Get("/register", h.registerForm)
	r.Post("/register", h.register)
	r.Get("/logout", h.logout)
	r.Post("/logout", h.logout)

	r.Get("/c/{slug}/quote", h.quoteForm)
	r.Post("/c/{slug}/quote", h.quoteSubmit)

	r.Group(func(r chi.Router) {
		r.Use(middleware.RequireAuth(h.Sessions, h.Svcs.Contractors))
		r.Use(middleware.CSRF(h.Sessions))

		r.Get("/dashboard", h.dashboard)
		r.Get("/leads", h.leadsIndex)
		r.Get("/leads/new", h.leadNewForm)
		r.Post("/leads", h.leadCreate)
		r.Get("/leads/{id}", h.leadDetail)
		r.Post("/leads/{id}/status", h.leadStatus)
		r.Post("/leads/{id}/notes", h.leadAddNote)
		r.Post("/leads/{id}/follow-up", h.leadManualFollowUp)
		r.Post("/leads/{id}/review-request", h.leadRequestReview)
		r.Post("/followups/{id}/cancel", h.followUpCancel)
		r.Get("/settings", h.settingsForm)
		r.Post("/settings", h.settingsSave)
	})

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		h.renderError(w, r, http.StatusNotFound, "Page not found")
	})
	return r
}

func (h *Handlers) root(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.Sessions.UserID(r); ok {
		http.Redirect(w, r, "/dashboard", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

// page builds the common per-request page data for authenticated views.
func (h *Handlers) page(r *http.Request, title, active string, data any) *views.Page {
	csrf := ""
	if token, ok := h.Sessions.CookieValue(r); ok {
		csrf = h.Sessions.CSRFToken(token)
	}
	return &views.Page{
		Title:      title,
		Active:     active,
		Contractor: middleware.ContractorFrom(r.Context()),
		CSRF:       csrf,
		Data:       data,
	}
}

func (h *Handlers) renderError(w http.ResponseWriter, r *http.Request, status int, message string) {
	h.Views.Render(w, status, "error", &views.Page{
		Title: message,
		Data:  map[string]any{"Status": status, "Message": message},
	})
}

func (h *Handlers) serverError(w http.ResponseWriter, r *http.Request, err error) {
	h.Log.Error("internal server error", "path", r.URL.Path, "error", err)
	h.renderError(w, r, http.StatusInternalServerError, "Something went wrong")
}

// urlID parses the {id} route parameter.
func urlID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	return id, err == nil && id > 0
}

func isHTMX(r *http.Request) bool {
	return r.Header.Get("HX-Request") == "true"
}

// quoteURL returns the absolute public quote form URL for a contractor.
func (h *Handlers) quoteURL(c *models.Contractor) string {
	return h.Cfg.AppURL + "/c/" + c.Slug + "/quote"
}
