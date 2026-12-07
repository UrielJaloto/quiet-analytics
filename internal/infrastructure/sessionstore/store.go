package sessionstore

import (
	"sync"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/session"
)

type Store struct {
	mutex    sync.Mutex
	sessions map[string]session.Session
}

func NewStore() *Store {
	return &Store{sessions: make(map[string]session.Session)}
}

func (s *Store) Find(key string) (session.Session, bool) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	found, ok := s.sessions[key]
	return found, ok
}

func (s *Store) Put(key string, value session.Session) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.sessions[key] = value
}

func (s *Store) Sweep(idleBefore time.Time) int {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	removed := 0
	for key, stored := range s.sessions {
		if stored.LastSeen.Before(idleBefore) {
			delete(s.sessions, key)
			removed++
		}
	}
	return removed
}

func (s *Store) Len() int {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return len(s.sessions)
}

func (s *Store) Clear() {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	clear(s.sessions)
}
