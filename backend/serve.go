// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"sync"
)

const (
	requestWorkers = 4
	// Long jobs get their own workers, so four running copies cannot make the
	// next folder wait for one of them to finish.
	longWorkers  = 4
	requestQueue = 256
	// Thumbnail jobs get their own workers so a burst of previews can never
	// occupy the pool that serves listDir, stat and operations.
	thumbWorkers = 8
	// The reads that only fill a tile get their own pool too. Four is what they
	// had when they shared the general one, so a fast disk is not slowed by the
	// split; what changes is that they can no longer fill it.
	decorWorkers = 4
)

type activeRequest struct {
	cancel     context.CancelFunc
	cancelable bool
	kind       string
	// tile marks a request the window said only decorates a tile, so the drop of the
	// tiles can stop it by that answer and not by the command's name.
	tile bool
	gate *pauseGate // nil for work that cannot pause
}

// cancelableCommand lists commands whose work checks the request context.
// Everything else can only be stopped while still queued, so cancel must not
// claim it stopped running work.
func cancelableCommand(cmd string) bool {
	switch cmd {
	case commandThumbnail, "mediaInfo", commandReadText, commandShapes, commandPeek,
		commandOverview, "search", "trash", "emptyTrash", "deleteTrashItem", "restoreTrashItem", "copy", "move", "open",
		"listArchive", "lookInto", "space", "copies", "alike", "extract", "compress", "shrink", "jobUndo", "jobAgain", "gitStatus", "gitBranches", "gitDiff", "gitAdd", "gitDrop", "gitCommit":
		return true
	default:
		return false
	}
}

// longCommand lists the commands that can run for as long as the data is big.
func longCommand(cmd string) bool {
	switch cmd {
	case "copy", "move", "listArchive", "lookInto", "space", "copies", "alike", "extract", "compress", "shrink", "jobUndo", "jobAgain", "gitAdd", "gitDrop", "gitCommit", "gitSwitch", "gitBranch", "folderSize", "search", "trash", "emptyTrash", "deleteTrashItem", "restoreTrashItem":
		return true
	default:
		return false
	}
}

type requestJob struct {
	req      Request
	ctx      context.Context
	cancel   context.CancelFunc
	active   *activeRequest
	priority int
	seat     *seat // a place of the long pool, for the commands that run there
	decor    bool  // the job only fills a tile, so a press of its disk goes first
}

// requestPath names the path a request works on, for the device it belongs to.
func requestPath(req Request) string {
	if req.Path != "" {
		return req.Path
	}
	if len(req.Paths) > 0 {
		return req.Paths[0]
	}
	return ""
}

// server is the state the reader goroutine and the workers share: the active
// request map, the thumbnail queue, the request handler and the reply writer.
// Keeping it in one place lets serve stay wiring plus the reader loop.
type server struct {
	active sync.Map // request id -> *activeRequest
	seats  chan struct{}
	thumbs *laneQueue
	decor  *laneQueue
	handle func(context.Context, Request) (any, *APIError)
	reply  func(id int, result any, apiErr *APIError)
}

// dropCancelled forgets a cancelled job's active entry, releases its context
// and answers cancelled. A job that never ran must still answer its request.
func (s *server) dropCancelled(job requestJob) {
	if job.active != nil {
		s.active.CompareAndDelete(job.req.ID, job.active)
	}
	if job.cancel != nil {
		job.cancel()
	}
	s.reply(job.req.ID, nil, apiError(errCancelled, msgCancelled))
}

func (s *server) runJob(job requestJob) {
	req := job.req
	ctx := job.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	// A queued request may have been cancelled while it waited. Do not
	// start a decoder for it.
	if ctx.Err() != nil {
		s.dropCancelled(job)
		return
	}
	// A spinning disk answers one read at a time. Nothing that only decorates a
	// tile of that disk may hold the head when the reader is waiting for a
	// folder of it, so both kinds of work pass through the same spindle. A press asks
	// the decoration to let go and reads at once; decoration waits its turn.
	// Big jobs keep their own seats and are not held, and a preview takes the head
	// itself, only when it has to render.
	var head *spindle
	if job.seat == nil && req.Cmd != commandThumbnail {
		head = spindleFor(requestPath(req))
	}
	if head != nil {
		if job.decor {
			got, give := head.decor(ctx.Done(), job.cancel)
			if !got {
				s.dropCancelled(job)
				return
			}
			defer give()
		} else {
			give := head.press()
			defer give()
		}
	}
	result, apiErr := s.handle(ctx, req)
	if job.active != nil {
		s.active.CompareAndDelete(req.ID, job.active)
	}
	if job.cancel != nil {
		job.cancel()
	}
	s.reply(req.ID, result, apiErr)
}

// refuseBusy answers busy and releases a request that could not be queued, so
// a later request with the same id can register its own cancel.
func (s *server) refuseBusy(req Request, entry *activeRequest, cancel context.CancelFunc) {
	if cancel != nil {
		s.active.CompareAndDelete(req.ID, entry)
		cancel()
	}
	s.reply(req.ID, nil, apiError(errBusy, msgBusy))
}

// handlePause answers pause and resume, named by cancelId like a cancel. A pause
// says whether the job is paused now, a resume whether it was and goes on. The
// job stops at the next check of its loops, not in this call.
func (s *server) handlePause(req Request) {
	var gate *pauseGate
	if value, ok := s.active.Load(req.CancelID); ok {
		if entry, ok := value.(*activeRequest); ok {
			gate = entry.gate
		}
	}
	if req.Cmd == commandPause {
		if gate != nil {
			gate.set(true)
		}
		s.reply(req.ID, PauseResult{Paused: gate != nil}, nil)
		return
	}
	s.reply(req.ID, ResumeResult{Resumed: gate != nil && gate.set(false)}, nil)
}

// pauseEnds cancels what is paused when the window is gone, as a stop would.
func (s *server) pauseEnds() {
	s.active.Range(func(_, value any) bool {
		if entry, ok := value.(*activeRequest); ok && entry.gate != nil && entry.cancel != nil {
			if paused, _ := entry.gate.state(); paused {
				entry.cancel()
			}
		}
		return true
	})
}

// dispatch gives the long jobs their seats in the order they came. A job that
// is paused waits aside for its resume, so it holds neither a seat nor the line.
func (s *server) dispatch(long <-chan requestJob, workers *sync.WaitGroup) {
	defer workers.Done()
	for job := range long {
		ctx := job.ctx
		if ctx == nil {
			ctx = context.Background()
		}
		paused := false
		if gate := pauseOf(ctx); gate != nil {
			paused, _ = gate.state()
		}
		if !paused && !job.seat.take(ctx) {
			s.dropCancelled(job)
			continue
		}
		workers.Add(1)
		go func() {
			defer workers.Done()
			defer job.seat.drop()
			if waitWhilePaused(ctx) != nil {
				s.dropCancelled(job)
				return
			}
			s.runJob(job)
		}()
	}
}

// handleCancel answers one cancel request. A bulk thumbnail cancel stops every
// thumbnail at once, replacing one cancel line per tile when the user leaves a
// folder. The decoration cancel does the same for the reads that fill a tile, and
// drops what is still queued there. A single cancel reports whether work was
// actually stopped.
func (s *server) handleCancel(req Request) {
	if req.CancelKind == commandThumbnail || req.CancelKind == decorCancel {
		queue, kind := s.thumbs, commandThumbnail
		if req.CancelKind == decorCancel {
			queue, kind = s.decor, ""
		}
		stopped := false
		s.active.Range(func(_, value any) bool {
			entry, ok := value.(*activeRequest)
			if !ok {
				return true
			}
			if entry.kind == kind || (kind == "" && entry.tile) {
				stopped = true
				if entry.cancel != nil {
					entry.cancel()
				}
			}
			return true
		})
		for _, job := range queue.drain() {
			s.dropCancelled(job)
			stopped = true
		}
		s.reply(req.ID, CancelResult{Stopped: stopped}, nil)
		return
	}
	stopped := false
	if value, ok := s.active.Load(req.CancelID); ok {
		if entry, ok := value.(*activeRequest); ok {
			stopped = entry.cancelable
			if entry.cancel != nil {
				entry.cancel()
			}
		}
	}
	// OB-011: a cancel reply states whether work was actually stopped.
	s.reply(req.ID, CancelResult{Stopped: stopped}, nil)
}

// startWorkers starts the bounded pools. The general pool serves what the reader
// asked for; the thumbnail and decoration lanes drain their own queues, so a
// folder full of previews cannot hold back the next folder.
func (s *server) startWorkers(jobs, long <-chan requestJob, workers, thumbWorkersWG *sync.WaitGroup) {
	pool := func(count int, queue <-chan requestJob) {
		for i := 0; i < count; i++ {
			workers.Add(1)
			go func() {
				defer workers.Done()
				for job := range queue {
					s.runJob(job)
				}
			}()
		}
	}
	pool(requestWorkers, jobs)
	workers.Add(1)
	go s.dispatch(long, workers)
	lane := func(count int, queue *laneQueue, group *sync.WaitGroup) {
		for i := 0; i < count; i++ {
			group.Add(1)
			go func() {
				defer group.Done()
				for {
					job, ok := queue.pop()
					if !ok {
						return
					}
					s.runJob(job)
				}
			}()
		}
	}
	lane(thumbWorkers, s.thumbs, thumbWorkersWG)
	lane(decorWorkers, s.decor, workers)
}

// serve reads requests on one goroutine and handles them on two bounded pools.
// Thumbnail jobs go to a visible-first queue with their own workers; everything
// else uses the general pool. Cancel is handled on the reader goroutine so it
// can stop a busy worker without waiting for a free slot. Replies are matched
// by id in QML.
func serve(in io.Reader, out io.Writer, handle func(context.Context, Request) (any, *APIError)) {
	jobs := make(chan requestJob, requestQueue)
	long := make(chan requestJob, requestQueue)
	var output sync.Mutex
	writeLine := func(raw []byte) {
		output.Lock()
		fmt.Fprintln(out, string(raw))
		output.Unlock()
	}
	watcher := newDirWatcher(func(ev dirEvent) {
		raw, err := json.Marshal(ev)
		if err != nil {
			return
		}
		writeLine(raw)
	})
	defer watcher.close()
	// the second folder, when two stand side by side
	beside := newDirWatcher(watcher.emit)
	defer beside.close()
	// a commit or a stage done elsewhere shows in the folder git keeps
	gitWatcher := newDirWatcher(func(ev dirEvent) {
		if slices.ContainsFunc(ev.Names, func(name string) bool { return name == "index" || name == "HEAD" }) {
			writeLine([]byte(`{"id":0,"event":"gitChanged"}`))
		}
	})
	defer gitWatcher.close()
	// plans asked from this window, kept by other processes
	plans := watchJobs(windowToken, windowBefore != "", func(ev jobEvent) {
		if raw, err := json.Marshal(ev); err == nil {
			writeLine(raw)
		}
	})
	defer plans.close()
	defer dropHere(windowToken)
	go clearOldLooks()
	go dropOldHeres()
	defer dropLooks()
	wrapped := func(ctx context.Context, req Request) (any, *APIError) {
		switch req.Cmd {
		case "copy", "move", "extract", "compress", "copies", "jobUndo", "jobAgain":
			ctx = withProgress(ctx, func(done, total int64) {
				if raw, err := json.Marshal(progressEvent{Event: "progress", Request: req.ID, Done: done, Total: total}); err == nil {
					writeLine(raw)
				}
			})
			return handle(ctx, req)
		case "search":
			// what the walk has matched so far, while it still runs
			ctx = withFound(ctx, func(part SearchResult) {
				if raw, err := json.Marshal(foundEvent{Event: "found", Request: req.ID, Result: part}); err == nil {
					writeLine(raw)
				}
			})
			return handle(ctx, req)
		case "watchDir":
			return watcher.watchSince(req.Path, req.Stamp)
		// no path ends it
		case "watchBeside":
			if req.Path == "" {
				beside.unwatch()
				return WatchResult{}, nil
			}
			return beside.watchSince(req.Path, req.Stamp)
		case "gitStatus":
			result, apiErr := handle(ctx, req)
			if status, ok := result.(GitStatusResult); ok && apiErr == nil {
				gitWatcher.follow(status.folder)
			}
			return result, apiErr
		case "unwatchDir":
			watcher.unwatch()
			return WatchResult{Path: "", Watching: false}, nil
		default:
			return handle(ctx, req)
		}
	}
	s := &server{
		seats:  make(chan struct{}, longWorkers),
		thumbs: newLaneQueue(thumbnailQueueLimit),
		decor:  newLaneQueue(decorQueueLimit),
		handle: wrapped,
		reply: func(id int, result any, apiErr *APIError) {
			line, err := replyLine(id, result, apiErr)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return
			}
			writeLine(line)
		},
	}
	var workers, thumbWorkersWG sync.WaitGroup
	s.startWorkers(jobs, long, &workers, &thumbWorkersWG)

	reader := bufio.NewReader(in)
	for {
		line, err := readLine(reader)
		if err != nil {
			break
		}
		req, parseErr := parseRequest(line)
		if parseErr != nil {
			s.reply(req.ID, nil, parseErr)
			continue
		}
		if req.Cmd == commandCancel {
			s.handleCancel(req)
			continue
		}
		if req.Cmd == commandPause || req.Cmd == commandResume {
			s.handlePause(req)
			continue
		}
		// Register cancel before queueing, so a request waiting in the
		// queue can be stopped too, not only the running ones.
		jobCtx := context.Background()
		var cancel context.CancelFunc
		var entry *activeRequest
		if req.ID > 0 {
			jobCtx, cancel = context.WithCancel(context.Background())
			entry = &activeRequest{cancel: cancel, cancelable: cancelableCommand(req.Cmd),
				kind: req.Cmd, tile: req.Tile}
			if pausableCommand(req.Cmd) {
				jobCtx = withPause(jobCtx)
				entry.gate = pauseOf(jobCtx)
			}
			// F2: a reused id must not overwrite a running request's cancel
			// function. Refuse it instead of losing access to the first job.
			if _, loaded := s.active.LoadOrStore(req.ID, entry); loaded {
				cancel()
				s.reply(req.ID, nil, apiError(errBadRequest, msgInvalidRequest))
				continue
			}
		}
		// The ask says whether it decorates a tile. The command's name does not: the
		// same reading serves a tile and the file the reader opened.
		job := requestJob{req: req, ctx: jobCtx, cancel: cancel, active: entry, priority: req.Priority,
			decor: req.Cmd == commandThumbnail || req.Tile}
		if longCommand(req.Cmd) {
			job.seat = &seat{sem: s.seats}
			if entry != nil && entry.gate != nil {
				entry.gate.seat = job.seat
			}
		}
		if req.Cmd == commandThumbnail {
			// A visible request upgrades any queued prefetch for the same
			// tile, so it never waits behind work that was warming ahead.
			if req.Priority <= 0 {
				s.thumbs.promote(req.Path, req.Size)
			}
			if !s.thumbs.push(job) {
				s.refuseBusy(req, entry, cancel)
			}
			continue
		}
		if job.decor && req.Cmd != commandThumbnail {
			if !s.decor.push(job) {
				s.refuseBusy(req, entry, cancel)
			}
			continue
		}
		queue := jobs
		if longCommand(req.Cmd) {
			queue = long
		}
		select {
		case queue <- job:
		default:
			s.refuseBusy(req, entry, cancel)
		}
	}
	s.pauseEnds()
	// a question nobody waits for any more, and the list it left
	s.active.Range(func(_, value any) bool {
		if entry := value.(*activeRequest); entry.kind == "jobAsk" {
			entry.cancel()
		}
		return true
	})
	dropHere(windowToken)
	close(jobs)
	close(long)
	s.thumbs.close()
	s.decor.close()
	workers.Wait()
	thumbWorkersWG.Wait()
}
