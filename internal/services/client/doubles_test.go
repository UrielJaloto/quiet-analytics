package client

import "net/netip"

type geoStub struct {
	country string
	calls   int
	got     netip.Addr
}

func (g *geoStub) Country(address netip.Addr) string {
	g.calls++
	g.got = address
	return g.country
}

type parserStub struct {
	userAgent UserAgent
	calls     int
	got       string
}

func (p *parserStub) Parse(userAgent string) UserAgent {
	p.calls++
	p.got = userAgent
	return p.userAgent
}
