// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func TestLinkHere(t *testing.T) {
	dir := t.TempDir()
	dest := t.TempDir()
	file := filepath.Join(dir, "note #1")
	alias := filepath.Join(dir, "shortcut")
	if err := os.WriteFile(file, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(file, alias); err != nil {
		t.Fatal(err)
	}
	for _, source := range []string{dir, file, alias} {
		req := Request{Cmd: "link", Path: source, Target: dest}
		got, apiErr := Handle(req)
		want := filepath.Join(dest, filepath.Base(source))
		if apiErr != nil || got != want {
			t.Fatalf("link = %v, %v", got, apiErr)
		}
		if _, apiErr := Handle(req); apiErr == nil || apiErr.Code != errExists {
			t.Fatalf("repeat link = %v", apiErr)
		}
		if target, err := os.Readlink(want); err != nil || target != source {
			t.Fatalf("target = %q, %v", target, err)
		}
	}
}

func TestLinkRefusesUnsafeDestinationsAndSources(t *testing.T) {
	dir := t.TempDir()
	dest := t.TempDir()
	child := filepath.Join(dir, "child")
	alias := filepath.Join(dir, "alias")
	pipe := filepath.Join(dir, "pipe")
	if err := os.Mkdir(child, 0700); err != nil {
		t.Fatal(err)
	}
	hidden := filepath.Join(dest, ".config")
	must(t, os.Mkdir(hidden, 0700))
	must(t, os.Symlink(hidden, alias))
	if err := unix.Mkfifo(pipe, 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ path, target, code string }{
		{"", dest, errBadTarget}, {dir, "", errBadTarget},
		{"/", dest, errBadName}, {dir, alias, errBadTarget},
		{dir, child, errBadTarget}, {pipe, dest, errUnsupported},
		{filepath.Join(dir, "missing"), dest, errBadSource},
	} {
		if _, e := linkEntry(tc.path, tc.target); e == nil || e.Code != tc.code {
			t.Errorf("%+v: got %v", tc, e)
		}
	}
	occupied := filepath.Join(dest, "child")
	if err := os.WriteFile(occupied, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, e := linkEntry(child, dest); e == nil || e.Code != errExists {
		t.Fatalf("clash = %v", e)
	}
	if data, err := os.ReadFile(occupied); err != nil || string(data) != "original" {
		t.Fatalf("destination changed: %q, %v", data, err)
	}
}
