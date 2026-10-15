package lifecycle

import (
	"context"
	"fmt"
	"sync"
)

type Task func(ctx context.Context) error

func Run(ctx context.Context, tasks map[string]Task) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var group sync.WaitGroup
	var firstFailure sync.Once
	var failure error
	for name, task := range tasks {
		group.Go(func() {
			if err := task(ctx); err != nil {
				firstFailure.Do(func() {
					failure = fmt.Errorf("%s: %w", name, err)
					cancel()
				})
			}
		})
	}
	group.Wait()
	return failure
}
