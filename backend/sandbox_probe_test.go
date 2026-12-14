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
	cmd, err := sandboxProcess(context.Background(), program, args, secret, out)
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
