// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

func TestCreateEntries(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, tc := range []struct {
		cmd, parent, name string
		folder            bool
	}{
		{"createFolder", "~", "notes", true},
		{"createFile", "~/notes", "你好 $HOME #1.txt", false},
		{"createFile", home, ".hidden", false},
		{"createFolder", home, strings.Repeat("a", maxNameBytes), true},
	} {
		req := Request{Cmd: tc.cmd, Path: tc.parent, Name: tc.name}
		result, apiErr := Handle(req)
		want := filepath.Join(strings.Replace(tc.parent, "~", home, 1), tc.name)
		if apiErr != nil || result != want {
			t.Fatalf("create = %v, %v, want %q", result, apiErr, want)
		}
		info, err := os.Lstat(want)
		if err != nil || info.IsDir() != tc.folder || info.Mode().Perm()&0077 != 0 {
			t.Fatalf("created entry = %v, %v", info, err)
		}
		if !tc.folder && (!info.Mode().IsRegular() || info.Size() != 0) {
			t.Fatalf("expected empty regular file, got %v", info)
		}
		if _, e := Handle(req); e == nil || e.Code != errExists {
			t.Fatalf("duplicate: %v", e)
		}
	}
}

func TestCreateRefusesInvalidNamesAndClashes(t *testing.T) {
	parent := t.TempDir()
	original := filepath.Join(parent, "taken")
	writeTestFile(t, original, "keep")
	missing := filepath.Join(t.TempDir(), "missing")
	if err := os.Symlink(missing, filepath.Join(parent, "link")); err != nil {
		t.Fatal(err)
	}
	for _, cmd := range []string{"createFile", "createFolder"} {
		for _, name := range []string{"", " ", ".", "..", "../out", "a/b", "a\\b", "a\x00b", strings.Repeat("é", 128)} {
			if _, e := Handle(Request{Cmd: cmd, Path: parent, Name: name}); e == nil || e.Code != errBadName {
				t.Errorf("%s %q: %v", cmd, name, e)
			}
		}
		for _, name := range []string{"taken", "link"} {
			if _, e := Handle(Request{Cmd: cmd, Path: parent, Name: name}); e == nil || e.Code != errExists {
				t.Errorf("%s %q: %v", cmd, name, e)
			}
		}
	}
	if data, err := os.ReadFile(original); err != nil || string(data) != "keep" {
		t.Fatalf("existing file changed: %q, %v", data, err)
	}
	if _, err := os.Lstat(missing); !os.IsNotExist(err) {
		t.Fatalf("followed a dangling shortcut: %v", err)
	}
}

func TestCreateOnlyOneRequestCanClaimAName(t *testing.T) {
	parent := t.TempDir()
	start := make(chan struct{})
	results := make(chan *APIError, 2)
	for _, cmd := range []string{"createFile", "createFolder"} {
		go func() {
			<-start
			_, e := createEntry(Request{Cmd: cmd, Path: parent, Name: "same"})
			results <- e
		}()
	}
	close(start)
	first, second := <-results, <-results
	if first != nil {
		first, second = second, first
	}
	if first != nil || second == nil || second.Code != errExists {
		t.Fatalf("expected one success and one clash, got %v, %v", first, second)
	}
}

func TestCreateChecksDestination(t *testing.T) {
	parent := t.TempDir()
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(parent, alias); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(parent, "child"), 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(parent, "file")
	writeTestFile(t, file, "keep")
	for _, tc := range []struct{ path, message string }{
		{"", msgBadFolder}, {trashLocation, msgBadFolder}, {"relative", msgBadFolder},
		{parent + "\x00bad", msgBadPath},
		{file, msgBadFolder}, {filepath.Join(parent, "gone"), msgBadFolder},
		{alias, msgShortcutFolder}, {filepath.Join(alias, "child"), msgShortcutFolder},
	} {
		if _, e := createEntry(Request{Cmd: "createFile", Path: tc.path, Name: "new"}); e == nil || e.Message != tc.message {
			t.Errorf("%q: %v", tc.path, e)
		}
	}
	if e := createError(unix.EROFS); e.Message != msgReadOnly {
		t.Fatal(e)
	}
	lockFolder(t, parent)
	for _, cmd := range []string{"createFile", "createFolder"} {
		if _, e := createEntry(Request{Cmd: cmd, Path: parent, Name: "new"}); e == nil || e.Message != msgWriteDenied {
			t.Errorf("locked destination: %v", e)
		}
	}
}
