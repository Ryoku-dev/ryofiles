// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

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

func waitForProcess(marker string, want bool, limit time.Duration) bool {
	deadline := time.Now().Add(limit)
	for time.Now().Before(deadline) {
		if processWithMarker(marker) == want {
			return true
		}
		time.Sleep(50 * time.Millisecond)
	}
	return processWithMarker(marker) == want
}

// TestOrphanDetectorWorks proves the check itself can see a surviving child.
// Without this, the sandbox teardown test could pass simply because the
// detector never worked.
func TestOrphanDetectorWorks(t *testing.T) {
	marker := orphanMarker()
	ctx, cancel := context.WithCancel(context.Background())
	script := fmt.Sprintf("bash -c 'sleep 20; true' %s & sleep 20\n", marker)
	cmd := exec.CommandContext(ctx, testBash, "-c", script)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer exec.Command("pkill", "-f", marker).Run()

	if !waitForProcess(marker, true, 5*time.Second) {
		t.Fatal("probe child never started")
	}
	cancel()
	cmd.Wait()
	if !processWithMarker(marker) {
		t.Fatal("detector did not see the orphan it was supposed to see")
	}
}

// TestSandboxTeardownKillsDescendants runs a forking process through the exact
// sandbox a decoder uses, cancels it, and checks that no child survives.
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
	script := fmt.Sprintf("bash -c 'sleep 20; true' %s & sleep 20\n", marker)

	ctx, cancel := context.WithCancel(context.Background())
	program, args := bashProbe("-c", script)
	cmd, err := sandboxProcess(ctx, program, args, source, out)
	if err != nil {
		t.Fatal(err)
	}
	defer closeSandboxExtras(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer exec.Command("pkill", "-f", marker).Run()

	if !waitForProcess(marker, true, 5*time.Second) {
		t.Fatal("child did not start inside the sandbox")
	}
	cancel()
	if err := cmd.Wait(); err != nil {
		t.Logf("sandbox exited after cancel: %v", err)
	}
	if !waitForProcess(marker, false, 5*time.Second) {
		t.Fatalf("a sandboxed child survived cancellation; matching processes:\n%s", processDetailsWithMarker(marker))
	}
}
