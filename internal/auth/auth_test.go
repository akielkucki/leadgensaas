package auth

import (
	"testing"
	"time"
)

func TestPasswordHashing(t *testing.T) {
	hash, err := HashPassword("hunter2secret")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if hash == "hunter2secret" {
		t.Fatal("hash equals plaintext")
	}
	if !CheckPassword(hash, "hunter2secret") {
		t.Error("correct password rejected")
	}
	if CheckPassword(hash, "wrong-password") {
		t.Error("wrong password accepted")
	}
}

func TestSessionTokenRoundTrip(t *testing.T) {
	s := NewSessions("test-secret", false)
	token := s.Token(42, time.Now().Add(time.Hour))

	userID, err := s.Parse(token)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if userID != 42 {
		t.Errorf("userID = %d, want 42", userID)
	}
}

func TestSessionTokenTamperRejected(t *testing.T) {
	s := NewSessions("test-secret", false)
	token := s.Token(42, time.Now().Add(time.Hour))

	// Flip the user ID: signature no longer matches.
	tampered := "9" + token[1:]
	if _, err := s.Parse(tampered); err == nil {
		t.Error("tampered token accepted")
	}

	// A token signed with a different secret must be rejected too.
	other := NewSessions("other-secret", false)
	if _, err := s.Parse(other.Token(42, time.Now().Add(time.Hour))); err == nil {
		t.Error("token from different secret accepted")
	}
}

func TestSessionTokenExpiry(t *testing.T) {
	s := NewSessions("test-secret", false)
	expired := s.Token(42, time.Now().Add(-time.Minute))
	if _, err := s.Parse(expired); err == nil {
		t.Error("expired token accepted")
	}
}

func TestCSRF(t *testing.T) {
	s := NewSessions("test-secret", false)
	session := s.Token(7, time.Now().Add(time.Hour))
	csrf := s.CSRFToken(session)

	if !s.VerifyCSRF(session, csrf) {
		t.Error("valid CSRF token rejected")
	}
	if s.VerifyCSRF(session, "bogus") {
		t.Error("bogus CSRF token accepted")
	}
	otherSession := s.Token(8, time.Now().Add(time.Hour))
	if s.VerifyCSRF(otherSession, csrf) {
		t.Error("CSRF token accepted for a different session")
	}
}
