package apikey

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/apikey"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/team"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/token"
)

var (
	now         = time.Date(2026, 11, 3, 10, 0, 0, 0, time.UTC)
	admin       = team.Membership{TeamID: "t1", UserID: "u1", Role: team.Admin}
	viewer      = team.Membership{TeamID: "t1", UserID: "u2", Role: team.Viewer}
	firstSecret = apikey.NewSecret(token.NewToken([token.Size]byte{1}))
)

type fixture struct {
	keys    *keysFake
	members *membershipStub
	service *APIKeyService
}

func newFixture() fixture {
	setup := fixture{keys: &keysFake{}, members: &membershipStub{membership: admin}}
	setup.service = NewAPIKeyService(setup.keys, setup.members, &tokenSequence{}, clockStub{now: now})
	return setup
}

func activeKeys(count int) []apikey.APIKey {
	keys := make([]apikey.APIKey, count)
	for index := range keys {
		keys[index] = apikey.APIKey{ID: fmt.Sprintf("k%d", index), TeamID: "t1"}
	}
	return keys
}

func storedKey(lastUsedAt time.Time) apikey.APIKey {
	return apikey.APIKey{ID: "k1", TeamID: "t1", Hash: firstSecret.Hash(), LastUsedAt: lastUsedAt}
}

func TestCreate_ByAdmin_ReturnsSecretOnce(t *testing.T) {
	fixture := newFixture()
	fixture.keys.keys = activeKeys(19)

	got, err := fixture.service.Create(context.Background(), NewKey{ActorID: "u1", TeamID: "t1", Name: " ci "})

	if err != nil || got.Secret != string(firstSecret) || len(got.Secret) != 46 {
		t.Fatalf("Create = %+v, %v; want secret %q of 46 chars", got, err, firstSecret)
	}
	wantView := KeyView{ID: "k9", Name: "ci", Prefix: got.Secret[3:11]}
	if got.Key != wantView {
		t.Errorf("Key = %+v, want %+v", got.Key, wantView)
	}
	wantStored := apikey.APIKey{TeamID: "t1", Name: "ci", Prefix: wantView.Prefix, Hash: firstSecret.Hash()}
	if !slices.Equal(fixture.keys.created, []apikey.APIKey{wantStored}) {
		t.Errorf("created %+v, want [%+v]", fixture.keys.created, wantStored)
	}
}

func TestCreate_TwentiethActive_ReturnsLimit(t *testing.T) {
	fixture := newFixture()
	fixture.keys.keys = activeKeys(20)

	got, err := fixture.service.Create(context.Background(), NewKey{ActorID: "u1", TeamID: "t1", Name: "ci"})

	if !errors.Is(err, apikey.ErrKeyLimit) || got != (CreatedKey{}) || len(fixture.keys.created) != 0 {
		t.Errorf("Create = %+v, %v, created %d; want ErrKeyLimit, nothing", got, err, len(fixture.keys.created))
	}
}

func TestCreate_ByViewer_ReturnsAdminRequired(t *testing.T) {
	fixture := newFixture()
	fixture.members.membership = viewer

	_, err := fixture.service.Create(context.Background(), NewKey{ActorID: "u2", TeamID: "t1", Name: "ci"})

	if !errors.Is(err, team.ErrAdminRequired) || len(fixture.keys.created) != 0 {
		t.Errorf("Create = %v, created %d; want ErrAdminRequired, 0", err, len(fixture.keys.created))
	}
}

func TestCreate_Outsider_ReturnsTeamNotFound(t *testing.T) {
	fixture := newFixture()
	fixture.members.err = team.ErrTeamNotFound

	_, err := fixture.service.Create(context.Background(), NewKey{ActorID: "u9", TeamID: "t1", Name: "ci"})

	if err != team.ErrTeamNotFound {
		t.Errorf("Create = %v, want ErrTeamNotFound as is", err)
	}
}

func TestCreate_InvalidName_ReturnsErrInvalidKeyName(t *testing.T) {
	fixture := newFixture()

	_, err := fixture.service.Create(context.Background(), NewKey{ActorID: "u1", TeamID: "t1", Name: ""})

	if !errors.Is(err, apikey.ErrInvalidKeyName) || fixture.members.reads != 0 {
		t.Errorf("Create = %v, reads %d; want ErrInvalidKeyName, 0", err, fixture.members.reads)
	}
}

func TestList_MapsUsage(t *testing.T) {
	fixture := newFixture()
	createdAt := time.Date(2026, 11, 1, 8, 0, 0, 0, time.UTC)
	usedAt := time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC)
	fixture.keys.keys = []apikey.APIKey{
		{ID: "k1", Name: "ci", Prefix: "abcdefgh", CreatedAt: createdAt},
		{ID: "k2", Name: "cron", Prefix: "ijklmnop", CreatedAt: createdAt, LastUsedAt: usedAt},
	}

	got, err := fixture.service.List(context.Background(), "u1", "t1")

	want := []KeyView{
		{ID: "k1", Name: "ci", Prefix: "abcdefgh", CreatedAt: createdAt},
		{ID: "k2", Name: "cron", Prefix: "ijklmnop", CreatedAt: createdAt, LastUsedAt: usedAt, HasBeenUsed: true},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("List = %+v, %v; want %+v", got, err, want)
	}
}

func TestList_None_ReturnsEmpty(t *testing.T) {
	fixture := newFixture()

	got, err := fixture.service.List(context.Background(), "u1", "t1")

	if err != nil || got == nil || len(got) != 0 {
		t.Errorf("List = %#v, %v; want empty non-nil slice", got, err)
	}
}

func TestList_ByViewer_ReturnsAdminRequired(t *testing.T) {
	fixture := newFixture()
	fixture.members.membership = viewer

	got, err := fixture.service.List(context.Background(), "u2", "t1")

	if !errors.Is(err, team.ErrAdminRequired) || got != nil {
		t.Errorf("List = %+v, %v; want nil, ErrAdminRequired", got, err)
	}
}

func TestRevoke_ByAdmin_Revokes(t *testing.T) {
	fixture := newFixture()

	err := fixture.service.Revoke(context.Background(), KeyRevocation{ActorID: "u1", TeamID: "t1", KeyID: "k1"})

	if err != nil || !slices.Equal(fixture.keys.revoked, []string{"k1"}) {
		t.Errorf("Revoke = %v, revoked %v; want nil, [k1]", err, fixture.keys.revoked)
	}
}

func TestRevoke_ByViewer_ReturnsAdminRequired(t *testing.T) {
	fixture := newFixture()
	fixture.members.membership = viewer

	err := fixture.service.Revoke(context.Background(), KeyRevocation{ActorID: "u2", TeamID: "t1", KeyID: "k1"})

	if !errors.Is(err, team.ErrAdminRequired) || len(fixture.keys.revoked) != 0 {
		t.Errorf("Revoke = %v, revoked %v; want ErrAdminRequired, none", err, fixture.keys.revoked)
	}
}

func TestRevoke_Unknown_ReturnsKeyNotFound(t *testing.T) {
	fixture := newFixture()
	fixture.keys.revokeErr = apikey.ErrKeyNotFound

	err := fixture.service.Revoke(context.Background(), KeyRevocation{ActorID: "u1", TeamID: "t1", KeyID: "k9"})

	if err != apikey.ErrKeyNotFound {
		t.Errorf("Revoke = %v, want ErrKeyNotFound as is", err)
	}
}

func TestAuthenticate_Valid_ReturnsTeam(t *testing.T) {
	fixture := newFixture()
	fixture.keys.keys = []apikey.APIKey{storedKey(time.Date(2026, 11, 3, 9, 58, 0, 0, time.UTC))}

	got, err := fixture.service.Authenticate(context.Background(), string(firstSecret))

	if err != nil || got != (KeyPrincipal{KeyID: "k1", TeamID: "t1"}) {
		t.Fatalf("Authenticate = %+v, %v; want {k1 t1}", got, err)
	}
	if !slices.Equal(fixture.keys.used, []usage{{id: "k1", at: now}}) {
		t.Errorf("used %+v, want one at %s", fixture.keys.used, now)
	}
}

func TestAuthenticate_UsedWithinMinute_DoesNotMark(t *testing.T) {
	fixture := newFixture()
	fixture.keys.keys = []apikey.APIKey{storedKey(time.Date(2026, 11, 3, 9, 59, 30, 0, time.UTC))}

	got, err := fixture.service.Authenticate(context.Background(), string(firstSecret))

	if err != nil || got != (KeyPrincipal{KeyID: "k1", TeamID: "t1"}) || len(fixture.keys.used) != 0 {
		t.Errorf("Authenticate = %+v, %v, used %d; want {k1 t1}, 0", got, err, len(fixture.keys.used))
	}
}

func TestAuthenticate_Malformed_ReturnsErrInvalidKey(t *testing.T) {
	for _, secret := range []string{"qa_x", ""} {
		fixture := newFixture()

		_, err := fixture.service.Authenticate(context.Background(), secret)

		if !errors.Is(err, apikey.ErrInvalidKey) || fixture.keys.lookups != 0 {
			t.Errorf("Authenticate(%q) = %v, lookups %d; want ErrInvalidKey, 0", secret, err, fixture.keys.lookups)
		}
	}
}

func TestAuthenticate_RevokedOrUnknown_ReturnsKeyNotFound(t *testing.T) {
	fixture := newFixture()

	got, err := fixture.service.Authenticate(context.Background(), string(firstSecret))

	if err != apikey.ErrKeyNotFound || got != (KeyPrincipal{}) {
		t.Errorf("Authenticate = %+v, %v; want zero, ErrKeyNotFound as is", got, err)
	}
}

func TestAPIKeyService_Errors_AreWrapped(t *testing.T) {
	cases := []struct {
		name        string
		breakStep   func(f fixture, cause error)
		call        func(s *APIKeyService) error
		wantMessage string
	}{
		{name: "create membership", breakStep: func(setup fixture, cause error) { setup.members.err = cause }, call: createKey, wantMessage: "find membership: x"},
		{name: "create active", breakStep: func(setup fixture, cause error) { setup.keys.activeErr = cause }, call: createKey, wantMessage: "list keys: x"},
		{name: "create", breakStep: func(setup fixture, cause error) { setup.keys.createErr = cause }, call: createKey, wantMessage: "create key: x"},
		{name: "list", breakStep: func(setup fixture, cause error) { setup.keys.activeErr = cause }, call: listKeys, wantMessage: "list keys: x"},
		{name: "revoke membership", breakStep: func(setup fixture, cause error) { setup.members.err = cause }, call: revokeKey, wantMessage: "find membership: x"},
		{name: "revoke", breakStep: func(setup fixture, cause error) { setup.keys.revokeErr = cause }, call: revokeKey, wantMessage: "revoke key: x"},
		{name: "find", breakStep: func(setup fixture, cause error) { setup.keys.findErr = cause }, call: authenticate, wantMessage: "find key: x"},
		{name: "mark used", breakStep: func(setup fixture, cause error) {
			setup.keys.keys = []apikey.APIKey{storedKey(time.Time{})}
			setup.keys.usedErr = cause
		}, call: authenticate, wantMessage: "mark key used: x"},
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

func createKey(service *APIKeyService) error {
	_, err := service.Create(context.Background(), NewKey{ActorID: "u1", TeamID: "t1", Name: "ci"})
	return err
}

func listKeys(service *APIKeyService) error {
	_, err := service.List(context.Background(), "u1", "t1")
	return err
}

func revokeKey(service *APIKeyService) error {
	return service.Revoke(context.Background(), KeyRevocation{ActorID: "u1", TeamID: "t1", KeyID: "k1"})
}

func authenticate(service *APIKeyService) error {
	_, err := service.Authenticate(context.Background(), string(firstSecret))
	return err
}
