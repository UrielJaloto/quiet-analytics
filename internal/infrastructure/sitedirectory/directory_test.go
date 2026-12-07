package sitedirectory

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/site"
	"github.com/UrielJaloto/quiet-analytics/internal/services/ingest"
)

var _ ingest.SiteDirectory = (*Directory)(nil)

type listerStub struct {
	mutex sync.Mutex
	sites []site.Site
	err   error
}

func newLister(domains ...site.Domain) *listerStub {
	lister := &listerStub{}
	lister.set(domains...)
	return lister
}

func (l *listerStub) set(domains ...site.Domain) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	l.sites = nil
	for _, domain := range domains {
		l.sites = append(l.sites, site.Site{ID: "id-" + string(domain), Domain: domain})
	}
}

func (l *listerStub) fail(err error) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	l.err = err
}

func (l *listerStub) All(_ context.Context) ([]site.Site, error) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	return l.sites, l.err
}

func refreshed(t *testing.T, lister *listerStub) *Directory {
	t.Helper()
	directory := NewDirectory(lister)
	if err := directory.Refresh(context.Background()); err != nil {
		t.Fatalf("Refresh = %v", err)
	}
	return directory
}

func tickUntilRefreshed(tick chan<- time.Time) {
	tick <- time.Time{}
	tick <- time.Time{}
}

func TestFind_BeforeRefresh_NotReady(t *testing.T) {
	_, err := NewDirectory(newLister("example.com")).Find(context.Background(), "example.com")

	if !errors.Is(err, ErrNotReady) || err.Error() != "site directory not loaded" {
		t.Errorf("Find = %v, want ErrNotReady", err)
	}
}

func TestFind_AfterRefresh(t *testing.T) {
	directory := refreshed(t, newLister("example.com"))

	found, err := directory.Find(context.Background(), "example.com")
	_, missingErr := directory.Find(context.Background(), "other.com")

	if err != nil || found.ID != "id-example.com" || !errors.Is(missingErr, site.ErrSiteNotFound) {
		t.Errorf("Find = %+v, %v; other.com %v; want example.com and ErrSiteNotFound", found, err, missingErr)
	}
}

func TestRefresh_Error_KeepsPrevious(t *testing.T) {
	lister := newLister("example.com")
	directory := refreshed(t, lister)
	cause := errors.New("x")
	lister.fail(cause)

	err := directory.Refresh(context.Background())

	_, findErr := directory.Find(context.Background(), "example.com")
	if !errors.Is(err, cause) || err.Error() != "list sites: x" || findErr != nil {
		t.Errorf("Refresh = %v, Find = %v; want list sites: x and example.com still found", err, findErr)
	}
}

func TestDirectory_OpenLoadsSitesAndCloseIsSafe(t *testing.T) {
	directory := NewDirectory(newLister("example.com"))

	if err := directory.Open(context.Background()); err != nil {
		t.Fatalf("Open = %v", err)
	}

	if found, err := directory.Find(context.Background(), "example.com"); err != nil || found.ID != "id-example.com" || directory.Close() != nil {
		t.Errorf("Find = %+v, %v; want id-example.com after Open", found, err)
	}
}
