package invitation

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/account"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/team"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/token"
)

var (
	invitedAt  = time.Date(2026, 11, 3, 10, 0, 0, 0, time.UTC)
	expiresAt  = time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	firstToken = token.NewToken([token.Size]byte{1})
	ana        = team.Membership{TeamID: "t1", TeamName: "Acme", UserID: "u1", Email: "ana@example.com", Role: team.Admin}
	bia        = team.Membership{TeamID: "t1", TeamName: "Acme", UserID: "u2", Email: "bia@example.com", Role: team.Viewer}
	pendingBia = team.Invitation{
		ID: "i1", TeamID: "t1", TeamName: "Acme", Email: "bia@example.com", Role: team.Viewer,
		TokenHash: firstToken.Hash(), ExpiresAt: expiresAt,
	}
	pendingBiaView = InvitationView{ID: "i1", TeamID: "t1", TeamName: "Acme", Email: "bia@example.com", Role: "viewer", ExpiresAt: expiresAt}
)

type fixture struct {
	invitations *invitationsFake
	members     *membersStub
	mailer      *mailerSpy
	clock       *clockStub
	service     *InvitationService
}

func newFixture() fixture {
	setup := fixture{
		invitations: &invitationsFake{found: pendingBia},
		members:     &membersStub{members: []team.Membership{ana, bia}},
		mailer:      &mailerSpy{canSend: true},
		clock:       &clockStub{now: invitedAt},
	}
	setup.service = NewInvitationService(setup.invitations, setup.members, &tokenSequence{}, setup.mailer, setup.clock)
	return setup
}

func inviteCarla(actorID string) InviteRequest {
	return InviteRequest{ActorID: actorID, TeamID: "t1", Email: "Carla@Example.com", Role: "viewer"}
}

func TestInvite_ByAdmin_WithMail_SendsAndReturnsLink(t *testing.T) {
	fixture := newFixture()
	fixture.members.members = []team.Membership{ana}

	got, err := fixture.service.Invite(context.Background(), InviteRequest{ActorID: "u1", TeamID: "t1", Email: "Bia@Example.com", Role: "viewer"})

	want := InviteResult{Invitation: pendingBiaView, Link: "/invite/" + firstToken.String(), IsMailed: true}
	if err != nil || got != want {
		t.Fatalf("Invite = %+v, %v; want %+v", got, err, want)
	}
	wantSent := []sentInvitation{{invitation: pendingBia, secret: firstToken}}
	if !slices.Equal(fixture.mailer.sent, wantSent) {
		t.Errorf("sent %+v, want %+v", fixture.mailer.sent, wantSent)
	}
}

func TestInvite_WithoutMail_ReturnsLinkNotMailed(t *testing.T) {
	fixture := newFixture()
	fixture.mailer.canSend = false

	got, err := fixture.service.Invite(context.Background(), inviteCarla("u1"))

	if err != nil || got.IsMailed || got.Link != "/invite/"+firstToken.String() || len(fixture.mailer.sent) != 0 {
		t.Errorf("Invite = %+v, %v, sent %d; want link, not mailed, no mail", got, err, len(fixture.mailer.sent))
	}
}

func TestInvite_ExistingMember_ReturnsAlreadyMember(t *testing.T) {
	fixture := newFixture()

	_, err := fixture.service.Invite(context.Background(), InviteRequest{ActorID: "u1", TeamID: "t1", Email: "bia@example.com", Role: "viewer"})

	if !errors.Is(err, team.ErrAlreadyMember) || len(fixture.invitations.replaced) != 0 {
		t.Errorf("Invite = %v, replaced %d; want ErrAlreadyMember, 0", err, len(fixture.invitations.replaced))
	}
}

func TestInvite_ByViewer_ReturnsAdminRequired(t *testing.T) {
	fixture := newFixture()

	_, err := fixture.service.Invite(context.Background(), inviteCarla("u2"))

	if !errors.Is(err, team.ErrAdminRequired) || len(fixture.invitations.replaced) != 0 {
		t.Errorf("Invite = %v, replaced %d; want ErrAdminRequired, 0", err, len(fixture.invitations.replaced))
	}
}

func TestInvite_Outsider_ReturnsTeamNotFound(t *testing.T) {
	fixture := newFixture()

	_, err := fixture.service.Invite(context.Background(), inviteCarla("u9"))

	if !errors.Is(err, team.ErrTeamNotFound) || len(fixture.invitations.replaced) != 0 {
		t.Errorf("Invite = %v, replaced %d; want ErrTeamNotFound, 0", err, len(fixture.invitations.replaced))
	}
}

func TestInvite_InvalidInput(t *testing.T) {
	cases := []struct {
		email   string
		role    string
		wantErr error
	}{
		{email: "bia", role: "viewer", wantErr: account.ErrInvalidEmail},
		{email: "bia@example.com", role: "owner", wantErr: team.ErrInvalidRole},
	}
	for _, testCase := range cases {
		fixture := newFixture()

		_, err := fixture.service.Invite(context.Background(), InviteRequest{ActorID: "u1", TeamID: "t1", Email: testCase.email, Role: testCase.role})

		if !errors.Is(err, testCase.wantErr) || fixture.members.reads != 0 {
			t.Errorf("Invite(%q, %q) = %v, reads %d; want %v, 0", testCase.email, testCase.role, err, fixture.members.reads, testCase.wantErr)
		}
	}
}

func TestPending_FiltersExpired(t *testing.T) {
	fixture := newFixture()
	expired := team.Invitation{ID: "i1", Email: "a@example.com", ExpiresAt: invitedAt}
	active := team.Invitation{ID: "i2", Email: "b@example.com", ExpiresAt: time.Date(2026, 11, 5, 0, 0, 0, 0, time.UTC)}
	fixture.invitations.pending = []team.Invitation{expired, active}

	got, err := fixture.service.Pending(context.Background(), "u1", "t1")

	want := []InvitationView{{ID: "i2", Email: "b@example.com", ExpiresAt: active.ExpiresAt}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("Pending = %+v, %v; want %+v", got, err, want)
	}
}

func TestPending_None_ReturnsEmpty(t *testing.T) {
	fixture := newFixture()

	got, err := fixture.service.Pending(context.Background(), "u1", "t1")

	if err != nil || got == nil || len(got) != 0 {
		t.Errorf("Pending = %#v, %v; want empty non-nil slice", got, err)
	}
}

func TestPending_ByViewer_ReturnsAdminRequired(t *testing.T) {
	fixture := newFixture()

	got, err := fixture.service.Pending(context.Background(), "u2", "t1")

	if !errors.Is(err, team.ErrAdminRequired) || got != nil {
		t.Errorf("Pending = %+v, %v; want nil, ErrAdminRequired", got, err)
	}
}

func TestPending_Outsider_ReturnsTeamNotFound(t *testing.T) {
	fixture := newFixture()

	_, err := fixture.service.Pending(context.Background(), "u9", "t1")

	if !errors.Is(err, team.ErrTeamNotFound) {
		t.Errorf("Pending = %v, want ErrTeamNotFound", err)
	}
}

func TestRevoke_ByAdmin_Revokes(t *testing.T) {
	fixture := newFixture()

	err := fixture.service.Revoke(context.Background(), Revocation{ActorID: "u1", TeamID: "t1", InvitationID: "i1"})

	want := []revokedInvitation{{teamID: "t1", id: "i1"}}
	if err != nil || !slices.Equal(fixture.invitations.revoked, want) {
		t.Errorf("Revoke = %v, revoked %+v; want nil, %+v", err, fixture.invitations.revoked, want)
	}
}

func TestRevoke_ByViewer_ReturnsAdminRequired(t *testing.T) {
	fixture := newFixture()

	err := fixture.service.Revoke(context.Background(), Revocation{ActorID: "u2", TeamID: "t1", InvitationID: "i1"})

	if !errors.Is(err, team.ErrAdminRequired) || len(fixture.invitations.revoked) != 0 {
		t.Errorf("Revoke = %v, revoked %d; want ErrAdminRequired, 0", err, len(fixture.invitations.revoked))
	}
}

func TestRevoke_Unknown_ReturnsNotFound(t *testing.T) {
	fixture := newFixture()
	fixture.invitations.revokeErr = team.ErrInvitationNotFound

	err := fixture.service.Revoke(context.Background(), Revocation{ActorID: "u1", TeamID: "t1", InvitationID: "i9"})

	if err != team.ErrInvitationNotFound {
		t.Errorf("Revoke = %v, want ErrInvitationNotFound as is", err)
	}
}

func TestFind_Active_ReturnsView(t *testing.T) {
	fixture := newFixture()

	got, err := fixture.service.Find(context.Background(), firstToken.String())

	if err != nil || got != pendingBiaView {
		t.Errorf("Find = %+v, %v; want %+v", got, err, pendingBiaView)
	}
}

func TestFind_Expired_ReturnsNotFound(t *testing.T) {
	fixture := newFixture()
	fixture.clock.now = expiresAt

	got, err := fixture.service.Find(context.Background(), firstToken.String())

	if err != team.ErrInvitationNotFound || got != (InvitationView{}) {
		t.Errorf("Find = %+v, %v; want zero, ErrInvitationNotFound", got, err)
	}
}

func TestFind_Malformed_ReturnsNotFound(t *testing.T) {
	fixture := newFixture()

	_, err := fixture.service.Find(context.Background(), "x")

	if err != team.ErrInvitationNotFound || fixture.invitations.lookups != 0 {
		t.Errorf("Find = %v, lookups %d; want ErrInvitationNotFound, 0", err, fixture.invitations.lookups)
	}
}

func TestFind_Unknown_ReturnsNotFound(t *testing.T) {
	fixture := newFixture()

	_, err := fixture.service.Find(context.Background(), token.NewToken([token.Size]byte{9}).String())

	if err != team.ErrInvitationNotFound {
		t.Errorf("Find = %v, want ErrInvitationNotFound as is", err)
	}
}

func TestAccept_MatchingEmail_Accepts(t *testing.T) {
	fixture := newFixture()

	err := fixture.service.Accept(context.Background(), Acceptance{UserID: "u5", Email: "BIA@example.com", Token: firstToken.String()})

	want := []acceptedInvitation{{invitationID: "i1", userID: "u5"}}
	if err != nil || !slices.Equal(fixture.invitations.accepted, want) {
		t.Errorf("Accept = %v, accepted %+v; want nil, %+v", err, fixture.invitations.accepted, want)
	}
}

func TestAccept_OtherEmail_ReturnsNotFound(t *testing.T) {
	cases := []string{"ana@example.com", "not-an-email"}
	for _, email := range cases {
		fixture := newFixture()

		err := fixture.service.Accept(context.Background(), Acceptance{UserID: "u5", Email: email, Token: firstToken.String()})

		if err != team.ErrInvitationNotFound || len(fixture.invitations.accepted) != 0 {
			t.Errorf("Accept(%q) = %v, accepted %d; want ErrInvitationNotFound, 0", email, err, len(fixture.invitations.accepted))
		}
	}
}

func TestAccept_Expired_ReturnsNotFound(t *testing.T) {
	fixture := newFixture()
	fixture.clock.now = expiresAt

	err := fixture.service.Accept(context.Background(), Acceptance{UserID: "u5", Email: "bia@example.com", Token: firstToken.String()})

	if err != team.ErrInvitationNotFound || len(fixture.invitations.accepted) != 0 {
		t.Errorf("Accept = %v, accepted %d; want ErrInvitationNotFound, 0", err, len(fixture.invitations.accepted))
	}
}

func TestAccept_AlreadyMember_ReturnsAlreadyMember(t *testing.T) {
	fixture := newFixture()
	fixture.invitations.acceptErr = team.ErrAlreadyMember

	err := fixture.service.Accept(context.Background(), Acceptance{UserID: "u2", Email: "bia@example.com", Token: firstToken.String()})

	if err != team.ErrAlreadyMember {
		t.Errorf("Accept = %v, want ErrAlreadyMember as is", err)
	}
}

func TestInvitationService_Errors_AreWrapped(t *testing.T) {
	cases := []struct {
		name        string
		breakStep   func(f fixture, cause error)
		call        func(s *InvitationService) error
		wantMessage string
	}{
		{name: "invite members", breakStep: func(setup fixture, cause error) { setup.members.err = cause }, call: invite, wantMessage: "list members: x"},
		{name: "replace", breakStep: func(setup fixture, cause error) { setup.invitations.replaceErr = cause }, call: invite, wantMessage: "save invitation: x"},
		{name: "mail", breakStep: func(setup fixture, cause error) { setup.mailer.err = cause }, call: invite, wantMessage: "send invitation: x"},
		{name: "pending members", breakStep: func(setup fixture, cause error) { setup.members.err = cause }, call: listPending, wantMessage: "list members: x"},
		{name: "pending", breakStep: func(setup fixture, cause error) { setup.invitations.pendingErr = cause }, call: listPending, wantMessage: "list invitations: x"},
		{name: "revoke members", breakStep: func(setup fixture, cause error) { setup.members.err = cause }, call: revoke, wantMessage: "list members: x"},
		{name: "revoke", breakStep: func(setup fixture, cause error) { setup.invitations.revokeErr = cause }, call: revoke, wantMessage: "revoke invitation: x"},
		{name: "find", breakStep: func(setup fixture, cause error) { setup.invitations.findErr = cause }, call: find, wantMessage: "find invitation: x"},
		{name: "accept lookup", breakStep: func(setup fixture, cause error) { setup.invitations.findErr = cause }, call: accept, wantMessage: "find invitation: x"},
		{name: "accept", breakStep: func(setup fixture, cause error) { setup.invitations.acceptErr = cause }, call: accept, wantMessage: "accept invitation: x"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			fixture := newFixture()
			cause := errors.New("x")
			testCase.breakStep(fixture, cause)

			err := testCase.call(fixture.service)

			if !errors.Is(err, cause) || err.Error() != testCase.wantMessage {
				t.Errorf("error = %v, want %q", err, testCase.wantMessage)
			}
		})
	}
}

func invite(service *InvitationService) error {
	_, err := service.Invite(context.Background(), inviteCarla("u1"))
	return err
}

func listPending(service *InvitationService) error {
	_, err := service.Pending(context.Background(), "u1", "t1")
	return err
}

func revoke(service *InvitationService) error {
	return service.Revoke(context.Background(), Revocation{ActorID: "u1", TeamID: "t1", InvitationID: "i1"})
}

func find(service *InvitationService) error {
	_, err := service.Find(context.Background(), firstToken.String())
	return err
}

func accept(service *InvitationService) error {
	return service.Accept(context.Background(), Acceptance{UserID: "u5", Email: "bia@example.com", Token: firstToken.String()})
}
