package report

import "time"

type Bucket struct {
	Start     time.Time
	Visitors  int64
	Pageviews int64
}

func FillBuckets(period Period, got []Bucket) []Bucket {
	byStart := make(map[int64]Bucket, len(got))
	for _, bucket := range got {
		byStart[bucket.Start.UnixNano()] = bucket
	}
	starts := period.Buckets()
	filled := make([]Bucket, 0, len(starts))
	for _, start := range starts {
		bucket := byStart[start.UnixNano()]
		filled = append(filled, Bucket{Start: start, Visitors: bucket.Visitors, Pageviews: bucket.Pageviews})
	}
	return filled
}
