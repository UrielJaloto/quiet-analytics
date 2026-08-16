package site

import (
	"errors"
	"testing"
	_ "time/tzdata"
)

func TestParseTimezone_Cases(t *testing.T) {
	cases := []struct {
		input    string
		wantName string
		wantErr  error
	}{
		{input: "", wantName: "UTC"},
		{input: "UTC", wantName: "UTC"},
		{input: "America/Sao_Paulo", wantName: "America/Sao_Paulo"},
		{input: "Mars/Olympus", wantErr: ErrInvalidTimezone},
		{input: "Local", wantErr: ErrInvalidTimezone},
	}
	for _, testCase := range cases {
		t.Run(testCase.input, func(t *testing.T) {
			got, err := ParseTimezone(testCase.input)

			if !errors.Is(err, testCase.wantErr) {
				t.Fatalf("ParseTimezone(%q) error = %v, want %v", testCase.input, err, testCase.wantErr)
			}
			if got.Name() != testCase.wantName {
				t.Errorf("Name = %q, want %q", got.Name(), testCase.wantName)
			}
			if testCase.wantErr == nil && got.Location().String() != testCase.wantName {
				t.Errorf("Location = %q, want %q", got.Location(), testCase.wantName)
			}
		})
	}
}

func TestNewSite_SetsFields(t *testing.T) {
	timezone, err := ParseTimezone("America/Sao_Paulo")
	if err != nil {
		t.Fatal(err)
	}

	got := NewSite("t1", "example.com", timezone)

	want := Site{TeamID: "t1", Domain: "example.com", Timezone: timezone}
	if got != want {
		t.Errorf("NewSite = %+v, want %+v", got, want)
	}
}

func TestPrincipal_Kinds(t *testing.T) {
	user := UserPrincipal("u")
	team := TeamPrincipal("t")

	if user != (Principal{UserID: "u"}) || user.Team() {
		t.Errorf("UserPrincipal = %+v, Team() = %v", user, user.Team())
	}
	if team != (Principal{TeamID: "t"}) || !team.Team() {
		t.Errorf("TeamPrincipal = %+v, Team() = %v", team, team.Team())
	}
}

func TestSnippet_ExactText(t *testing.T) {
	got := Snippet("example.com", "https://collect.example.net")

	want := `<script defer data-domain="example.com" src="https://collect.example.net/script.js"></script>`
	if got != want {
		t.Errorf("Snippet = %q, want %q", got, want)
	}
}

func TestErrors_Messages(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{err: ErrInvalidTimezone, want: "invalid time zone"},
		{err: ErrSiteNotFound, want: "site not found"},
		{err: ErrDomainTaken, want: "domain already registered"},
		{err: ErrSiteLimit, want: "site limit reached"},
	}
	for _, testCase := range cases {
		if got := testCase.err.Error(); got != testCase.want {
			t.Errorf("message = %q, want %q", got, testCase.want)
		}
	}
}
