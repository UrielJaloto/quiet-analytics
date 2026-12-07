package smtpmail

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/account"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/team"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/token"
)

const (
	lineBreak   = "\r\n"
	sendTimeout = 10 * time.Second
)

var ErrHeaderInjection = errors.New("invalid mail header")

type Settings struct {
	Host     string
	Port     int
	Username string
	Password string
	From     *mail.Address
	BaseURL  string
}

type Clock interface {
	Now() time.Time
}

type Mailer struct {
	settings Settings
	clock    Clock
	send     func(address string, authentication smtp.Auth, mail envelope) error
}

type message struct {
	to      string
	subject string
	body    []string
}

func NewMailer(settings Settings, clock Clock) *Mailer {
	return &Mailer{settings: settings, clock: clock, send: transport{timeout: sendTimeout, clock: clock}.sendMessage}
}

func (m *Mailer) CanSend() bool {
	return m.settings.Host != ""
}

func (m *Mailer) SendPasswordReset(ctx context.Context, to account.Email, secret token.Token) error {
	return m.deliver(ctx, message{
		to:      string(to),
		subject: "Reset your quiet-analytics password",
		body: []string{
			"Use this link within one hour to choose a new password:", "",
			m.settings.BaseURL + "/reset/" + secret.String(), "",
			"If you did not ask for it, ignore this email.",
		},
	})
}

func (m *Mailer) SendInvitation(ctx context.Context, inv team.Invitation, secret token.Token) error {
	return m.deliver(ctx, message{
		to:      string(inv.Email),
		subject: "You are invited to " + string(inv.TeamName) + " on quiet-analytics",
		body: []string{
			"You were invited to join " + string(inv.TeamName) + " as " + string(inv.Role) + ".", "",
			"Accept within seven days: " + m.settings.BaseURL + "/invite/" + secret.String(),
		},
	})
}

func (m *Mailer) deliver(ctx context.Context, letter message) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	encoded, err := m.encode(letter)
	if err != nil {
		return err
	}
	address := net.JoinHostPort(m.settings.Host, strconv.Itoa(m.settings.Port))
	if err := m.send(address, m.auth(), envelope{from: m.settings.From.Address, to: []string{letter.to}, content: encoded}); err != nil {
		return fmt.Errorf("send mail: %w", err)
	}
	return nil
}

func (m *Mailer) auth() smtp.Auth {
	if m.settings.Username == "" {
		return nil
	}
	return smtp.PlainAuth("", m.settings.Username, m.settings.Password, m.settings.Host)
}

func (m *Mailer) encode(letter message) ([]byte, error) {
	headers := [][2]string{
		{"From", m.settings.From.String()},
		{"To", letter.to},
		{"Subject", letter.subject},
		{"Date", m.clock.Now().UTC().Format(time.RFC1123Z)},
		{"MIME-Version", "1.0"},
		{"Content-Type", "text/plain; charset=utf-8"},
	}
	var encoded strings.Builder
	for _, header := range headers {
		if strings.ContainsAny(header[1], "\r\n") {
			return nil, ErrHeaderInjection
		}
		encoded.WriteString(header[0] + ": " + header[1] + lineBreak)
	}
	encoded.WriteString(lineBreak + strings.Join(letter.body, lineBreak) + lineBreak)
	return []byte(encoded.String()), nil
}

type envelope struct {
	from    string
	to      []string
	content []byte
}

type transport struct {
	timeout time.Duration
	clock   Clock
}

func (t transport) sendMessage(address string, authentication smtp.Auth, mail envelope) error {
	connection, err := (&net.Dialer{Timeout: t.timeout}).Dial("tcp", address)
	if err != nil {
		return err
	}
	_ = connection.SetDeadline(t.clock.Now().Add(t.timeout))
	host, _, _ := net.SplitHostPort(address)
	client, err := smtp.NewClient(connection, host)
	if err != nil {
		return errors.Join(err, connection.Close())
	}
	defer client.Close()
	if err := secure(client, host, authentication); err != nil {
		return err
	}
	return transfer(client, mail)
}

func secure(client *smtp.Client, host string, authentication smtp.Auth) error {
	if supported, _ := client.Extension("STARTTLS"); supported {
		if err := client.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
			return err
		}
	}
	if authentication == nil {
		return nil
	}
	return client.Auth(authentication)
}

func transfer(client *smtp.Client, mail envelope) error {
	if err := client.Mail(mail.from); err != nil {
		return err
	}
	for _, recipient := range mail.to {
		if err := client.Rcpt(recipient); err != nil {
			return err
		}
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	_, writeErr := writer.Write(mail.content)
	if err := errors.Join(writeErr, writer.Close()); err != nil {
		return err
	}
	return client.Quit()
}
