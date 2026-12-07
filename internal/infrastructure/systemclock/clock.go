package systemclock

import (
	"context"
	"time"
)

type Clock struct{}

func (Clock) Now() time.Time {
	return time.Now().UTC()
}

func (Clock) Tick(ctx context.Context, interval time.Duration) <-chan time.Time {
	ticks := make(chan time.Time)
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case tick := <-ticker.C:
				sendTick(ctx, ticks, tick)
			}
		}
	}()
	return ticks
}

func sendTick(ctx context.Context, ticks chan<- time.Time, tick time.Time) {
	select {
	case ticks <- tick:
	case <-ctx.Done():
	}
}
