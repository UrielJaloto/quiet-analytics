//go:build integration

package e2e

import (
	"net/http"
	"strings"
	"testing"
)

func TestE2E_HealthReadinessMetrics(t *testing.T) {
	t.Parallel()
	stack := startStack(t)

	for _, target := range []string{stack.Collector + "/healthz", stack.API + "/healthz", stack.API + "/readyz"} {
		if answer := fetch(t, target); answer.status != http.StatusOK || !strings.Contains(answer.body, `"status":"ok"`) {
			t.Errorf("GET %s = %d %s", target, answer.status, answer.body)
		}
	}
	if body := fetch(t, stack.Metrics+"/metrics").body; !strings.Contains(body, `quiet_events_received_total{outcome="accepted"} 0`) {
		t.Errorf("metrics lack the zero accepted counter:\n%s", body)
	}
}

func TestE2E_ScriptServed(t *testing.T) {
	t.Parallel()
	stack := startStack(t)

	answer := fetch(t, stack.Collector+"/script.js")

	if answer.status != http.StatusOK || answer.header.Get("Content-Type") != "application/javascript; charset=utf-8" || answer.header.Get("Cache-Control") != "public, max-age=3600" || len(answer.body) > 1024 {
		t.Errorf("GET /script.js = %d %v, %d bytes", answer.status, answer.header, len(answer.body))
	}
}

func TestE2E_MigrateIdempotentAndUsage(t *testing.T) {
	t.Parallel()
	topic := uniqueName()
	t.Cleanup(func() { deleteTopics(topic) })

	again := runQuiet(storesEnv(topic, uniqueName()), "migrate")
	usage := runQuiet(nil, "bogus")

	if again.code != 0 || !strings.Contains(again.stdout, `"postgres":0,"clickhouse":0`) {
		t.Errorf("migrate again = %d %s %s", again.code, again.stdout, again.stderr)
	}
	if usage.code != 2 || !strings.Contains(usage.stderr, "usage: quiet [collector] [enricher] [api] | migrate | version") {
		t.Errorf("quiet bogus = %d %q", usage.code, usage.stderr)
	}
}

func TestE2E_GracefulShutdown(t *testing.T) {
	t.Parallel()
	stack, owner := startWithOwner(t)
	for _, path := range []string{"/", "/a", "/b"} {
		pageview(t, stack, "203.0.113.10", owner.domain, path)
	}

	if code := stack.stop(t); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	restarted := startProcess(t, stack.environment)

	waitForPageviews(t, restarted, owner.key, owner.domain, 3)
}
