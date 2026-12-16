// SPDX-License-Identifier: Apache-2.0

package limiter

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type notifyingContext struct {
	context.Context
	waiting chan struct{}
	once    sync.Once
}

func (c *notifyingContext) Done() <-chan struct{} {
	c.once.Do(func() { close(c.waiting) })
	return c.Context.Done()
}

func TestLookupGroupConcurrentCallersShareResult(t *testing.T) {
	var group lookupGroup
	var calls atomic.Int64
	started := make(chan struct{})
	release := make(chan struct{})
	lookup := func(context.Context) (int64, bool, error) {
		if calls.Add(1) == 1 {
			close(started)
		}
		<-release
		return 42, true, nil
	}
	type outcome struct {
		limit int64
		found bool
		err   error
	}
	run := func(ctx context.Context) <-chan outcome {
		result := make(chan outcome, 1)
		go func() {
			limit, found, err := group.do(ctx, "hot-key", lookup)
			result <- outcome{limit: limit, found: found, err: err}
		}()
		return result
	}

	owner := run(context.Background())
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("first lookup did not start")
	}

	waiterCtx := &notifyingContext{Context: context.Background(), waiting: make(chan struct{})}
	waiter := run(waiterCtx)
	select {
	case <-waiterCtx.waiting:
	case <-time.After(2 * time.Second):
		close(release)
		t.Fatal("second caller did not join the in-flight lookup")
	}
	close(release)

	for _, result := range []<-chan outcome{owner, waiter} {
		select {
		case got := <-result:
			if got.err != nil || !got.found || got.limit != 42 {
				t.Errorf("lookup result = (%d, %v, %v), want (42, true, nil)", got.limit, got.found, got.err)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("lookup result was not delivered")
		}
	}
	if got := calls.Load(); got != 1 {
		t.Errorf("store lookups = %d, want 1", got)
	}
}
