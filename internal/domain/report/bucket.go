package report

import "time"

type Bucket struct {
	Start     time.Time
	Visitors  int64
	Pageviews int64
}

func (p Period) FillBuckets(got []Bucket) []Bucket {
	byStart := make(map[int64]Bucket, len(got))
	for _, bucket := range got {
		byStart[bucket.Start.UnixNano()] = bucket
	}
	starts := p.Buckets()
	filled := make([]Bucket, 0, len(starts))
	for _, start := range starts {
		bucket := byStart[start.UnixNano()]
		filled = append(filled, Bucket{Start: start, Visitors: bucket.Visitors, Pageviews: bucket.Pageviews})
	}
	return filled
}
