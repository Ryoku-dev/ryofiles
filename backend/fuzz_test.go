// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bufio"
	"bytes"
	"strings"
	"testing"
)

func FuzzReadPNGMetadata(f *testing.F) {
	f.Add([]byte("not a png"))
	f.Add(tinyPNG)
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = readPNGMetadata(data)
	})
}

func FuzzReadLine(f *testing.F) {
	f.Add([]byte("{\"id\":1,\"cmd\":\"ping\"}\n"))
	f.Add([]byte(strings.Repeat("x", 200) + "\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		reader := bufio.NewReader(bytes.NewReader(data))
		for {
			line, err := readLine(reader)
			if err != nil {
				return
			}
			_, _ = parseRequest(line)
		}
	})
}

// Fuzz seeds run in normal go test. The full fuzzer is run separately with
// go test -fuzz=FuzzParseRequest -fuzztime=30s ./...

func FuzzParseRequest(f *testing.F) {
	f.Add(`{"id":1,"cmd":"ping"}`)
	f.Add(`{"id":2,"cmd":"thumbnail","path":"/home/x/a.png","size":128}`)
	f.Add(`{"id":3,"cmd":"stat","paths":["~/x"]}`)
	f.Add(`not json`)
	f.Fuzz(func(t *testing.T, line string) {
		_, _ = parseRequest(line)
	})
}

func FuzzExpandPath(f *testing.F) {
	f.Add("")
	f.Add("~")
	f.Add("~/Pictures")
	f.Add("../../etc/passwd")
	f.Add("/tmp/a\x00b")
	f.Fuzz(func(t *testing.T, path string) {
		_, _ = expandPath(path)
	})
}

func FuzzValidNewName(f *testing.F) {
	f.Add("notes.txt")
	f.Add("..")
	f.Add("../escape")
	f.Add("a/b")
	f.Add(strings.Repeat("x", 300))
	f.Fuzz(func(t *testing.T, name string) {
		_ = validNewName(name)
	})
}

func FuzzFileURI(f *testing.F) {
	f.Add("/home/clem/a b#c.png")
	f.Add("/home/clem/a%b;c.png")
	f.Fuzz(func(t *testing.T, path string) {
		uri := fileURI(path)
		if !strings.HasPrefix(uri, "file://") {
			t.Fatal("uri lost its scheme")
		}
	})
}

func FuzzPNGMetadata(f *testing.F) {
	f.Add("Thumb::URI", "file:///home/clem/photo.png")
	f.Add("Software", "ryofiles 1.0")
	f.Fuzz(func(t *testing.T, key, value string) {
		if strings.ContainsAny(key, "\x00\n\r") || strings.ContainsRune(value, '\x00') {
			t.Skip()
		}
		if len(key) > 128 || len(value) > maxPNGText {
			t.Skip()
		}
		out, err := writePNGMetadata(tinyPNG, map[string]string{key: value})
		if err != nil {
			t.Fatal(err)
		}
		meta, err := readPNGMetadata(out)
		if err != nil || meta[key] != value {
			t.Fatalf("metadata did not round trip: %v %v", meta, err)
		}
	})
}

func FuzzParseClipboardPayloads(f *testing.F) {
	f.Add([]byte("file:///tmp/a%20b.txt\r\n"))
	f.Add([]byte("copy\nfile:///tmp/a.txt\n"))
	f.Add([]byte("cut\nfile://localhost/tmp/a/../b\n"))
	f.Add([]byte("file://host/share\r\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = parseURIListPayload(data)
		_, _, _ = parseGnomeCopiedFilesPayload(data)
		_ = parseKDECutSelection(data)
	})
}
