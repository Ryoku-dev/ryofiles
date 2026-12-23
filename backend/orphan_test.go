// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Only the forked child signals readiness. The launcher also has the marker
// in its argv, so pgrep cannot establish that the child has started. The child
// stays bash: on Nix sleep is one of many names of a single program, which does
// not start under the marker's name.
const orphanProbeScript = `bash -c ': > "$1" || exit; sleep 20; :' "$1" "$2" & wait`

func orphanMarker() string {
	return "ryofiles-orphan-probe-" + strconv.FormatInt(time.Now().UnixNano(), 10)
}

func processWithMarker(marker string) bool {
	output, err := exec.Command("pgrep", "-f", marker).Output()
	return err == nil && len(output) > 0
}

func processDetailsWithMarker(marker string) string {
	output, _ := exec.Command("pgrep", "-af", marker).CombinedOutput()
	return strings.TrimSpace(string(output))
}

func waitForProbeExit(marker string, limit time.Duration) bool {
	deadline := time.Now().Add(limit)
	for time.Now().Before(deadline) {
		if !processWithMarker(marker) {
			return true
		}
		time.Sleep(50 * time.Millisecond)
	}
	return !processWithMarker(marker)
}

func waitForOrphanChild(t *testing.T, readyPath string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(readyPath); err == nil {
			return
		} else if !os.IsNotExist(err) {
			t.Fatal(err)
		}
		if time.Now().After(deadline) {
			t.Fatal("probe child never signaled readiness")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// TestOrphanDetectorWorks proves the check itself can see a surviving child.
// Without this, the sandbox teardown test could pass simply because the
// detector never worked.
func TestOrphanDetectorWorks(t *testing.T) {
	marker := orphanMarker()
	ready := filepath.Join(t.TempDir(), "ready")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cmd := exec.CommandContext(ctx, testBash, "-c", orphanProbeScript, "orphan-probe", marker, ready)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer exec.Command("pkill", "-f", marker).Run()

	waitForOrphanChild(t, ready)
	cancel()
	cmd.Wait()
	if !processWithMarker(marker) {
		t.Fatal("detector did not see the orphan it was supposed to see")
	}
}

// TestSandboxTeardownKillsDescendants runs a forking process through the exact
// sandbox a decoder uses, cancels it once the child is running, and checks
// that no child survives.
// This is what --die-with-parent and the PID namespace are there for.
func TestSandboxTeardownKillsDescendants(t *testing.T) {
	if err := sandboxReady("ffmpeg"); err != nil {
		t.Skipf("sandbox not available: %v", err)
	}

	dir := t.TempDir()
	source := filepath.Join(dir, "input.txt")
	writeTestFile(t, source, "input")
	out := filepath.Join(dir, "out")
	if err := os.Mkdir(out, 0o700); err != nil {
		t.Fatal(err)
	}
	marker := orphanMarker()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	program, args := bashProbe("-c", orphanProbeScript, "orphan-probe", marker, "/out/ready")
	cmd, err := sandboxProcess(ctx, program, args, source, out, maxCachedPNG)
	if err != nil {
		t.Fatal(err)
	}
	defer closeSandboxExtras(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer exec.Command("pkill", "-f", marker).Run()

	waitForOrphanChild(t, filepath.Join(out, "ready"))
	cancel()
	if err := cmd.Wait(); err != nil {
		t.Logf("sandbox exited after cancel: %v", err)
	}
	if !waitForProbeExit(marker, 5*time.Second) {
		t.Fatalf("a sandboxed child survived cancellation; matching processes:\n%s", processDetailsWithMarker(marker))
	}
}
