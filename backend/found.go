// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"sync/atomic"
	"time"
)

var (
	// foundFirst is how long a search runs before it shows what it has, so a
	// search that ends at once never sends a notice beside its own answer.
	foundFirst = 50 * time.Millisecond
	// foundEvery is the shortest wait between two notices. Each one carries the
	// whole list, so they cost a write; a slow folder need not pay that often.
	foundEvery = 250 * time.Millisecond
)

type foundKey struct{}

// foundEvent is the whole answer as it stands at a moment while a search runs.
// It is unsolicited, like the bytes of a picture: the window matches it by the
// request id and may ignore it.
type foundEvent struct {
	ID      int          `json:"id"`
	Event   string       `json:"event"`
	Request int          `json:"request"`
	Result  SearchResult `json:"result"`
}

// withFound gives a request somewhere to tell what it has matched so far.
func withFound(ctx context.Context, tell func(SearchResult)) context.Context {
	return context.WithValue(ctx, foundKey{}, tell)
}

// foundOf answers nil when nothing listens, so a search started from a plain
// request writes no notices.
func foundOf(ctx context.Context) func(SearchResult) {
	if tell, ok := ctx.Value(foundKey{}).(func(SearchResult)); ok {
		return tell
	}
	return nil
}

// foundPace is one search's habit of telling: it waits for the search to be worth
// a look, then keeps a rhythm, and it never sends beside a finished answer.
type foundPace struct {
	quit  chan struct{}
	done  chan struct{}
	nudge chan struct{}

	// grown counts the times the answer changed. A notice is sent only when the
	// count moved since the last one.
	grown atomic.Int64
}

// newFound starts telling for one search. Call stop before the answer is written.
// It answers nil when nobody listens for the notices.
func newFound(ctx context.Context, list func() SearchResult) *foundPace {
	tell := foundOf(ctx)
	if tell == nil {
		return nil
	}
	p := &foundPace{
		quit:  make(chan struct{}),
		done:  make(chan struct{}),
		nudge: make(chan struct{}, 1),
	}
	go p.run(ctx, tell, list)
	return p
}

// grew says the answer holds something it did not hold before. The search's own
// lock is held, so it must not wait.
func (p *foundPace) grew() {
	if p == nil {
		return
	}
	p.grown.Add(1)
	select {
	case p.nudge <- struct{}{}:
	default:
	}
}

// stop ends the telling and waits for it, so no notice can reach the window
// after the answer.
func (p *foundPace) stop() {
	if p == nil {
		return
	}
	close(p.quit)
	<-p.done
}

// run is the wait between notices. list answers the answer as it stands.
func (p *foundPace) run(ctx context.Context, tell func(SearchResult), list func() SearchResult) {
	defer close(p.done)
	start := time.Now()
	told := -1
	var due time.Duration // the soonest moment of the notice after the last one
	timer := time.NewTimer(time.Hour)
	if !timer.Stop() {
		<-timer.C
	}
	defer timer.Stop()

	for {
		// the first notice waits for the floor; the rest for the rhythm
		may := foundFirst
		if told >= 0 {
			may = due
		}
		have := int(p.grown.Load())
		since := time.Since(start)
		if have > 0 && have != told && since >= may {
			told = have
			due = since + foundEvery
			tell(list())
			continue
		}

		// sleep until the answer moves or until telling is allowed again
		var wait time.Duration
		if have == 0 {
			if since < foundFirst {
				wait = foundFirst - since
			}
		} else if since < may {
			wait = may - since
		}
		var after <-chan time.Time
		if wait > 0 {
			timer.Reset(wait)
			after = timer.C
		}
		select {
		case <-p.quit:
			return
		case <-ctx.Done():
			return
		case <-after:
		case <-p.nudge:
		}
	}
}
