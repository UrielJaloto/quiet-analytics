package registration

import (
	"context"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/account"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/team"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/token"
)

type createdWithTeam struct {
	user NewUser
	name team.TeamName
}

type createdInvited struct {
	user       NewUser
	invitation team.Invitation
}

type registryStub struct {
	count      int64
	countErr   error
	countCalls int
	id         string
	createErr  error
	withTeam   []createdWithTeam
	invited    []createdInvited
}

func (r *registryStub) CountUsers(context.Context) (int64, error) {
	r.countCalls++
	return r.count, r.countErr
}

func (r *registryStub) CreateOwner(_ context.Context, candidate NewUser, name team.TeamName) (string, error) {
	r.withTeam = append(r.withTeam, createdWithTeam{user: candidate, name: name})
	return r.id, r.createErr
}

func (r *registryStub) CreateInvited(_ context.Context, candidate NewUser, inv team.Invitation) (string, error) {
	r.invited = append(r.invited, createdInvited{user: candidate, invitation: inv})
	return r.id, r.createErr
}

func (r *registryStub) creates() int {
	return len(r.withTeam) + len(r.invited)
}

type finderStub struct {
	inv    team.Invitation
	err    error
	hashes []token.Hash
}

func (f *finderStub) FindPending(_ context.Context, hash token.Hash) (team.Invitation, error) {
	f.hashes = append(f.hashes, hash)
	return f.inv, f.err
}

type hasherStub struct {
	encoded string
	err     error
	calls   int
}

func (h *hasherStub) Hash(account.Password) (string, error) {
	h.calls++
	return h.encoded, h.err
}

type clockStub struct {
	now time.Time
}

func (c clockStub) Now() time.Time {
	return c.now
}
