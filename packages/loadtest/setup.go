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
	jar, _ := cookiejar.New(nil)
	d := &dashboard{
		client: &http.Client{Jar: jar, Timeout: client.Timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		base:   base,
	}
	suffix := randomHex()
	domain := "load-" + suffix + ".example.com"
	if _, err := d.post(ctx, "/signup", url.Values{"email": {"load-" + suffix + "@example.com"}, "password": {setupPassword}}, http.StatusSeeOther); err != nil {
		return target{}, fmt.Errorf("sign up: %w", err)
	}
	form, err := d.get(ctx, "/sites/new")
	if err != nil {
		return target{}, err
	}
	team := teamPattern.FindStringSubmatch(form)
	if team == nil {
		return target{}, fmt.Errorf("new site form lists no team")
	}
	if _, err := d.post(ctx, "/sites/new", url.Values{"domain": {domain}, "timezone": {"UTC"}, "team_id": {team[1]}}, http.StatusSeeOther); err != nil {
		return target{}, fmt.Errorf("add site: %w", err)
	}
	if _, err := d.get(ctx, "/teams/"+team[1]); err != nil {
		return target{}, err
	}
	page, err := d.post(ctx, "/teams/"+team[1]+"/keys", url.Values{"name": {"load test"}}, http.StatusOK)
	if err != nil {
		return target{}, fmt.Errorf("create key: %w", err)
	}
	secret := secretPattern.FindStringSubmatch(page)
	if secret == nil {
		return target{}, fmt.Errorf("key page shows no secret")
	}
	return target{domain: domain, key: secret[1]}, nil
}

func (d *dashboard) get(ctx context.Context, path string) (string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, d.base+path, nil)
	if err != nil {
		return "", err
	}
	return d.send(request, http.StatusOK)
}

func (d *dashboard) post(ctx context.Context, path string, values url.Values, want int) (string, error) {
	if d.csrf != "" {
		values.Set("csrf_token", d.csrf)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, d.base+path, strings.NewReader(values.Encode()))
	if err != nil {
		return "", err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return d.send(request, want)
}

func (d *dashboard) send(request *http.Request, want int) (string, error) {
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
	buffer := make([]byte, 6)
	rand.Read(buffer)
	return hex.EncodeToString(buffer)
}
