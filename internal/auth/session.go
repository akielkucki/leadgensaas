package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	// CookieName is the session cookie name.
	CookieName = "ll_session"
	sessionTTL = 30 * 24 * time.Hour
)

var (
	ErrInvalidToken = errors.New("invalid session token")
	ErrExpiredToken = errors.New("expired session token")
)

// Sessions issues and verifies stateless HMAC-signed session cookies of the
// form "<userID>.<expiryUnix>.<signature>".
type Sessions struct {
	secret []byte
	secure bool
}

func NewSessions(secret string, secure bool) *Sessions {
	return &Sessions{secret: []byte(secret), secure: secure}
}

func (s *Sessions) sign(payload string) string {
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(payload))
	return hex.EncodeToString(mac.Sum(nil))
}

// Token creates a signed session token for the given user.
func (s *Sessions) Token(userID int64, expires time.Time) string {
	payload := fmt.Sprintf("%d.%d", userID, expires.Unix())
	return payload + "." + s.sign(payload)
}

// Parse validates a token and returns the user ID it was issued for.
func (s *Sessions) Parse(token string) (int64, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return 0, ErrInvalidToken
	}
	payload := parts[0] + "." + parts[1]
	if !hmac.Equal([]byte(s.sign(payload)), []byte(parts[2])) {
		return 0, ErrInvalidToken
	}
	exp, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return 0, ErrInvalidToken
	}
	if time.Now().Unix() > exp {
		return 0, ErrExpiredToken
	}
	userID, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return 0, ErrInvalidToken
	}
	return userID, nil
}

// SetCookie writes a fresh session cookie for the user.
func (s *Sessions) SetCookie(w http.ResponseWriter, userID int64) {
	expires := time.Now().Add(sessionTTL)
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    s.Token(userID, expires),
		Path:     "/",
		Expires:  expires,
		HttpOnly: true,
		Secure:   s.secure,
		SameSite: http.SameSiteLaxMode,
	})
}

// ClearCookie removes the session cookie.
func (s *Sessions) ClearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   s.secure,
		SameSite: http.SameSiteLaxMode,
	})
}

// UserID extracts and validates the logged-in user ID from the request.
func (s *Sessions) UserID(r *http.Request) (int64, bool) {
	raw, ok := s.CookieValue(r)
	if !ok {
		return 0, false
	}
	userID, err := s.Parse(raw)
	if err != nil {
		return 0, false
	}
	return userID, true
}

// CookieValue returns the raw session cookie value, if present.
func (s *Sessions) CookieValue(r *http.Request) (string, bool) {
	c, err := r.Cookie(CookieName)
	if err != nil || c.Value == "" {
		return "", false
	}
	return c.Value, true
}

// CSRFToken derives a CSRF token bound to the given session token.
func (s *Sessions) CSRFToken(sessionToken string) string {
	return s.sign("csrf:" + sessionToken)
}

// VerifyCSRF checks a submitted CSRF token against the session it should be
// bound to.
func (s *Sessions) VerifyCSRF(sessionToken, token string) bool {
	return hmac.Equal([]byte(s.CSRFToken(sessionToken)), []byte(token))
}
