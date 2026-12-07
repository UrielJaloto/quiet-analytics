package apikey

import (
	"context"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/apikey"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/team"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/token"
)

type usage struct {
	id string
	at time.Time
}

type keysFake struct {
	keys      []apikey.APIKey
	createErr error
	activeErr error
	revokeErr error
	findErr   error
	usedErr   error
	lookups   int
	created   []apikey.APIKey
	revoked   []string
	used      []usage
}

func (f *keysFake) Create(_ context.Context, key apikey.APIKey) (apikey.APIKey, error) {
	f.created = append(f.created, key)
	if f.createErr != nil {
		return apikey.APIKey{}, f.createErr
	}
	key.ID = "k9"
	return key, nil
}

func (f *keysFake) Active(_ context.Context, _ string) ([]apikey.APIKey, error) {
	return f.keys, f.activeErr
}

func (f *keysFake) Revoke(_ context.Context, _ string, id string) error {
	f.revoked = append(f.revoked, id)
	return f.revokeErr
}

func (f *keysFake) FindActive(_ context.Context, hash token.Hash) (apikey.APIKey, error) {
	f.lookups++
	if f.findErr != nil {
		return apikey.APIKey{}, f.findErr
	}
	for _, key := range f.keys {
		if key.Hash == hash {
			return key, nil
		}
	}
	return apikey.APIKey{}, apikey.ErrKeyNotFound
}

func (f *keysFake) MarkUsed(_ context.Context, id string, at time.Time) error {
	f.used = append(f.used, usage{id: id, at: at})
	return f.usedErr
}

type membershipStub struct {
	membership team.Membership
	err        error
	reads      int
}

func (s *membershipStub) Membership(_ context.Context, _ string, _ string) (team.Membership, error) {
	s.reads++
	return s.membership, s.err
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
