// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const fakeFlock = `#!/bin/sh
printf '%s\n' "$@" > "$RYOKU_FAKE_FLOCK_LOG"
while [ "$#" -gt 0 ]; do
	case "$1" in
		-n|-o|-x) shift ;;
		-E) shift 2 ;;
		-*) shift ;;
		*) break ;;
	esac
done
shift
exec "$@"
`

func helperPath(t *testing.T) string {
	t.Helper()
	path, err := filepath.Abs(filepath.Join("..", "ryoku-ryofiles-lock"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	return path
}

// runLockHelper runs the launcher helper with a temp runtime dir and a fake
// flock, returning the args flock received and the helper's exit status.
func runLockHelper(t *testing.T, runtime string, args ...string) (string, error) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "flock"), []byte(fakeFlock), 0o700); err != nil {
		t.Fatal(err)
	}
	logFile := filepath.Join(t.TempDir(), "flock-args")
	fakeFlockPath := filepath.Join(bin, "flock")
	env := append(os.Environ(),
		"XDG_RUNTIME_DIR="+runtime,
		"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
		"RYOKU_FAKE_FLOCK_LOG="+logFile,
		"RYOKU_FLOCK="+fakeFlockPath,
	)
	cmd := exec.Command(helperPath(t), args...)
	cmd.Env = env
	err := cmd.Run()
	log, _ := os.ReadFile(logFile)
	return string(log), err
}

func TestLockHelperUsesRuntimeDir(t *testing.T) {
	runtime := t.TempDir()
	marker := filepath.Join(t.TempDir(), "ran")
	log, err := runLockHelper(t, runtime, "sh", "-c", "echo ran > "+marker)
	if err != nil {
		t.Fatalf("helper failed: %v", err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("command did not run: %v", err)
	}
	if !strings.Contains(log, filepath.Join(runtime, "ryofiles.lock")) {
		t.Fatalf("lock path was not in the runtime dir: %q", log)
	}
	if strings.Contains(log, "/tmp/ryofiles.lock") {
		t.Fatalf("lock path fell back to the old /tmp location: %q", log)
	}
}

func TestLockHelperRefusesSymlink(t *testing.T) {
	runtime := t.TempDir()
	target := filepath.Join(t.TempDir(), "somewhere-else")
	if err := os.WriteFile(target, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(runtime, "ryofiles.lock")); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(t.TempDir(), "ran")
	log, err := runLockHelper(t, runtime, "sh", "-c", "echo ran > "+marker)
	if err == nil {
		t.Fatal("helper accepted a symlinked lock path")
	}
	if log != "" {
		t.Fatalf("flock was called despite the symlink: %q", log)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("command ran despite the symlink")
	}
}

func TestLockHelperRefusesNonRegularPath(t *testing.T) {
	runtime := t.TempDir()
	if err := os.Mkdir(filepath.Join(runtime, "ryofiles.lock"), 0o700); err != nil {
		t.Fatal(err)
	}
	log, err := runLockHelper(t, runtime, "true")
	if err == nil {
		t.Fatal("helper accepted a directory as the lock path")
	}
	if log != "" {
		t.Fatalf("flock was called despite the directory: %q", log)
	}
}

func TestDesktopUsesLockHelper(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "ryofiles.desktop"))
	if err != nil {
		t.Fatal(err)
	}
	var execLine string
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "Exec=") {
			execLine = line
			break
		}
	}
	if execLine == "" {
		t.Fatal("desktop file has no Exec line")
	}
	if strings.Contains(execLine, "/tmp/") {
		t.Fatalf("Exec still uses /tmp: %s", execLine)
	}
	if !strings.Contains(execLine, "ryoku-ryofiles-lock") {
		t.Fatalf("Exec does not use the lock helper: %s", execLine)
	}
}
