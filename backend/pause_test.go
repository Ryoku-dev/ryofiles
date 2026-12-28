// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// pausingJob is a job that pauses itself, by its own progress, once it has
// moved `at` bytes. That is exact where a timer would not be.
func pausingJob(t *testing.T, at int64) (ctx context.Context, cancel context.CancelFunc, gate *pauseGate, paused <-chan struct{}) {
	t.Helper()
	old := progressPause
	progressPause = time.Microsecond // a quick disk copies it all within a millisecond
	t.Cleanup(func() { progressPause = old })
	ctx, cancel = context.WithCancel(withPause(t.Context()))
	t.Cleanup(cancel)
	gate = pauseOf(ctx)
	here := make(chan struct{})
	var once sync.Once
	far := &progress{}
	far.total.Store(1 << 40)
	far.tell = func(done, _ int64) {
		if done >= at {
			once.Do(func() { gate.set(true); close(here) })
		}
	}
	return context.WithValue(ctx, progressKey{}, far), cancel, gate, here
}

func bytesUnder(dir string) (sum int64) {
	_ = filepath.WalkDir(dir, func(_ string, entry fs.DirEntry, err error) error {
		if err == nil && entry.Type().IsRegular() {
			if info, err := entry.Info(); err == nil {
				sum += info.Size()
			}
		}
		return nil
	})
	return sum
}

// manyFiles makes files of known words, so a copy can be compared byte by byte.
func manyFiles(t *testing.T, dir string, count, size int) {
	t.Helper()
	for i := range count {
		path := filepath.Join(dir, "d"+strconv.Itoa(i%4), "f"+strconv.Itoa(i))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, bytes.Repeat([]byte{byte(i)}, size), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func sameTree(t *testing.T, a, b string) {
	t.Helper()
	if tree(t, a) != tree(t, b) {
		t.Fatal("the copy is not what was copied")
	}
}

// holdsStill fails when what a folder holds grows while paused, and returns
// what it held.
func holdsStill(t *testing.T, size func() int64) int64 {
	t.Helper()
	time.Sleep(150 * time.Millisecond)
	was := size()
	time.Sleep(400 * time.Millisecond)
	if now := size(); now != was {
		t.Fatalf("grew while paused: %d, then %d", was, now)
	}
	return was
}

type answer struct {
	path string
	err  *APIError
}

func goCopy(ctx context.Context, from, to string, move bool) <-chan answer {
	out := make(chan answer, 1)
	go func() {
		var got string
		var err *APIError
		if move {
			got, err = moveEntry(ctx, from, to)
		} else {
			got, err = copyEntry(ctx, from, to)
		}
		out <- answer{got, err}
	}()
	return out
}

func finishes(t *testing.T, out <-chan answer) answer {
	t.Helper()
	select {
	case got := <-out:
		return got
	case <-time.After(10 * time.Second):
		t.Fatal("did not end")
		return answer{}
	}
}

func TestPauseHoldsACopy(t *testing.T) {
	dir := t.TempDir()
	source, target := filepath.Join(dir, "from"), filepath.Join(dir, "to")
	manyFiles(t, source, 40, 256<<10)
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, _, gate, paused := pausingJob(t, 2<<20)
	out := goCopy(ctx, source, target, false)
	<-paused
	was := holdsStill(t, func() int64 { return bytesUnder(target) })
	if was >= 40*256<<10 {
		t.Fatal("it was over before the pause")
	}
	select {
	case <-out:
		t.Fatal("ended while paused")
	default:
	}
	gate.set(false)
	if got := finishes(t, out); got.err != nil {
		t.Fatal(got.err)
	}
	sameTree(t, source, filepath.Join(target, "from"))
}

func TestPausedCopyCancelsClean(t *testing.T) {
	dir := t.TempDir()
	source, target := filepath.Join(dir, "from"), filepath.Join(dir, "to")
	manyFiles(t, source, 40, 256<<10)
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel, _, paused := pausingJob(t, 2<<20)
	out := goCopy(ctx, source, target, false)
	<-paused
	time.Sleep(100 * time.Millisecond)
	cancel()
	if got := finishes(t, out); got.err == nil || got.err.Code != errCancelled {
		t.Fatal(got)
	}
	if left, _ := os.ReadDir(target); len(left) != 0 {
		t.Fatal("half a copy was left", left)
	}
}

// A move to another drive removes nothing before it is all copied, paused or not.
func TestPausedMoveAcrossDrivesKeepsTheOriginal(t *testing.T) {
	for _, stop := range []bool{false, true} {
		dir := t.TempDir()
		forceExdev(t)
		source, target := filepath.Join(dir, "from"), filepath.Join(dir, "to")
		manyFiles(t, source, 40, 128<<10)
		if err := os.Mkdir(target, 0o755); err != nil {
			t.Fatal(err)
		}
		ctx, cancel, gate, paused := pausingJob(t, 1<<20)
		out := goCopy(ctx, source, target, true)
		<-paused
		time.Sleep(200 * time.Millisecond)
		if got := bytesUnder(source); got != 40*128<<10 {
			t.Fatal("the original lost files while paused:", got)
		}
		if stop {
			cancel()
			if got := finishes(t, out); got.err == nil || got.err.Code != errCancelled {
				t.Fatal(got)
			}
			if got := bytesUnder(source); got != 40*128<<10 {
				t.Fatal("the original lost files in a stop:", got)
			}
			if left, _ := os.ReadDir(target); len(left) != 0 {
				t.Fatal("half a copy was left", left)
			}
			continue
		}
		gate.set(false)
		if got := finishes(t, out); got.err != nil {
			t.Fatal(got.err)
		}
		if _, err := os.Lstat(source); !os.IsNotExist(err) {
			t.Fatal("the original is still there")
		}
		if got := bytesUnder(filepath.Join(target, "from")); got != 40*128<<10 {
			t.Fatal("the move is not whole:", got)
		}
	}
}

func TestPauseHoldsPacking(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "box")
	manyFiles(t, source, 30, 256<<10)
	ctx, _, gate, paused := pausingJob(t, 2<<20)
	made := make(chan *APIError, 1)
	go func() {
		_, err := compressEntries(ctx, []string{source}, dir, "box.zip")
		made <- err
	}()
	<-paused
	stage := func() int64 {
		var sum int64
		left, _ := filepath.Glob(filepath.Join(dir, stagePrefix+"*"))
		for _, one := range left {
			if info, err := os.Stat(one); err == nil {
				sum += info.Size()
			}
		}
		return sum
	}
	holdsStill(t, stage)
	select {
	case <-made:
		t.Fatal("ended while paused")
	default:
	}
	gate.set(false)
	select {
	case err := <-made:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("did not end")
	}
	noStage(t, dir)
	reader, err := zip.OpenReader(filepath.Join(dir, "box.zip"))
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	files := 0
	for _, one := range reader.File {
		if !one.FileInfo().IsDir() {
			files++
			if rc, err := one.Open(); err != nil || rc.Close() != nil {
				t.Fatal(err)
			}
			if one.UncompressedSize64 != 256<<10 {
				t.Fatal(one.Name, one.UncompressedSize64)
			}
		}
	}
	if files != 30 {
		t.Fatal(files)
	}
}

func TestPausedPackingCancelsClean(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "box")
	manyFiles(t, source, 30, 256<<10)
	ctx, cancel, _, paused := pausingJob(t, 2<<20)
	made := make(chan *APIError, 1)
	go func() {
		_, err := compressEntries(ctx, []string{source}, dir, "box.tar.gz")
		made <- err
	}()
	<-paused
	cancel()
	select {
	case err := <-made:
		if err == nil || err.Code != errCancelled {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("did not end")
	}
	noStage(t, dir)
	if _, err := os.Stat(filepath.Join(dir, "box.tar.gz")); err == nil {
		t.Fatal("half an archive was left")
	}
}

// ── the tool in the sandbox ──

// below lists every process that descends from this one, with its state.
func below(t *testing.T) map[int]byte {
	t.Helper()
	table, found := processes(), map[int]byte{}
	for pid, one := range table {
		if table.below(pid, os.Getpid()) {
			found[pid] = one.state
		}
	}
	return found
}

func bigTar(t *testing.T, path string, files int) {
	t.Helper()
	var data bytes.Buffer
	out := tar.NewWriter(&data)
	body := bytes.Repeat([]byte("ryo"), 400)
	for i := range files {
		header := tar.Header{Name: fmt.Sprintf("d%d/f%d", i%8, i), Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(body)), ModTime: time.Unix(1, 0)}
		if err := out.WriteHeader(&header); err != nil {
			t.Fatal(err)
		}
		_, _ = out.Write(body)
	}
	_ = out.Close()
	if err := os.WriteFile(path, data.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestPauseFreezesTheSandboxedTool(t *testing.T) {
	needUnpacker(t)
	for _, stop := range []bool{false, true} {
		dir := t.TempDir()
		archive := filepath.Join(dir, "many.tar")
		const files = 20000
		bigTar(t, archive, files)
		ctx, cancel, gate, paused := pausingJob(t, 1<<20)
		made := make(chan *APIError, 1)
		go func() {
			_, err := extractArchive(ctx, archive, dir, "", "")
			made <- err
		}()
		<-paused
		count := func() int64 {
			var n int64
			_ = filepath.WalkDir(dir, func(_ string, entry fs.DirEntry, err error) error {
				if err == nil && entry.Type().IsRegular() && filepath.Ext(entry.Name()) != ".tar" {
					n++
				}
				return nil
			})
			return n
		}
		// it takes a moment for the signal to reach the group
		tool := func() byte {
			for pid, state := range below(t) {
				if name, _ := os.ReadFile(fmt.Sprintf("/proc/%d/comm", pid)); strings.TrimSpace(string(name)) == "bsdtar" {
					return state
				}
			}
			return 0
		}
		for range 100 {
			if tool() == 'T' {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		if state := tool(); state != 'T' {
			t.Fatalf("the tool is not stopped: %c", state)
		}
		var was int64
		was = holdsStill(t, count)
		if was >= files {
			t.Fatal("it was over before the pause")
		}
		if stop {
			cancel()
		} else {
			gate.set(false)
		}
		select {
		case err := <-made:
			if stop != (err != nil) || stop && err.Code != errCancelled {
				t.Fatal(stop, err)
			}
		case <-time.After(20 * time.Second):
			t.Fatal("did not end")
		}
		if stop {
			noStage(t, dir)
			for range 100 {
				if len(below(t)) == 0 {
					break
				}
				time.Sleep(20 * time.Millisecond)
			}
			if left := below(t); len(left) != 0 {
				t.Fatal("processes left behind:", left)
			}
			continue
		}
		if got := count(); got != files {
			t.Fatal("the unpacked folder is not whole:", got)
		}
	}
}

// ── the connection ──

// keepsAt is a copy that works in small steps and waits at the gate between them.
func keepsAt(started chan<- int, release <-chan struct{}, active, peak *atomic.Int32) func(context.Context, Request) (any, *APIError) {
	return func(ctx context.Context, req Request) (any, *APIError) {
		started <- req.ID
		for {
			if waitWhilePaused(ctx) != nil {
				return nil, apiError(errCancelled, msgCancelled)
			}
			now := active.Add(1)
			for was := peak.Load(); was < now && !peak.CompareAndSwap(was, now); was = peak.Load() {
			}
			select {
			case <-release:
				active.Add(-1)
				return struct{}{}, nil
			case <-ctx.Done():
				active.Add(-1)
				return nil, apiError(errCancelled, msgCancelled)
			case <-time.After(3 * time.Millisecond):
				active.Add(-1)
			}
		}
	}
}

func say(w interface{ Write([]byte) (int, error) }, id int, cmd string, target int) {
	fmt.Fprintf(w, `{"id":%d,"cmd":%q,"cancelId":%d}`+"\n", id, cmd, target)
}

func result(t *testing.T, out *lockedBuffer, id int) json.RawMessage {
	t.Helper()
	waitFor(t, func() bool { _, ok := replyByID(out.String(), id); return ok }, "no reply "+strconv.Itoa(id))
	reply, _ := replyByID(out.String(), id)
	return reply.Result
}

func answers(t *testing.T, out *lockedBuffer, id int, want string) {
	t.Helper()
	if got := string(result(t, out, id)); got != want {
		t.Fatalf("reply %d = %s, want %s", id, got, want)
	}
}

func hears(t *testing.T, started <-chan int, id int) {
	t.Helper()
	select {
	case got := <-started:
		if got != id {
			t.Fatalf("job %d started, wanted %d", got, id)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("job %d did not start", id)
	}
}

func silent(t *testing.T, started <-chan int, what string) {
	t.Helper()
	select {
	case got := <-started:
		t.Fatalf("job %d started: %s", got, what)
	case <-time.After(300 * time.Millisecond):
	}
}

// Four paused jobs give their places back: a fifth copy starts, and when they
// go on again they wait for a place, never more than four at once.
func TestFourPausedDoNotBlockAFifth(t *testing.T) {
	started, release := make(chan int, 16), make(chan struct{})
	var active, peak atomic.Int32
	writer, out, done := startServe(t, keepsAt(started, release, &active, &peak))
	for id := 1; id <= longWorkers; id++ {
		fmt.Fprintf(writer, `{"id":%d,"cmd":"copy"}`+"\n", id)
		hears(t, started, id)
	}
	for id := 1; id <= longWorkers; id++ {
		say(writer, 10+id, "pause", id)
		answers(t, out, 10+id, `{"paused":true}`)
	}
	fmt.Fprintln(writer, `{"id":5,"cmd":"copy"}`)
	hears(t, started, 5)
	for id := 1; id <= longWorkers; id++ {
		say(writer, 20+id, "resume", id)
		answers(t, out, 20+id, `{"resumed":true}`)
	}
	time.Sleep(300 * time.Millisecond)
	if peak.Load() > longWorkers {
		t.Fatalf("%d ran at once", peak.Load())
	}
	close(release)
	writer.Close()
	<-done
	for id := 1; id <= 5; id++ {
		if reply, ok := replyByID(out.String(), id); !ok || !reply.OK {
			t.Fatalf("job %d: %+v", id, reply)
		}
	}
}

func TestPauseInTheQueue(t *testing.T) {
	started, hold, release := make(chan int, 16), make(chan struct{}), make(chan struct{})
	var active, peak atomic.Int32
	loop := keepsAt(started, release, &active, &peak)
	writer, out, done := startServe(t, func(ctx context.Context, req Request) (any, *APIError) {
		if req.ID > longWorkers {
			return loop(ctx, req)
		}
		started <- req.ID
		<-hold
		return struct{}{}, nil
	})
	for id := 1; id <= longWorkers; id++ {
		fmt.Fprintf(writer, `{"id":%d,"cmd":"copy"}`+"\n", id)
		hears(t, started, id)
	}
	// 5 and 6 wait for a place, 7 behind them
	for id := 5; id <= 7; id++ {
		fmt.Fprintf(writer, `{"id":%d,"cmd":"copy"}`+"\n", id)
	}
	say(writer, 15, "pause", 5)
	say(writer, 16, "pause", 6)
	answers(t, out, 15, `{"paused":true}`)
	answers(t, out, 16, `{"paused":true}`)
	close(hold)
	hears(t, started, 7)
	silent(t, started, "a paused job in the queue began")
	say(writer, 25, "resume", 5)
	hears(t, started, 5)
	silent(t, started, "6 is still paused")
	say(writer, 26, "resume", 6)
	hears(t, started, 6)
	close(release)
	writer.Close()
	<-done
}

func TestPauseAnswersForWhatCannotPause(t *testing.T) {
	started, release := make(chan int, 4), make(chan struct{})
	var active, peak atomic.Int32
	writer, out, done := startServe(t, keepsAt(started, release, &active, &peak))
	fmt.Fprintln(writer, `{"id":1,"cmd":"trash"}`)
	hears(t, started, 1)
	fmt.Fprintln(writer, `{"id":2,"cmd":"copy"}`)
	hears(t, started, 2)
	say(writer, 11, "pause", 1)
	answers(t, out, 11, `{"paused":false}`)
	say(writer, 12, "pause", 99)
	answers(t, out, 12, `{"paused":false}`)
	say(writer, 13, "resume", 99)
	answers(t, out, 13, `{"resumed":false}`)
	say(writer, 14, "resume", 2)
	answers(t, out, 14, `{"resumed":false}`)
	say(writer, 15, "pause", 2)
	say(writer, 16, "pause", 2)
	answers(t, out, 16, `{"paused":true}`)
	// the stop of a paused job still gets through
	say(writer, 17, "cancel", 2)
	answers(t, out, 17, `{"stopped":true}`)
	// its own answer comes from its worker, a moment after the stop was taken
	waitFor(t, func() bool { _, ok := replyByID(out.String(), 2); return ok }, "job 2 did not answer")
	if reply, _ := replyByID(out.String(), 2); reply.OK || reply.Code != errCancelled {
		t.Fatalf("job 2: %+v", reply)
	}
	close(release)
	writer.Close()
	<-done
}

func TestPausedJobEndsWhenTheWindowIsGone(t *testing.T) {
	started, release := make(chan int, 4), make(chan struct{})
	defer close(release)
	var active, peak atomic.Int32
	writer, out, done := startServe(t, keepsAt(started, release, &active, &peak))
	for id := 1; id <= longWorkers+1; id++ {
		fmt.Fprintf(writer, `{"id":%d,"cmd":"copy"}`+"\n", id)
		if id <= longWorkers {
			hears(t, started, id)
		}
	}
	// the fifth waits in the queue, the first is paused
	say(writer, 20, "pause", 5)
	say(writer, 21, "pause", 1)
	answers(t, out, 21, `{"paused":true}`)
	for id := 2; id <= longWorkers; id++ {
		say(writer, 30+id, "pause", id)
	}
	writer.Close()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("serve hangs on paused work")
	}
	for id := 1; id <= 5; id++ {
		if reply, ok := replyByID(out.String(), id); !ok || reply.Code != errCancelled {
			t.Fatalf("job %d: %+v", id, reply)
		}
	}
}

// The same through the real handler: a copy paused by the wire holds still,
// goes on, and lands whole.
func TestPauseOverTheWire(t *testing.T) {
	dir := t.TempDir()
	source, target := filepath.Join(dir, "from"), filepath.Join(dir, "to")
	manyFiles(t, source, 60, 256<<10)
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	// every file waits until the pause was answered, or a quick disk is through before it comes
	paused := make(chan struct{})
	hold := func() { <-paused }
	testCopyHold.Store(&hold)
	testCopyCount.Store(true)
	defer func() { testCopyCount.Store(false); testCopyHold.Store(nil) }()
	writer, out, done := startServe(t, HandleContext)
	req, _ := json.Marshal(Request{ID: 1, Cmd: "copy", Path: source, Target: target})
	fmt.Fprintln(writer, string(req))
	say(writer, 2, "pause", 1)
	answers(t, out, 2, `{"paused":true}`)
	close(paused)
	time.Sleep(100 * time.Millisecond)
	was := bytesUnder(target)
	time.Sleep(300 * time.Millisecond)
	if now := bytesUnder(target); now != was {
		t.Fatal("grew while paused")
	}
	if _, ok := replyByID(out.String(), 1); ok {
		t.Fatal("answered while paused")
	}
	say(writer, 3, "resume", 1)
	answers(t, out, 3, `{"resumed":true}`)
	waitFor(t, func() bool { _, ok := replyByID(out.String(), 1); return ok }, "the copy did not end")
	if reply, _ := replyByID(out.String(), 1); !reply.OK {
		t.Fatal(reply)
	}
	writer.Close()
	<-done
	sameTree(t, source, filepath.Join(target, "from"))
}

// A paused job hands its seat back, and several loops of one job waking from
// the pause together must take it again once, not once each. A place taken and
// never handed back is a seat of the long pool lost for good.
func TestSeatSurvivesWakingTogether(t *testing.T) {
	// The pool stands roomy, so a seat that over-claims is counted rather than
	// left waiting on a full channel.
	pool := make(chan struct{}, 1024)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ctx = withPause(ctx)
	gate := pauseOf(ctx)
	gate.seat = &seat{sem: pool}
	gate.set(true) // every loop waits at the gate before the first wake

	arrived := make(chan struct{}, 8)
	release := make(chan struct{})
	var wg sync.WaitGroup
	for range 8 { // the loops of one job, all parked at the gate
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				if waitWhilePaused(ctx) != nil {
					return
				}
				arrived <- struct{}{}
				<-release
			}
		}()
	}
	// The racing window between reading a free seat and claiming it is a few
	// instructions wide, so one wake trips it only now and then; repeats until a
	// lost place cannot hide in the noise, and each lost place stays lost.
	for range 8000 {
		gate.set(false) // one change wakes all eight at once: each asks for a seat
		for range 8 {
			<-arrived
		}
		gate.set(true) // pause again, so the loops hand the seat back
		for range 8 {
			release <- struct{}{}
		}
	}
	gate.seat.drop() // the place a still-held seat owns goes back
	cancel()         // wake the loops so they leave the gate
	wg.Wait()
	if left := len(pool); left != 0 {
		t.Fatalf("%d places of the pool were lost for good", left)
	}
}

// Paused before it began, a replace has not yet taken the old file away.
func TestPausedReplaceLeavesTheOldOne(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, ".local/share"))
	from, folder := filepath.Join(dir, "doc.txt"), filepath.Join(dir, "there")
	old := filepath.Join(folder, "doc.txt")
	if err := errors.Join(os.Mkdir(folder, 0o755), os.WriteFile(from, []byte("new"), 0o644), os.WriteFile(old, []byte("old"), 0o644)); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(withPause(t.Context()))
	pauseOf(ctx).set(true)
	done := make(chan *APIError, 1)
	go func() { _, apiErr := copyEntryWithConflict(ctx, from, folder, conflictReplace, ""); done <- apiErr }()
	time.Sleep(200 * time.Millisecond)
	if words, err := os.ReadFile(old); err != nil || string(words) != "old" {
		t.Fatalf("while paused: %q %v", words, err)
	}
	cancel()
	if apiErr := <-done; apiErr == nil || apiErr.Code != errCancelled {
		t.Fatal(apiErr)
	}
	if words, err := os.ReadFile(old); err != nil || string(words) != "old" {
		t.Fatalf("after the stop: %q %v", words, err)
	}
	// the old one went another way during the pause: nothing is left to replace
	ctx = withPause(t.Context())
	pauseOf(ctx).set(true)
	go func() { _, apiErr := copyEntryWithConflict(ctx, from, folder, conflictReplace, ""); done <- apiErr }()
	time.Sleep(100 * time.Millisecond)
	if err := os.Remove(old); err != nil {
		t.Fatal(err)
	}
	pauseOf(ctx).set(false)
	if apiErr := <-done; apiErr != nil {
		t.Fatal(apiErr)
	}
	if words, err := os.ReadFile(old); err != nil || string(words) != "new" {
		t.Fatalf("after it went on: %q %v", words, err)
	}
}
