package services

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"contractorLeadGen/internal/models"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ContractorService struct {
	pool *pgxpool.Pool
}

const contractorCols = `id, user_id, business_name, slug, owner_name, phone, email,
	website_url, review_link, trade, service_area, created_at, updated_at`

func scanContractor(row pgx.Row) (*models.Contractor, error) {
	c := &models.Contractor{}
	err := row.Scan(&c.ID, &c.UserID, &c.BusinessName, &c.Slug, &c.OwnerName, &c.Phone,
		&c.Email, &c.WebsiteURL, &c.ReviewLink, &c.Trade, &c.ServiceArea,
		&c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return c, nil
}

func (s *ContractorService) GetByUserID(ctx context.Context, userID int64) (*models.Contractor, error) {
	return scanContractor(s.pool.QueryRow(ctx,
		`SELECT `+contractorCols+` FROM contractors WHERE user_id = $1`, userID))
}

func (s *ContractorService) GetBySlug(ctx context.Context, slug string) (*models.Contractor, error) {
	return scanContractor(s.pool.QueryRow(ctx,
		`SELECT `+contractorCols+` FROM contractors WHERE slug = $1`, slug))
}

type ContractorUpdate struct {
	BusinessName string
	OwnerName    string
	Phone        string
	Email        string
	WebsiteURL   string
	ReviewLink   string
	Trade        string
	ServiceArea  string
}

func (s *ContractorService) Update(ctx context.Context, id int64, in ContractorUpdate) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE contractors SET business_name = $2, owner_name = $3, phone = $4, email = $5,
			website_url = $6, review_link = $7, trade = $8, service_area = $9, updated_at = now()
		 WHERE id = $1`,
		id, strings.TrimSpace(in.BusinessName), strings.TrimSpace(in.OwnerName),
		strings.TrimSpace(in.Phone), strings.TrimSpace(in.Email),
		strings.TrimSpace(in.WebsiteURL), strings.TrimSpace(in.ReviewLink),
		strings.TrimSpace(in.Trade), strings.TrimSpace(in.ServiceArea))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

var slugStrip = regexp.MustCompile(`[^a-z0-9]+`)

// Slugify converts a business name to a URL-safe slug.
func Slugify(name string) string {
	slug := strings.ToLower(strings.TrimSpace(name))
	slug = slugStrip.ReplaceAllString(slug, "-")
	slug = strings.Trim(slug, "-")
	if slug == "" {
		slug = "contractor"
	}
	return slug
}

// uniqueSlug returns the base slug, appending -2, -3, ... until it is unique.
func uniqueSlug(ctx context.Context, tx pgx.Tx, businessName string) (string, error) {
	base := Slugify(businessName)
	slug := base
	for i := 2; ; i++ {
		var exists bool
		if err := tx.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM contractors WHERE slug = $1)`, slug,
		).Scan(&exists); err != nil {
			return "", err
		}
		if !exists {
			return slug, nil
		}
		slug = fmt.Sprintf("%s-%d", base, i)
	}
}
