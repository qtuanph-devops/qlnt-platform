package security

import (
	"bufio"
	"context"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"
)

type fakeSMTPServer struct {
	addr              string
	advertiseStartTLS bool
	requireAuth       bool
	failQuit          bool
	messages          chan string
	auths             chan string
}

type fakeSMTPOptions struct {
	failQuit bool
}

func newFakeSMTPServer(t *testing.T, advertiseStartTLS, requireAuth bool, options ...fakeSMTPOptions) *fakeSMTPServer {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	server := &fakeSMTPServer{
		addr:              listener.Addr().String(),
		advertiseStartTLS: advertiseStartTLS,
		requireAuth:       requireAuth,
		messages:          make(chan string, 2),
		auths:             make(chan string, 2),
	}
	if len(options) > 0 {
		server.failQuit = options[0].failQuit
	}
	go server.serve(listener)
	t.Cleanup(func() {
		_ = listener.Close()
	})
	return server
}

func (s *fakeSMTPServer) serve(listener net.Listener) {
	connection, err := listener.Accept()
	if err != nil {
		return
	}
	defer func() {
		_ = connection.Close()
	}()

	reader := bufio.NewReader(connection)
	writer := bufio.NewWriter(connection)
	send := func(line string) bool {
		if _, err := writer.WriteString(line + "\r\n"); err != nil {
			return false
		}
		return writer.Flush() == nil
	}
	if !send("220 localhost ESMTP") {
		return
	}

	inData := false
	var body strings.Builder
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		if inData {
			if line == "." {
				s.messages <- body.String()
				body.Reset()
				inData = false
				if !send("250 2.0.0 OK") {
					return
				}
				continue
			}
			body.WriteString(line)
			body.WriteString("\n")
			continue
		}

		upper := strings.ToUpper(line)
		switch {
		case strings.HasPrefix(upper, "EHLO"):
			lines := []string{"250-localhost"}
			if s.advertiseStartTLS {
				lines = append(lines, "250-STARTTLS")
			}
			if s.requireAuth {
				lines = append(lines, "250-AUTH PLAIN")
			}
			lines = append(lines, "250 OK")
			for _, response := range lines {
				if !send(response) {
					return
				}
			}
		case strings.HasPrefix(upper, "HELO"):
			if !send("250 OK") {
				return
			}
		case upper == "STARTTLS":
			if !send("454 4.7.0 TLS not available") {
				return
			}
		case strings.HasPrefix(upper, "AUTH PLAIN"):
			select {
			case s.auths <- line:
			default:
			}
			if !send("235 2.7.0 Authentication successful") {
				return
			}
		case strings.HasPrefix(upper, "MAIL FROM"), strings.HasPrefix(upper, "RCPT TO"), strings.HasPrefix(upper, "RSET"):
			if !send("250 OK") {
				return
			}
		case upper == "DATA":
			if !send("354 End data with <CR><LF>.<CR><LF>") {
				return
			}
			inData = true
		case upper == "QUIT":
			if s.failQuit {
				_ = send("500 5.5.1 QUIT failed")
				return
			}
			_ = send("221 2.0.0 Bye")
			return
		default:
			if !send("250 OK") {
				return
			}
		}
	}
}

func smtpMailerFor(t *testing.T, server *fakeSMTPServer, startTLS bool, username string) *SMTPMailer {
	t.Helper()
	host, portValue, err := net.SplitHostPort(server.addr)
	if err != nil {
		t.Fatalf("split address: %v", err)
	}
	port, err := strconv.Atoi(portValue)
	if err != nil {
		t.Fatalf("parse port: %v", err)
	}
	return NewSMTPMailer(SMTPConfig{
		Host:     host,
		Port:     port,
		Username: username,
		Password: "secret",
		From:     "noreply@example.com",
		StartTLS: &startTLS,
	})
}

func TestSMTPMailerPlainTextModeForMailHog(t *testing.T) {
	server := newFakeSMTPServer(t, false, false)
	mailer := smtpMailerFor(t, server, false, "")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := mailer.SendOTP(ctx, "alice@example.com", "123456"); err != nil {
		t.Fatalf("send otp: %v", err)
	}

	select {
	case message := <-server.messages:
		if !strings.Contains(message, "To: alice@example.com") || !strings.Contains(message, "123456") {
			t.Fatalf("message = %q", message)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("fake smtp server did not receive the message")
	}
}

func TestSMTPMailerRequiresStartTLSWhenEnabled(t *testing.T) {
	server := newFakeSMTPServer(t, false, false)
	mailer := smtpMailerFor(t, server, true, "")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := mailer.SendOTP(ctx, "alice@example.com", "123456")
	if err == nil || !strings.Contains(err.Error(), "STARTTLS") {
		t.Fatalf("error = %v", err)
	}
}

func TestSMTPMailerPlainTextModeStillAuthenticates(t *testing.T) {
	server := newFakeSMTPServer(t, false, true)
	mailer := smtpMailerFor(t, server, false, "mailer")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := mailer.SendOTP(ctx, "alice@example.com", "123456"); err != nil {
		t.Fatalf("send otp: %v", err)
	}

	select {
	case auth := <-server.auths:
		if !strings.HasPrefix(auth, "AUTH PLAIN ") {
			t.Fatalf("auth line = %q", auth)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("fake smtp server did not receive AUTH")
	}
}

func TestSMTPConfigStartTLSDefault(t *testing.T) {
	if !(SMTPConfig{}).startTLSEnabled() {
		t.Fatal("zero-value config disabled STARTTLS")
	}
	enabled := true
	if !(SMTPConfig{StartTLS: &enabled}).startTLSEnabled() {
		t.Fatal("explicit true disabled STARTTLS")
	}
	disabled := false
	if (SMTPConfig{StartTLS: &disabled}).startTLSEnabled() {
		t.Fatal("explicit false enabled STARTTLS")
	}
}

func TestSMTPMailerQuitFailureAfterDataIsSuccess(t *testing.T) {
	server := newFakeSMTPServer(t, false, false, fakeSMTPOptions{failQuit: true})
	mailer := smtpMailerFor(t, server, false, "")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := mailer.SendOTP(ctx, "alice@example.com", "123456"); err != nil {
		t.Fatalf("send otp: %v", err)
	}

	select {
	case message := <-server.messages:
		if !strings.Contains(message, "123456") {
			t.Fatalf("message = %q", message)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("fake smtp server did not receive the message")
	}
}
