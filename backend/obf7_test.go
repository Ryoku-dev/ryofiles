// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSandboxCmdStartsWithEmptyEnvironment(t *testing.T) {
	t.Setenv("RYOFILES_ENV_CANARY", "1")
	dir := t.TempDir()
	source := filepath.Join(dir, "source.png")
	if err := os.WriteFile(source, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out")
	if err := os.Mkdir(out, 0o700); err != nil {
		t.Fatal(err)
	}

	cmd, err := sandboxProcess(context.Background(), ffmpegBin, nil, source, out, maxCachedPNG)
	if err != nil {
		t.Fatal(err)
	}
	defer closeSandboxExtras(cmd)
	if cmd.Env == nil {
		t.Fatal("nil Cmd.Env inherits the backend environment")
	}
	if len(cmd.Env) != 0 {
		t.Fatalf("sandbox environment = %v, want empty", cmd.Env)
	}
	for _, entry := range cmd.Env {
		if strings.HasPrefix(entry, "RYOFILES_ENV_CANARY=") {
			t.Fatal("canary reached the prlimit command")
		}
	}
}
