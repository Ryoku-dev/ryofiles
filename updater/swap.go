// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// renameEntry is a var so the rollback path can be tested without racing a
// real filesystem failure.
var renameEntry = os.Rename

// verifyTree checks that a staged release has every part the launcher, the
// backend and the next update need, and that its VERSION is the one the
// release named. It runs before the live tree is touched.
func verifyTree(root, version string) error {
	if !looksInstalled(root) {
		return errors.New("release is missing the installed layout")
	}
	got, err := installedVersion(root)
	if err != nil {
		return err
	}
	if got != version {
		return fmt.Errorf("release VERSION is %q, expected %q", got, version)
	}
	for _, rel := range []string{
		filepath.Join("bin", "ryofiles"),
		filepath.Join(appDir, "backend", "ryofiles-backend"),
		filepath.Join(appDir, "updater", "ryofiles-updater"),
	} {
		info, err := os.Stat(filepath.Join(root, rel))
		if err != nil {
			return err
		}
		if info.Mode().Perm()&0o111 == 0 {
			return fmt.Errorf("%s is not executable", rel)
		}
	}
	return nil
}

// swapInstall replaces the installed tree with the staged one in two
// renames. The staged tree is complete before the first rename and the old
// tree stays whole until the second one lands, so a failure at any point
// leaves the previous install in place. Linux keeps the running processes'
// files alive through the rename, so the updater and the shell survive it.
func swapInstall(root, staged, version string) error {
	if err := verifyTree(staged, version); err != nil {
		return err
	}
	parent := filepath.Dir(root)
	old := filepath.Join(parent, ".ryofiles-old-"+strconv.FormatInt(time.Now().UnixNano(), 36))
	os.RemoveAll(old)
	if err := renameEntry(root, old); err != nil {
		return err
	}
	if err := renameEntry(staged, root); err != nil {
		renameEntry(old, root)
		return err
	}
	if installed, err := installedVersion(root); err != nil || installed != version {
		renameEntry(root, staged)
		renameEntry(old, root)
		return errors.New("swapped tree reports the wrong version")
	}
	os.RemoveAll(old)
	return nil
}
