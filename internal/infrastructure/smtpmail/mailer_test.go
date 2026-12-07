package smtpmail

import (
	"bufio"
	"context"
	"errors"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"testing"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/team"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/token"
	"github.com/UrielJaloto/quiet-analytics/internal/services/invitation"
	"github.com/UrielJaloto/quiet-analytics/internal/services/recovery"
)

type wallClock struct{}

func (wallClock) Now() time.Time {
	return time.Now()
}

var (
	_ recovery.ResetMailer        = (*Mailer)(nil)
	_ invitation.InvitationMailer = (*Mailer)(nil)
)

type capture struct {
	recipients []string
	data       string
}

func serveSMTP(t *testing.T, recipientReply string) (string, int, chan capture) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	captured := make(chan capture, 1)
	go func() {
		connection, err := listener.Accept()
		if err != nil {
			return
		}
		defer connection.Close()
		captured <- converse(connection, recipientReply)
	}()
	address := listener.Addr().(*net.TCPAddr)
	return address.IP.String(), address.Port, captured
}

func converse(connection net.Conn, recipientReply string) capture {
	reader := bufio.NewReader(connection)
	reply := func(line string) { connection.Write([]byte(line + "\r\n")) }
	var result capture
	reply("220 test")
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return result
		}
		command := strings.ToUpper(strings.TrimSpace(line))
		switch {
		case strings.HasPrefix(command, "EHLO"), strings.HasPrefix(command, "HELO"), strings.HasPrefix(command, "MAIL"):
			reply("250 ok")
		case strings.HasPrefix(command, "RCPT"):
			result.recipients = append(result.recipients, strings.Trim(strings.TrimPrefix(strings.TrimSpace(line), "RCPT TO:"), "<>"))
			reply(recipientReply)
		case command == "DATA":
			reply("354 go")
			result.data = readData(reader)
			reply("250 queued")
		case command == "QUIT":
			reply("221 bye")
			return result
		default:
			reply("250 ok")
		}
	}
}

func readData(reader *bufio.Reader) string {
	var data strings.Builder
	for {
		line, err := reader.ReadString('\n')
		if err != nil || line == ".\r\n" {
			return data.String()
		}
		data.WriteString(line)
	}
}

func testMailer(host string, port int) *Mailer {
	return NewMailer(Settings{Host: host, Port: port, From: &mail.Address{Name: "quiet", Address: "noreply@q.example"}, BaseURL: "https://q.example"}, wallClock{})
}

var secret = token.NewToken([token.Size]byte{7})

func TestCanSend(t *testing.T) {
	if testMailer("", 25).CanSend() || !testMailer("smtp.example", 25).CanSend() {
		t.Error("CanSend should follow whether a host is set")
	}
}

func TestSendPasswordReset_Message(t *testing.T) {
	host, port, captured := serveSMTP(t, "250 ok")

	if err := testMailer(host, port).SendPasswordReset(context.Background(), "ana@example.com", secret); err != nil {
		t.Fatalf("SendPasswordReset = %v", err)
	}

	got := <-captured
	link := "https://q.example/reset/" + secret.String()
	if len(got.recipients) != 1 || got.recipients[0] != "ana@example.com" {
		t.Errorf("recipients = %v, want ana@example.com", got.recipients)
	}
	if !strings.Contains(got.data, "Subject: Reset your quiet-analytics password\r\n") || !strings.Contains(got.data, link+"\r\n") {
		t.Errorf("message = %q, want the subject and %s", got.data, link)
	}
}

func TestSendInvitation_Message(t *testing.T) {
	host, port, captured := serveSMTP(t, "250 ok")
	invite := team.Invitation{TeamName: "Acme", Email: "bob@example.com", Role: team.Viewer}

	if err := testMailer(host, port).SendInvitation(context.Background(), invite, secret); err != nil {
		t.Fatalf("SendInvitation = %v", err)
	}

	got := (<-captured).data
	wants := []string{"Subject: You are invited to Acme on quiet-analytics\r\n", "as viewer.", "/invite/" + secret.String(), "Content-Type: text/plain; charset=utf-8\r\n"}
	for _, want := range wants {
		if !strings.Contains(got, want) {
			t.Errorf("message = %q, want it to contain %q", got, want)
		}
	}
}

func TestSend_AuthOnlyWithUsername(t *testing.T) {
	var auths []smtp.Auth
	mailer := testMailer("smtp.example", 587)
	mailer.send = func(_ string, authentication smtp.Auth, _ envelope) error {
		auths = append(auths, authentication)
		return nil
	}

	mailer.SendPasswordReset(context.Background(), "ana@example.com", secret)
	mailer.settings.Username = "user"
	mailer.SendPasswordReset(context.Background(), "ana@example.com", secret)

	if len(auths) != 2 || auths[0] != nil || auths[1] == nil {
		t.Errorf("auths = %v, want nil then plain auth", auths)
	}
}

func TestSend_HeaderInjection(t *testing.T) {
	mailer := testMailer("smtp.example", 25)
	sent := false
	mailer.send = func(string, smtp.Auth, envelope) error { sent = true; return nil }

	err := mailer.SendInvitation(context.Background(), team.Invitation{TeamName: "Acme\r\nBcc: x", Email: "bob@example.com"}, secret)

	if !errors.Is(err, ErrHeaderInjection) || sent {
		t.Errorf("SendInvitation = %v, sent %v; want ErrHeaderInjection and nothing sent", err, sent)
	}
}

func TestSend_ServerError(t *testing.T) {
	host, port, _ := serveSMTP(t, "550 no such user")

	err := testMailer(host, port).SendPasswordReset(context.Background(), "ana@example.com", secret)

	if err == nil || !strings.HasPrefix(err.Error(), "send mail: ") {
		t.Errorf("SendPasswordReset = %v, want a send mail error", err)
	}
}

func TestSend_CanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := testMailer("smtp.example", 25).SendPasswordReset(ctx, "ana@example.com", secret)

	if !errors.Is(err, context.Canceled) {
		t.Errorf("SendPasswordReset = %v, want context.Canceled", err)
	}
}
