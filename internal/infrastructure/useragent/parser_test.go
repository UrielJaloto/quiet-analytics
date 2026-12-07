package useragent

import (
	"strings"
	"testing"

	"github.com/UrielJaloto/quiet-analytics/internal/services/client"
)

var _ client.UserAgentParser = Parser{}

const chromeDesktop = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/142.0.0.0 Safari/537.36"

func TestParse_Browsers(t *testing.T) {
	cases := []struct {
		userAgent string
		browser   string
		text      string
	}{
		{userAgent: chromeDesktop + " Edg/142.0.0.0", browser: "Edge", text: "Windows"},
		{userAgent: chromeDesktop, browser: "Chrome", text: "Windows"},
		{userAgent: chromeDesktop + " OPR/124.0.0.0", browser: "Opera", text: "Windows"},
		{userAgent: "Opera/9.80 (X11; Linux x86_64) Presto/2.12.388 Version/12.16", browser: "Opera", text: "Linux"},
		{userAgent: "Mozilla/5.0 (Linux; Android 15; SM-S928B) AppleWebKit/537.36 (KHTML, like Gecko) SamsungBrowser/28.0 Chrome/130.0.0.0 Mobile Safari/537.36", browser: "Samsung Internet", text: "Android"},
		{userAgent: "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) YaBrowser/25.8.0.0 Chrome/138.0.0.0 Safari/537.36", browser: "Yandex", text: "Windows"},
		{userAgent: "Mozilla/5.0 (Macintosh; Intel Mac OS X 15.6; rv:144.0) Gecko/20100101 Firefox/144.0", browser: "Firefox", text: "macOS"},
		{userAgent: "Mozilla/5.0 (iPhone; CPU iPhone OS 18_6 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) CriOS/142.0 Mobile/15E148 Safari/604.1", browser: "Chrome", text: "iOS"},
		{userAgent: "Mozilla/5.0 (iPad; CPU OS 18_6 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) FxiOS/144.0 Mobile/15E148 Safari/605.1.15", browser: "Firefox", text: "iOS"},
		{userAgent: "Mozilla/5.0 (iPod touch; CPU iPhone OS 18_6 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/26.0 Mobile/15E148 Safari/604.1", browser: "Safari", text: "iOS"},
		{userAgent: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/26.0 Safari/605.1.15", browser: "Safari", text: "macOS"},
		{userAgent: "Mozilla/5.0 (X11; CrOS x86_64 16328.65.0) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/142.0.0.0 Safari/537.36", browser: "Chrome", text: "ChromeOS"},
		{userAgent: "Mozilla/5.0 (X11; Linux x86_64; rv:144.0) Gecko/20100101 Firefox/144.0", browser: "Firefox", text: "Linux"},
		{userAgent: "Lynx/2.9.2 libwww-FM/2.14", browser: "Unknown", text: "Unknown"},
	}
	for _, testCase := range cases {
		got := Parser{}.Parse(testCase.userAgent)

		want := client.UserAgent{Browser: testCase.browser, OS: testCase.text}
		if got != want {
			t.Errorf("Parse(%.60q) = %+v, want %+v", testCase.userAgent, got, want)
		}
	}
}

func TestParse_Bots(t *testing.T) {
	tokens := []string{
		"Googlebot", "Crawler", "Spider", "Slurp", "CURL", "Wget", "Python-Requests", "Python-urllib",
		"Go-http-client", "Java/", "OkHttp", "Axios", "Node-Fetch", "HeadlessChrome", "PhantomJS",
		"Lighthouse", "Pingdom", "UptimeRobot", "facebookexternalhit", "WhatsApp", "Preview",
	}
	if len(tokens) != len(bots) {
		t.Fatalf("%d tokens tested, %d in the bot table", len(tokens), len(bots))
	}
	for index, token := range tokens {
		if !strings.Contains(strings.ToLower(token), bots[index]) {
			t.Fatalf("token %d = %q does not embed table entry %q", index, token, bots[index])
		}
		got := Parser{}.Parse("Mozilla/5.0 (compatible; X" + token + "/1.0)")

		if !got.IsBot {
			t.Errorf("Parse with %q = %+v, want IsBot", token, got)
		}
	}
}

func BenchmarkParse_Chrome(b *testing.B) {
	for b.Loop() {
		Parser{}.Parse(chromeDesktop)
	}
}
