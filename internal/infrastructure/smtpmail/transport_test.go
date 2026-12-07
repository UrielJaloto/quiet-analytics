package smtpmail

import (
	"bufio"
	"cmp"
	"net"
	"net/smtp"
	"strings"
	"testing"
	"time"
)

var defaultReplies = map[string]string{"DATA": "354 go", "QUIT": "221 bye"}

type script struct {
	banner     string
	extensions []string
	replies    map[string]string
	silent     bool
}

func (s script) serve(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		connection, err := listener.Accept()
		if err != nil {
			return
		}
		defer connection.Close()
		if s.silent {
			time.Sleep(time.Second)
			return
		}
		s.converse(connection)
	}()
	return listener.Addr().String()
}

func (s script) converse(connection net.Conn) {
	reader := bufio.NewReader(connection)
	write := func(text string) { connection.Write([]byte(text + "\r\n")) }
	write(s.banner)
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return
		}
		verb, _, _ := strings.Cut(strings.ToUpper(strings.TrimSpace(line)), " ")
		if verb == "EHLO" {
			write("250-test")
			for _, extension := range s.extensions {
				write("250-" + extension)
			}
			write("250 ok")
			continue
		}
		reply := cmp.Or(s.replies[verb], defaultReplies[verb], "250 ok")
		write(reply)
		if verb == "DATA" && strings.HasPrefix(reply, "354") {
			readData(reader)
			write(cmp.Or(s.replies["END"], "250 queued"))
		}
		if verb == "QUIT" {
			return
		}
	}
}

func sendThrough(addr string, authentication smtp.Auth) error {
	return transport{timeout: 300 * time.Millisecond, clock: wallClock{}}.sendMessage(addr, authentication, envelope{from: "noreply@q.example", to: []string{"ana@example.com"}, content: []byte("Subject: x\r\n\r\nbody\r\n")})
}

func TestTransport_Delivers(t *testing.T) {
	addr := script{banner: "220 test", extensions: []string{"AUTH PLAIN"}, replies: map[string]string{"AUTH": "235 ok"}}.serve(t)

	if err := sendThrough(addr, smtp.PlainAuth("", "user", "secret", "127.0.0.1")); err != nil {
		t.Errorf("send = %v, want nil", err)
	}
}

func TestTransport_Failures(t *testing.T) {
	cases := []struct {
		name           string
		addr           string
		authentication smtp.Auth
		reason         string
	}{
		{"unreachable", "127.0.0.1:1", nil, "dial tcp"},
		{"silent server", script{silent: true}.serve(t), nil, "timeout"},
		{"rejected greeting", script{banner: "554 go away"}.serve(t), nil, "554"},
		{"starttls refused", script{banner: "220 test", extensions: []string{"STARTTLS"}, replies: map[string]string{"STARTTLS": "454 not now"}}.serve(t), nil, "454"},
		{"auth refused", script{banner: "220 test", extensions: []string{"AUTH PLAIN"}, replies: map[string]string{"AUTH": "535 bad credentials"}}.serve(t), smtp.PlainAuth("", "user", "wrong", "127.0.0.1"), "535"},
		{"sender refused", script{banner: "220 test", replies: map[string]string{"MAIL": "550 sender"}}.serve(t), nil, `550 "sender"`},
		{"recipient refused", script{banner: "220 test", replies: map[string]string{"RCPT": "550 recipient"}}.serve(t), nil, `550 "recipient"`},
		{"data refused", script{banner: "220 test", replies: map[string]string{"DATA": "554 no data"}}.serve(t), nil, `554 "no data"`},
		{"message refused", script{banner: "220 test", replies: map[string]string{"END": "552 too big"}}.serve(t), nil, "552"},
	}
	for _, testCase := range cases {
		err := sendThrough(testCase.addr, testCase.authentication)

		if err == nil || !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(testCase.reason)) {
			t.Errorf("%s: send = %v, want an error mentioning %q", testCase.name, err, testCase.reason)
		}
	}
}
