package site

import (
	"errors"
	"time"
)

const (
	MaximumSitesPerTeam = 50
	defaultTimezone     = "UTC"
	localTimezone       = "Local"
)

var (
	ErrInvalidTimezone = errors.New("invalid time zone")
	ErrSiteNotFound    = errors.New("site not found")
	ErrDomainTaken     = errors.New("domain already registered")
	ErrSiteLimit       = errors.New("site limit reached")
)

type Timezone struct {
	name string
	loc  *time.Location
}

func ParseTimezone(text string) (Timezone, error) {
	if text == "" {
		text = defaultTimezone
	}
	if text == localTimezone {
		return Timezone{}, ErrInvalidTimezone
	}
	location, err := time.LoadLocation(text)
	if err != nil {
		return Timezone{}, ErrInvalidTimezone
	}
	return Timezone{name: text, loc: location}, nil
}

func (tz Timezone) Name() string {
	return tz.name
}

func (tz Timezone) Location() *time.Location {
	return tz.loc
}

type Site struct {
	ID        string
	TeamID    string
	Domain    Domain
	Timezone  Timezone
	CreatedAt time.Time
}

func NewSite(teamID string, domain Domain, timezone Timezone) Site {
	return Site{TeamID: teamID, Domain: domain, Timezone: timezone}
}

type Principal struct {
	UserID string
	TeamID string
}

func UserPrincipal(id string) Principal {
	return Principal{UserID: id}
}

func TeamPrincipal(id string) Principal {
	return Principal{TeamID: id}
}

func (p Principal) Team() bool {
	return p.TeamID != ""
}

func Snippet(domain Domain, collectorURL string) string {
	return `<script defer data-domain="` + string(domain) + `" src="` + collectorURL + `/script.js"></script>`
}
