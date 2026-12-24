package mail

import (
	"io"
	"mime"
	"mime/quotedprintable"
	"net/mail"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEncode(t *testing.T) {
	t.Parallel()
	raw, err := encode("noreply@example.org", Message{To: "a@example.org", Subject: "Umfrage für\r\nBcc: x@example.org", Body: "Überfällig\nZeile = 2"})
	require.NoError(t, err)
	msg, err := mail.ReadMessage(strings.NewReader(string(raw)))
	require.NoError(t, err)
	assert.Empty(t, msg.Header.Get("Bcc"))
	subject, err := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject"))
	require.NoError(t, err)
	assert.Equal(t, "Umfrage für Bcc: x@example.org", subject)
	body, err := io.ReadAll(quotedprintable.NewReader(msg.Body))
	require.NoError(t, err)
	assert.Equal(t, "Überfällig\r\nZeile = 2", strings.TrimSpace(string(body)))

	_, err = encode("noreply@example.org", Message{To: "a@example.org\r\nBcc: x@example.org"})
	assert.Error(t, err)
}
