// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"testing"

	"golang.org/x/sys/unix"
)

func TestSeccompAllowsSleep(t *testing.T) {
	program := seccompFilter()
	for _, syscall := range []int{unix.SYS_NANOSLEEP, unix.SYS_CLOCK_NANOSLEEP} {
		if got := evalFilter(program, uint32(syscall), 0); got != seccompAllow {
			t.Errorf("sleep syscall %d was not allowed: %#x", syscall, got)
		}
	}
}

func TestSandboxAllowsSleep(t *testing.T) {
	if err := sandboxReady("ffmpeg"); err != nil {
		t.Skipf("sandbox not available: %v", err)
	}
	output, err := sandboxProbe(t, t.TempDir(), "x", testSleep, []string{"0.01"})
	if err != nil {
		t.Fatalf("sleep was killed in the sandbox: %v\n%s", err, output)
	}
}
