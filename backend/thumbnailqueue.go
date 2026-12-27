// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import "sync"

// thumbnailQueueLimit bounds queued thumbnail work. A folder with 1000 files
// can ask for every tile at once; the frontend normally cancels offscreen
// work, so this is a backstop rather than a target.
const thumbnailQueueLimit = 1024

// thumbnailPrefetchShare of thumbnailPrefetchParts of the queue may hold
// prefetch. The rest is held for visible jobs, so a prefetch burst can never
// make a visible request answer busy.
const (
	thumbnailPrefetchShare = 3
	thumbnailPrefetchParts = 4
)

// laneQueue is a bounded two-lane FIFO: visible jobs always drain before
// prefetch jobs, so scrolling never waits behind work for offscreen tiles. The
// thumbnail lane and the lane that reads tiles both use it.
type laneQueue struct {
	mu            sync.Mutex
	cond          *sync.Cond
	visible       []requestJob
	prefetch      []requestJob
	closed        bool
	limit         int
	prefetchLimit int
}

func newLaneQueue(limit int) *laneQueue {
	q := &laneQueue{
		limit:         limit,
		prefetchLimit: limit * thumbnailPrefetchShare / thumbnailPrefetchParts,
	}
	q.cond = sync.NewCond(&q.mu)
	return q
}

// push adds one job. It never blocks the reader, so a full queue answers busy
// instead of stalling cancellation. Prefetch is capped below the total limit
// so a burst of offscreen work cannot take the room a visible job needs.
func (q *laneQueue) push(job requestJob) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return false
	}
	if job.priority > 0 {
		if len(q.prefetch) >= q.prefetchLimit {
			return false
		}
		q.prefetch = append(q.prefetch, job)
	} else {
		if len(q.visible)+len(q.prefetch) >= q.limit {
			return false
		}
		q.visible = append(q.visible, job)
	}
	q.cond.Signal()
	return true
}

// promote moves a queued prefetch job for the same path and size into the
// visible lane. The job keeps its id and context, so it still answers its own
// request. It returns true when a job moved.
func (q *laneQueue) promote(path string, size int) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	for i, job := range q.prefetch {
		if job.req.Path != path || job.req.Size != size {
			continue
		}
		q.prefetch = append(q.prefetch[:i], q.prefetch[i+1:]...)
		if len(q.prefetch) == 0 {
			q.prefetch = nil
		}
		q.visible = append(q.visible, job)
		return true
	}
	return false
}

// popLane takes the front job of one lane. It clears the slot so a drained
// lane does not keep a job alive, and reports false when the lane is empty.
func popLane(lane *[]requestJob) (requestJob, bool) {
	if len(*lane) == 0 {
		return requestJob{}, false
	}
	job := (*lane)[0]
	(*lane)[0] = requestJob{}
	*lane = (*lane)[1:]
	if len(*lane) == 0 {
		*lane = nil
	}
	return job, true
}

// pop returns the next visible job, then the next prefetch job. It blocks
// until one arrives or the queue is closed and empty.
func (q *laneQueue) pop() (requestJob, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for {
		if job, ok := popLane(&q.visible); ok {
			return job, true
		}
		if job, ok := popLane(&q.prefetch); ok {
			return job, true
		}
		if q.closed {
			return requestJob{}, false
		}
		q.cond.Wait()
	}
}

// close stops new work and wakes every worker. Queued jobs still drain.
func (q *laneQueue) close() {
	q.mu.Lock()
	q.closed = true
	q.cond.Broadcast()
	q.mu.Unlock()
}

// drain removes every queued job for a bulk cancel. The queued jobs must
// answer cancelled now, not run later after the user has left the folder.
func (q *laneQueue) drain() []requestJob {
	q.mu.Lock()
	defer q.mu.Unlock()
	jobs := make([]requestJob, 0, len(q.visible)+len(q.prefetch))
	jobs = append(jobs, q.visible...)
	jobs = append(jobs, q.prefetch...)
	q.visible = nil
	q.prefetch = nil
	return jobs
}
