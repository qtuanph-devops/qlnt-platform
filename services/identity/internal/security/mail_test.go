package security

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestSMTPMailerRequiresConfiguration(t *testing.T) {
	mailer := NewSMTPMailer(SMTPConfig{})
	err := mailer.SendOTP(context.Background(), "alice@example.com", "123456")
	if !errors.Is(err, ErrMailNotConfigured) {
		t.Fatalf("error = %v", err)
	}
}

func TestSMTPMailerBuildsMessage(t *testing.T) {
	message := buildOTPMessage("noreply@example.com", "alice@example.com", "123456")
	if !strings.Contains(message, "From: noreply@example.com\r\n") {
		t.Fatalf("missing From header: %q", message)
	}
	if !strings.Contains(message, "To: alice@example.com\r\n") {
		t.Fatalf("missing To header: %q", message)
	}
	if !strings.Contains(message, "Subject: ") {
		t.Fatalf("missing Subject header: %q", message)
	}
	if !strings.Contains(message, "\r\n\r\n") {
		t.Fatalf("missing header/body separator: %q", message)
	}
	if !strings.Contains(message, "123456") {
		t.Fatalf("missing otp: %q", message)
	}
	if !strings.Contains(message, "5 phút") {
		t.Fatalf("missing expiry text: %q", message)
	}
}

func TestSMTPMailerRejectsEmptyRecipient(t *testing.T) {
	mailer := NewSMTPMailer(SMTPConfig{Host: "smtp.example.com", From: "noreply@example.com"})
	if err := mailer.SendOTP(context.Background(), "", "123456"); err == nil {
		t.Fatal("empty recipient accepted")
	}
	if err := mailer.SendOTP(context.Background(), "alice@example.com", ""); err == nil {
		t.Fatal("empty otp accepted")
	}
}
