package lifecycle

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

func waitForCancel(stopped *atomic.Int32) Task {
	return func(ctx context.Context) error {
		<-ctx.Done()
		stopped.Add(1)
		return nil
	}
}

func TestRun_AllStopOnSignal(t *testing.T) {
	var stopped atomic.Int32
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(50*time.Millisecond, cancel)

	err := Run(ctx, map[string]Task{"a": waitForCancel(&stopped), "b": waitForCancel(&stopped), "c": waitForCancel(&stopped)})

	if err != nil || stopped.Load() != 3 {
		t.Errorf("Run = %v with %d stopped, want nil and 3", err, stopped.Load())
	}
}

func TestRun_FirstErrorStopsOthers(t *testing.T) {
	var stopped atomic.Int32
	failing := func(context.Context) error {
		time.Sleep(50 * time.Millisecond)
		return errors.New("x")
	}

	err := Run(context.Background(), map[string]Task{"a": waitForCancel(&stopped), "b": failing, "c": waitForCancel(&stopped)})

	if err == nil || err.Error() != "b: x" || stopped.Load() != 2 {
		t.Errorf("Run = %v with %d stopped, want b: x and 2", err, stopped.Load())
	}
}

func TestRun_EarlyNilDoesNotStop(t *testing.T) {
	var stopped atomic.Int32
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(200*time.Millisecond, cancel)
	started := time.Now()

	err := Run(ctx, map[string]Task{"a": func(context.Context) error { return nil }, "b": waitForCancel(&stopped)})

	if err != nil || stopped.Load() != 1 || time.Since(started) < 200*time.Millisecond {
		t.Errorf("Run = %v after %s, want b to run until the cancel", err, time.Since(started))
	}
}

func TestRun_Empty(t *testing.T) {
	if err := Run(context.Background(), nil); err != nil {
		t.Errorf("Run = %v, want nil", err)
	}
}
