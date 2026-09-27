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
	mutex    sync.Mutex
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
	directory := New(lister)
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
	_, err := New(newLister("example.com")).Find(context.Background(), "example.com")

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

func TestRun_TickRefreshes(t *testing.T) {
	lister := newLister("example.com")
	directory := refreshed(t, lister)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	tick := make(chan time.Time)
	go directory.Run(ctx, tick, func(error) {})
	lister.set("example.com", "new.com")

	tickUntilRefreshed(tick)

	if _, err := directory.Find(context.Background(), "new.com"); err != nil {
		t.Errorf("Find(new.com) = %v, want found after the tick", err)
	}
}

func TestRun_TickRemovesDeleted(t *testing.T) {
	lister := newLister("example.com")
	directory := refreshed(t, lister)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	tick := make(chan time.Time)
	go directory.Run(ctx, tick, func(error) {})
	lister.set()

	tickUntilRefreshed(tick)

	if _, err := directory.Find(context.Background(), "example.com"); !errors.Is(err, site.ErrSiteNotFound) {
		t.Errorf("Find(example.com) = %v, want ErrSiteNotFound after the tick", err)
	}
}

func TestRun_ErrorReported_ContextStops(t *testing.T) {
	lister := newLister()
	lister.fail(errors.New("x"))
	directory := New(lister)
	ctx, cancel := context.WithCancel(context.Background())
	tick := make(chan time.Time)
	reported := make(chan error, 2)
	stopped := make(chan struct{})
	go func() {
		directory.Run(ctx, tick, func(err error) { reported <- err })
		close(stopped)
	}()

	tick <- time.Time{}
	err := <-reported
	cancel()

	select {
	case <-stopped:
	case <-time.After(10 * time.Second):
		t.Fatal("Run did not return after cancel")
	}
	if err == nil || err.Error() != "list sites: x" || len(reported) != 0 {
		t.Errorf("reported %v and %d more, want one list sites: x", err, len(reported))
	}
}
