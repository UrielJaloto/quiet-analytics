package useragent

import (
	"strings"

	"github.com/UrielJaloto/quiet-analytics/internal/services/client"
)

const unknown = "Unknown"

type rule struct {
	tokens []string
	name   string
}

var browsers = []rule{
	{tokens: []string{"Edg/"}, name: "Edge"},
	{tokens: []string{"OPR/", "Opera"}, name: "Opera"},
	{tokens: []string{"SamsungBrowser/"}, name: "Samsung Internet"},
	{tokens: []string{"YaBrowser/"}, name: "Yandex"},
	{tokens: []string{"Firefox/", "FxiOS/"}, name: "Firefox"},
	{tokens: []string{"CriOS/", "Chrome/"}, name: "Chrome"},
	{tokens: []string{"Safari/"}, name: "Safari"},
}

var systems = []rule{
	{tokens: []string{"Windows NT"}, name: "Windows"},
	{tokens: []string{"iPhone", "iPad", "iPod"}, name: "iOS"},
	{tokens: []string{"Android"}, name: "Android"},
	{tokens: []string{"CrOS"}, name: "ChromeOS"},
	{tokens: []string{"Mac OS X", "Macintosh"}, name: "macOS"},
	{tokens: []string{"Linux"}, name: "Linux"},
}

var bots = []string{
	"bot", "crawl", "spider", "slurp", "curl", "wget", "python-requests", "python-urllib",
	"go-http-client", "java/", "okhttp", "axios", "node-fetch", "headlesschrome", "phantomjs",
	"lighthouse", "pingdom", "uptimerobot", "facebookexternalhit", "whatsapp", "preview",
}

type Parser struct{}

func (Parser) Parse(userAgent string) client.UserAgent {
	if isBot(userAgent) {
		return client.UserAgent{Browser: unknown, OS: unknown, IsBot: true}
	}
	return client.UserAgent{Browser: firstMatch(browsers, userAgent), OS: firstMatch(systems, userAgent)}
}

func isBot(userAgent string) bool {
	lowered := strings.ToLower(userAgent)
	for _, token := range bots {
		if strings.Contains(lowered, token) {
			return true
		}
	}
	return false
}

func firstMatch(rules []rule, userAgent string) string {
	for _, candidate := range rules {
		if candidate.matches(userAgent) {
			return candidate.name
		}
	}
	return unknown
}

func (r rule) matches(userAgent string) bool {
	for _, token := range r.tokens {
		if strings.Contains(userAgent, token) {
			return true
		}
	}
	return false
}
