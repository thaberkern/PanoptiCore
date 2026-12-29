package mail

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Message represents an outbound email notification.
type Message struct {
	To      string
	Subject string
	Body    string
}

// Mailer delivers emails.
type Mailer interface {
	Send(ctx context.Context, msg Message) error
}

// NewFromEnv builds an SMTPMailer when SMTP_HOST is set, otherwise it returns nil.
func NewFromEnv() Mailer {
	host := strings.TrimSpace(os.Getenv("SMTP_HOST"))
	if host == "" {
		return nil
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

// SMTPMailer sends emails over SMTP.
type SMTPMailer struct {
	Host     string
	Port     string
	User     string
	Password string
	From     string
	UseTLS   bool

	rootCAs *x509.CertPool // nil uses the certificates of the system
}

// sendTimeout limits one delivery, so an unresponsive server does not block the others.
const sendTimeout = 30 * time.Second

// Send delivers one message. With UseTLS it fails if the server offers no encryption.
func (s *SMTPMailer) Send(ctx context.Context, msg Message) error {
	from, err := mail.ParseAddress(s.From)
	if err != nil {
		return fmt.Errorf("invalid sender address: %w", err)
	}
	raw, err := encode(from, msg)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	conn, err := new(net.Dialer).DialContext(ctx, "tcp", net.JoinHostPort(s.Host, s.Port))
	if err != nil {
		return fmt.Errorf("smtp dial: %w", err)
	}
	defer func() { _ = conn.Close() }()
	if deadline, ok := ctx.Deadline(); ok {
		if err := conn.SetDeadline(deadline); err != nil {
			return fmt.Errorf("smtp deadline: %w", err)
		}
	}
	config := &tls.Config{ServerName: s.Host, MinVersion: tls.VersionTLS12, RootCAs: s.rootCAs}
	implicit := s.UseTLS && s.Port == "465"
	if implicit {
		conn = tls.Client(conn, config)
	}
	client, err := smtp.NewClient(conn, s.Host)
	if err != nil {
		return fmt.Errorf("smtp client: %w", err)
	}
	if !implicit {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(config); err != nil {
				return fmt.Errorf("smtp starttls: %w", err)
			}
		} else if s.UseTLS {
			return errors.New("smtp server does not offer STARTTLS, but SMTP_TLS requires encryption")
		}
	}
	if s.User != "" {
		if err := client.Auth(smtp.PlainAuth("", s.User, s.Password, s.Host)); err != nil {
			return fmt.Errorf("smtp auth: %w", err)
		}
	}
	if err := client.Mail(from.Address); err != nil {
		return fmt.Errorf("smtp mail from: %w", err)
	}
	if err := client.Rcpt(msg.To); err != nil {
		return fmt.Errorf("smtp rcpt to: %w", err)
	}
	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("smtp data: %w", err)
	}
	if _, err := w.Write(raw); err != nil {
		return fmt.Errorf("smtp write: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("smtp data: %w", err)
	}
	// The server has accepted the message. A failed QUIT must not cause a second delivery.
	_ = client.Quit()
	return nil
}

// encode builds the message. Line breaks in header values are refused, other characters are encoded.
func encode(from *mail.Address, msg Message) ([]byte, error) {
	if strings.ContainsAny(msg.To, "\r\n") {
		return nil, errors.New("invalid email address")
	}
	subject := mime.QEncoding.Encode("utf-8", strings.Join(strings.Fields(msg.Subject), " "))
	var b bytes.Buffer
	_, domain, _ := strings.Cut(from.Address, "@")
	fmt.Fprintf(&b, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMessage-ID: <%s@%s>\r\n",
		from, msg.To, subject, time.Now().Format(time.RFC1123Z), uuid.NewString(), domain)
	b.WriteString("MIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n")
	w := quotedprintable.NewWriter(&b)
	if _, err := w.Write([]byte(msg.Body)); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	b.WriteString("\r\n")
	return b.Bytes(), nil
}
