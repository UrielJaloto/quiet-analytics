//go:build integration

package e2e

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestE2E_PageviewsReachDashboard(t *testing.T) {
	t.Parallel()
	stack, owner := startWithOwner(t)
	visits := map[string][]string{
		"203.0.113.1": {"/", "/blog", "/blog/"},
		"203.0.113.2": {"/", "/pricing"},
		"203.0.113.3": {"/docs"},
		"203.0.113.4": {"/"},
	}
	for address, paths := range visits {
		for _, path := range paths {
			pageview(t, stack, address, owner.domain, path)
		}
	}

	waitForPageviews(t, stack, owner.key, owner.domain, 7)

	totals := aggregate(t, stack, owner.key, owner.domain, "")
	if totals["visitors"] != 4 || totals["visits"] != 4 {
		t.Errorf("totals = %v, want 4 visitors and 4 visits", totals)
	}
	if page := owner.browser.get("/" + owner.domain + "?period=day"); !strings.Contains(page.body, `<div class="value">7</div>`) {
		t.Errorf("dashboard lacks the 7 pageviews:\n%s", page.body)
	}
	if row := rowOf(breakdown(t, stack, owner.key, owner.domain, "page", ""), "page", "/blog"); row == nil || row["pageviews"] != float64(2) {
		t.Errorf("/blog row = %v, want 2 pageviews", row)
	}
}

func TestE2E_RejectsAndDrops(t *testing.T) {
	t.Parallel()
	stack, owner := startWithOwner(t)
	pageview(t, stack, "203.0.113.30", owner.domain, "/")
	waitForPageviews(t, stack, owner.key, owner.domain, 1)
	page := "https://" + owner.domain + "/"
	rejected := []struct {
		name string
		body string
		want int
	}{
		{"oversized", `{"d":"` + strings.Repeat("a", 4090) + `"}`, http.StatusRequestEntityTooLarge},
		{"broken json", `{`, http.StatusBadRequest},
		{"no dot in domain", hitBody("localhost", "https://localhost/", ""), http.StatusBadRequest},
		{"bad event name", `{"n":"a/b","d":"` + owner.domain + `","u":"` + page + `"}`, http.StatusBadRequest},
		{"foreign url", hitBody(owner.domain, "https://elsewhere.example.org/", ""), http.StatusBadRequest},
	}
	for _, testCase := range rejected {
		if answer := sendHit(t, stack, "203.0.113.31", chromeDesktop, testCase.body); answer.status != testCase.want {
			t.Errorf("%s: status %d, want %d", testCase.name, answer.status, testCase.want)
		}
	}

	dropped := []response{
		sendHit(t, stack, "203.0.113.32", chromeDesktop, foreignHit()),
		sendHit(t, stack, "203.0.113.33", "curl/8.0", hitBody(owner.domain, page, "")),
		sendHit(t, stack, "203.0.113.34", chromeDesktop, hitBody(owner.domain, page, ""), "Purpose", "prefetch"),
	}
	for index, answer := range dropped {
		if answer.status != http.StatusAccepted {
			t.Errorf("dropped hit %d: status %d, want 202", index, answer.status)
		}
	}
	limited := burst(t, stack, "203.0.113.35", foreignHit(), 41)

	if limited.status != http.StatusTooManyRequests || limited.header.Get("Retry-After") != "1" {
		t.Errorf("burst never limited: last answer %d %v", limited.status, limited.header)
	}
	if metricValue(t, stack, `quiet_events_received_total{outcome="unknown_site"}`) < 1 || metricValue(t, stack, `quiet_events_received_total{outcome="bot"}`) != 2 {
		t.Errorf("drop counters wrong:\n%s", fetch(t, stack.Metrics+"/metrics").body)
	}
	time.Sleep(time.Second)
	if pageviews := aggregate(t, stack, owner.key, owner.domain, "")["pageviews"]; pageviews != 1 {
		t.Errorf("pageviews = %d, want the dropped hits left out", pageviews)
	}
}

func foreignHit() string {
	domain := uniqueDomain()
	return hitBody(domain, "https://"+domain+"/", "")
}

func burst(t *testing.T, running *stack, address, body string, count int) response {
	t.Helper()
	var last response
	for index := 0; index < count; index++ {
		last = sendHit(t, running, address, chromeDesktop, body)
		if last.status == http.StatusTooManyRequests {
			return last
		}
	}
	return last
}

func TestE2E_SourcesAndUTM(t *testing.T) {
	t.Parallel()
	stack, owner := startWithOwner(t)
	home := "https://" + owner.domain + "/"
	hits := []struct{ address, page, referrer string }{
		{"203.0.113.21", home, ""},
		{"203.0.113.22", home, "https://www.google.com/"},
		{"203.0.113.23", home, "https://news.ycombinator.com/item?id=1"},
		{"203.0.113.24", home, "https://blog.golang.org/x"},
		{"203.0.113.25", home, "https://" + owner.domain + "/other"},
		{"203.0.113.26", home + "?utm_source=newsletter&utm_medium=email&utm_campaign=launch", "https://www.google.com/"},
	}
	for _, hit := range hits {
		if answer := sendHit(t, stack, hit.address, chromeDesktop, hitBody(owner.domain, hit.page, hit.referrer)); answer.status != http.StatusAccepted {
			t.Fatalf("hit from %s = %d", hit.address, answer.status)
		}
	}

	waitForPageviews(t, stack, owner.key, owner.domain, 6)

	sources := breakdown(t, stack, owner.key, owner.domain, "source", "")
	for source, visitors := range map[string]float64{"Direct": 2, "Google": 1, "Hacker News": 1, "blog.golang.org": 1, "newsletter": 1} {
		if row := rowOf(sources, "source", source); row == nil || row["visitors"] != visitors {
			t.Errorf("source %s = %v, want %v visitors (all rows %v)", source, row, visitors, sources)
		}
	}
	if rowOf(breakdown(t, stack, owner.key, owner.domain, "utm_medium", ""), "utm_medium", "email") == nil {
		t.Error("utm_medium lacks email")
	}
	if rowOf(breakdown(t, stack, owner.key, owner.domain, "utm_campaign", ""), "utm_campaign", "launch") == nil {
		t.Error("utm_campaign lacks launch")
	}
}

func TestE2E_FiltersAndBreakdowns(t *testing.T) {
	t.Parallel()
	stack, owner := startWithOwner(t)
	pages := []string{"/a", "/a", "/a", "/a", "/a", "/a", "/b", "/b", "/b", "/b", "/c", "/c"}
	brazilian := map[int]bool{0: true, 1: true, 2: true, 6: true, 10: true}
	for index, path := range pages {
		address := "8.8.8.8"
		if brazilian[index] {
			address = "200.160.2.3"
		}
		userAgent := strings.Replace(chromeDesktop, "Chrome/142.0.0.0", fmt.Sprintf("Chrome/142.0.0.%d", index), 1)
		if answer := sendHit(t, stack, address, userAgent, hitBody(owner.domain, "https://"+owner.domain+path, "")); answer.status != http.StatusAccepted {
			t.Fatalf("hit %d = %d", index, answer.status)
		}
	}

	waitForPageviews(t, stack, owner.key, owner.domain, 12)

	if brazil := aggregate(t, stack, owner.key, owner.domain, "&filter=country:BR"); brazil["visitors"] != 5 || brazil["pageviews"] != 5 {
		t.Errorf("filtered totals = %v, want 5 visitors and 5 pageviews", brazil)
	}
	if second := breakdown(t, stack, owner.key, owner.domain, "page", "&limit=2&page=2"); len(second) != 1 || second[0]["page"] != "/c" {
		t.Errorf("second page = %v, want only /c", second)
	}
	report := owner.browser.get("/" + owner.domain + "?period=day").body
	if !strings.Contains(report, `href="?filter=country%3ABR&amp;period=day"`) {
		t.Errorf("country row lacks the filter link:\n%s", report)
	}
	if filtered := owner.browser.get("/" + owner.domain + "?filter=country%3ABR&period=day").body; !strings.Contains(filtered, `class="chip" href="?period=day"`) {
		t.Errorf("chip does not remove the filter:\n%s", filtered)
	}
}

func rowOf(rows []map[string]any, dimension, value string) map[string]any {
	for _, row := range rows {
		if row[dimension] == value {
			return row
		}
	}
	return nil
}
