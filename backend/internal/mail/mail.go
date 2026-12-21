package mail

import (
	"context"
	"crypto/tls"
	"fmt"
	"log/slog"
	"net"
	"net/smtp"
	"os"
	"strings"
)

// Message represents an outbound email notification.
type Message struct {
	To      string
	Subject string
	Body    string
}

// Mailer abstracts outbound email delivery (SMTP in production, LogMailer in local dev).
type Mailer interface {
	Send(ctx context.Context, msg Message) error
}

// NewFromEnv builds an SMTPMailer when SMTP_HOST is set, otherwise returns a LogMailer fallback.
func NewFromEnv(logger *slog.Logger) Mailer {
	host := strings.TrimSpace(os.Getenv("SMTP_HOST"))
	if host == "" {
		return &LogMailer{logger: logger}
	}
	port := strings.TrimSpace(os.Getenv("SMTP_PORT"))
	if port == "" {
		port = "587"
	}
	from := strings.TrimSpace(os.Getenv("SMTP_FROM"))
	if from == "" {
		from = "noreply@panopticore.local"
	}
	return &SMTPMailer{
		Host:     host,
		Port:     port,
		User:     strings.TrimSpace(os.Getenv("SMTP_USER")),
		Password: os.Getenv("SMTP_PASSWORD"),
		From:     from,
		UseTLS:   !strings.EqualFold(strings.TrimSpace(os.Getenv("SMTP_TLS")), "false"),
	}
}

// LogMailer logs outbound emails instead of sending via SMTP (dev/test fallback).
type LogMailer struct {
	logger *slog.Logger
}

func (l *LogMailer) Send(ctx context.Context, msg Message) error {
	if l.logger != nil {
		l.logger.InfoContext(ctx, "email notification (LogMailer)",
			slog.String("to", msg.To),
			slog.String("subject", msg.Subject),
		)
	}
	return nil
}

// SMTPMailer sends emails over SMTP.
type SMTPMailer struct {
	Host     string
	Port     string
	User     string
	Password string
	From     string
	UseTLS   bool
}

func (s *SMTPMailer) Send(_ context.Context, msg Message) error {
	addr := net.JoinHostPort(s.Host, s.Port)
	var auth smtp.Auth
	if s.User != "" {
		auth = smtp.PlainAuth("", s.User, s.Password, s.Host)
	}
	raw := fmt.Sprintf(
		"From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n%s\r\n",
		s.From, msg.To, msg.Subject, msg.Body,
	)

	if s.UseTLS && s.Port == "465" {
		conn, err := tls.Dial("tcp", addr, &tls.Config{ServerName: s.Host, MinVersion: tls.VersionTLS12})
		if err != nil {
			return fmt.Errorf("smtp tls dial: %w", err)
		}
		defer func() { _ = conn.Close() }()
		client, err := smtp.NewClient(conn, s.Host)
		if err != nil {
			return fmt.Errorf("smtp client: %w", err)
		}
		defer func() { _ = client.Quit() }()
		if auth != nil {
			if err := client.Auth(auth); err != nil {
				return fmt.Errorf("smtp auth: %w", err)
			}
		}
		if err := client.Mail(s.From); err != nil {
			return fmt.Errorf("smtp mail from: %w", err)
		}
		if err := client.Rcpt(msg.To); err != nil {
			return fmt.Errorf("smtp rcpt to: %w", err)
		}
		w, err := client.Data()
		if err != nil {
			return fmt.Errorf("smtp data: %w", err)
		}
		if _, err := w.Write([]byte(raw)); err != nil {
			return fmt.Errorf("smtp write: %w", err)
		}
		return w.Close()
	}

	return smtp.SendMail(addr, auth, s.From, []string{msg.To}, []byte(raw))
}
