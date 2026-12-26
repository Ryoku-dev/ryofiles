// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"strings"
	"testing"
)

func TestParseClosureAcceptsStoreEntries(t *testing.T) {
	input := "/nix/store/aaa-glibc\n\n/nix/store/bbb-ffmpeg\n"
	paths, err := parseClosure(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) != 2 || paths[0] != "/nix/store/aaa-glibc" || paths[1] != "/nix/store/bbb-ffmpeg" {
		t.Fatalf("paths = %v", paths)
	}
}

func TestParseClosureRefusesAnythingElse(t *testing.T) {
	for _, entry := range []string{
		"/home/user",
		"/",
		"/nix/store",
		"/nix/store/",
		"/nix/store/../../etc",
		"/nix/store/aaa-x/../../../home",
		"/nix/store/aaa-x/lib",
		"/nix/store/.links",
		"nix/store/aaa-x",
		"/nix/store//aaa-x",
	} {
		if _, err := parseClosure(strings.NewReader(entry + "\n")); err == nil {
			t.Errorf("accepted %q", entry)
		}
	}
	if _, err := parseClosure(strings.NewReader("\n")); err == nil {
		t.Error("accepted an empty closure")
	}
}

func TestReadClosureRefusesListOutsideStore(t *testing.T) {
	list := t.TempDir() + "/store-paths"
	writeTestFile(t, list, "/nix/store/aaa-glibc\n")
	if _, err := readClosure(list); err == nil {
		t.Fatal("read a closure list from outside the store")
	}
}

func TestSandboxStoreBindsEmptyWithoutClosure(t *testing.T) {
	if sandboxClosure != "" {
		t.Skip("built with a Nix closure")
	}
	binds, err := sandboxStoreBinds()
	if err != nil || binds != nil {
		t.Fatalf("binds = %v, err = %v; want none", binds, err)
	}
}

func TestDecoderPathOnlyKnowsPinnedDecoders(t *testing.T) {
	if decoderPath("ffmpeg") != ffmpegBin || decoderPath("ffprobe") != ffprobeBin ||
		decoderPath("pdftoppm") != pdftoppmBin || decoderPath("pdftotext") != pdftotextBin {
		t.Fatal("decoder paths are not the pinned binaries")
	}
	for _, tool := range []string{"", "sh", "bash", "/usr/bin/ffmpeg", "../ffmpeg"} {
		if decoderPath(tool) != "" {
			t.Errorf("decoderPath(%q) is not empty", tool)
		}
	}
}
