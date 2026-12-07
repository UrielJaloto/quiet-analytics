package visitor

import (
	"context"
	"errors"
	"net/netip"
	"testing"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/visitor"
)

func saltOf(value byte) visitor.Salt {
	var salt visitor.Salt
	for index := range salt {
		salt[index] = value
	}
	return salt
}

func identityAt(t *testing.T, at string) visitor.Identity {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, at)
	if err != nil {
		t.Fatal(err)
	}
	return visitor.Identity{
		SiteID:    "0190a5c8-0000-7000-8000-000000000001",
		IP:        netip.MustParseAddr("203.0.113.7"),
		UserAgent: "Mozilla/5.0 (X11; Linux x86_64)",
		At:        parsed,
	}
}

func assertDays(t *testing.T, got []visitor.Day, want string) {
	t.Helper()
	if len(got) != 1 || got[0].String() != want {
		t.Errorf("days = %v, want [%s]", got, want)
	}
}

func TestIdentify_KnownSalt_ReturnsVector(t *testing.T) {
	store := &saltStoreStub{salt: saltOf(0x01)}
	service := NewVisitorService(store)

	got, err := service.Identify(context.Background(), identityAt(t, "2026-11-03T10:00:00Z"))

	if err != nil || got != "149cea16a2a04507cb1e33078d92f926" {
		t.Errorf("Identify = %q, %v; want the known vector, nil", got, err)
	}
	assertDays(t, store.days, "2026-11-03")
}

func TestIdentify_LocalTimeAfterUTCMidnight_UsesUTCDay(t *testing.T) {
	store := &saltStoreStub{salt: saltOf(0x01)}

	_, err := NewVisitorService(store).Identify(context.Background(), identityAt(t, "2026-11-03T22:30:00-03:00"))

	if err != nil {
		t.Fatalf("Identify error = %v", err)
	}
	assertDays(t, store.days, "2026-11-04")
}

func TestIdentify_StoreFails_WrapsError(t *testing.T) {
	cause := errors.New("db down")
	store := &saltStoreStub{err: cause}

	got, err := NewVisitorService(store).Identify(context.Background(), identityAt(t, "2026-11-03T10:00:00Z"))

	if got != "" || !errors.Is(err, cause) || err.Error() != "load salt: db down" {
		t.Errorf("Identify = %q, %v; want empty hash and load salt: db down", got, err)
	}
}

func TestForget_DeletesBeforeYesterday(t *testing.T) {
	cases := map[string]string{
		"2026-11-03T00:30:00Z":      "2026-11-02",
		"2026-11-03T22:30:00-03:00": "2026-11-03",
	}
	for now, want := range cases {
		t.Run(now, func(t *testing.T) {
			store := &saltStoreStub{}

			err := NewVisitorService(store).Forget(context.Background(), identityAt(t, now).At)

			if err != nil {
				t.Fatalf("Forget error = %v", err)
			}
			assertDays(t, store.deletedBefore, want)
		})
	}
}

func TestForget_StoreFails_WrapsError(t *testing.T) {
	cause := errors.New("db down")
	store := &saltStoreStub{deleteErr: cause}

	err := NewVisitorService(store).Forget(context.Background(), time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC))

	if !errors.Is(err, cause) || err.Error() != "delete old salts: db down" {
		t.Errorf("Forget error = %v, want delete old salts: db down", err)
	}
}
