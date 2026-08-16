package traffic

import (
	"errors"
	"net/netip"
	"strings"
)

const (
	UnknownCountry = "ZZ"
	UnknownName    = "Unknown"
)

var ErrBot = errors.New("bot traffic")

type Client struct {
	Country string
	Browser string
	OS      string
}

func UnknownClient() Client {
	return Client{Country: UnknownCountry, Browser: UnknownName, OS: UnknownName}
}

type ClientHints struct {
	IP         netip.Addr
	UserAgent  string
	IsPrefetch bool
}

func (h ClientHints) HasUserAgent() bool {
	return strings.TrimSpace(h.UserAgent) != ""
}
