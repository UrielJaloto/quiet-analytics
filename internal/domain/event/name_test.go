package event

import (
	"errors"
	"strings"
	"testing"
)

func TestParseEventName_Cases(t *testing.T) {
	cases := []struct {
		input   string
		want    EventName
		wantErr error
	}{
		{input: "", want: Pageview},
		{input: "  ", want: Pageview},
		{input: "pageview", want: Pageview},
		{input: "signup", want: "signup"},
		{input: "  Sign Up: step.2_a-b  ", want: "Sign Up: step.2_a-b"},
		{input: strings.Repeat("a", 64), want: EventName(strings.Repeat("a", 64))},
		{input: strings.Repeat("a", 65), wantErr: ErrInvalidEventName},
		{input: "sign/up", wantErr: ErrInvalidEventName},
		{input: "café", wantErr: ErrInvalidEventName},
		{input: "<script>", wantErr: ErrInvalidEventName},
	}
	for _, testCase := range cases {
		t.Run(testCase.input, func(t *testing.T) {
			got, err := ParseEventName(testCase.input)

			if got != testCase.want || !errors.Is(err, testCase.wantErr) {
				t.Errorf("ParseEventName = %q, %v; want %q, %v", got, err, testCase.want, testCase.wantErr)
			}
		})
	}
}

func TestEventName_Pageview(t *testing.T) {
	if !EventName("pageview").Pageview() || EventName("signup").Pageview() {
		t.Error("Pageview: want true for pageview and false for signup")
	}
}

func TestErrors_Messages(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{err: ErrInvalidEventName, want: "invalid event name"},
		{err: ErrInvalidHit, want: "invalid hit"},
		{err: ErrHostMismatch, want: "url host does not match domain"},
	}
	for _, testCase := range cases {
		if got := testCase.err.Error(); got != testCase.want {
			t.Errorf("message = %q, want %q", got, testCase.want)
		}
	}
}
