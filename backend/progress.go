// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"sync/atomic"
	"time"
)

// progressEvent tells the window how far a long operation is. Like dirChanged
// it carries id 0; Request is the id it speaks of.
type progressEvent struct {
	ID      int    `json:"id"`
	Event   string `json:"event"`
	Request int    `json:"request"`
	Done    int64  `json:"done"`
	Total   int64  `json:"total"`
}

// The bytes one operation has moved, told at most this often. A var for tests.
var progressPause = 120 * time.Millisecond

type progress struct {
	total, done, last atomic.Int64
	tell              func(done, total int64)
}

type progressKey struct{}

func withProgress(ctx context.Context, tell func(done, total int64)) context.Context {
	return context.WithValue(ctx, progressKey{}, &progress{tell: tell})
}

// progressOf never returns nil: work nobody watches counts for itself.
func progressOf(ctx context.Context) *progress {
	if p, ok := ctx.Value(progressKey{}).(*progress); ok {
		return p
	}
	return &progress{}
}

func (p *progress) add(n int64) { p.at(p.done.Add(n)) }

func (p *progress) at(done int64) {
	p.done.Store(done)
	now, last, total := time.Now().UnixNano(), p.last.Load(), p.total.Load()
	if p.tell == nil || total <= 0 || now-last < int64(progressPause) || !p.last.CompareAndSwap(last, now) {
		return
	}
	p.tell(min(done, total), total)
}

// measureAfter is how long a copy runs before it is worth a second walk of its files.
var measureAfter = 250 * time.Millisecond

// measure adds up what a copy will move while the copy already runs, so the
// count starts late instead of the work. A tree that cannot be read has no total.
func measure(ctx context.Context, path string) (stop func()) {
	far := progressOf(ctx)
	if far.tell == nil {
		return func() {}
	}
	ctx, cancel := context.WithCancel(ctx)
	go func() {
		// Most copies are over before anyone could see a bar: they are not added up.
		select {
		case <-ctx.Done():
			return
		case <-time.After(measureAfter):
		}
		var sum int64
		err := filepath.WalkDir(path, func(_ string, entry fs.DirEntry, err error) error {
			if err = errors.Join(err, ctx.Err()); err != nil {
				return err
			}
			if entry.Type().IsRegular() {
				if info, err := entry.Info(); err == nil {
					sum += info.Size()
				}
			}
			return nil
		})
		if err == nil {
			far.total.Store(sum)
		}
	}()
	return cancel
}
