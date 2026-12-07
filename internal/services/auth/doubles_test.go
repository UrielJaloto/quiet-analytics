package auth

import (
	"context"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/account"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/token"
)

type finderStub struct {
	user account.User
	err  error
}

func (f *finderStub) FindByEmail(context.Context, account.Email) (account.User, error) {
	if f.err != nil {
		return account.User{}, f.err
	}
	return f.user, nil
}

type sessionsFake struct {
	rows      map[token.Hash]account.Session
	createErr error
	findErr   error
	deleteErr error
	deleted   []token.Hash
}

func newSessionsFake() *sessionsFake {
	return &sessionsFake{rows: map[token.Hash]account.Session{}}
}

func (s *sessionsFake) Create(_ context.Context, session account.Session) error {
	if s.createErr != nil {
		return s.createErr
	}
	s.rows[session.TokenHash] = session
	return nil
}

func (s *sessionsFake) FindByHash(_ context.Context, hash token.Hash) (account.Session, error) {
	if s.findErr != nil {
		return account.Session{}, s.findErr
	}
	session, isFound := s.rows[hash]
	if !isFound {
		return account.Session{}, account.ErrSessionNotFound
	}
	return session, nil
}

func (s *sessionsFake) Delete(_ context.Context, hash token.Hash) error {
	if s.deleteErr != nil {
		return s.deleteErr
	}
	s.deleted = append(s.deleted, hash)
	delete(s.rows, hash)
	return nil
}

type matchCall struct {
	encoded string
	plain   string
}

type hasherSpy struct {
	matches bool
	err     error
	calls   []matchCall
}

func (h *hasherSpy) Matches(encoded string, plain string) (bool, error) {
	h.calls = append(h.calls, matchCall{encoded: encoded, plain: plain})
	return h.matches, h.err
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

func (c *clockStub) Now() time.Time {
	return c.now
}
