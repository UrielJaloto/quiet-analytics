package traffic

import "testing"

func TestClassifySource_DirectAndUTM(t *testing.T) {
	cases := []struct {
		name      string
		reference string
		utm       UTM
		want      string
	}{
		{name: "nothing", reference: "", want: Direct},
		{name: "utm beats referrer", reference: "google.com", utm: UTM{Source: "newsletter"}, want: "newsletter"},
		{name: "utm only", reference: "", utm: UTM{Source: "ads"}, want: "ads"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := ClassifySource(testCase.reference, testCase.utm); got != testCase.want {
				t.Errorf("ClassifySource = %q, want %q", got, testCase.want)
			}
		})
	}
}

func TestClassifySource_KnownHosts(t *testing.T) {
	cases := map[string]string{
		"google.com":           "Google",
		"google.com.br":        "Google",
		"google.de":            "Google",
		"yandex.ru":            "Yandex",
		"bing.com":             "Bing",
		"duckduckgo.com":       "DuckDuckGo",
		"search.yahoo.com":     "Yahoo",
		"baidu.com":            "Baidu",
		"ecosia.org":           "Ecosia",
		"facebook.com":         "Facebook",
		"m.facebook.com":       "Facebook",
		"l.facebook.com":       "Facebook",
		"instagram.com":        "Instagram",
		"l.instagram.com":      "Instagram",
		"t.co":                 "X",
		"x.com":                "X",
		"twitter.com":          "X",
		"linkedin.com":         "LinkedIn",
		"lnkd.in":              "LinkedIn",
		"reddit.com":           "Reddit",
		"old.reddit.com":       "Reddit",
		"out.reddit.com":       "Reddit",
		"news.ycombinator.com": "Hacker News",
		"youtube.com":          "YouTube",
		"m.youtube.com":        "YouTube",
		"github.com":           "GitHub",
		"chatgpt.com":          "ChatGPT",
	}
	for reference, want := range cases {
		t.Run(string(reference), func(t *testing.T) {
			if got := ClassifySource(reference, UTM{}); got != want {
				t.Errorf("ClassifySource(%q) = %q, want %q", reference, got, want)
			}
		})
	}
}

func TestClassifySource_PrefixIsNotEnough(t *testing.T) {
	for _, reference := range []string{"notgoogle.com", "googleblog.com", "news.google.com", "mybing.com", "google"} {
		t.Run(string(reference), func(t *testing.T) {
			if got := ClassifySource(reference, UTM{}); got != reference {
				t.Errorf("ClassifySource(%q) = %q, want the host", reference, got)
			}
		})
	}
}

func TestClassifySource_OtherHost_ReturnsHost(t *testing.T) {
	if got := ClassifySource("blog.golang.org", UTM{}); got != "blog.golang.org" {
		t.Errorf("ClassifySource = %q, want blog.golang.org", got)
	}
}

func BenchmarkClassifySource(b *testing.B) {
	for b.Loop() {
		ClassifySource("blog.golang.org", UTM{})
	}
}
