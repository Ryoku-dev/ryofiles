// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"strconv"
	"strings"
	"testing"
)

// tmpfsKiB reads df's 1K-blocks column for each mount from inside the sandbox.
func tmpfsKiB(t *testing.T, text, mount string) int {
	t.Helper()
	for _, line := range strings.Split(text, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[len(fields)-1] == mount {
			value, err := strconv.Atoi(fields[1])
			if err != nil {
				t.Fatalf("df line %q: %v", line, err)
			}
			return value
		}
	}
	t.Fatalf("df did not report %s:\n%s", mount, text)
	return 0
}

func TestSandboxTmpfsCaps(t *testing.T) {
	if err := sandboxReady("ffmpeg"); err != nil {
		t.Skipf("sandbox not available: %v", err)
	}
	output, runErr := sandboxProbe(t, t.TempDir(), "x", testDf, []string{"-k", "/dev/shm", "/tmp"})
	if runErr != nil {
		t.Fatalf("df failed: %v\n%s", runErr, output)
	}
	for _, mount := range []string{"/dev/shm", "/tmp"} {
		if got := tmpfsKiB(t, output, mount); got > 65536 {
			t.Fatalf("%s is %d KiB, want at most 65536:\n%s", mount, got, output)
		}
	}
}
