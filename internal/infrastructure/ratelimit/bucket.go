package ratelimit

import (
	"math"
	"sync"
	"time"
)

const (
	sweepInterval = time.Minute
	minimumWait   = time.Second
	tokenCost     = 1
)

func CollectorRule() Rule {
	return Rule{Rate: 20, Burst: 40, IdleTimeout: 10 * time.Minute}
}

func LoginEmailRule() Rule {
	return Rule{Rate: 5.0 / 60, Burst: 5, IdleTimeout: 10 * time.Minute}
}

func LoginIPRule() Rule {
	return Rule{Rate: 20.0 / 60, Burst: 20, IdleTimeout: 10 * time.Minute}
}

func StatsKeyRule() Rule {
	return Rule{Rate: 10, Burst: 600, IdleTimeout: 10 * time.Minute}
}

type Rule struct {
	Rate        float64
	Burst       float64
	IdleTimeout time.Duration
}

type bucket struct {
	tokens   float64
	lastSeen time.Time
}

type Limiter struct {
	rule      Rule
	now       func() time.Time
	mutex     sync.Mutex
	buckets   map[string]*bucket
	lastSweep time.Time
}

func NewLimiter(rule Rule, now func() time.Time) *Limiter {
	return &Limiter{rule: rule, now: now, buckets: make(map[string]*bucket), lastSweep: now()}
}

func (l *Limiter) Allow(key string) (bool, time.Duration) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	now := l.now()
	l.sweepIdle(now)
	current := l.refilledBucket(key, now)
	if current.tokens < tokenCost {
		return false, l.awaitToken(current.tokens)
	}
	current.tokens -= tokenCost
	return true, 0
}

func (l *Limiter) Len() int {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	return len(l.buckets)
}

func (l *Limiter) refilledBucket(key string, now time.Time) *bucket {
	current, exists := l.buckets[key]
	if !exists {
		current = &bucket{tokens: l.rule.Burst, lastSeen: now}
		l.buckets[key] = current
	}
	elapsed := now.Sub(current.lastSeen).Seconds()
	current.tokens = math.Min(l.rule.Burst, current.tokens+elapsed*l.rule.Rate)
	current.lastSeen = now
	return current
}

func (l *Limiter) awaitToken(tokens float64) time.Duration {
	untilToken := time.Duration((tokenCost - tokens) / l.rule.Rate * float64(time.Second)).Round(time.Microsecond)
	return max(roundUpToSecond(untilToken), minimumWait)
}

func (l *Limiter) sweepIdle(now time.Time) {
	if now.Sub(l.lastSweep) < sweepInterval {
		return
	}
	for key, current := range l.buckets {
		if now.Sub(current.lastSeen) > l.rule.IdleTimeout {
			delete(l.buckets, key)
		}
	}
	l.lastSweep = now
}

func roundUpToSecond(duration time.Duration) time.Duration {
	if duration%time.Second == 0 {
		return duration
	}
	return duration.Truncate(time.Second) + time.Second
}
