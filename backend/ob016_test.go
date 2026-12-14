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

const fakeGo = `#!/bin/sh
printf '%s\n' "$PWD" >> "$RYOKU_FAKE_GO_PWD"
printf '%s\n' "$@" >> "$RYOKU_FAKE_GO_ARGS"
`

const fakeQs = `#!/bin/sh
printf '%s\n' "$@" > "$RYOKU_FAKE_QS_ARGS"
`

func TestRunScriptResolvesSymlinkAndBuildsBackend(t *testing.T) {
	app, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	runScript := filepath.Join(app, "run.sh")

	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte(fakeGo), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "qs"), []byte(fakeQs), 0o700); err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	goPwd := filepath.Join(out, "go-pwd")
	goArgs := filepath.Join(out, "go-args")
	qsArgs := filepath.Join(out, "qs-args")
	fakeQsPath := filepath.Join(bin, "qs")

	link := filepath.Join(out, "ryofiles-link.sh")
	if err := os.Symlink(runScript, link); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command("bash", link)
	cmd.Dir = t.TempDir()
	cmd.Env = append(os.Environ(),
		"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
		"RYOKU_FAKE_GO_PWD="+goPwd,
		"RYOKU_FAKE_GO_ARGS="+goArgs,
		"RYOKU_FAKE_QS_ARGS="+qsArgs,
		"RYOKU_QS="+fakeQsPath,
		// The Nix dev shell exports this; the argv check is for the plain build.
		"RYOFILES_LDFLAGS=",
	)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("run.sh failed: %v\n%s", err, output)
	}

	gotQs, err := os.ReadFile(qsArgs)
	if err != nil {
		t.Fatal(err)
	}
	qsLines := strings.Split(strings.TrimSpace(string(gotQs)), "\n")
	if len(qsLines) != 2 || qsLines[0] != "-p" || qsLines[1] != filepath.Join(app, "quickshell") {
		t.Fatalf("qs args = %q, want -p %q", qsLines, filepath.Join(app, "quickshell"))
	}

	gotPwd, err := os.ReadFile(goPwd)
	if err != nil {
		t.Fatal(err)
	}
	// run.sh builds the backend and updater in their own modules, in order.
	wantPwd := filepath.Join(app, "backend") + "\n" + filepath.Join(app, "updater")
	if strings.TrimSpace(string(gotPwd)) != wantPwd {
		t.Fatalf("go working directories = %q, want %q", strings.TrimSpace(string(gotPwd)), wantPwd)
	}

	gotArgs, err := os.ReadFile(goArgs)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(gotArgs)) != "build\n-o\nryofiles-backend\n.\nbuild\n-o\nryofiles-updater\n." {
		t.Fatalf("go args = %q", gotArgs)
	}
}

func TestRunScriptHasNoStaleBackendNote(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "run.sh"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, stale := range []string{"not started yet", "v0.2.0"} {
		if strings.Contains(text, stale) {
			t.Fatalf("run.sh still says %q", stale)
		}
	}
}
