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

type Mailer struct {
	settings Settings
	send     func(addr string, a smtp.Auth, from string, to []string, message []byte) error
}

type message struct {
	to      string
	subject string
	body    []string
}

func New(s Settings) *Mailer {
	return &Mailer{settings: s, send: transport{timeout: sendTimeout}.send}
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

func (m *Mailer) deliver(ctx context.Context, message message) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	encoded, err := m.encode(message)
	if err != nil {
		return err
	}
	address := net.JoinHostPort(m.settings.Host, strconv.Itoa(m.settings.Port))
	if err := m.send(address, m.auth(), m.settings.From.Address, []string{message.to}, encoded); err != nil {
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

func (m *Mailer) encode(message message) ([]byte, error) {
	headers := [][2]string{
		{"From", m.settings.From.String()},
		{"To", message.to},
		{"Subject", message.subject},
		{"Date", time.Now().UTC().Format(time.RFC1123Z)},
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
	encoded.WriteString(lineBreak + strings.Join(message.body, lineBreak) + lineBreak)
	return []byte(encoded.String()), nil
}

type transport struct {
	timeout time.Duration
}

func (t transport) send(addr string, authentication smtp.Auth, from string, to []string, message []byte) error {
	connection, err := (&net.Dialer{Timeout: t.timeout}).Dial("tcp", addr)
	if err != nil {
		return err
	}
	connection.SetDeadline(time.Now().Add(t.timeout))
	host, _, _ := net.SplitHostPort(addr)
	client, err := smtp.NewClient(connection, host)
	if err != nil {
		connection.Close()
		return err
	}
	defer client.Close()
	if err := secure(client, host, authentication); err != nil {
		return err
	}
	return transfer(client, from, to, message)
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

func transfer(client *smtp.Client, from string, to []string, message []byte) error {
	if err := client.Mail(from); err != nil {
		return err
	}
	for _, recipient := range to {
		if err := client.Rcpt(recipient); err != nil {
			return err
		}
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	_, writeErr := writer.Write(message)
	if err := errors.Join(writeErr, writer.Close()); err != nil {
		return err
	}
	return client.Quit()
}
