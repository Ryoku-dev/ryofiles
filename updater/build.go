// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// buildTimeout bounds one compile of the fetched tree.
const buildTimeout = 5 * time.Minute

// The binary names this updater maintains. Both are swapped from the same
// transaction, so the updater never ends up older than the checkout it
// serves. The fresh and rollback names are hidden dot-files beside them.
const (
	backendName = "ryofiles-backend"
	updaterName = "ryofiles-updater"
)

// buildRunner compiles one module of a checked-out tree into target. It is
// a var so the transaction tests run without invoking a toolchain; the real
// build inherits the environment (GOCACHE and friends) unchanged.
var buildRunner = func(tree, moduleDir, target string) error {
	ctx, cancel := context.WithTimeout(context.Background(), buildTimeout)
	defer cancel()
	command := exec.CommandContext(ctx, goBin, "build", "-o", target, ".")
	command.Dir = filepath.Join(tree, moduleDir)
	output, err := command.CombinedOutput()
	if err != nil {
		detail := string(output)
		if len(detail) > 400 {
			detail = detail[len(detail)-400:]
		}
		return fmt.Errorf("%v: %s", err, detail)
	}
	return nil
}

// buildAndSwapBinary compiles one module of the fetched tree and moves the
// binary into place atomically, keeping the previous one for rollback until
// the caller says the whole update landed. The fresh file is built beside
// its destination, so the final rename never crosses a filesystem.
// Replacing a running executable by rename is safe on Linux: the old inode
// stays alive for whoever has it open, and the next start gets the new one.
func buildAndSwapBinary(repo, tree, moduleDir, binName string) (rollback func(), err error) {
	binDir := filepath.Join(repo, moduleDir)
	target := filepath.Join(binDir, binName)
	fresh := filepath.Join(binDir, "."+binName+".fresh")
	old := filepath.Join(binDir, "."+binName+".old")
	os.Remove(fresh)
	os.Remove(old)

	if buildErr := buildRunner(tree, moduleDir, fresh); buildErr != nil {
		os.Remove(fresh)
		return nil, buildErr
	}
	if chmodErr := os.Chmod(fresh, 0o755); chmodErr != nil {
		os.Remove(fresh)
		return nil, chmodErr
	}
	hadOld := false
	if _, statErr := os.Stat(target); statErr == nil {
		if renameErr := os.Rename(target, old); renameErr != nil {
			os.Remove(fresh)
			return nil, renameErr
		}
		hadOld = true
	}
	if renameErr := os.Rename(fresh, target); renameErr != nil {
		if hadOld {
			os.Rename(old, target)
		}
		os.Remove(fresh)
		return nil, renameErr
	}
	return func() {
		if hadOld {
			os.Remove(target)
			os.Rename(old, target)
		} else {
			os.Remove(target)
		}
		os.Remove(old)
	}, nil
}

// buildAndSwap runs the one transaction for both binaries. Either both
// compile and swap, or the checkout keeps exactly what it had.
func buildAndSwap(repo, tree string) (rollback func(), err error) {
	rollbackBackend, err := buildAndSwapBinary(repo, tree, "backend", backendName)
	if err != nil {
		return nil, err
	}
	rollbackUpdater, err := buildAndSwapBinary(repo, tree, "updater", updaterName)
	if err != nil {
		rollbackBackend()
		return nil, err
	}
	return func() {
		rollbackUpdater()
		rollbackBackend()
	}, nil
}

// commitSwap removes the rollback copies once the update has fully landed.
func commitSwap(repo string) {
	for _, moduleDir := range []string{"backend", "updater"} {
		for _, binName := range []string{backendName, updaterName} {
			os.Remove(filepath.Join(repo, moduleDir, "."+binName+".fresh"))
			os.Remove(filepath.Join(repo, moduleDir, "."+binName+".old"))
		}
	}
}
