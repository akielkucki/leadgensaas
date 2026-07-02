package middleware

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"contractorLeadGen/internal/auth"
	"contractorLeadGen/internal/models"
	"contractorLeadGen/internal/services"
)

type ctxKey int

const contractorKey ctxKey = iota

// ContractorFrom returns the authenticated contractor stored on the request
// context by RequireAuth. It is nil for unauthenticated requests.
func ContractorFrom(ctx context.Context) *models.Contractor {
	c, _ := ctx.Value(contractorKey).(*models.Contractor)
	return c
}

// RequireAuth guards dashboard routes: it validates the session cookie, loads
// the contractor profile onto the context, and redirects to /login otherwise.
func RequireAuth(sessions *auth.Sessions, contractors *services.ContractorService) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userID, ok := sessions.UserID(r)
			if !ok {
				redirectToLogin(w, r)
				return
			}
			contractor, err := contractors.GetByUserID(r.Context(), userID)
			if err != nil {
				sessions.ClearCookie(w)
				redirectToLogin(w, r)
				return
			}
			ctx := context.WithValue(r.Context(), contractorKey, contractor)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func redirectToLogin(w http.ResponseWriter, r *http.Request) {
	// HTMX requests can't follow a normal redirect into a swap; tell HTMX to
	// do a full browser redirect instead.
	if r.Header.Get("HX-Request") == "true" {
		w.Header().Set("HX-Redirect", "/login")
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

// CSRF verifies the session-bound CSRF token on mutating requests. Tokens are
// accepted from the X-CSRF-Token header (HTMX) or a csrf_token form field.
func CSRF(sessions *auth.Sessions) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.Method {
			case http.MethodGet, http.MethodHead, http.MethodOptions:
				next.ServeHTTP(w, r)
				return
			}
			sessionToken, ok := sessions.CookieValue(r)
			if !ok {
				http.Error(w, "Forbidden", http.StatusForbidden)
				return
			}
			token := r.Header.Get("X-CSRF-Token")
			if token == "" {
				token = r.PostFormValue("csrf_token")
			}
			if !sessions.VerifyCSRF(sessionToken, token) {
				http.Error(w, "Invalid CSRF token", http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// Logger logs each request with method, path, status and duration.
func Logger(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(sw, r)
			log.Info("request",
				"method", r.Method,
				"path", r.URL.Path,
				"status", sw.status,
				"duration", time.Since(start).Round(time.Millisecond).String(),
			)
		})
	}
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}
