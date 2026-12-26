// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"maps"
	"os"
	"path/filepath"
	"testing"
)

func startPathMust(t *testing.T) string {
	t.Helper()
	path, apiErr := startPath()
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	return path
}

func TestStartPathOpensHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	config := filepath.Join(home, ".config")
	t.Setenv("XDG_CONFIG_HOME", config)
	if err := os.MkdirAll(filepath.Join(home, "Documents"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(config, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(config, "user-dirs.dirs"),
		[]byte("XDG_DOCUMENTS_DIR=\"$HOME/Documents\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if got := startPathMust(t); got != home {
		t.Fatalf("startPath() = %q, want home %q", got, home)
	}
}

func TestStartPathRejectsMissingHome(t *testing.T) {
	t.Setenv("HOME", "")
	if _, apiErr := startPath(); apiErr == nil || apiErr.Code != errNoHome {
		t.Fatalf("startPath() error = %v, want %s", apiErr, errNoHome)
	}
}

// The window's own places have the names this person's system gave them (issue 1304).
func TestStartPathNamesTheFolders(t *testing.T) {
	real := t.TempDir()
	home := filepath.Join(t.TempDir(), "me") // a home that is a link keeps the name it is told by
	if err := os.Symlink(real, home); err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(home, ".config")
	if err := os.MkdirAll(config, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	english := map[string]string{}
	for _, name := range []string{"Desktop", "Documents", "Downloads", "Music", "Pictures", "Videos"} {
		english[name] = filepath.Join(home, name)
	}
	is := func(dirs string, other map[string]string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(config, "user-dirs.dirs"), []byte(dirs), 0o644); err != nil {
			t.Fatal(err)
		}
		want := maps.Clone(english)
		maps.Copy(want, other)
		if got := startFolders(home); !maps.Equal(got, want) {
			t.Errorf("%q gives %v, want %v", dirs, got, want)
		}
	}
	if got := startFolders(home); !maps.Equal(got, english) {
		t.Errorf("with no file: %v", got)
	}
	is("XDG_DOWNLOAD_DIR=\"$HOME/Downloads\"\n", nil)
	is("# made by xdg-user-dirs-update\nXDG_DOWNLOAD_DIR=\"$HOME/Descargas\"\nXDG_MUSIC_DIR=\"$HOME/Música\"\nXDG_PICTURES_DIR=\"/mnt/big/Fotos\"\n",
		map[string]string{"Downloads": home + "/Descargas", "Music": home + "/Música", "Pictures": "/mnt/big/Fotos"})
	// home itself is how the file says that there is none
	is("XDG_VIDEOS_DIR=\"$HOME/\"\nXDG_DOCUMENTS_DIR=\"$HOME\"\nXDG_DESKTOP_DIR=\"somewhere\"\n", nil)
}
