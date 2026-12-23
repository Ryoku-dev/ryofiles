// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"errors"
	"os/exec"
	"time"
)

const gioTimeout = 15 * time.Second

// Emptying deletes file by file, so a full Trash takes minutes.
const emptyTimeout = time.Hour

// OB-018: gioBin lives in tools.go with the other pinned binaries, so a
// planted PATH entry cannot supply gio in the unsandboxed parent.
func runGio(ctx context.Context, args ...string) error {
	cmd := exec.CommandContext(ctx, gioBin, args...)
	return cmd.Run()
}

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

// emptyTrash permanently deletes the contents of the desktop Trash. The
// location is chosen by GIO, not by a path from the UI.
func emptyTrash(ctx context.Context) *APIError {
	timed, cancel := context.WithTimeout(ctx, emptyTimeout)
	defer cancel()
	if err := gioRunner(timed, "trash", "--empty"); err != nil {
		return gioError(timed, err)
	}
	return nil
}
