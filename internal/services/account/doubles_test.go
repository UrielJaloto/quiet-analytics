package account

import (
	"context"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/account"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/token"
)

type passwordUpdate struct {
	userID  string
	encoded string
}

type redeemCall struct {
	hash    token.Hash
	now     time.Time
	encoded string
}

type usersStub struct {
	user      account.User
	findErr   error
	finds     int
	updateErr error
	redeemErr error
	updated   []passwordUpdate
	redeemed  []redeemCall
}

func (u *usersStub) FindByID(context.Context, string) (account.User, error) {
	u.finds++
	if u.findErr != nil {
		return account.User{}, u.findErr
	}
	return u.user, nil
}

func (u *usersStub) UpdatePassword(_ context.Context, userID string, encoded string) error {
	u.updated = append(u.updated, passwordUpdate{userID: userID, encoded: encoded})
	return u.updateErr
}

func (u *usersStub) RedeemReset(_ context.Context, hash token.Hash, now time.Time, encoded string) error {
	u.redeemed = append(u.redeemed, redeemCall{hash: hash, now: now, encoded: encoded})
	return u.redeemErr
}

type matchCall struct {
	encoded string
	plain   string
}

type hasherStub struct {
	encoded   string
	hashErr   error
	hashCalls int
	matches   bool
	matchErr  error
	matched   []matchCall
}

func (h *hasherStub) Hash(account.Password) (string, error) {
	h.hashCalls++
	return h.encoded, h.hashErr
}

func (h *hasherStub) Matches(encoded string, plain string) (bool, error) {
	h.matched = append(h.matched, matchCall{encoded: encoded, plain: plain})
	return h.matches, h.matchErr
}

type clockStub struct {
	now time.Time
}

func (c clockStub) Now() time.Time {
	return c.now
}
