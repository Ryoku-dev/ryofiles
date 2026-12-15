// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func intPtr(v int) *int { return &v }

func TestSetPermissionsFileAndZeroRestore(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "script.sh")
	if err := os.WriteFile(file, []byte("#!/bin/sh\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Set to 0000 and restore back to 0750: O_PATH pinning works even without read bits.
	res, apiErr := setPermissionsEntry(file, intPtr(0))
	if apiErr != nil {
		t.Fatalf("chmod 0000 failed: %+v", apiErr)
	}
	if res.Mode != 0 || res.Permissions != "----------" {
		t.Fatalf("chmod 0000 = %+v", res)
	}

	res, apiErr = setPermissionsEntry(file, intPtr(0o750))
	if apiErr != nil {
		t.Fatalf("chmod 0750 failed: %+v", apiErr)
	}
	if res.Mode != 0o750 || res.Permissions != "-rwxr-x---" {
		t.Fatalf("chmod 0750 = %+v", res)
	}
}

func TestSetPermissionsDirectoryPreservesSpecialBits(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "shared")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(sub, os.ModeSticky|0o755); err != nil {
		t.Fatal(err)
	}

	res, apiErr := setPermissionsEntry(sub, intPtr(0o700))
	if apiErr != nil {
		t.Fatalf("chmod dir failed: %+v", apiErr)
	}
	if res.Mode != 0o700 {
		t.Fatalf("dir mode = %#o, want 0700", res.Mode)
	}
	info, err := os.Lstat(sub)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&os.ModeSticky == 0 {
		t.Fatalf("sticky bit was stripped: %v", info.Mode())
	}
}

func TestSetPermissionsRejectsSymlinksAndSpecialFiles(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target.txt")
	if err := os.WriteFile(target, []byte("hi"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "shortcut")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}

	_, apiErr := setPermissionsEntry(link, intPtr(0o644))
	if apiErr == nil || apiErr.Message != msgPermSymlink {
		t.Fatalf("symlink error = %+v, want %q", apiErr, msgPermSymlink)
	}
	info, err := os.Lstat(target)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("symlink target mode changed to %#o", info.Mode().Perm())
	}

	fifo := filepath.Join(dir, "pipe")
	if err := unix.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	_, apiErr = setPermissionsEntry(fifo, intPtr(0o644))
	if apiErr == nil || apiErr.Code != errUnsupported || apiErr.Message != msgPermUnsupported {
		t.Fatalf("fifo error = %+v", apiErr)
	}
}

func TestSetPermissionsRejectsBadInputs(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(file, []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}

	for _, bad := range []*int{nil, intPtr(-1), intPtr(0o1000), intPtr(0o4755)} {
		if _, err := setPermissionsEntry(file, bad); err == nil || err.Message != msgInvalidPerm {
			t.Errorf("perm %v: err = %+v, want %q", bad, err, msgInvalidPerm)
		}
	}
	for _, path := range []string{"", "/", trashLocation, "a\x00b"} {
		if _, err := setPermissionsEntry(path, intPtr(0o644)); err == nil || err.Message != msgBadPath {
			t.Errorf("path %q: err = %+v, want %q", path, err, msgBadPath)
		}
	}
	if _, err := setPermissionsEntry(filepath.Join(dir, "missing"), intPtr(0o644)); err == nil || err.Message != msgSourceGone {
		t.Errorf("missing err = %+v, want %q", err, msgSourceGone)
	}
}

func TestSetPermissionsHandleLineZeroMode(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "zero.txt")
	if err := os.WriteFile(file, []byte("z"), 0o644); err != nil {
		t.Fatal(err)
	}
	line := fmt.Sprintf(`{"id":9,"cmd":"setPermissions","path":%q,"perm":0}`, file)
	raw, err := HandleLine(line)
	if err != nil {
		t.Fatal(err)
	}
	var resp struct {
		ID     int               `json:"id"`
		OK     bool              `json:"ok"`
		Result PermissionsResult `json:"result"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.OK || resp.ID != 9 || resp.Result.Mode != 0 {
		t.Fatalf("resp = %+v", resp)
	}
}
