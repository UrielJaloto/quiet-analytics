package sessionstore

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/session"
	"github.com/UrielJaloto/quiet-analytics/internal/services/enrich"
)

var _ enrich.SessionStore = (*Store)(nil)

func at(hour, minute int) time.Time {
	return time.Date(2026, 11, 4, hour, minute, 0, 0, time.UTC)
}

func TestStore_PutFind(t *testing.T) {
	store := NewStore()
	stored := session.Session{ID: "a1", StartedAt: at(10, 0), LastSeen: at(10, 5)}

	store.Put("s1:v1", stored)
	got, ok := store.Find("s1:v1")

	if !ok || got != stored {
		t.Errorf("Get = %+v, %v; want %+v, true", got, ok, stored)
	}
}

func TestStore_GetMissing(t *testing.T) {
	got, ok := NewStore().Find("s1:v1")

	if ok || got != (session.Session{}) {
		t.Errorf("Get = %+v, %v; want zero, false", got, ok)
	}
}

func TestStore_Sweep_RemovesIdle(t *testing.T) {
	store := NewStore()
	store.Put("old", session.Session{ID: "a1", LastSeen: at(10, 0)})
	store.Put("recent", session.Session{ID: "a2", LastSeen: at(10, 40)})

	removed := store.Sweep(at(10, 30))

	_, hasOld := store.Find("old")
	_, hasRecent := store.Find("recent")
	if removed != 1 || hasOld || !hasRecent {
		t.Errorf("Sweep = %d, old kept %v, recent kept %v; want 1, false, true", removed, hasOld, hasRecent)
	}
}

func TestStore_Sweep_EqualIsKept(t *testing.T) {
	store := NewStore()
	store.Put("edge", session.Session{ID: "a1", LastSeen: at(10, 30)})

	if removed := store.Sweep(at(10, 30)); removed != 0 || store.Len() != 1 {
		t.Errorf("Sweep = %d, Len = %d; want 0, 1", removed, store.Len())
	}
}

func TestStore_Clear(t *testing.T) {
	store := NewStore()
	for index := range 3 {
		store.Put(fmt.Sprintf("k%d", index), session.Session{ID: fmt.Sprintf("a%d", index)})
	}

	store.Clear()

	if got := store.Len(); got != 0 {
		t.Errorf("Len = %d, want 0", got)
	}
}

func TestStore_Concurrent(t *testing.T) {
	store := NewStore()
	var group sync.WaitGroup

	for worker := range 50 {
		group.Go(func() {
			key := fmt.Sprintf("k%d", worker)
			store.Put(key, session.Session{ID: key, LastSeen: at(11, 0)})
			store.Find(key)
			store.Sweep(at(10, 0))
		})
	}
	group.Wait()

	if got := store.Len(); got != 50 {
		t.Errorf("Len = %d, want 50", got)
	}
}
