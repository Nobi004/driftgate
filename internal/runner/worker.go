package runner

import (
	"context"
	"fmt"

	"golang.org/x/sync/errgroup"
)

// WorkerPool runs test cases in parallel with controlled concurrency
type WorkerPool struct {
	concurrency int
}

func NewWorkerPool(concurrency int) *WorkerPool {
	return &WorkerPool{concurrency: concurrency}
}

// Run executes all test cases in parallel, stopping on first fatal error
func (wp *WorkerPool) Run(ctx context.Context, tasks []func() error) error {
	if len(tasks) == 0 {
		return nil
	}
	workerCount := wp.concurrency
	if workerCount > len(tasks) {
		workerCount = len(tasks)
	}

	g, ctx := errgroup.WithContext(ctx)
	taskCh := make(chan taskItem)

	for range workerCount {
		g.Go(func() error {
			for {
				select {
				case item, ok := <-taskCh:
					if !ok {
						return nil
					}
					if err := item.fn(); err != nil {
						return fmt.Errorf("task %d: %w", item.index, err)
					}
				case <-ctx.Done():
					return ctx.Err()
				}
			}
		})
	}

	var dispatchErr error
sendLoop:
	for i, task := range tasks {
		select {
		case taskCh <- taskItem{index: i, fn: task}:
		case <-ctx.Done():
			dispatchErr = ctx.Err()
			break sendLoop
		}
	}
	close(taskCh)
	if err := g.Wait(); err != nil {
		return err
	}
	return dispatchErr
}

type taskItem struct {
	index int
	fn    func() error
}
