package dashboard

import (
	"html/template"
	"math"
	"strconv"
	"strings"

	domainreport "github.com/UrielJaloto/quiet-analytics/internal/domain/report"
	"github.com/UrielJaloto/quiet-analytics/internal/services/report"
)

const (
	chartWidth    = 800.0
	chartHeight   = 240.0
	chartLeft     = 40.0
	chartBottom   = 20.0
	chartTop      = 20.0
	chartLabels   = 6
	hourLabel     = "15:04"
	dayLabel      = "Jan 2"
	labelBaseline = chartHeight - 4
)

func LineChart(points []report.Point, interval string) template.HTML {
	var svg strings.Builder
	svg.WriteString(`<svg viewBox="0 0 800 240" role="img" aria-label="Visitors" xmlns="http://www.w3.org/2000/svg">`)
	if len(points) > 0 {
		peak := peakVisitors(points)
		svg.WriteString(`<text class="y-label" x="0" y="` + coordinate(chartTop) + `">` + strconv.FormatInt(peak, 10) + `</text>`)
		svg.WriteString(`<polyline points="` + polylinePoints(points, peak) + `"/>`)
		writeTimeLabels(&svg, points, interval)
	}
	svg.WriteString(`</svg>`)
	return template.HTML(svg.String())
}

func peakVisitors(points []report.Point) int64 {
	var peak int64
	for _, point := range points {
		peak = max(peak, point.Visitors)
	}
	return peak
}

func polylinePoints(points []report.Point, peak int64) string {
	pairs := make([]string, len(points))
	for item, point := range points {
		pairs[item] = coordinate(plotX(item, len(points))) + "," + coordinate(plotY(point.Visitors, peak))
	}
	return strings.Join(pairs, " ")
}

func writeTimeLabels(svg *strings.Builder, points []report.Point, interval string) {
	layout := dayLabel
	if interval == string(domainreport.Hour) {
		layout = hourLabel
	}
	step := int(math.Ceil(float64(len(points)) / chartLabels))
	for index := 0; index < len(points); index += step {
		label := template.HTMLEscapeString(points[index].Start.Format(layout))
		svg.WriteString(`<text class="x-label" x="` + coordinate(plotX(index, len(points))) + `" y="` + coordinate(labelBaseline) + `">` + label + `</text>`)
	}
}

func plotX(index, count int) float64 {
	if count == 1 {
		return chartLeft
	}
	return chartLeft + float64(index)*(chartWidth-chartLeft)/float64(count-1)
}

func plotY(visitors, peak int64) float64 {
	floor := chartHeight - chartBottom
	if peak == 0 {
		return floor
	}
	return floor - float64(visitors)/float64(peak)*(floor-chartTop)
}

func coordinate(value float64) string {
	return strconv.FormatFloat(value, 'f', 1, 64)
}
