package security

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"net"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

const (
	defaultSMTPPort    = 587
	defaultSMTPTimeout = 10 * time.Second
	otpSubject         = "Mã xác nhận"
)

// ErrMailNotConfigured means SMTP_HOST is empty.
var ErrMailNotConfigured = errors.New("smtp is not configured")

// SMTPConfig configures the mailer. StartTLS is a pointer so the zero value
// keeps STARTTLS enabled; set it to false only for a local plaintext relay such
// as MailHog.
type SMTPConfig struct {
	Host     string
	Port     int
	Username string
	Password string
	From     string
	Timeout  time.Duration
	StartTLS *bool
}

// SMTPMailer sends plain-text OTP messages over SMTP with STARTTLS.
type SMTPMailer struct {
	config SMTPConfig
}

// NewSMTPMailer normalizes defaults without requiring a live server.
func NewSMTPMailer(config SMTPConfig) *SMTPMailer {
	config.Host = strings.TrimSpace(config.Host)
	config.Username = strings.TrimSpace(config.Username)
	config.From = strings.TrimSpace(config.From)
	if config.Port <= 0 {
		config.Port = defaultSMTPPort
	}
	if config.From == "" {
		config.From = config.Username
	}
	if config.Timeout <= 0 {
		config.Timeout = defaultSMTPTimeout
	}
	return &SMTPMailer{config: config}
}

// SendOTP delivers the code. The code is never logged.
func (m *SMTPMailer) SendOTP(ctx context.Context, to, otp string) error {
	if m.config.Host == "" || m.config.From == "" {
		return ErrMailNotConfigured
	}
	to = strings.TrimSpace(to)
	otp = strings.TrimSpace(otp)
	if to == "" || otp == "" {
		return errors.New("otp recipient and code are required")
	}
	if strings.ContainsAny(to, "\r\n") {
		return errors.New("otp recipient contains invalid characters")
	}
	return m.send(ctx, to, buildOTPMessage(m.config.From, to, otp))
}

func (m *SMTPMailer) send(ctx context.Context, to, message string) error {
	address := net.JoinHostPort(m.config.Host, strconv.Itoa(m.config.Port))
	deadline := time.Now().Add(m.config.Timeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}

	dialer := net.Dialer{Timeout: m.config.Timeout, Deadline: deadline}
	connection, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return fmt.Errorf("dial smtp: %w", err)
	}
	defer func() {
		_ = connection.Close()
	}()
	_ = connection.SetDeadline(deadline)

	client, err := smtp.NewClient(connection, m.config.Host)
	if err != nil {
		return fmt.Errorf("open smtp session: %w", err)
	}
	defer func() {
		_ = client.Close()
	}()

	if m.config.startTLSEnabled() {
		supported, _ := client.Extension("STARTTLS")
		if !supported {
			return errors.New("smtp server does not support STARTTLS")
		}
		if err := client.StartTLS(&tls.Config{
			ServerName: m.config.Host,
			MinVersion: tls.VersionTLS12,
		}); err != nil {
			return fmt.Errorf("start smtp tls: %w", err)
		}
	}
	if m.config.Username != "" {
		auth := smtp.PlainAuth("", m.config.Username, m.config.Password, m.config.Host)
		if err := client.Auth(auth); err != nil {
			return fmt.Errorf("authenticate smtp: %w", err)
		}
	}
	if err := client.Mail(m.config.From); err != nil {
		return fmt.Errorf("smtp mail from: %w", err)
	}
	if err := client.Rcpt(to); err != nil {
		return fmt.Errorf("smtp rcpt: %w", err)
	}

	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("smtp data: %w", err)
	}
	if _, err := writer.Write([]byte(message)); err != nil {
		_ = writer.Close()
		return fmt.Errorf("write smtp message: %w", err)
	}
	if err := writer.Close(); err != nil {
		return fmt.Errorf("close smtp message: %w", err)
	}
	// Once the terminating dot is accepted the message is delivered. A
	// failed QUIT must not turn a delivered OTP into a failed send.
	if err := client.Quit(); err != nil {
		slog.Default().Warn("smtp quit failed after message accepted", "error", err)
	}
	return nil
}

func (c SMTPConfig) startTLSEnabled() bool {
	return c.StartTLS == nil || *c.StartTLS
}

func buildOTPMessage(from, to, otp string) string {
	headers := []string{
		"From: " + from,
		"To: " + to,
		"Subject: " + mime.QEncoding.Encode("utf-8", otpSubject),
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=UTF-8",
		"Content-Transfer-Encoding: 8bit",
	}
	body := "Mã OTP của bạn là: " + otp + "\r\nMã này chỉ có hiệu lực trong 5 phút.\r\n"
	return strings.Join(headers, "\r\n") + "\r\n\r\n" + body
}
