// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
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
	// a remark behind the name is no part of it, a mark inside the name is
	is("XDG_DOWNLOAD_DIR=\"$HOME/Downloads\" # mine\nXDG_MUSIC_DIR=\"$HOME/A #1\"\t# \"loud\"\nXDG_VIDEOS_DIR=$HOME/Films\r\nXDG_PICTURES_DIR=\"$HOME/Fotos\n",
		map[string]string{"Music": home + "/A #1", "Videos": home + "/Films", "Pictures": home + "/Fotos"})

	// What is no small file is not read: a pipe never ends its answer, and
	// /dev/zero never ends.
	file := filepath.Join(config, "user-dirs.dirs")
	for name, put := range map[string]func() error{
		"a pipe":           func() error { return syscall.Mkfifo(file, 0o600) },
		"a link to a pipe": func() error { return errors.Join(syscall.Mkfifo(file+".pipe", 0o600), os.Symlink(file+".pipe", file)) },
		"a link to a zero": func() error { return os.Symlink("/dev/zero", file) },
		"a folder":         func() error { return os.Mkdir(file, 0o755) },
		"a file far too big": func() error {
			return os.WriteFile(file, []byte("XDG_MUSIC_DIR=\"$HOME/M\"\n"+strings.Repeat("#", 2<<20)), 0o644)
		},
	} {
		if err := errors.Join(os.Remove(file), put()); err != nil {
			t.Fatal(name, err)
		}
		got := make(chan map[string]string, 1)
		go func() { got <- startFolders(home) }()
		select {
		case folders := <-got:
			if !maps.Equal(folders, english) {
				t.Errorf("%s gives %v", name, folders)
			}
		case <-time.After(5 * time.Second):
			t.Fatal(name, "was read")
		}
	}
}
