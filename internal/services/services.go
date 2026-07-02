package services

import (
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotFound           = errors.New("not found")
	ErrEmailTaken         = errors.New("an account with that email already exists")
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrNoReviewLink       = errors.New("no review link configured")
	ErrNoContactInfo      = errors.New("lead has no phone number or email")
)

// Services bundles the application's domain services around a shared pool.
type Services struct {
	Auth        *AuthService
	Contractors *ContractorService
	Leads       *LeadService
}

func New(pool *pgxpool.Pool) *Services {
	return &Services{
		Auth:        &AuthService{pool: pool},
		Contractors: &ContractorService{pool: pool},
		Leads:       &LeadService{pool: pool},
	}
}
