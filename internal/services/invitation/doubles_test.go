package invitation

import (
	"context"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/team"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/token"
)

type revokedInvitation struct {
	teamID string
	id     string
}

type acceptedInvitation struct {
	invitationID string
	userID       string
}

type invitationsFake struct {
	pending    []team.Invitation
	found      team.Invitation
	replaceErr error
	pendingErr error
	revokeErr  error
	findErr    error
	acceptErr  error
	lookups    int
	replaced   []team.Invitation
	revoked    []revokedInvitation
	accepted   []acceptedInvitation
}

func (f *invitationsFake) Replace(_ context.Context, inv team.Invitation) (team.Invitation, error) {
	f.replaced = append(f.replaced, inv)
	if f.replaceErr != nil {
		return team.Invitation{}, f.replaceErr
	}
	inv.ID = "i1"
	return inv, nil
}

func (f *invitationsFake) Pending(_ context.Context, _ string) ([]team.Invitation, error) {
	return f.pending, f.pendingErr
}

func (f *invitationsFake) Revoke(_ context.Context, teamID string, id string) error {
	f.revoked = append(f.revoked, revokedInvitation{teamID: teamID, id: id})
	return f.revokeErr
}

func (f *invitationsFake) FindPending(_ context.Context, hash token.Hash) (team.Invitation, error) {
	f.lookups++
	if f.findErr != nil {
		return team.Invitation{}, f.findErr
	}
	if hash != f.found.TokenHash {
		return team.Invitation{}, team.ErrInvitationNotFound
	}
	return f.found, nil
}

func (f *invitationsFake) Accept(_ context.Context, inv team.Invitation, userID string) error {
	f.accepted = append(f.accepted, acceptedInvitation{invitationID: inv.ID, userID: userID})
	return f.acceptErr
}

type membersStub struct {
	members []team.Membership
	err     error
	reads   int
}

func (s *membersStub) Members(_ context.Context, _ string) ([]team.Membership, error) {
	s.reads++
	return s.members, s.err
}

type tokenSequence struct {
	counter byte
}

func (s *tokenSequence) NewToken() token.Token {
	s.counter++
	return token.NewToken([token.Size]byte{s.counter})
}

type sentInvitation struct {
	invitation team.Invitation
	secret     token.Token
}

type mailerSpy struct {
	canSend bool
	err     error
	sent    []sentInvitation
}

func (m *mailerSpy) CanSend() bool {
	return m.canSend
}

func (m *mailerSpy) SendInvitation(_ context.Context, inv team.Invitation, secret token.Token) error {
	m.sent = append(m.sent, sentInvitation{invitation: inv, secret: secret})
	return m.err
}

type clockStub struct {
	now time.Time
}

func (c *clockStub) Now() time.Time {
	return c.now
}
