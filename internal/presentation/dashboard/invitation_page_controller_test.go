package dashboard

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/team"
)

func TestInvite_Anonymous_ShowsSignup(t *testing.T) {
	response := getPage(newAccountFixture().handler(), "/invite/inv-token", false)

	body := response.Body.String()
	if response.Code != http.StatusOK || !strings.Contains(body, `value="bia@example.com"`) || !strings.Contains(body, `name="invitation" value="inv-token"`) || !strings.Contains(body, "Join Acme") {
		t.Errorf("GET /invite = %d %s", response.Code, body)
	}
}

func TestInvite_SignedIn_ShowsAccept(t *testing.T) {
	body := getPage(newAccountFixture().handler(), "/invite/inv-token", true).Body.String()

	if !strings.Contains(body, `action="/invite/inv-token"`) || !strings.Contains(body, "Accept invitation") {
		t.Errorf("signed-in invite page lacks the accept form: %s", body)
	}
}

func TestInvite_NotFound(t *testing.T) {
	for _, signedIn := range []bool{false, true} {
		fixture := newAccountFixture()
		fixture.invitations.findErr = team.ErrInvitationNotFound
		fixture.invitations.acceptErr = team.ErrInvitationNotFound

		response := getPage(fixture.handler(), "/invite/tok", false)
		if signedIn {
			response = postForm(fixture.handler(), "/invite/tok", url.Values{}, true)
		}

		if response.Code != http.StatusNotFound || !strings.Contains(response.Body.String(), "invitation not found") {
			t.Errorf("signed in %v: %d", signedIn, response.Code)
		}
	}
}

func TestInvite_Accept_SignedIn(t *testing.T) {
	fixture := newAccountFixture()

	response := postForm(fixture.handler(), "/invite/inv-token", url.Values{}, true)

	want := fixture.invitations.accepted
	if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/sites" || want.UserID != testViewer.UserID || want.Email != testViewer.Email || want.Token != "inv-token" {
		t.Errorf("POST /invite = %d, accepted %+v", response.Code, want)
	}
}
