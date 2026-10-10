//go:build integration

package postgres

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/apikey"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/site"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/token"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/visitor"
	visitorservice "github.com/UrielJaloto/quiet-analytics/internal/services/visitor"
)

var _ visitorservice.SaltStore = (*SaltRepository)(nil)

func filledReader(value byte) *bytes.Reader {
	return bytes.NewReader(bytes.Repeat([]byte{value}, visitor.SaltSize))
}

func TestSalt_SameDayAgrees(t *testing.T) {
	pool := newTestPool(t)
	day := visitor.NewDay(time.Date(2026, 5, 10, 15, 0, 0, 0, time.UTC))

	first, err := NewSaltRepository(pool, filledReader(1)).Salt(context.Background(), day)
	if err != nil {
		t.Fatalf("first Salt = %v", err)
	}
	second, err := NewSaltRepository(pool, filledReader(2)).Salt(context.Background(), day)

	if err != nil || second != first || first != visitor.Salt(bytes.Repeat([]byte{1}, visitor.SaltSize)) {
		t.Errorf("Salt = %x, %v; want the first replica's salt %x", second, err, first)
	}
}

func TestSalt_DeleteBefore(t *testing.T) {
	pool := newTestPool(t)
	salts := NewSaltRepository(pool, filledReader(1))
	ctx := context.Background()
	middle := visitor.NewDay(time.Date(2026, 5, 10, 0, 0, 0, 0, time.UTC))
	for _, day := range []visitor.Day{middle.Previous(), middle, visitor.NewDay(middle.Time().AddDate(0, 0, 1))} {
		salts.random = filledReader(1)
		if _, err := salts.Salt(ctx, day); err != nil {
			t.Fatal(err)
		}
	}

	deleted, err := salts.DeleteBefore(ctx, middle)

	if deleted != 1 || err != nil {
		t.Errorf("DeleteBefore = %d, %v; want 1, nil", deleted, err)
	}
}

func TestSalt_RandomFails_ReturnsErr(t *testing.T) {
	failure := errors.New("entropy exhausted")
	salts := NewSaltRepository(newTestPool(t), iotest.ErrReader(failure))

	_, err := salts.Salt(context.Background(), visitor.NewDay(time.Now()))

	if !errors.Is(err, failure) || !strings.HasPrefix(err.Error(), "generate salt: ") {
		t.Errorf("Salt = %v, want the wrapped reader error", err)
	}
}

func TestSiteKeySalt_ClosedPool_WrapErrors(t *testing.T) {
	pool := closedPool(t)
	sites := NewSiteRepository(pool)
	keys := NewAPIKeyRepository(pool)
	salts := NewSaltRepository(pool, filledReader(1))
	ctx := context.Background()
	day := visitor.NewDay(time.Now())
	calls := map[string]func() error{
		"count sites: ":       func() error { _, err := sites.CountTeamSites(ctx, unknownUUID); return err },
		"create site: ":       func() error { _, err := sites.Create(ctx, site.Site{TeamID: unknownUUID}); return err },
		"list sites: ":        func() error { _, err := sites.ListTeamSites(ctx, []string{unknownUUID}); return err },
		"find site: ":         func() error { _, err := sites.FindByDomain(ctx, "example.com"); return err },
		"delete site: ":       func() error { return sites.Delete(ctx, unknownUUID) },
		"create api key: ":    func() error { _, err := keys.Create(ctx, apikey.APIKey{TeamID: unknownUUID}); return err },
		"list api keys: ":     func() error { _, err := keys.Active(ctx, unknownUUID); return err },
		"revoke api key: ":    func() error { return keys.Revoke(ctx, unknownUUID, unknownUUID) },
		"find api key: ":      func() error { _, err := keys.FindActive(ctx, token.Hash{}); return err },
		"mark api key used: ": func() error { return keys.MarkUsed(ctx, unknownUUID, time.Now()) },
		"claim salt: ":        func() error { _, err := salts.Salt(ctx, day); return err },
		"delete salts: ":      func() error { _, err := salts.DeleteBefore(ctx, day); return err },
	}
	for prefix, call := range calls {
		err := call()

		if err == nil || !strings.HasPrefix(err.Error(), prefix) || isStoreSentinel(err) {
			t.Errorf("%s error = %v, want it wrapped with the operation name", prefix, err)
		}
	}
}

func isStoreSentinel(err error) bool {
	sentinels := []error{site.ErrSiteNotFound, site.ErrDomainTaken, apikey.ErrKeyNotFound}
	for _, sentinel := range sentinels {
		if errors.Is(err, sentinel) {
			return true
		}
	}
	return false
}
