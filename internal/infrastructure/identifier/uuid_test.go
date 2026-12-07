package identifier

import (
	"bytes"
	"crypto/rand"
	"io"
	"regexp"
	"slices"
	"testing"
	"testing/iotest"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/services/enrich"
)

var _ enrich.IDGenerator = (*Generator)(nil)

var uuidV7 = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

type clockFunc func() time.Time

func (f clockFunc) Now() time.Time {
	return f()
}

func fixedTime(at time.Time) clockFunc {
	return func() time.Time { return at }
}

func TestGenerator_NewID_FormatAndVersion(t *testing.T) {
	now := time.Date(2026, 11, 4, 12, 0, 0, 123_000_000, time.UTC)
	generator := NewGenerator(fixedTime(now), bytes.NewReader(make([]byte, 10)))

	if got := generator.NewID(); got != "01a1a66e-2a7b-7000-8000-000000000000" {
		t.Errorf("New = %s, want 01a1a66e-2a7b-7000-8000-000000000000", got)
	}
}

func TestGenerator_NewID_KeepsRandomBitsOutsideVersionAndVariant(t *testing.T) {
	now := time.Date(2026, 11, 4, 12, 0, 0, 123_000_000, time.UTC)
	generator := NewGenerator(fixedTime(now), bytes.NewReader(bytes.Repeat([]byte{0xff}, 10)))

	if got := generator.NewID(); got != "01a1a66e-2a7b-7fff-bfff-ffffffffffff" {
		t.Errorf("New = %s, want 01a1a66e-2a7b-7fff-bfff-ffffffffffff", got)
	}
}

func TestGenerator_NewID_IsTimeOrdered(t *testing.T) {
	start := time.Date(2026, 11, 4, 12, 0, 0, 0, time.UTC)
	calls := 0
	now := clockFunc(func() time.Time {
		calls++
		return start.Add(time.Duration(calls) * time.Millisecond)
	})
	generator := NewGenerator(now, bytes.NewReader(bytes.Repeat([]byte{0xff, 0x00}, 50)))

	var ids []string
	for range 10 {
		ids = append(ids, generator.NewID())
	}

	if !slices.IsSorted(ids) {
		t.Errorf("ids are not ordered by creation: %v", ids)
	}
}

func TestGenerator_NewID_DefaultIsUnique(t *testing.T) {
	generator := NewGenerator(fixedTime(time.Date(2026, 11, 4, 12, 0, 0, 0, time.UTC)), rand.Reader)
	seen := make(map[string]bool, 1000)

	for range 1000 {
		id := generator.NewID()
		if !uuidV7.MatchString(id) || seen[id] {
			t.Fatalf("New = %s: invalid or repeated", id)
		}
		seen[id] = true
	}
}

func TestGenerator_NewID_ReaderFails_Panics(t *testing.T) {
	generator := NewGenerator(fixedTime(time.Time{}), iotest.ErrReader(io.ErrUnexpectedEOF))
	defer func() {
		if recovered := recover(); recovered != "identifier: random source failed" {
			t.Errorf("panic = %v, want identifier: random source failed", recovered)
		}
	}()

	generator.NewID()
}
