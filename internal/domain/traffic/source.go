package traffic

import "strings"

const Direct Source = "Direct"

type Source string

var sourcesByFirstLabel = map[string]Source{
	"google": "Google",
	"yandex": "Yandex",
}

var sourcesByHost = map[string]Source{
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

func ClassifySource(reference Referrer, utm UTM) Source {
	if utm.Source != "" {
		return Source(utm.Source)
	}
	if reference.Empty() {
		return Direct
	}
	return classifyHost(string(reference))
}

func classifyHost(host string) Source {
	firstLabel, _, hasDot := strings.Cut(host, ".")
	if source, isKnown := sourcesByFirstLabel[firstLabel]; isKnown && hasDot {
		return source
	}
	if source, isKnown := sourcesByHost[host]; isKnown {
		return source
	}
	return Source(host)
}
