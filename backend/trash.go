// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"
)

const gioTimeout = 15 * time.Second

// Emptying deletes file by file, so a full Trash takes minutes.
const emptyTimeout = time.Hour

// OB-018: gioBin lives in tools.go with the other pinned binaries, so a
// planted PATH entry cannot supply gio in the unsandboxed parent.
func runGio(ctx context.Context, args ...string) error {
	cmd := exec.CommandContext(ctx, gioBin, args...)
	if lock, ok := ctx.Value(gioLock{}).(*os.File); ok {
		cmd.ExtraFiles = []*os.File{lock}
	}
	return cmd.Run()
}

// gioLock is the context key of a job's lock. gio holds it too: if this process
// is killed, gio goes on for a moment, and an undo must not start before it ends.
type gioLock struct{}

// gioRunner is a variable so tests can prove success, failure and cancellation
// without touching the real desktop Trash. gioContext is the one place that
// applies the timeout; the fixed argv shape is owned by the two callers.
var gioRunner = runGio

func gioContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, gioTimeout)
}

func gioError(ctx context.Context, err error) *APIError {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) ||
		ctx.Err() != nil {
		return apiError(errCancelled, msgCancelled)
	}
	return apiError(errOperation, msgOperation)
}

// gioTrashError names the everyday cause, for which gio has no word: a folder
// that may not be written, or one that may not leave its place
func gioTrashError(ctx context.Context, err error, path string) *APIError {
	apiErr := gioError(ctx, err)
	if apiErr.Code == errCancelled {
		return apiErr
	}
	locked := errors.Is(unix.Faccessat(unix.AT_FDCWD, filepath.Dir(path), unix.W_OK, unix.AT_EACCESS), unix.EACCES)
	if info, err := os.Lstat(path); err == nil && info.IsDir() {
		locked = locked || errors.Is(unix.Faccessat(unix.AT_FDCWD, path, unix.W_OK, unix.AT_EACCESS), unix.EACCES)
	}
	if locked {
		apiErr.Message = msgWriteDenied
	}
	return apiErr
}

// emptyTrash permanently deletes the contents of the desktop Trash. The
// location is chosen by GIO, not by a path from the UI. What gio could not
// take is taken here, so a folder it may not write keeps nothing forever.
func emptyTrash(ctx context.Context) *APIError {
	timed, cancel := context.WithTimeout(ctx, emptyTimeout)
	defer cancel()
	was := trashRecords()
	if err := gioRunner(timed, "trash", "--empty"); err != nil {
		if apiErr := gioError(timed, err); apiErr.Code == errCancelled {
			return apiErr
		}
		// what is thrown away while gio works was never asked for and stays
		left := func() (paths []string) {
			for path, when := range trashRecords() {
				if then, ok := was[path]; ok && then.Equal(when) {
					paths = append(paths, path)
				}
			}
			return paths
		}
		for _, path := range left() {
			if timed.Err() != nil {
				return apiError(errCancelled, msgCancelled)
			}
			// an item that stays is found by the look below, not by a word here
			deleteTrashItem(timed, path)
		}
		if len(left()) > 0 {
			return apiError(errOperation, msgOperation)
		}
	}
	return nil
}

// trashRecords gives every item with the date of its record: another date under
// the same name is another item
func trashRecords() map[string]time.Time {
	list, _ := listTrash()
	records := make(map[string]time.Time, len(list.Entries))
	for _, entry := range list.Entries {
		var when time.Time
		if info, err := os.Lstat(filepath.Join(trashInfoDir(filepath.Dir(entry.Path)), entry.Name+".trashinfo")); err == nil {
			when = info.ModTime()
		}
		records[entry.Path] = when
	}
	return records
}
