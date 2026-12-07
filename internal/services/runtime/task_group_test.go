package runtime

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
)

func countStops(stopped *atomic.Int32) Task {
	return func(ctx context.Context) error {
		<-ctx.Done()
		stopped.Add(1)
		return nil
	}
}

func TestRunTasks_AllStopWhenContextEnds(t *testing.T) {
	var stopped atomic.Int32
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := runTasks(ctx, map[string]Task{"a": countStops(&stopped), "b": countStops(&stopped)})

	if err != nil || stopped.Load() != 2 {
		t.Errorf("runTasks = %v with %d stopped, want nil and 2", err, stopped.Load())
	}
}

func TestRunTasks_FirstErrorStopsOthers(t *testing.T) {
	var stopped atomic.Int32
	failing := func(context.Context) error { return errors.New("x") }

	err := runTasks(context.Background(), map[string]Task{"a": countStops(&stopped), "b": failing, "c": countStops(&stopped)})

	if err == nil || err.Error() != "b: x" || stopped.Load() != 2 {
		t.Errorf("runTasks = %v with %d stopped, want b: x and 2", err, stopped.Load())
	}
}

func TestRunTasks_EarlyNilKeepsOthersRunning(t *testing.T) {
	var stopped atomic.Int32
	ctx, cancel := context.WithCancel(context.Background())
	finished := func(context.Context) error {
		cancel()
		return nil
	}

	err := runTasks(ctx, map[string]Task{"a": finished, "b": countStops(&stopped)})

	if err != nil || stopped.Load() != 1 {
		t.Errorf("runTasks = %v with %d stopped, want nil and 1", err, stopped.Load())
	}
}
