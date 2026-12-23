// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// sandboxProbe runs a program through the exact sandbox a decoder uses. The
// caller owns dir so it can name paths the probe script needs; the helper owns
// the input file, the writable output mount and the filter fds.
func sandboxProbe(t *testing.T, dir, content, program string, args []string) (string, error) {
	t.Helper()
	secret := filepath.Join(dir, "secret.txt")
	if err := os.WriteFile(secret, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out")
	if err := os.Mkdir(out, 0o700); err != nil {
		t.Fatal(err)
	}
	cmd, err := sandboxProcess(context.Background(), program, args, secret, out, maxCachedPNG)
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Env == nil || len(cmd.Env) != 0 {
		t.Fatalf("probe environment = %v, want explicit empty", cmd.Env)
	}
	defer closeSandboxExtras(cmd)
	output, runErr := cmd.CombinedOutput()
	return string(output), runErr
}

// sandboxCommandOutput captures a decoder's stderr for an integration-test
// failure. Production deliberately discards decoder output because it can
// contain untrusted file data or paths.
func sandboxCommandOutput(t *testing.T, tool string, args []string, source string) (string, error) {
	t.Helper()
	out := t.TempDir()
	cmd, err := sandboxCommand(context.Background(), tool, args, source, out, maxCachedPNG)
	if err != nil {
		return "", err
	}
	// A KILL_PROCESS seccomp action hides si_syscall from strace. Only the
	// failure-only CI rerun opts into TRAP; ordinary tests retain production's
	// kill action. TRAP still blocks the syscall but exposes its number.
	if os.Getenv("RYOFILES_SECCOMP_DIAGNOSTIC") == "1" {
		diagnosticFilter, err := seccompFilterFileWithDefault(seccompTrap)
		if err != nil {
			closeSandboxExtras(cmd)
			return "", err
		}
		cmd.ExtraFiles[0].Close()
		cmd.ExtraFiles[0] = diagnosticFilter
	}
	defer closeSandboxExtras(cmd)
	output, runErr := cmd.CombinedOutput()
	return string(output), runErr
}
