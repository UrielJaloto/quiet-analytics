package ingest

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/event"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/site"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/traffic"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/visitor"
)

var ErrPublish = errors.New("event not accepted")

type SiteDirectory interface {
	Find(ctx context.Context, domain site.Domain) (site.Site, error)
}

type ClientDescriber interface {
	Describe(h traffic.ClientHints) (traffic.Client, error)
}

type VisitorIdentifier interface {
	Identify(ctx context.Context, id visitor.Identity) (visitor.Hash, error)
}

type EventPublisher interface {
	Publish(ctx context.Context, e event.Event) error
}

type Clock interface {
	Now() time.Time
}

type HitInput struct {
	Hit    event.RawHit
	Client traffic.ClientHints
}

type IngestService struct {
	sites    SiteDirectory
	clients  ClientDescriber
	visitors VisitorIdentifier
	events   EventPublisher
	clock    Clock
}

func NewIngestService(sites SiteDirectory, clients ClientDescriber, visitors VisitorIdentifier, events EventPublisher, clock Clock) *IngestService {
	return &IngestService{sites: sites, clients: clients, visitors: visitors, events: events, clock: clock}
}

func (s *IngestService) Collect(ctx context.Context, in HitInput) error {
	hit, err := event.NewHit(in.Hit)
	if err != nil {
		return err
	}
	status, err := s.findSite(ctx, hit.Domain)
	if err != nil {
		return err
	}
	client, err := s.clients.Describe(in.Client)
	if err != nil {
		return err
	}
	now := s.clock.Now()
	hash, err := s.identify(ctx, visitor.Identity{SiteID: status.ID, IP: in.Client.IP, UserAgent: in.Client.UserAgent, At: now})
	if err != nil {
		return err
	}
	return s.publish(ctx, hit.Event(event.Origin{SiteID: status.ID, Visitor: hash, Client: client, At: now}))
}

func (s *IngestService) findSite(ctx context.Context, domain site.Domain) (site.Site, error) {
	status, err := s.sites.Find(ctx, domain)
	if errors.Is(err, site.ErrSiteNotFound) {
		return site.Site{}, err
	}
	if err != nil {
		return site.Site{}, fmt.Errorf("%w: find site: %w", ErrPublish, err)
	}
	return status, nil
}

func (s *IngestService) identify(ctx context.Context, id visitor.Identity) (visitor.Hash, error) {
	hash, err := s.visitors.Identify(ctx, id)
	if err != nil {
		return "", fmt.Errorf("%w: identify visitor: %w", ErrPublish, err)
	}
	return hash, nil
}

func (s *IngestService) publish(ctx context.Context, incoming event.Event) error {
	if err := s.events.Publish(ctx, incoming); err != nil {
		return fmt.Errorf("%w: publish: %w", ErrPublish, err)
	}
	return nil
}
