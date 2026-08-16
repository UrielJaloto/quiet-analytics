package traffic

import "testing"

func TestUnknownClient(t *testing.T) {
	want := Client{Country: "ZZ", Browser: "Unknown", OS: "Unknown"}

	if got := UnknownClient(); got != want {
		t.Errorf("UnknownClient = %+v, want %+v", got, want)
	}
}

func TestClientHints_HasUserAgent(t *testing.T) {
	cases := map[string]bool{
		"":            false,
		"   ":         false,
		"\t":          false,
		"Mozilla/5.0": true,
	}
	for agent, want := range cases {
		t.Run(agent, func(t *testing.T) {
			if got := (ClientHints{UserAgent: agent}).HasUserAgent(); got != want {
				t.Errorf("HasUserAgent(%q) = %v, want %v", agent, got, want)
			}
		})
	}
}

func TestErrBot_Message(t *testing.T) {
	if got := ErrBot.Error(); got != "bot traffic" {
		t.Errorf("message = %q", got)
	}
}
