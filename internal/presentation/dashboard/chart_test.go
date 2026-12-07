package dashboard

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/services/report"
)

var polylinePattern = regexp.MustCompile(`<polyline points="([^"]*)"`)

func pointsOf(visitors ...int64) []report.Point {
	start := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	points := make([]report.Point, len(visitors))
	for index, count := range visitors {
		points[index] = report.Point{Start: start.Add(time.Duration(index) * time.Hour), Visitors: count}
	}
	return points
}

func polylineOf(t *testing.T, svg string) string {
	t.Helper()
	match := polylinePattern.FindStringSubmatch(svg)
	if match == nil {
		t.Fatalf("no polyline in %s", svg)
	}
	return match[1]
}

func TestLineChart_Points(t *testing.T) {
	svg := string(LineChart(pointsOf(0, 5, 10), "day"))

	if got := polylineOf(t, svg); got != "40.0,220.0 420.0,120.0 800.0,20.0" {
		t.Errorf("points = %q", got)
	}
	if !strings.HasPrefix(svg, `<svg viewBox="0 0 800 240" role="img" aria-label="Visitors"`) || !strings.Contains(svg, `class="y-label" x="0" y="20.0">10<`) {
		t.Errorf("svg = %s", svg)
	}
}

func TestLineChart_AllZero(t *testing.T) {
	if got := polylineOf(t, string(LineChart(pointsOf(0, 0), "day"))); got != "40.0,220.0 800.0,220.0" {
		t.Errorf("points = %q", got)
	}
}

func TestLineChart_SinglePoint(t *testing.T) {
	if got := polylineOf(t, string(LineChart(pointsOf(4), "day"))); got != "40.0,20.0" {
		t.Errorf("points = %q", got)
	}
}

func TestLineChart_Labels(t *testing.T) {
	svg := string(LineChart(pointsOf(make([]int64, 24)...), "hour"))

	labels := regexp.MustCompile(`class="x-label"[^>]*>([^<]*)<`).FindAllStringSubmatch(svg, -1)
	want := []string{"00:00", "04:00", "08:00", "12:00", "16:00", "20:00"}
	if len(labels) != len(want) {
		t.Fatalf("labels = %v, want %v", labels, want)
	}
	for item, label := range labels {
		if label[1] != want[item] {
			t.Errorf("label %d = %q, want %q", item, label[1], want[item])
		}
	}
}

func TestLineChart_DailyLabels(t *testing.T) {
	if svg := string(LineChart(pointsOf(1, 2), "day")); !strings.Contains(svg, ">Nov 1</text>") {
		t.Errorf("daily labels = %s", svg)
	}
}

func TestLineChart_Empty(t *testing.T) {
	if svg := string(LineChart(nil, "day")); strings.Contains(svg, "<polyline") || !strings.HasSuffix(svg, "</svg>") {
		t.Errorf("empty chart = %s", svg)
	}
}
