package report

import (
	"testing"
	"time"
)

func TestPeriod_FillBuckets_FillsZerosAndIgnoresOutside(t *testing.T) {
	tz := saoPaulo(t)
	period, err := ParsePeriod(PeriodQuery{Kind: "day"}, tz, paulistaNow(t))
	if err != nil {
		t.Fatal(err)
	}
	midnight := localDay(t, tz, "2026-11-03")
	tenOClock := midnight.Add(10 * time.Hour)
	got := []Bucket{
		{Start: tenOClock.UTC(), Visitors: 3, Pageviews: 5},
		{Start: midnight.AddDate(0, 0, 1), Visitors: 9, Pageviews: 9},
	}

	filled := FillBuckets(period, got)

	if len(filled) != 24 {
		t.Fatalf("FillBuckets = %d buckets, want 24", len(filled))
	}
	for i, bucket := range filled {
		want := Bucket{Start: midnight.Add(time.Duration(i) * time.Hour)}
		if i == 10 {
			want.Visitors, want.Pageviews = 3, 5
		}
		if !bucket.Start.Equal(want.Start) || bucket.Visitors != want.Visitors || bucket.Pageviews != want.Pageviews {
			t.Errorf("bucket %d = %+v, want %+v", i, bucket, want)
		}
	}
}
