package traffic

import (
	"net/url"
	"strings"
	"testing"
)

func TestParseUTM_TrimsAndLimits(t *testing.T) {
	cases := []struct {
		name  string
		query string
		want  UTM
	}{
		{name: "surrounding spaces", query: "utm_source=%20%20news%20%20", want: UTM{Source: "news"}},
		{name: "101 runes", query: "utm_campaign=" + strings.Repeat("ç", 101), want: UTM{Campaign: strings.Repeat("ç", 100)}},
		{name: "repeated key", query: "utm_source=a&utm_source=b", want: UTM{Source: "a"}},
		{name: "no utm", query: "x=1", want: UTM{}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			query, err := url.ParseQuery(testCase.query)
			if err != nil {
				t.Fatal(err)
			}

			if got := ParseUTM(query); got != testCase.want {
				t.Errorf("ParseUTM = %+v, want %+v", got, testCase.want)
			}
		})
	}
}
