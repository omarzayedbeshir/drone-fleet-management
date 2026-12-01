package administration

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/smtp"
	"strings"
	"time"

	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/auth"
)

// Mailer is optional. The invitation link is returned even when delivery is
// unconfigured or fails, so an authorised operator can deliver it privately.
// SMTP requires implicit TLS (usually port 465), and never logs credentials.
type Mailer struct{ Address, Username, Password, From, PublicOrigin string }

func (m *Mailer) Send(ctx context.Context, invitation Invitation) error {
	if m == nil {
		return fmt.Errorf("invitation mail is not configured")
	}
	host, _, err := net.SplitHostPort(m.Address)
	if err != nil {
		return err
	}
	from, err := auth.NormalizeEmail(m.From)
	if err != nil {
		return err
	}
	dialer := tls.Dialer{NetDialer: &net.Dialer{Timeout: 3 * time.Second}, Config: &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}}
	conn, err := dialer.DialContext(ctx, "tcp", m.Address)
	if err != nil {
		return err
	}
	defer conn.Close()
	deadline := time.Now().Add(4 * time.Second)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	_ = conn.SetDeadline(deadline)
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		return err
	}
	defer c.Close()
	if m.Username != "" {
		if err = c.Auth(smtp.PlainAuth("", m.Username, m.Password, host)); err != nil {
			return err
		}
	}
	if err = c.Mail(from); err != nil {
		return err
	}
	if err = c.Rcpt(invitation.Account.Email); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	link := strings.TrimRight(m.PublicOrigin, "/") + "/#invite=" + invitation.Token
	message := "From: " + from + "\r\nTo: " + invitation.Account.Email + "\r\nSubject: AeroSync account invitation\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\nYou have been invited to AeroSync. Set your password using this private link within 48 hours:\r\n" + link + "\r\n"
	if _, err = w.Write([]byte(message)); err != nil {
		return err
	}
	if err = w.Close(); err != nil {
		return err
	}
	return c.Quit()
}
