package client

import (
	"net/netip"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/traffic"
)

type GeoLocator interface {
	Country(ip netip.Addr) string
}

type UserAgent struct {
	Browser string
	OS      string
	IsBot   bool
}

type UserAgentParser interface {
	Parse(userAgent string) UserAgent
}

type ClientService struct {
	geo    GeoLocator
	agents UserAgentParser
}

func NewClientService(geo GeoLocator, agents UserAgentParser) *ClientService {
	return &ClientService{geo: geo, agents: agents}
}

func (s *ClientService) Describe(hints traffic.ClientHints) (traffic.Client, error) {
	if hints.IsPrefetch || !hints.HasUserAgent() {
		return traffic.Client{}, traffic.ErrBot
	}
	agent := s.agents.Parse(hints.UserAgent)
	if agent.IsBot {
		return traffic.Client{}, traffic.ErrBot
	}
	return traffic.Client{Country: s.geo.Country(hints.IP), Browser: agent.Browser, OS: agent.OS}, nil
}
