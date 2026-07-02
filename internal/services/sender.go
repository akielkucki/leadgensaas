package services

import (
	"errors"
	"log/slog"
)

// MessageSender abstracts outbound customer communication so providers
// (Twilio for SMS, Resend/SMTP for email) can be plugged in without touching
// business logic.
type MessageSender interface {
	SendSMS(to string, body string) error
	SendEmail(to string, subject string, body string) error
}

// DevSender logs messages instead of sending them. Used in development.
type DevSender struct {
	Log *slog.Logger
}

func NewDevSender(log *slog.Logger) *DevSender {
	if log == nil {
		log = slog.Default()
	}
	return &DevSender{Log: log}
}

func (s *DevSender) SendSMS(to, body string) error {
	s.Log.Info("[dev sender] SMS", "to", to, "body", body)
	return nil
}

func (s *DevSender) SendEmail(to, subject, body string) error {
	s.Log.Info("[dev sender] EMAIL", "to", to, "subject", subject, "body", body)
	return nil
}

// TwilioSender sends SMS through Twilio.
//
// TODO: implement using the Twilio REST API:
//
//	POST https://api.twilio.com/2010-04-01/Accounts/{AccountSID}/Messages.json
//	with basic auth (AccountSID:AuthToken) and form fields From, To, Body.
type TwilioSender struct {
	AccountSID string
	AuthToken  string
	From       string
}

func (s *TwilioSender) SendSMS(to, body string) error {
	return errors.New("twilio sender not implemented yet")
}

func (s *TwilioSender) SendEmail(to, subject, body string) error {
	return errors.New("twilio sender does not support email")
}

// ResendSender sends email through Resend.
//
// TODO: implement using the Resend API:
//
//	POST https://api.resend.com/emails
//	with bearer auth (APIKey) and JSON body {from, to, subject, text}.
type ResendSender struct {
	APIKey string
	From   string
}

func (s *ResendSender) SendSMS(to, body string) error {
	return errors.New("resend sender does not support SMS")
}

func (s *ResendSender) SendEmail(to, subject, body string) error {
	return errors.New("resend sender not implemented yet")
}
