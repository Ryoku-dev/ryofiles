// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestSandboxIsolation runs a probe through the exact same bwrap command a
// real decoder uses. It asks the running sandbox what it can actually see and
// reach, instead of trusting the argv check in the unit tests. If a bwrap flag
// or a resource limit is removed later, this test fails.
func TestSandboxIsolation(t *testing.T) {
	t.Setenv("RYOFILES_ENV_CANARY", "1")
	if err := sandboxReady("ffmpeg"); err != nil {
		t.Skipf("sandbox not available: %v", err)
	}

	dir := t.TempDir()
	secret := filepath.Join(dir, "secret.txt")
	outside := filepath.Join(dir, "pwned.txt")

	script := fmt.Sprintf(`
		if [ "$(cat /in)" = "SECRET_CANARY" ]; then echo INPUT_OK; else echo INPUT_FAIL; fi
		if echo x >> /in >/dev/null 2>&1; then echo IN_WRITABLE; else echo IN_READONLY; fi
		if cat %q >/dev/null 2>&1; then echo READ_OUTSIDE_OK; else echo READ_OUTSIDE_BLOCKED; fi
		if touch %q >/dev/null 2>&1; then echo WRITE_OUTSIDE_OK; else echo WRITE_OUTSIDE_BLOCKED; fi
		if env | grep -qE 'DBUS_SESSION_BUS_ADDRESS|RYOFILES_ENV_CANARY'; then echo ENV_LEAKED; else echo ENV_CLEAN; fi
		echo RLIMIT_V:$(ulimit -v)
		echo RLIMIT_F:$(ulimit -f)
		if timeout 2 bash -c 'exec 3<>/dev/tcp/1.1.1.1/80' >/dev/null 2>&1; then echo NET_OK; else echo NET_BLOCKED:$?; fi
	`, secret, outside)

	program, args := bashProbe("-c", script)
	text, runErr := sandboxProbe(t, dir, "SECRET_CANARY", program, args)
	if runErr != nil {
		t.Fatalf("probe failed: %v\n%s", runErr, text)
	}
	for _, want := range []string{
		"INPUT_OK", "IN_READONLY", "READ_OUTSIDE_BLOCKED", "WRITE_OUTSIDE_BLOCKED",
		"ENV_CLEAN", "NET_BLOCKED:159",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("sandbox did not report %s:\n%s", want, text)
		}
	}
	for _, leak := range []string{"INPUT_FAIL", "IN_WRITABLE", "READ_OUTSIDE_OK", "WRITE_OUTSIDE_OK", "ENV_LEAKED", "NET_OK"} {
		if strings.Contains(text, leak) {
			t.Errorf("sandbox reported %s:\n%s", leak, text)
		}
	}
	if v := labeledInt(text, "RLIMIT_V:"); v != 1048576 {
		t.Errorf("address-space limit is %d KiB, want 1048576:\n%s", v, text)
	}
	// bash reports RLIMIT_FSIZE in 1 KiB blocks: 8 MiB is 8192.
	if f := labeledInt(text, "RLIMIT_F:"); f != 8192 {
		t.Errorf("file-size limit is %d blocks, want 8192:\n%s", f, text)
	}
	if _, err := os.Stat(outside); !os.IsNotExist(err) {
		t.Fatal("sandbox wrote to a host path outside /out")
	}
}

func labeledInt(text, label string) int {
	start := strings.Index(text, label)
	if start < 0 {
		return 0
	}
	rest := text[start+len(label):]
	if end := strings.IndexAny(rest, "\r\n "); end >= 0 {
		rest = rest[:end]
	}
	value, _ := strconv.Atoi(rest)
	return value
}
