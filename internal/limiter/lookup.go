// SPDX-License-Identifier: Apache-2.0

package limiter

import (
	"context"
	"sync"
)

type lookupResult struct {
	limit int64
	found bool
	err   error
}

type lookupCall struct {
	done   chan struct{}
	result lookupResult
}

type lookupGroup struct {
	calls sync.Map
}

func (g *lookupGroup) do(ctx context.Context, key string, lookup func(context.Context) (int64, bool, error)) (int64, bool, error) {
	call := &lookupCall{done: make(chan struct{})}
	actual, loaded := g.calls.LoadOrStore(key, call)
	if loaded {
		call = actual.(*lookupCall)
		select {
		case <-call.done:
			return call.result.limit, call.result.found, call.result.err
		case <-ctx.Done():
			return 0, false, ctx.Err()
		}
	}

	defer func() {
		g.calls.Delete(key)
		close(call.done)
	}()
	call.result.limit, call.result.found, call.result.err = lookup(ctx)
	return call.result.limit, call.result.found, call.result.err
}
