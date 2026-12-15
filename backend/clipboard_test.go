// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"errors"
	"reflect"
	"strings"
	"testing"
)

type fakeClipboardBackend struct {
	avail    bool
	payloads map[string][]byte
	cleared  bool
	offer    desktopOffer
	readErr  error
}

func (f *fakeClipboardBackend) available() bool { return f.avail }

func (f *fakeClipboardBackend) set(payloads map[string][]byte) (bool, error) {
	if !f.avail {
		return false, nil
	}
	f.payloads = payloads
	f.cleared = false
	return true, nil
}

func (f *fakeClipboardBackend) clear() (bool, error) {
	if !f.avail {
		return false, nil
	}
	f.payloads = nil
	f.cleared = true
	return true, nil
}

func (f *fakeClipboardBackend) readOffer() (desktopOffer, bool, error) {
	if !f.avail {
		return desktopOffer{}, false, nil
	}
	if f.readErr != nil {
		return desktopOffer{}, false, f.readErr
	}
	return f.offer, true, nil
}

func useFakeClipboard(t *testing.T, fake *fakeClipboardBackend) {
	t.Helper()
	prev := desktopClipboard
	desktopClipboard = fake
	t.Cleanup(func() { desktopClipboard = prev })
}

func TestBuildClipboardOffer(t *testing.T) {
	payloads, apiErr := buildClipboardOffer("cut", []string{
		"/tmp/alpha beta#1.txt",
		"/tmp/100% 力.txt",
		"/tmp/alpha beta#1.txt",
	})
	if apiErr != nil {
		t.Fatalf("unexpected error: %+v", apiErr)
	}
	wantURI := "file:///tmp/alpha%20beta%231.txt\r\nfile:///tmp/100%25%20%E5%8A%9B.txt\r\n"
	if got := string(payloads[mimeURIList]); got != wantURI {
		t.Errorf("uri-list = %q, want %q", got, wantURI)
	}
	wantGnome := "cut\nfile:///tmp/alpha%20beta%231.txt\nfile:///tmp/100%25%20%E5%8A%9B.txt"
	if got := string(payloads[mimeGnomeCopiedFiles]); got != wantGnome {
		t.Errorf("gnome-copied-files = %q, want %q", got, wantGnome)
	}
	if got := string(payloads[mimeKDECutSelection]); got != "1" {
		t.Errorf("kde-cutselection = %q, want %q", got, "1")
	}
	wantPlain := "/tmp/alpha beta#1.txt\n/tmp/100% 力.txt"
	if got := string(payloads[mimeTextPlainUTF8]); got != wantPlain {
		t.Errorf("text/plain = %q, want %q", got, wantPlain)
	}

	copyPayloads, apiErr := buildClipboardOffer("copy", []string{"/tmp/one"})
	if apiErr != nil {
		t.Fatalf("copy error: %+v", apiErr)
	}
	if got := string(copyPayloads[mimeKDECutSelection]); got != "0" {
		t.Errorf("copy kde-cutselection = %q, want 0", got)
	}
}

func TestBuildClipboardOfferRejectsBadInputs(t *testing.T) {
	for _, tc := range []struct {
		mode  string
		paths []string
	}{
		{"move", []string{"/tmp/a"}},
		{"copy", nil},
		{"copy", []string{""}},
		{"copy", []string{trashLocation}},
		{"copy", []string{"/tmp/bad\x00name"}},
	} {
		if _, err := buildClipboardOffer(tc.mode, tc.paths); err == nil {
			t.Errorf("expected error for (%q, %v)", tc.mode, tc.paths)
		}
	}
	tooMany := make([]string, clipboardMaxPaths+1)
	for i := range tooMany {
		tooMany[i] = "/tmp/x"
	}
	if _, err := buildClipboardOffer("copy", tooMany); err == nil {
		t.Error("expected error for >1024 paths")
	}
}

func TestParseDesktopOfferFormats(t *testing.T) {
	// 1. GNOME copied files (cut)
	res := parseDesktopOffer(desktopOffer{
		mimes: []string{mimeGnomeCopiedFiles, mimeURIList},
		readMIME: func(mime string, _ int) ([]byte, error) {
			if mime == mimeGnomeCopiedFiles {
				return []byte("cut\nfile:///tmp/a%20b.txt\nfile://localhost/tmp/c.txt\x00"), nil
			}
			return nil, errors.New("unexpected mime")
		},
	})
	if !res.Available || !res.HasFiles || res.Mode != "cut" || !reflect.DeepEqual(res.Paths, []string{"/tmp/a b.txt", "/tmp/c.txt"}) {
		t.Fatalf("gnome cut = %+v", res)
	}

	// 2. KDE uri-list + cutselection=1
	res = parseDesktopOffer(desktopOffer{
		mimes: []string{mimeURIList, mimeKDECutSelection},
		readMIME: func(mime string, _ int) ([]byte, error) {
			if mime == mimeURIList {
				return []byte("# comment\r\nfile:///tmp/one/\r\nfile:/tmp/two\r\n"), nil
			}
			if mime == mimeKDECutSelection {
				return []byte("1\n"), nil
			}
			return nil, errors.New("unexpected")
		},
	})
	if !res.HasFiles || res.Mode != "cut" || !reflect.DeepEqual(res.Paths, []string{"/tmp/one", "/tmp/two"}) {
		t.Fatalf("kde cut = %+v", res)
	}

	// 3. Plain uri-list defaults to copy
	res = parseDesktopOffer(desktopOffer{
		mimes: []string{mimeURIList, mimeKDECutSelection},
		readMIME: func(mime string, _ int) ([]byte, error) {
			if mime == mimeURIList {
				return []byte("file:///tmp/one\r\n"), nil
			}
			return []byte("0"), nil
		},
	})
	if !res.HasFiles || res.Mode != "copy" || !reflect.DeepEqual(res.Paths, []string{"/tmp/one"}) {
		t.Fatalf("kde copy = %+v", res)
	}

	// 4. Text-only clipboard returns HasFiles=false, Error=""
	res = parseDesktopOffer(desktopOffer{
		mimes: []string{mimeTextPlainUTF8, "text/html"},
	})
	if !res.Available || res.HasFiles || res.Error != "" {
		t.Fatalf("plain text = %+v", res)
	}
}

func TestParseDesktopOfferRejectsHostilePayloads(t *testing.T) {
	badURIs := []string{
		"file:///",
		"file:relative",
		"file://evil.example/tmp/a",
		"file:////host/share",
		"file:///tmp/a%00b",
		"file:///tmp/a%2Fb",
		"file:///tmp/a#frag",
		"file:///tmp/a?query=1",
		"file:///../etc/passwd",
		"file:///tmp/%2e%2e/etc/passwd",
		"file:///tmp/%ff",
		"file:///tmp/ok\nhttps://example.org/x",
		"file:///tmp/" + strings.Repeat("a", clipboardMaxPathBytes),
	}
	for _, raw := range badURIs {
		res := parseDesktopOffer(desktopOffer{
			mimes: []string{mimeURIList},
			readMIME: func(string, int) ([]byte, error) {
				return []byte(raw), nil
			},
		})
		if res.HasFiles || res.Error == "" {
			t.Errorf("accepted bad uri %q -> %+v", raw, res)
		}
	}

	// Oversized payload
	res := parseDesktopOffer(desktopOffer{
		mimes: []string{mimeURIList},
		readMIME: func(string, int) ([]byte, error) {
			return bytes.Repeat([]byte("a"), clipboardMaxPayloadBytes+1), nil
		},
	})
	if res.HasFiles || res.Error != msgClipboardTooLarge {
		t.Fatalf("oversized = %+v", res)
	}

	// Bad gnome action
	res = parseDesktopOffer(desktopOffer{
		mimes: []string{mimeGnomeCopiedFiles},
		readMIME: func(string, int) ([]byte, error) {
			return []byte("delete\nfile:///tmp/a"), nil
		},
	})
	if res.HasFiles || res.Error != msgClipboardInvalid {
		t.Fatalf("bad gnome action = %+v", res)
	}
}

func TestClipboardCommandsWithFakeBackend(t *testing.T) {
	fake := &fakeClipboardBackend{avail: true}
	useFakeClipboard(t, fake)

	st, err := setClipboardCmd("copy", []string{"/tmp/demo.txt"})
	if err != nil || !st.Available {
		t.Fatalf("setClipboard = %+v, %+v", st, err)
	}
	if string(fake.payloads[mimeURIList]) != "file:///tmp/demo.txt\r\n" {
		t.Fatalf("payloads = %+v", fake.payloads)
	}

	fake.offer = desktopOffer{own: true}
	got, err := getClipboardCmd()
	if err != nil || !got.Available || !got.Own {
		t.Fatalf("getClipboard own = %+v, %+v", got, err)
	}

	st, err = clearClipboardCmd()
	if err != nil || !st.Available || !fake.cleared {
		t.Fatalf("clearClipboard = %+v, %+v, cleared=%v", st, err, fake.cleared)
	}
}
