package traffic

import (
	"errors"
	"net/url"
	"strings"
)

const (
	MaximumURLBytes = 2048
	wwwPrefix       = "www."
)

var ErrInvalidURL = errors.New("invalid url")

type PageURL struct {
	Host string
	Path Pathname
	UTM  UTM
}

func ParsePageURL(text string) (PageURL, error) {
	if text == "" || len(text) > MaximumURLBytes {
		return PageURL{}, ErrInvalidURL
	}
	parsed, err := url.Parse(text)
	if err != nil || !isWebURL(parsed) {
		return PageURL{}, ErrInvalidURL
	}
	return PageURL{
		Host: normalizeHost(parsed.Hostname()),
		Path: NormalizePath(parsed.EscapedPath()),
		UTM:  ParseUTM(parsed.Query()),
	}, nil
}

func isWebURL(address *url.URL) bool {
	scheme := strings.ToLower(address.Scheme)
	isHTTP := scheme == "http" || scheme == "https"
	return isHTTP && address.Hostname() != ""
}

func normalizeHost(host string) string {
	return strings.TrimPrefix(strings.ToLower(host), wwwPrefix)
}
