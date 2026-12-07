package sitedirectory

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/site"
)

const RefreshInterval = 30 * time.Second

var ErrNotReady = errors.New("site directory not loaded")

type SiteLister interface {
	All(ctx context.Context) ([]site.Site, error)
}

type Directory struct {
	lister SiteLister
	mutex  sync.RWMutex
	sites  map[site.Domain]site.Site
	ready  bool
}

func NewDirectory(lister SiteLister) *Directory {
	return &Directory{lister: lister}
}

func (d *Directory) Open(ctx context.Context) error {
	return d.Refresh(ctx)
}

func (d *Directory) Close() error {
	return nil
}

func (d *Directory) Refresh(ctx context.Context) error {
	listed, err := d.lister.All(ctx)
	if err != nil {
		return fmt.Errorf("list sites: %w", err)
	}
	byDomain := make(map[site.Domain]site.Site, len(listed))
	for _, found := range listed {
		byDomain[found.Domain] = found
	}
	d.mutex.Lock()
	defer d.mutex.Unlock()
	d.sites = byDomain
	d.ready = true
	return nil
}

func (d *Directory) Find(_ context.Context, domain site.Domain) (site.Site, error) {
	d.mutex.RLock()
	defer d.mutex.RUnlock()
	if !d.ready {
		return site.Site{}, ErrNotReady
	}
	found, ok := d.sites[domain]
	if !ok {
		return site.Site{}, site.ErrSiteNotFound
	}
	return found, nil
}
