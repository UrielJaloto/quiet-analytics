package report

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestParseDimension_All(t *testing.T) {
	cases := map[string]Dimension{
		"page": Page, "entry_page": EntryPage, "source": SourceDimension, "utm_medium": UTMMedium,
		"utm_campaign": UTMCampaign, "country": Country, "browser": Browser, "os": OS,
		"device": DeviceDimension, "event": EventDimension,
	}
	for input, want := range cases {
		if got, err := ParseDimension(input); err != nil || got != want {
			t.Errorf("ParseDimension(%q) = %q, %v; want %q, nil", input, got, err, want)
		}
	}
	for _, input := range []string{"Page", "", "city"} {
		if got, err := ParseDimension(input); !errors.Is(err, ErrInvalidProperty) || got != "" {
			t.Errorf("ParseDimension(%q) = %q, %v; want ErrInvalidProperty", input, got, err)
		}
	}
}

func TestDimensions_Order(t *testing.T) {
	want := []Dimension{Page, EntryPage, SourceDimension, UTMMedium, UTMCampaign, Country, Browser, OS, DeviceDimension, EventDimension}

	if got := Dimensions(); !slices.Equal(got, want) {
		t.Errorf("Dimensions = %v, want %v", got, want)
	}
}

func TestDimension_Flags(t *testing.T) {
	sessionScoped := []Dimension{EntryPage, SourceDimension, UTMMedium, UTMCampaign}
	withBounces := []Dimension{EntryPage, SourceDimension}
	for _, dimension := range Dimensions() {
		if got, want := dimension.SessionScoped(), slices.Contains(sessionScoped, dimension); got != want {
			t.Errorf("%s.SessionScoped = %v, want %v", dimension, got, want)
		}
		if got, want := dimension.HasBounceRate(), slices.Contains(withBounces, dimension); got != want {
			t.Errorf("%s.HasBounceRate = %v, want %v", dimension, got, want)
		}
	}
}

func TestParseFilter_Cases(t *testing.T) {
	cases := []struct {
		input   string
		want    Filter
		wantErr error
	}{
		{input: "page:/blog", want: Filter{Dimension: Page, Value: "/blog"}},
		{input: "source:Hacker News", want: Filter{Dimension: SourceDimension, Value: "Hacker News"}},
		{input: "page:/a:b", want: Filter{Dimension: Page, Value: "/a:b"}},
		{input: "page:" + strings.Repeat("a", 512), want: Filter{Dimension: Page, Value: strings.Repeat("a", 512)}},
		{input: "page:", wantErr: ErrInvalidFilter},
		{input: ":x", wantErr: ErrInvalidFilter},
		{input: "city:Lisbon", wantErr: ErrInvalidFilter},
		{input: "page", wantErr: ErrInvalidFilter},
		{input: "page:" + strings.Repeat("a", 513), wantErr: ErrInvalidFilter},
	}
	for _, testCase := range cases {
		got, err := ParseFilter(testCase.input)

		if got != testCase.want || !errors.Is(err, testCase.wantErr) {
			t.Errorf("ParseFilter(%.20q) = %+v, %v; want %+v, %v", testCase.input, got, err, testCase.want, testCase.wantErr)
		}
	}
}

func TestParseFilters_FirstErrorWins(t *testing.T) {
	got, err := ParseFilters([]string{"page:/a", "bad", "city:x"})

	if !errors.Is(err, ErrInvalidFilter) || got != nil {
		t.Errorf("ParseFilters = %v, %v; want nil, ErrInvalidFilter", got, err)
	}
}

func TestParseFilters_KeepsOrder(t *testing.T) {
	got, err := ParseFilters([]string{"source:X", "page:/a"})

	want := []Filter{{Dimension: SourceDimension, Value: "X"}, {Dimension: Page, Value: "/a"}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("ParseFilters = %v, %v; want %v, nil", got, err, want)
	}
}

func TestParseFilters_Empty(t *testing.T) {
	got, err := ParseFilters(nil)

	if err != nil || got == nil || len(got) != 0 {
		t.Errorf("ParseFilters(nil) = %#v, %v; want empty slice, nil", got, err)
	}
}

func TestDimensionErrors_Messages(t *testing.T) {
	if ErrInvalidProperty.Error() != "invalid property" || ErrInvalidFilter.Error() != "invalid filter" {
		t.Errorf("messages = %q, %q", ErrInvalidProperty, ErrInvalidFilter)
	}
}
