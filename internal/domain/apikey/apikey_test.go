package apikey

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/token"
)

const zeroSecret = "qa_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

func TestParseKeyName_Limits(t *testing.T) {
	cases := []struct {
		name    string
		input   string
		want    KeyName
		wantErr error
	}{
		{name: "empty", input: "", wantErr: ErrInvalidKeyName},
		{name: "space", input: " ", wantErr: ErrInvalidKeyName},
		{name: "one rune", input: "a", want: "a"},
		{name: "60 runes", input: strings.Repeat("é", 60), want: KeyName(strings.Repeat("é", 60))},
		{name: "61 runes", input: strings.Repeat("é", 61), wantErr: ErrInvalidKeyName},
		{name: "surrounding spaces", input: " ci ", want: "ci"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := ParseKeyName(testCase.input)

			if got != testCase.want || !errors.Is(err, testCase.wantErr) {
				t.Errorf("ParseKeyName = %q, %v; want %q, %v", got, err, testCase.want, testCase.wantErr)
			}
		})
	}
}

func TestNewSecret_Format(t *testing.T) {
	got := NewSecret(token.NewToken([token.Size]byte{}))

	if got != zeroSecret || len(got) != 46 {
		t.Errorf("NewSecret = %q (%d chars), want %q (46 chars)", got, len(got), zeroSecret)
	}
}

func TestSecret_Prefix(t *testing.T) {
	if got := Secret(zeroSecret).Prefix(); got != "AAAAAAAA" {
		t.Errorf("Prefix = %q, want AAAAAAAA", got)
	}
}

func TestParseSecret_Valid_RoundTrips(t *testing.T) {
	want := NewSecret(token.NewToken([token.Size]byte{5, 6, 7}))

	got, err := ParseSecret(string(want))

	if err != nil || got != want {
		t.Errorf("ParseSecret = %q, %v; want %q, nil", got, err, want)
	}
}

func TestParseSecret_Invalid(t *testing.T) {
	valid := token.NewToken([token.Size]byte{5}).String()
	inputs := map[string]string{
		"empty":           "",
		"prefix only":     "qa_",
		"short":           "qa_short",
		"uppercase":       "QA_" + valid,
		"no prefix":       valid,
		"trailing char":   "qa_" + valid + "x",
		"bearer included": "Bearer qa_" + valid,
	}
	for name, input := range inputs {
		t.Run(name, func(t *testing.T) {
			got, err := ParseSecret(input)

			if !errors.Is(err, ErrInvalidKey) || got != "" {
				t.Errorf("ParseSecret(%q) = %q, %v; want ErrInvalidKey", input, got, err)
			}
		})
	}
}

func TestSecret_Hash_IsTokenHash(t *testing.T) {
	issued := token.NewToken([token.Size]byte{9})

	if got := NewSecret(issued).Hash(); got != issued.Hash() {
		t.Errorf("Hash = %s, want %s", got, issued.Hash())
	}
}

func TestSecret_Issue_SetsPrefixAndHash(t *testing.T) {
	secret := NewSecret(token.NewToken([token.Size]byte{}))

	got := secret.Issue("t1", "ci")

	want := APIKey{TeamID: "t1", Name: "ci", Prefix: "AAAAAAAA", Hash: secret.Hash()}
	if got != want || got.HasBeenUsed() {
		t.Errorf("Issue = %+v (used %v), want %+v unused", got, got.HasBeenUsed(), want)
	}
}

func TestAPIKey_HasBeenUsed_AfterUse(t *testing.T) {
	key := APIKey{LastUsedAt: time.Date(2026, 11, 3, 10, 0, 0, 0, time.UTC)}

	if !key.HasBeenUsed() {
		t.Error("HasBeenUsed = false, want true")
	}
}

func TestAPIKey_UsageStale(t *testing.T) {
	lastUsed := time.Date(2026, 11, 3, 10, 0, 0, 0, time.UTC)
	cases := []struct {
		name string
		key  APIKey
		now  time.Time
		want bool
	}{
		{name: "59 seconds later", key: APIKey{LastUsedAt: lastUsed}, now: lastUsed.Add(59 * time.Second), want: false},
		{name: "60 seconds later", key: APIKey{LastUsedAt: lastUsed}, now: lastUsed.Add(60 * time.Second), want: true},
		{name: "never used", key: APIKey{}, now: lastUsed, want: true},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := testCase.key.UsageStale(testCase.now); got != testCase.want {
				t.Errorf("UsageStale = %v, want %v", got, testCase.want)
			}
		})
	}
}

func TestErrors_Messages(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{err: ErrInvalidKeyName, want: "key name must have 1 to 60 characters"},
		{err: ErrInvalidKey, want: "invalid api key"},
		{err: ErrKeyNotFound, want: "api key not found"},
		{err: ErrKeyLimit, want: "api key limit reached"},
	}
	for _, testCase := range cases {
		if got := testCase.err.Error(); got != testCase.want {
			t.Errorf("message = %q, want %q", got, testCase.want)
		}
	}
}
