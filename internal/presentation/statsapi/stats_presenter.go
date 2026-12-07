package statsapi

import (
	"bytes"
	"encoding/json"
	"strconv"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/services/report"
)

type orderedObject struct {
	buffer bytes.Buffer
}

func (o *orderedObject) field(name string, value []byte) {
	if o.buffer.Len() > 0 {
		o.buffer.WriteByte(',')
	}
	encodedName, _ := json.Marshal(name)
	o.buffer.Write(encodedName)
	o.buffer.WriteByte(':')
	o.buffer.Write(value)
}

func (o *orderedObject) bytes() []byte {
	return []byte("{" + o.buffer.String() + "}")
}

func number(count int64) []byte {
	return []byte(strconv.FormatInt(count, 10))
}

func text(value string) []byte {
	encoded, _ := json.Marshal(value)
	return encoded
}

func results(body []byte) []byte {
	var envelope orderedObject
	envelope.field("results", body)
	return envelope.bytes()
}

func array(items [][]byte) []byte {
	return append(append([]byte("["), bytes.Join(items, []byte(","))...), ']')
}

func aggregateBody(metrics []report.MetricResult) []byte {
	var object orderedObject
	for _, metric := range metrics {
		var value orderedObject
		value.field("value", number(metric.Value))
		object.field(metric.Name, value.bytes())
	}
	return results(object.bytes())
}

func timeseriesBody(points []report.Point) []byte {
	items := make([][]byte, 0, len(points))
	for _, point := range points {
		var item orderedObject
		item.field("date", text(point.Start.Format(time.RFC3339)))
		item.field("visitors", number(point.Visitors))
		item.field("pageviews", number(point.Pageviews))
		items = append(items, item.bytes())
	}
	return results(array(items))
}

func breakdownBody(property string, rows []report.BreakdownRow) []byte {
	items := make([][]byte, 0, len(rows))
	for _, row := range rows {
		var item orderedObject
		item.field(property, text(row.Value))
		item.field("visitors", number(row.Visitors))
		item.field("pageviews", number(row.Pageviews))
		if row.HasBounceRate {
			item.field("bounce_rate", number(row.BounceRate))
		}
		items = append(items, item.bytes())
	}
	return results(array(items))
}
