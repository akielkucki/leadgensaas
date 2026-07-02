package handlers

import (
	"errors"
	"net/http"
	"strings"

	"contractorLeadGen/internal/services"
	"contractorLeadGen/internal/views"
)

func (h *Handlers) loginForm(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.Sessions.UserID(r); ok {
		http.Redirect(w, r, "/dashboard", http.StatusSeeOther)
		return
	}
	h.Views.Render(w, http.StatusOK, "login", &views.Page{
		Title: "Sign in",
		Data:  map[string]string{},
	})
}

func (h *Handlers) login(w http.ResponseWriter, r *http.Request) {
	email := r.PostFormValue("email")
	password := r.PostFormValue("password")

	user, err := h.Svcs.Auth.Authenticate(r.Context(), email, password)
	if err != nil {
		msg := "Invalid email or password."
		if !errors.Is(err, services.ErrInvalidCredentials) {
			h.Log.Error("login failed", "error", err)
			msg = "Something went wrong. Please try again."
		}
		h.Views.Render(w, http.StatusUnprocessableEntity, "login", &views.Page{
			Title: "Sign in",
			Data:  map[string]string{"Error": msg, "Email": email},
		})
		return
	}

	h.Sessions.SetCookie(w, user.ID)
	http.Redirect(w, r, "/dashboard", http.StatusSeeOther)
}

func (h *Handlers) registerForm(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.Sessions.UserID(r); ok {
		http.Redirect(w, r, "/dashboard", http.StatusSeeOther)
		return
	}
	h.Views.Render(w, http.StatusOK, "register", &views.Page{
		Title: "Create account",
		Data: map[string]any{
			"Errors": map[string]string{},
			"Form":   map[string]string{},
		},
	})
}

func (h *Handlers) register(w http.ResponseWriter, r *http.Request) {
	form := map[string]string{
		"email":         strings.TrimSpace(r.PostFormValue("email")),
		"business_name": strings.TrimSpace(r.PostFormValue("business_name")),
		"owner_name":    strings.TrimSpace(r.PostFormValue("owner_name")),
		"phone":         strings.TrimSpace(r.PostFormValue("phone")),
		"trade":         strings.TrimSpace(r.PostFormValue("trade")),
		"service_area":  strings.TrimSpace(r.PostFormValue("service_area")),
	}
	password := r.PostFormValue("password")

	errs := map[string]string{}
	if form["email"] == "" || !strings.Contains(form["email"], "@") {
		errs["email"] = "Enter a valid email address."
	}
	if len(password) < 8 {
		errs["password"] = "Password must be at least 8 characters."
	}
	if form["business_name"] == "" {
		errs["business_name"] = "Business name is required."
	}

	renderErrs := func(status int) {
		h.Views.Render(w, status, "register", &views.Page{
			Title: "Create account",
			Data:  map[string]any{"Errors": errs, "Form": form},
		})
	}
	if len(errs) > 0 {
		renderErrs(http.StatusUnprocessableEntity)
		return
	}

	user, err := h.Svcs.Auth.Register(r.Context(), services.RegisterInput{
		Email:        form["email"],
		Password:     password,
		BusinessName: form["business_name"],
		OwnerName:    form["owner_name"],
		Phone:        form["phone"],
		Trade:        form["trade"],
		ServiceArea:  form["service_area"],
	})
	if err != nil {
		if errors.Is(err, services.ErrEmailTaken) {
			errs["email"] = "An account with that email already exists."
			renderErrs(http.StatusUnprocessableEntity)
			return
		}
		h.serverError(w, r, err)
		return
	}

	h.Sessions.SetCookie(w, user.ID)
	http.Redirect(w, r, "/dashboard", http.StatusSeeOther)
}

func (h *Handlers) logout(w http.ResponseWriter, r *http.Request) {
	h.Sessions.ClearCookie(w)
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}
