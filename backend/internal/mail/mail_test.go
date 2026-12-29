package mail

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/http/httptest"
	"net/mail"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var sender = &mail.Address{Name: "PanoptiCore Büro", Address: "noreply@example.org"}

func TestEncode(t *testing.T) {
	t.Parallel()
	raw, err := encode(sender, Message{To: "a@example.org", Subject: "Umfrage für\r\nBcc: x@example.org", Body: "Überfällig\nZeile = 2"})
	require.NoError(t, err)
	msg, err := mail.ReadMessage(strings.NewReader(string(raw)))
	require.NoError(t, err)
	assert.Empty(t, msg.Header.Get("Bcc"))
	assert.Regexp(t, `^<[0-9a-f-]+@example\.org>$`, msg.Header.Get("Message-ID"))
	from, err := msg.Header.AddressList("From")
	require.NoError(t, err)
	assert.Equal(t, sender, from[0])
	subject, err := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject"))
	require.NoError(t, err)
	assert.Equal(t, "Umfrage für Bcc: x@example.org", subject)
	body, err := io.ReadAll(quotedprintable.NewReader(msg.Body))
	require.NoError(t, err)
	assert.Equal(t, "Überfällig\r\nZeile = 2", strings.TrimSpace(string(body)))

	_, err = encode(sender, Message{To: "a@example.org\r\nBcc: x@example.org"})
	assert.Error(t, err)
}

// serve answers one SMTP session and returns the received commands.
func serve(t *testing.T, cert *tls.Certificate) (port string, received <-chan []string) {
	t.Helper()
	listener, err := new(net.ListenConfig).Listen(context.Background(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	out := make(chan []string, 1)
	go func() {
		var lines []string
		defer func() { out <- lines }()
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
		reply := func(text string) { _, _ = io.WriteString(conn, text+"\r\n") }
		reader, secure := bufio.NewReader(conn), false
		reply("220 test")
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			line = strings.TrimSpace(line)
			lines = append(lines, line)
			switch {
			case strings.HasPrefix(line, "EHLO") && cert != nil && !secure:
				reply("250-test\r\n250 STARTTLS")
			case line == "STARTTLS":
				reply("220 go")
				conn = tls.Server(conn, &tls.Config{Certificates: []tls.Certificate{*cert}, MinVersion: tls.VersionTLS12})
				reader, secure = bufio.NewReader(conn), true
			case line == "DATA":
				reply("354 go")
				for line != "." {
					if line, err = reader.ReadString('\n'); err != nil {
						return
					}
					line = strings.TrimSpace(line)
				}
				reply("250 ok")
			case line == "QUIT":
				return // No reply: the message was accepted already.
			default:
				reply("250 ok")
			}
		}
	}()
	_, port, err = net.SplitHostPort(listener.Addr().String())
	require.NoError(t, err)
	return port, out
}

func TestSend(t *testing.T) {
	t.Parallel()
	web := httptest.NewUnstartedServer(nil)
	web.StartTLS()
	t.Cleanup(web.Close)
	pool := x509.NewCertPool()
	pool.AddCert(web.Certificate())
	msg := Message{To: "a@example.org", Subject: "s", Body: "b"}

	port, received := serve(t, &web.TLS.Certificates[0])
	m := &SMTPMailer{Host: "127.0.0.1", Port: port, From: "PanoptiCore <noreply@example.org>", UseTLS: true, rootCAs: pool}
	require.NoError(t, m.Send(context.Background(), msg))
	lines := <-received
	assert.Contains(t, lines, "STARTTLS")
	assert.Contains(t, lines, "MAIL FROM:<noreply@example.org>", "without the display name")

	port, received = serve(t, nil)
	m = &SMTPMailer{Host: "127.0.0.1", Port: port, From: "noreply@example.org", UseTLS: true}
	require.ErrorContains(t, m.Send(context.Background(), msg), "STARTTLS")
	assert.NotContains(t, strings.Join(<-received, " "), "MAIL FROM", "nothing is sent unencrypted")

	port, _ = serve(t, nil)
	m = &SMTPMailer{Host: "127.0.0.1", Port: port, From: "noreply@example.org"}
	require.NoError(t, m.Send(context.Background(), msg))
}

func TestSendGivesUpOnSilentServer(t *testing.T) {
	t.Parallel()
	listener, err := new(net.ListenConfig).Listen(context.Background(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	_, port, err := net.SplitHostPort(listener.Addr().String())
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	assert.Error(t, (&SMTPMailer{Host: "127.0.0.1", Port: port, From: "noreply@example.org"}).Send(ctx, Message{To: "a@example.org"}))
}
