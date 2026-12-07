package recovery

import (
	"context"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/account"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/token"
)

type storeStub struct {
	user    account.User
	findErr error
	saveErr error
	saved   []account.ResetToken
	lookups []account.Email
}

func (s *storeStub) FindByEmail(_ context.Context, email account.Email) (account.User, error) {
	s.lookups = append(s.lookups, email)
	if s.findErr != nil {
		return account.User{}, s.findErr
	}
	return s.user, nil
}

func (s *storeStub) SaveResetToken(_ context.Context, reset account.ResetToken) error {
	s.saved = append(s.saved, reset)
	return s.saveErr
}

type sentReset struct {
	to     account.Email
	secret token.Token
}

type mailerSpy struct {
	canSend bool
	err     error
	sent    []sentReset
}

func (m *mailerSpy) CanSend() bool {
	return m.canSend
}

func (m *mailerSpy) SendPasswordReset(_ context.Context, to account.Email, secret token.Token) error {
	m.sent = append(m.sent, sentReset{to: to, secret: secret})
	return m.err
}

type tokenSequence struct {
	counter byte
}

func (s *tokenSequence) NewToken() token.Token {
	s.counter++
	return token.NewToken([token.Size]byte{s.counter})
}

type clockStub struct {
	now time.Time
}

func (c clockStub) Now() time.Time {
	return c.now
}
