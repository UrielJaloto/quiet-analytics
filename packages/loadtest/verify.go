package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

type totals struct {
	pageviews int
	visitors  int
}

type statsClient struct {
	http     *http.Client
	base     string
	key      string
	domain   string
	interval time.Duration
}

func (c statsClient) totals(ctx context.Context) (totals, error) {
	query := url.Values{"site_id": {c.domain}, "metrics": {"pageviews,visitors"}, "period": {"day"}}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/api/v1/stats/aggregate?"+query.Encode(), nil)
	if err != nil {
		return totals{}, err
	}
	request.Header.Set("Authorization", "Bearer "+c.key)
	response, err := c.http.Do(request)
	if err != nil {
		return totals{}, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return totals{}, fmt.Errorf("aggregate answered %d", response.StatusCode)
	}
	var decoded struct {
		Results map[string]struct {
			Value int `json:"value"`
		} `json:"results"`
	}
	if err := json.NewDecoder(response.Body).Decode(&decoded); err != nil {
		return totals{}, err
	}
	return totals{pageviews: decoded.Results["pageviews"].Value, visitors: decoded.Results["visitors"].Value}, nil
}

func verify(ctx context.Context, stats statsClient, found results, settle time.Duration) error {
	want := totals{pageviews: found.acceptedTotal(), visitors: len(found.accepted)}
	deadline := time.Now().Add(settle)
	var got totals
	for {
		var err error
		got, err = stats.totals(ctx)
		if err != nil {
			return err
		}
		if got.pageviews == want.pageviews || !time.Now().Before(deadline) {
			break
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(stats.interval):
		}
	}
	if got.pageviews != want.pageviews {
		return fmt.Errorf("stored %d pageviews, collector accepted %d", got.pageviews, want.pageviews)
	}
	if got.visitors != want.visitors {
		return fmt.Errorf("stored %d visitors, collector accepted events from %d", got.visitors, want.visitors)
	}
	return nil
}
