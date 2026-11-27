// Package mailer sends email through the server owner's own provider.
// There is no Aspis-run mail service.
package mailer

import (
	"context"
	"errors"
)

// ErrNotConfigured means the owner has not set up a mail provider. Callers
// fall back (invites: show the code to the owner; alerts: terminal only).
var ErrNotConfigured = errors.New("no email provider configured")

// Message is one email. From is filled from the provider config.
type Message struct {
	To      []string
	Subject string
	Text    string
	HTML    string // optional
}

// Mailer is implemented by every provider (Resend, SendGrid, Mailgun,
// Postmark, SES, Brevo, SMTP).
type Mailer interface {
	Name() string
	Send(ctx context.Context, m Message) error
}
