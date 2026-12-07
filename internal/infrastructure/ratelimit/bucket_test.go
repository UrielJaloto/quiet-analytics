package ratelimit

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fakeClock struct {
	mutex sync.Mutex
	now   time.Time
}

func newFakeClock() *fakeClock {
	return &fakeClock{now: time.Date(2026, 11, 4, 12, 0, 0, 0, time.UTC)}
}

func (c *fakeClock) Now() time.Time {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	return c.now
}

func (c *fakeClock) advance(duration time.Duration) {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	c.now = c.now.Add(duration)
}

func drain(t *testing.T, limiter *Limiter, key string, calls int) (int, time.Duration) {
	t.Helper()
	allowed := 0
	var lastWait time.Duration
	for range calls {
		isAllowed, wait := limiter.Allow(key)
		if isAllowed {
			allowed++
			continue
		}
		lastWait = wait
	}
	return allowed, lastWait
}

func TestAllow_BurstThenReject(t *testing.T) {
	limiter := NewLimiter(CollectorRule(), newFakeClock().Now)

	allowed, wait := drain(t, limiter, "a", 41)

	if allowed != 40 || wait != time.Second {
		t.Errorf("allowed %d, wait %s; want 40, 1s", allowed, wait)
	}
}

func TestAllow_RefillsAtRate(t *testing.T) {
	clock := newFakeClock()
	limiter := NewLimiter(CollectorRule(), clock.Now)
	drain(t, limiter, "a", 40)
	clock.advance(50 * time.Millisecond)

	first, _ := limiter.Allow("a")
	second, wait := limiter.Allow("a")

	if !first || second || wait != time.Second {
		t.Errorf("after 50ms: %v then %v (wait %s); want true then false, 1s", first, second, wait)
	}
}

func TestAllow_KeysAreIndependent(t *testing.T) {
	limiter := NewLimiter(CollectorRule(), newFakeClock().Now)
	drain(t, limiter, "a", 41)

	if allowed, _ := limiter.Allow("b"); !allowed {
		t.Error("Allow(b) = false after a burst on a, want true")
	}
}

func TestAllow_LoginEmail_FivePerMinute(t *testing.T) {
	limiter := NewLimiter(LoginEmailRule(), newFakeClock().Now)

	allowed, wait := drain(t, limiter, "ana@example.com", 6)

	if allowed != 5 || wait != 12*time.Second {
		t.Errorf("allowed %d, wait %s; want 5, 12s", allowed, wait)
	}
}

func TestAllow_LoginIP_TwentyPerMinute(t *testing.T) {
	limiter := NewLimiter(LoginIPRule(), newFakeClock().Now)

	allowed, wait := drain(t, limiter, "203.0.113.7", 21)

	if allowed != 20 || wait != 3*time.Second {
		t.Errorf("allowed %d, wait %s; want 20, 3s", allowed, wait)
	}
}

func TestAllow_StatsKey_Wait(t *testing.T) {
	limiter := NewLimiter(StatsKeyRule(), newFakeClock().Now)

	allowed, wait := drain(t, limiter, "k1", 601)

	if allowed != 600 || wait != time.Second {
		t.Errorf("allowed %d, wait %s; want 600, 1s", allowed, wait)
	}
}

func TestAllow_PartialRefill_WaitsForTheRest(t *testing.T) {
	clock := newFakeClock()
	limiter := NewLimiter(LoginEmailRule(), clock.Now)
	drain(t, limiter, "a", 5)
	clock.advance(5 * time.Second)

	allowed, wait := limiter.Allow("a")

	if allowed || wait != 7*time.Second {
		t.Errorf("Allow = %v, %s; want false, 7s", allowed, wait)
	}
}

func TestAllow_IdleBucketsEvicted(t *testing.T) {
	clock := newFakeClock()
	limiter := NewLimiter(CollectorRule(), clock.Now)
	limiter.Allow("a")
	clock.advance(11 * time.Minute)

	limiter.Allow("b")

	if got := limiter.Len(); got != 1 {
		t.Errorf("Len = %d, want 1", got)
	}
}

func TestAllow_ActiveBucketKept(t *testing.T) {
	clock := newFakeClock()
	limiter := NewLimiter(CollectorRule(), clock.Now)
	limiter.Allow("a")
	clock.advance(9 * time.Minute)

	limiter.Allow("b")

	if got := limiter.Len(); got != 2 {
		t.Errorf("Len = %d, want 2", got)
	}
}

func TestAllow_SweepWaitsOneMinute(t *testing.T) {
	clock := newFakeClock()
	limiter := NewLimiter(Rule{Rate: 1, Burst: 1, IdleTimeout: time.Second}, clock.Now)
	limiter.Allow("a")
	clock.advance(30 * time.Second)

	limiter.Allow("b")

	if got := limiter.Len(); got != 2 {
		t.Errorf("Len = %d, want 2 before a minute has passed since the last sweep", got)
	}
}

func TestAllow_Concurrent(t *testing.T) {
	limiter := NewLimiter(CollectorRule(), newFakeClock().Now)
	var allowed atomic.Int64
	var group sync.WaitGroup

	for range 100 {
		group.Go(func() {
			for range 10 {
				if isAllowed, _ := limiter.Allow("a"); isAllowed {
					allowed.Add(1)
				}
			}
		})
	}
	group.Wait()

	if got := allowed.Load(); got != 40 {
		t.Errorf("allowed %d, want 40", got)
	}
}
