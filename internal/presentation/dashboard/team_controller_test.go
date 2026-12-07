package dashboard

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/apikey"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/team"
	apikeyservice "github.com/UrielJaloto/quiet-analytics/internal/services/apikey"
	"github.com/UrielJaloto/quiet-analytics/internal/services/invitation"
	teamservice "github.com/UrielJaloto/quiet-analytics/internal/services/team"
)

type teamDoubles struct {
	role      string
	failOn    string
	err       error
	mailed    bool
	removed   teamservice.MemberRemoval
	roleSet   teamservice.RoleChange
	renamed   teamservice.TeamRename
	invited   invitation.InviteRequest
	revoked   string
	keyName   string
	created   teamservice.NewTeam
	listTeams []teamservice.TeamView
}

func (d *teamDoubles) fail(call string) error {
	if d.failOn == call {
		return d.err
	}
	return nil
}

func (d *teamDoubles) Create(_ context.Context, in teamservice.NewTeam) (teamservice.TeamView, error) {
	d.created = in
	return teamservice.TeamView{ID: "t9", Name: in.Name}, d.fail("create team")
}

func (d *teamDoubles) List(context.Context, string) ([]teamservice.TeamView, error) {
	if d.listTeams != nil {
		return d.listTeams, d.fail("list")
	}
	return []teamservice.TeamView{{ID: "t1", Name: "Acme", Role: d.role}}, d.fail("list")
}

func (d *teamDoubles) Members(context.Context, string, string) ([]teamservice.MemberView, error) {
	return []teamservice.MemberView{{UserID: testViewer.UserID, Email: testViewer.Email, Role: d.role}, {UserID: "u2", Email: "bia@example.com", Role: "viewer"}}, d.fail("members")
}

func (d *teamDoubles) Rename(_ context.Context, in teamservice.TeamRename) error {
	d.renamed = in
	return d.fail("rename")
}

func (d *teamDoubles) ChangeRole(_ context.Context, in teamservice.RoleChange) error {
	d.roleSet = in
	return d.fail("role")
}

func (d *teamDoubles) RemoveMember(_ context.Context, in teamservice.MemberRemoval) error {
	d.removed = in
	return d.fail("remove")
}

func (d *teamDoubles) Invite(_ context.Context, in invitation.InviteRequest) (invitation.InviteResult, error) {
	d.invited = in
	return invitation.InviteResult{Invitation: invitation.InvitationView{Email: in.Email}, Link: "/invite/secret-token", IsMailed: d.mailed}, d.fail("invite")
}

func (d *teamDoubles) Pending(context.Context, string, string) ([]invitation.InvitationView, error) {
	return []invitation.InvitationView{{ID: "i1", Email: "cris@example.com", Role: "viewer", ExpiresAt: time.Now()}}, d.fail("pending")
}

func (d *teamDoubles) Revoke(_ context.Context, in invitation.Revocation) error {
	d.revoked = in.InvitationID
	return d.fail("revoke invitation")
}

type keyDoubles struct{ *teamDoubles }

func (k keyDoubles) Create(_ context.Context, in apikeyservice.NewKey) (apikeyservice.CreatedKey, error) {
	k.keyName = in.Name
	return apikeyservice.CreatedKey{Secret: "qa_full-secret-value"}, k.fail("create key")
}

func (k keyDoubles) List(context.Context, string, string) ([]apikeyservice.KeyView, error) {
	return []apikeyservice.KeyView{{ID: "k1", Name: "ci", Prefix: "abcd1234", CreatedAt: time.Now()}}, k.fail("keys")
}

func (k keyDoubles) Revoke(_ context.Context, in apikeyservice.KeyRevocation) error {
	k.revoked = in.KeyID
	return k.fail("revoke key")
}

func teamHandler(doubles *teamDoubles) http.Handler {
	dependencies := signedInDependencies()
	dependencies.Workspace.TeamManager, dependencies.Workspace.MemberManager = doubles, doubles
	dependencies.Workspace.Inviter, dependencies.Workspace.KeyManager = doubles, keyDoubles{doubles}
	return newTestHandler(dependencies)
}

func adminTeam() *teamDoubles { return &teamDoubles{role: "admin"} }

func TestTeamController_New_Form(t *testing.T) {
	if body := getPage(teamHandler(adminTeam()), "/teams/new", true).Body.String(); !strings.Contains(body, `action="/teams/new"`) {
		t.Errorf("new team form = %s", body)
	}
}

func TestTeamController_New_Success(t *testing.T) {
	doubles := adminTeam()

	response := postForm(teamHandler(doubles), "/teams/new", url.Values{"name": {"Acme"}}, true)

	if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/teams/t9" || doubles.created != (teamservice.NewTeam{ActorID: testViewer.UserID, Name: "Acme"}) {
		t.Errorf("POST /teams/new = %d %v, created %+v", response.Code, response.Header(), doubles.created)
	}
}

func TestTeamController_New_Errors(t *testing.T) {
	for err, message := range map[error]string{team.ErrInvalidTeamName: "team name must have 1 to 60 characters", team.ErrTeamLimit: "team limit reached"} {
		response := postForm(teamHandler(&teamDoubles{failOn: "create team", err: err}), "/teams/new", url.Values{}, true)

		if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), message) {
			t.Errorf("%v: %d", err, response.Code)
		}
	}
}

func TestTeam_AdminView(t *testing.T) {
	body := getPage(teamHandler(adminTeam()), "/teams/t1", true).Body.String()

	for _, want := range []string{"/teams/t1/members/u2/role", "/teams/t1/members/u2/remove", "Leave team", "cris@example.com", "/teams/t1/invitations/i1/revoke", "qa_abcd1234...", "never", `action="/teams/t1/keys"`, `action="/teams/t1/rename"`} {
		if !strings.Contains(body, want) {
			t.Errorf("admin page lacks %q", want)
		}
	}
}

func TestTeam_ViewerView(t *testing.T) {
	body := getPage(teamHandler(&teamDoubles{role: "viewer"}), "/teams/t1", true).Body.String()

	if !strings.Contains(body, "bia@example.com") || !strings.Contains(body, "Leave team") {
		t.Errorf("viewer page lacks the members: %s", body)
	}
	for _, hidden := range []string{"/role", "/members/u2/remove", "/invitations", "/keys", "/rename"} {
		if strings.Contains(body, hidden) {
			t.Errorf("viewer page shows %q", hidden)
		}
	}
}

func TestTeam_ViewerView_SkipsAdminQueries(t *testing.T) {
	for _, call := range []string{"pending", "keys"} {
		response := getPage(teamHandler(&teamDoubles{role: "viewer", failOn: call, err: errUnexpected}), "/teams/t1", true)

		if response.Code != http.StatusOK {
			t.Errorf("%s: status %d, a viewer page must not query admin data", call, response.Code)
		}
	}
}

func TestTeam_Invite_Mailed(t *testing.T) {
	doubles := adminTeam()
	doubles.mailed = true

	response := postForm(teamHandler(doubles), "/teams/t1/invitations", url.Values{"email": {"dan@example.com"}, "role": {"viewer"}}, true)

	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "Invitation sent to dan@example.com") {
		t.Errorf("POST invite = %d %s", response.Code, response.Body.String())
	}
	if doubles.invited != (invitation.InviteRequest{ActorID: testViewer.UserID, TeamID: "t1", Email: "dan@example.com", Role: "viewer"}) {
		t.Errorf("invited = %+v", doubles.invited)
	}
}

func TestTeam_Invite_LinkShown(t *testing.T) {
	body := postForm(teamHandler(adminTeam()), "/teams/t1/invitations", url.Values{"email": {"dan@example.com"}}, true).Body.String()

	if !strings.Contains(body, "<pre>https://q.example/invite/secret-token</pre>") {
		t.Errorf("page lacks the invitation link: %s", body)
	}
}

func TestTeam_ChangeRole(t *testing.T) {
	doubles := adminTeam()

	response := postForm(teamHandler(doubles), "/teams/t1/members/u2/role", url.Values{"role": {"admin"}}, true)

	if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/teams/t1" || doubles.roleSet != (teamservice.RoleChange{ActorID: testViewer.UserID, TeamID: "t1", UserID: "u2", Role: "admin"}) {
		t.Errorf("POST role = %d %v, change %+v", response.Code, response.Header(), doubles.roleSet)
	}
}

func TestTeam_ChangeRole_LastAdmin(t *testing.T) {
	doubles := &teamDoubles{role: "admin", failOn: "role", err: team.ErrTeamNeedsAdmin}

	response := postForm(teamHandler(doubles), "/teams/t1/members/u1/role", url.Values{"role": {"viewer"}}, true)

	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), "team needs an admin") || !strings.Contains(response.Body.String(), "bia@example.com") {
		t.Errorf("POST role = %d %s", response.Code, response.Body.String())
	}
}

func TestTeam_Leave_RedirectsToSites(t *testing.T) {
	doubles := adminTeam()

	response := postForm(teamHandler(doubles), "/teams/t1/members/u1/remove", url.Values{}, true)

	if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/sites" || doubles.removed.UserID != testViewer.UserID {
		t.Errorf("leave = %d %v", response.Code, response.Header())
	}
}

func TestTeam_RemoveOther_RedirectsToTeam(t *testing.T) {
	response := postForm(teamHandler(adminTeam()), "/teams/t1/members/u2/remove", url.Values{}, true)

	if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/teams/t1" {
		t.Errorf("remove = %d %v", response.Code, response.Header())
	}
}

func TestTeam_RenameAndRevokes_RedirectBack(t *testing.T) {
	doubles := adminTeam()
	for _, path := range []string{"/teams/t1/rename", "/teams/t1/invitations/i1/revoke", "/teams/t1/keys/k1/revoke"} {
		response := postForm(teamHandler(doubles), path, url.Values{"name": {"Renamed"}}, true)

		if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/teams/t1" {
			t.Errorf("POST %s = %d %v", path, response.Code, response.Header())
		}
	}
	if doubles.renamed.Name != "Renamed" || doubles.revoked != "k1" {
		t.Errorf("renamed %+v, last revoked %q", doubles.renamed, doubles.revoked)
	}
}

func TestTeam_CreateKey_ShowsSecretOnce(t *testing.T) {
	doubles := adminTeam()

	response := postForm(teamHandler(doubles), "/teams/t1/keys", url.Values{"name": {"ci"}}, true)

	body := response.Body.String()
	if response.Code != http.StatusOK || !strings.Contains(body, "qa_full-secret-value") || !strings.Contains(body, "Copy this key now. It is not shown again.") || doubles.keyName != "ci" {
		t.Errorf("POST keys = %d %s", response.Code, body)
	}
	if strings.Contains(getPage(teamHandler(doubles), "/teams/t1", true).Body.String(), "qa_full-secret-value") {
		t.Error("the secret must not be shown again")
	}
}

func TestTeam_KeyLimit_422(t *testing.T) {
	response := postForm(teamHandler(&teamDoubles{role: "admin", failOn: "create key", err: apikey.ErrKeyLimit}), "/teams/t1/keys", url.Values{}, true)

	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), "api key limit reached") {
		t.Errorf("POST keys = %d", response.Code)
	}
}

func TestTeam_Missing_404(t *testing.T) {
	cases := map[string]struct {
		call, path, message string
		err                 error
	}{
		"revoke key":        {"revoke key", "/teams/t1/keys/k1/revoke", "api key not found", apikey.ErrKeyNotFound},
		"revoke invitation": {"revoke invitation", "/teams/t1/invitations/i1/revoke", "invitation not found", team.ErrInvitationNotFound},
		"remove member":     {"remove", "/teams/t1/members/u7/remove", "member not found", team.ErrMemberNotFound},
		"not admin":         {"rename", "/teams/t1/rename", "not found", team.ErrAdminRequired},
	}
	for name, testCase := range cases {
		response := postForm(teamHandler(&teamDoubles{role: "admin", failOn: testCase.call, err: testCase.err}), testCase.path, url.Values{}, true)

		if response.Code != http.StatusNotFound || !strings.Contains(response.Body.String(), testCase.message) {
			t.Errorf("%s: %d", name, response.Code)
		}
	}
}

func TestTeam_NotMember_404(t *testing.T) {
	doubles := adminTeam()
	doubles.listTeams = []teamservice.TeamView{{ID: "other", Name: "Other", Role: "admin"}}

	if response := getPage(teamHandler(doubles), "/teams/t1", true); response.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", response.Code)
	}
}

func TestTeam_UnexpectedErrors_500(t *testing.T) {
	cases := []struct{ call, method, path string }{
		{"create team", "POST", "/teams/new"},
		{"list", "GET", "/teams/t1"},
		{"members", "GET", "/teams/t1"},
		{"pending", "GET", "/teams/t1"},
		{"keys", "GET", "/teams/t1"},
		{"rename", "POST", "/teams/t1/rename"},
		{"role", "POST", "/teams/t1/members/u2/role"},
		{"remove", "POST", "/teams/t1/members/u2/remove"},
		{"invite", "POST", "/teams/t1/invitations"},
		{"revoke invitation", "POST", "/teams/t1/invitations/i1/revoke"},
		{"create key", "POST", "/teams/t1/keys"},
		{"revoke key", "POST", "/teams/t1/keys/k1/revoke"},
	}
	for _, testCase := range cases {
		response := sendAs(teamHandler(&teamDoubles{role: "admin", failOn: testCase.call, err: errUnexpected}), testCase.method, testCase.path, true)

		if response.Code != http.StatusInternalServerError {
			t.Errorf("%s: status %d, want 500", testCase.call, response.Code)
		}
	}
}

func TestTeam_FailureReload_TeamGone_404(t *testing.T) {
	doubles := &teamDoubles{role: "admin", failOn: "role", err: team.ErrTeamNeedsAdmin}
	doubles.listTeams = []teamservice.TeamView{}

	if response := postForm(teamHandler(doubles), "/teams/t1/members/u1/role", url.Values{}, true); response.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404 when the team vanished", response.Code)
	}
}
