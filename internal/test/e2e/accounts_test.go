//go:build integration

package e2e

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

func TestE2E_SignUpAddSiteSnippet(t *testing.T) {
	t.Parallel()
	stack := startStack(t)
	browser := newBrowser(t, stack.API)

	signedUp := browser.postForm("/signup", url.Values{"email": {uniqueEmail()}, "password": {password}})

	cookie := signedUp.header.Get("Set-Cookie")
	for _, attribute := range []string{"quiet_session=", "Path=/", "Max-Age=2592000", "HttpOnly", "SameSite=Lax"} {
		if !strings.Contains(cookie, attribute) {
			t.Errorf("session cookie %q lacks %s", cookie, attribute)
		}
	}
	if strings.Contains(cookie, "Secure") {
		t.Errorf("session cookie %q must not be Secure on an http base URL", cookie)
	}
	domain := uniqueDomain()
	if forged := browser.postRaw("/sites/new", url.Values{"domain": {domain}, "timezone": {"UTC"}, "team_id": {browser.firstTeamID()}}); forged.status != http.StatusForbidden {
		t.Errorf("form without csrf_token = %d, want 403", forged.status)
	}
	browser.addSite(domain)
	snippet := `&lt;script defer data-domain=&#34;` + domain + `&#34; src=&#34;http://localhost:8081/script.js&#34;&gt;&lt;/script&gt;`
	if settings := browser.get("/" + domain + "/settings"); !strings.Contains(settings.body, snippet) {
		t.Errorf("settings lack the snippet:\n%s", settings.body)
	}
}

func TestE2E_TeamInviteAndRoles(t *testing.T) {
	t.Parallel()
	mail := newSMTPFake(t)
	stack := startStack(t, mail.env()...)
	admin := newBrowser(t, stack.API)
	adminEmail := uniqueEmail()
	admin.signUp(adminEmail)
	domain := uniqueDomain()
	teamID := admin.addSite(domain)
	viewerEmail := uniqueEmail()
	admin.get("/teams/" + teamID)
	if invited := admin.postForm("/teams/"+teamID+"/invitations", url.Values{"email": {viewerEmail}, "role": {"viewer"}}); !strings.Contains(invited.body, "Invitation sent to "+viewerEmail) {
		t.Fatalf("invite = %d\n%s", invited.status, invited.body)
	}

	viewer := newBrowser(t, stack.API)
	link := mail.linkTo(t, viewerEmail, "invite")
	invitation := viewer.get(link)
	viewer.signUpWith(url.Values{"email": {viewerEmail}, "password": {password}, "invitation": {hiddenInvitation(t, invitation.body)}})

	if report := viewer.get("/" + domain); report.status != http.StatusOK {
		t.Errorf("viewer report = %d", report.status)
	}
	if settings := viewer.get("/" + domain + "/settings"); strings.Contains(settings.body, "/delete") {
		t.Error("viewer settings show the delete form")
	}
	if deleted := viewer.postForm("/"+domain+"/delete", url.Values{}); deleted.status != http.StatusNotFound {
		t.Errorf("viewer delete = %d, want 404", deleted.status)
	}
	admin.get("/teams/" + teamID)
	demoted := admin.postForm("/teams/"+teamID+"/members/"+userIDOf(t, adminEmail)+"/role", url.Values{"role": {"viewer"}})
	if demoted.status != http.StatusUnprocessableEntity || !strings.Contains(demoted.body, "team needs an admin") {
		t.Errorf("sole admin demotion = %d", demoted.status)
	}
	outsider := newBrowser(t, stack.API)
	outsider.signUp(uniqueEmail())
	if foreign := outsider.get("/" + domain); foreign.status != http.StatusNotFound {
		t.Errorf("other team report = %d, want 404", foreign.status)
	}
}

func TestE2E_PasswordReset(t *testing.T) {
	t.Parallel()
	mail := newSMTPFake(t)
	stack := startStack(t, mail.env()...)
	email := uniqueEmail()
	first := newBrowser(t, stack.API)
	first.signUp(email)
	second := newBrowser(t, stack.API)
	second.postForm("/login", url.Values{"email": {email}, "password": {password}})

	newBrowser(t, stack.API).postForm("/forgot", url.Values{"email": {email}})
	link := mail.linkTo(t, email, "reset")
	resetter := newBrowser(t, stack.API)
	if reset := resetter.postForm(link, url.Values{"password": {"brand-new-password"}}); reset.status != http.StatusSeeOther {
		t.Fatalf("reset = %d %s", reset.status, reset.body)
	}

	for name, old := range map[string]*browser{"first": first, "second": second} {
		if page := old.get("/sites"); page.status != http.StatusSeeOther || page.header.Get("Location") != "/login" {
			t.Errorf("%s session still valid: %d", name, page.status)
		}
	}
	if login := newBrowser(t, stack.API).postForm("/login", url.Values{"email": {email}, "password": {"brand-new-password"}}); login.status != http.StatusSeeOther {
		t.Errorf("new password sign in = %d", login.status)
	}
	if again := resetter.postForm(link, url.Values{"password": {"another-password-1"}}); again.status != http.StatusUnprocessableEntity {
		t.Errorf("second use of the link = %d, want 422", again.status)
	}
}

func TestE2E_LoginRateLimit(t *testing.T) {
	t.Parallel()
	stack := startStack(t)
	email := uniqueEmail()
	newBrowser(t, stack.API).signUp(email)
	attacker := newBrowser(t, stack.API)
	attacker.forwardedFor = "203.0.113.70"

	var last response
	for attempt := 1; attempt <= 6; attempt++ {
		last = attacker.postForm("/login", url.Values{"email": {email}, "password": {"wrong-password-1"}})
		if attempt < 6 && last.status != http.StatusUnprocessableEntity {
			t.Errorf("attempt %d = %d, want 422", attempt, last.status)
		}
	}

	if last.status != http.StatusTooManyRequests || !strings.Contains(last.body, "too many attempts") {
		t.Errorf("sixth attempt = %d", last.status)
	}
	stranger := newBrowser(t, stack.API)
	stranger.forwardedFor = "203.0.113.71"
	known := newBrowser(t, stack.API)
	known.forwardedFor = "203.0.113.72"
	unknownAnswer := stranger.postForm("/login", url.Values{"email": {uniqueEmail()}, "password": {"wrong-password-1"}})
	knownAnswer := known.postForm("/login", url.Values{"email": {registeredEmail(t, stack)}, "password": {"wrong-password-1"}})
	if errorMessage(unknownAnswer.body) != errorMessage(knownAnswer.body) || errorMessage(knownAnswer.body) != "invalid credentials" {
		t.Errorf("unknown email says %q, wrong password says %q", errorMessage(unknownAnswer.body), errorMessage(knownAnswer.body))
	}
}

func registeredEmail(t *testing.T, running *stack) string {
	t.Helper()
	email := uniqueEmail()
	newBrowser(t, running.API).signUp(email)
	return email
}

var errorPattern = regexp.MustCompile(`<p class="error">([^<]*)</p>`)

func errorMessage(body string) string {
	if match := errorPattern.FindStringSubmatch(body); match != nil {
		return match[1]
	}
	return ""
}

func TestE2E_InviteOnlyRegistration(t *testing.T) {
	t.Parallel()
	stack := startStack(t, "QUIET_DATABASE_URL="+freshPostgresDatabase(t), "QUIET_REGISTRATION=invite_only")
	first := newBrowser(t, stack.API)
	first.signUp(uniqueEmail())

	closed := newBrowser(t, stack.API).postForm("/signup", url.Values{"email": {uniqueEmail()}, "password": {password}})
	teamID := first.firstTeamID()
	first.get("/teams/" + teamID)
	invitedEmail := uniqueEmail()
	invited := first.postForm("/teams/"+teamID+"/invitations", url.Values{"email": {invitedEmail}, "role": {"viewer"}})
	token := regexp.MustCompile(`/invite/([A-Za-z0-9_-]+)</pre>`).FindStringSubmatch(invited.body)
	if token == nil {
		t.Fatalf("invitation link not shown:\n%s", invited.body)
	}
	joined := newBrowser(t, stack.API).postForm("/signup", url.Values{"email": {invitedEmail}, "password": {password}, "invitation": {token[1]}})

	if closed.status != http.StatusUnprocessableEntity || errorMessage(closed.body) != "registration closed" {
		t.Errorf("second sign up = %d %q", closed.status, errorMessage(closed.body))
	}
	if joined.status != http.StatusSeeOther {
		t.Errorf("invited sign up = %d %s", joined.status, joined.body)
	}
}

var hiddenInvitationPattern = regexp.MustCompile(`name="invitation" value="([^"]+)"`)

func hiddenInvitation(t *testing.T, body string) string {
	t.Helper()
	match := hiddenInvitationPattern.FindStringSubmatch(body)
	if match == nil {
		t.Fatalf("invitation page lacks the hidden token:\n%s", body)
	}
	return match[1]
}

func userIDOf(t *testing.T, email string) string {
	t.Helper()
	connection, err := pgx.Connect(context.Background(), databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close(context.Background())
	var id string
	if err := connection.QueryRow(context.Background(), "SELECT id::text FROM users WHERE email = $1", email).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}
