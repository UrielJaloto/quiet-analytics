package ingest

import (
	"context"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/event"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/site"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/traffic"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/visitor"
)

type directoryStub struct {
	site  site.Site
	err   error
	calls int
	got   site.Domain
}

func (d *directoryStub) Find(_ context.Context, domain site.Domain) (site.Site, error) {
	d.calls++
	d.got = domain
	return d.site, d.err
}

type describerStub struct {
	client traffic.Client
	err    error
	calls  int
	got    traffic.ClientHints
}

func (d *describerStub) Describe(hints traffic.ClientHints) (traffic.Client, error) {
	d.calls++
	d.got = hints
	return d.client, d.err
}

type identifierStub struct {
	hash  visitor.Hash
	err   error
	calls int
	got   visitor.Identity
}

func (i *identifierStub) Identify(_ context.Context, id visitor.Identity) (visitor.Hash, error) {
	i.calls++
	i.got = id
	return i.hash, i.err
}

type publisherSpy struct {
	err    error
	events []event.Event
}

func (p *publisherSpy) Publish(_ context.Context, incoming event.Event) error {
	p.events = append(p.events, incoming)
	return p.err
}

type clockStub struct {
	now time.Time
}

func (c clockStub) Now() time.Time {
	return c.now
}
