package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strings"
)

const suffixBytes = 6

const setupPassword = "load-test-password"

var (
	csrfPattern   = regexp.MustCompile(`name="csrf_token" value="([^"]+)"`)
	teamPattern   = regexp.MustCompile(`<option value="([^"]+)"`)
	secretPattern = regexp.MustCompile(`<pre>(qa_[A-Za-z0-9_-]+)</pre>`)
)

type target struct {
	domain string
	key    string
}

type dashboard struct {
	client *http.Client
	base   string
	csrf   string
}

func setup(ctx context.Context, client *http.Client, base string) (target, error) {
	board, err := newDashboard(client, base)
	if err != nil {
		return target{}, err
	}
	suffix := randomHex()
	domain := "load-" + suffix + ".example.com"
	if _, err := board.postForm(ctx, "/signup", url.Values{"email": {"load-" + suffix + "@example.com"}, "password": {setupPassword}}, http.StatusSeeOther); err != nil {
		return target{}, fmt.Errorf("sign up: %w", err)
	}
	teamID, err := board.addSite(ctx, domain)
	if err != nil {
		return target{}, err
	}
	key, err := board.createKey(ctx, teamID)
	if err != nil {
		return target{}, err
	}
	return target{domain: domain, key: key}, nil
}

func newDashboard(client *http.Client, base string) (*dashboard, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	return &dashboard{
		client: &http.Client{Jar: jar, Timeout: client.Timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		base:   base,
	}, nil
}

func (d *dashboard) addSite(ctx context.Context, domain string) (string, error) {
	form, err := d.get(ctx, "/sites/new")
	if err != nil {
		return "", err
	}
	team := teamPattern.FindStringSubmatch(form)
	if team == nil {
		return "", fmt.Errorf("new site form lists no team")
	}
	if _, err := d.postForm(ctx, "/sites/new", url.Values{"domain": {domain}, "timezone": {"UTC"}, "team_id": {team[1]}}, http.StatusSeeOther); err != nil {
		return "", fmt.Errorf("add site: %w", err)
	}
	return team[1], nil
}

func (d *dashboard) createKey(ctx context.Context, teamID string) (string, error) {
	if _, err := d.get(ctx, "/teams/"+teamID); err != nil {
		return "", err
	}
	page, err := d.postForm(ctx, "/teams/"+teamID+"/keys", url.Values{"name": {"load test"}}, http.StatusOK)
	if err != nil {
		return "", fmt.Errorf("create key: %w", err)
	}
	secret := secretPattern.FindStringSubmatch(page)
	if secret == nil {
		return "", fmt.Errorf("key page shows no secret")
	}
	return secret[1], nil
}

func (d *dashboard) get(ctx context.Context, path string) (string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, d.base+path, nil)
	if err != nil {
		return "", err
	}
	return d.sendRequest(request, http.StatusOK)
}

func (d *dashboard) postForm(ctx context.Context, path string, values url.Values, want int) (string, error) {
	if d.csrf != "" {
		values.Set("csrf_token", d.csrf)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, d.base+path, strings.NewReader(values.Encode()))
	if err != nil {
		return "", err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return d.sendRequest(request, want)
}

func (d *dashboard) sendRequest(request *http.Request, want int) (string, error) {
	response, err := d.client.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return "", err
	}
	if response.StatusCode != want {
		return "", fmt.Errorf("%s %s answered %d, want %d", request.Method, request.URL.Path, response.StatusCode, want)
	}
	if match := csrfPattern.FindSubmatch(body); match != nil {
		d.csrf = string(match[1])
	}
	return string(body), nil
}

func randomHex() string {
	buffer := make([]byte, suffixBytes)
	rand.Read(buffer)
	return hex.EncodeToString(buffer)
}
