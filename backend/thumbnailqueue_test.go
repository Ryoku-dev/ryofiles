// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import "testing"

func queueJob(id, priority int) requestJob {
	return requestJob{req: Request{ID: id, Cmd: "thumbnail"}, priority: priority}
}

func queueThumbJob(id, priority int, path string, size int) requestJob {
	job := queueJob(id, priority)
	job.req.Path = path
	job.req.Size = size
	return job
}

// queueSize reads both lanes under the queue lock. It lives in the test so the
// queue carries no method that only tests use.
func queueSize(q *thumbnailQueue) int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.visible) + len(q.prefetch)
}

func TestThumbnailQueuePrefersVisible(t *testing.T) {
	q := newThumbnailQueue(8)
	q.push(queueJob(1, 1))
	q.push(queueJob(2, 0))
	q.push(queueJob(3, 1))
	q.push(queueJob(4, 0))
	for _, want := range []int{2, 4, 1, 3} {
		job, ok := q.pop()
		if !ok || job.req.ID != want {
			t.Fatalf("pop = (%d, %v), want (%d, true)", job.req.ID, ok, want)
		}
	}
	q.close()
	if _, ok := q.pop(); ok {
		t.Fatal("closed queue returned a job")
	}
}

func TestThumbnailQueueBounds(t *testing.T) {
	q := newThumbnailQueue(2)
	if !q.push(queueJob(1, 0)) || !q.push(queueJob(2, 0)) {
		t.Fatal("queue refused work below its limit")
	}
	if q.push(queueJob(3, 0)) {
		t.Fatal("queue accepted work over its limit")
	}
	if _, ok := q.pop(); !ok {
		t.Fatal("pop failed")
	}
	if !q.push(queueJob(3, 0)) {
		t.Fatal("queue refused work after a pop")
	}
	q.close()
}

func TestThumbnailQueueCloseDrains(t *testing.T) {
	q := newThumbnailQueue(8)
	q.push(queueJob(1, 0))
	q.push(queueJob(2, 1))
	q.close()
	if q.push(queueJob(3, 0)) {
		t.Fatal("closed queue accepted a job")
	}
	for _, want := range []int{1, 2} {
		job, ok := q.pop()
		if !ok || job.req.ID != want {
			t.Fatalf("pop = (%d, %v), want (%d, true)", job.req.ID, ok, want)
		}
	}
	if _, ok := q.pop(); ok {
		t.Fatal("drained queue returned a job")
	}
}

func TestThumbnailQueueDrain(t *testing.T) {
	q := newThumbnailQueue(8)
	q.push(queueJob(1, 0))
	q.push(queueJob(2, 1))
	q.push(queueJob(3, 0))
	jobs := q.drain()
	if len(jobs) != 3 {
		t.Fatalf("drained %d jobs, want 3", len(jobs))
	}
	if queueSize(q) != 0 {
		t.Fatalf("queue size after drain = %d, want 0", queueSize(q))
	}
	q.close()
	if _, ok := q.pop(); ok {
		t.Fatal("drained queue returned a job")
	}
}

func TestThumbnailQueuePromotesPrefetch(t *testing.T) {
	q := newThumbnailQueue(8)
	q.push(queueThumbJob(1, 1, "/a", 128))
	q.push(queueThumbJob(2, 1, "/b", 128))
	q.push(queueThumbJob(3, 1, "/c", 128))

	if q.promote("/b", 288) {
		t.Fatal("promote matched a different size")
	}
	if !q.promote("/b", 128) {
		t.Fatal("promote did not move the queued prefetch job")
	}
	if q.promote("/b", 128) {
		t.Fatal("promote moved an already promoted job")
	}
	q.push(queueThumbJob(4, 0, "/b", 128))

	q.mu.Lock()
	for _, job := range q.prefetch {
		if job.req.Path == "/b" {
			q.mu.Unlock()
			t.Fatal("promoted job is still in the prefetch lane")
		}
	}
	q.mu.Unlock()

	// The promoted job runs before the prefetch jobs that were older than the
	// visible request, and before the new visible request that follows it.
	for _, want := range []int{2, 4, 1, 3} {
		job, ok := q.pop()
		if !ok || job.req.ID != want {
			t.Fatalf("pop = (%d, %v), want (%d, true)", job.req.ID, ok, want)
		}
	}
	q.close()
}

func TestThumbnailQueuePrefetchCannotStarveVisible(t *testing.T) {
	// A limit of four leaves three prefetch slots and one visible slot.
	q := newThumbnailQueue(4)
	for _, path := range []string{"/a", "/b", "/c"} {
		if !q.push(queueThumbJob(1, 1, path, 128)) {
			t.Fatalf("prefetch %s refused below its share", path)
		}
	}
	if q.push(queueThumbJob(4, 1, "/d", 128)) {
		t.Fatal("prefetch went over its share")
	}
	if !q.push(queueThumbJob(5, 0, "/visible", 128)) {
		t.Fatal("visible job refused while the prefetch lane was full")
	}
	job, ok := q.pop()
	if !ok || job.req.ID != 5 {
		t.Fatalf("pop = (%d, %v), want the visible job 5", job.req.ID, ok)
	}
	q.close()
}
