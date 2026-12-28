// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color/palette"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The desktop's program stands in: it writes down the picture it was given, what
// that is really called and what is in it.
func TestSetWallpaper(t *testing.T) {
	bin, home, runtime := t.TempDir(), t.TempDir(), t.TempDir()
	told := filepath.Join(bin, "told")
	answer := func(script string) {
		body := "#!/bin/sh\n[ $# = 3 ] && [ \"$1 $2\" = 'wallpaper import' ] || exit 9\n" +
			"printf '%s\\n' \"$3\" > '" + told + "'\n/usr/bin/cat -- \"$3\" >> '" + told + "'\n" + script
		if err := os.WriteFile(filepath.Join(bin, "ryogami"), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	t.Setenv("HOME", home)
	t.Setenv("XDG_RUNTIME_DIR", runtime)
	if canSetWallpaper() {
		t.Fatal("offered without the desktop's program")
	}
	answer("")
	if !canSetWallpaper() {
		t.Fatal("not offered")
	}

	keep := func(name, body string) string {
		path := filepath.Join(home, name)
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	picture := func(encode func(io.Writer, image.Image) error) string {
		var out bytes.Buffer
		img := image.NewPaletted(image.Rect(0, 0, 300, 200), palette.Plan9)
		for i := range img.Pix {
			img.Pix[i] = uint8(i * i >> 7)
		}
		if err := encode(&out, img); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	png := picture(png.Encode)
	jpg := picture(func(w io.Writer, m image.Image) error { return jpeg.Encode(w, m, nil) })
	gif := picture(func(w io.Writer, m image.Image) error { return gif.Encode(w, m, nil) })

	wide := png[:16] + "\x00\x00\x40\x00\x00\x00\x20\x00" + png[24:29] // 16384x8192
	sum := binary.BigEndian.AppendUint32(nil, crc32.ChecksumIEEE([]byte(wide[12:])))
	wide += string(sum) + png[33:]

	// as it is called, also with two spaces; what its line cannot carry goes by another name
	type asked struct {
		name string
		asIs bool
	}
	cases := []asked{
		{"sea.jpg", true}, {"a  b.PNG", true}, {"-x.gif", true}, {"really a png.jpg", true},
		{"two\nlines.jpg", false}, {"a --screen DP-1 b.jpg", false}, {"a --workspace b.jpg", false},
		{"$(id) 'q' \"z\".jpeg", false}, {"sea.jpg#", false}, {"no ending #", false},
	}
	// one character at a time, since the desktop takes the name of its copy into an address
	for _, c := range []string{"#", "%", "?", "\"", "{", "}", "|", "<", ">", "^", "\\", "`", "\t", "\x7f"} {
		cases = append(cases, asked{"a" + c + "b.jpg", false})
	}
	for _, c := range []string{" ", "  ", "'", "(", ")", "[", "]", "&", ",", ";", "=", "+",
		"@", "!", "$", "~", "é", "写真", "🙂"} {
		cases = append(cases, asked{"a" + c + "b.jpg", true})
	}
	for _, test := range cases {
		name, asIs := test.name, test.asIs
		picture := jpg
		switch {
		case strings.HasSuffix(name, "PNG") || strings.Contains(name, "really"):
			picture = png
		case strings.HasSuffix(name, "gif"):
			picture = gif
		}
		path := keep(name, picture)
		if err := setWallpaper(context.Background(), path); err != nil {
			t.Fatalf("%q: %v", name, err)
		}
		got, _ := os.ReadFile(told)
		given, body, _ := strings.Cut(string(got), "\n")
		want := filepath.Ext(name)
		if !asIs {
			want = pictureEnding(path) // the name it goes by carries a known safe ending
		}
		if body != picture || (given == path) != asIs || filepath.Ext(given) != want {
			t.Errorf("%q was given as %q with %d bytes", name, given, len(body))
		}
		if strings.Contains(given, "--") {
			t.Errorf("%q reads as an option", given)
		}
		if !addressSafe(filepath.Base(given)) {
			t.Errorf("%q was given as %q, which no address can carry", name, given)
		}
	}
	// the ending of the link: a bad one is answered for by the picture inside
	if got := pictureEnding(keep("a.b#c", png)); got != ".png" {
		t.Errorf("the picture inside answers for a bad ending, got %q", got)
	}
	if got := pictureEnding(keep("sea.JPG", jpg)); got != ".JPG" {
		t.Errorf("an ending that stands is kept as it is, got %q", got)
	}
	if left, _ := filepath.Glob(runtime + "/*/*"); len(left) != 0 {
		t.Errorf("left behind: %q", left)
	}

	good := filepath.Join(home, "sea.jpg")
	for script, want := range map[string]string{
		"echo 'ryogami: daemon not reachable at /x (is `ryogami` running?)' >&2; exit 1":             msgWallpaperOff,
		"echo 'ryogami: wallpaper: write /x/y: no space left on device' >&2; exit 1":                 msgNoSpace,
		"echo 'ryogami: wallpaper: secret /x/y.jpg is not an image the library shows' >&2; exit 1\n": msgWallpaper,
	} {
		answer(script)
		if err := setWallpaper(context.Background(), good); err == nil || err.Message != want {
			t.Errorf("%s: %v, want %q", script, err, want)
		}
	}

	// not asked at all
	answer("")
	os.Remove(told)
	for path, want := range map[string]string{
		filepath.Join(home, "gone.jpg"):         msgSourceGone,
		home:                                    msgWallpaper,
		keep("words.png", "nonsense"):           msgWallpaperBroken,
		keep("cut.jpg", jpg[:len(jpg)*2/3]):     msgWallpaperBroken,
		keep("cut.png", png[:len(png)*2/3]):     msgWallpaperBroken,
		keep("cut too.png", jpg[:len(jpg)*2/3]): msgWallpaperBroken,
		keep("cut too.jpg", png[:len(png)*2/3]): msgWallpaperBroken,
		keep("wide.png", wide):                  msgWallpaperLarge,
		keep("empty.webp", ""):                  msgWallpaperBroken,
		keep("bent.png", strings.Replace(png, "IDAT", "IDAT\x01\x02", 1)): msgWallpaperBroken,
	} {
		if err := setWallpaper(context.Background(), path); err == nil || err.Message != want {
			t.Errorf("%s: %v, want %q", path, err, want)
		}
	}
	if _, err := os.Stat(told); err == nil {
		t.Error("the desktop was asked for something that is no picture")
	}
}

// A whole picture the preview has no memory for is refused as too large. One that is cut, bent
// or small stays damaged, and so does one whose end the tail of the file does not show.
func TestWallpaperHeavyPNG(t *testing.T) {
	if sandboxReady("ffmpeg") != nil {
		t.Skip("no decoder sandbox")
	}
	home, runtime := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	t.Setenv("XDG_RUNTIME_DIR", runtime)

	bent := func(body []byte) []byte { body[60] ^= 0xff; return body } // inside the pixels, so only a checksum tells

	piece := func(kind string, body []byte) []byte {
		chunk := binary.BigEndian.AppendUint32(nil, uint32(len(body)))
		chunk = append(chunk, kind...)
		chunk = append(chunk, body...)
		return binary.BigEndian.AppendUint32(chunk, crc32.ChecksumIEEE(chunk[4:]))
	}
	// rows that stop short of the height the picture names, so no decoder finishes it. rotten
	// breaks the picture inside instead, and leaves every chunk checksum right.
	picture := func(wide, high uint32, rows int, rotten bool) []byte {
		ihdr := make([]byte, 13)
		binary.BigEndian.PutUint32(ihdr, wide)
		binary.BigEndian.PutUint32(ihdr[4:], high)
		ihdr[8], ihdr[9] = 8, 2 // eight bits, three bytes to a pixel
		var idat bytes.Buffer
		sink := zlib.NewWriter(&idat)
		if _, err := sink.Write(make([]byte, rows*int(1+wide*3))); err != nil {
			t.Fatal(err)
		}
		if err := sink.Close(); err != nil {
			t.Fatal(err)
		}
		body := idat.Bytes()
		if rotten {
			body[0] ^= 0xff
		}
		out := append([]byte("\x89PNG\r\n\x1a\n"), piece("IHDR", ihdr)...)
		out = append(out, piece("IDAT", body)...)
		return append(out, piece("IEND", nil)...)
	}
	for _, test := range []struct {
		name string
		body []byte
		want string
	}{
		{"7900x7900", picture(7900, 7900, 120, false), msgWallpaperLarge},
		{"3840x2160 broken inside", picture(3840, 2160, 120, true), msgWallpaperBroken},
		{"300x200", picture(300, 200, 120, false), msgWallpaperBroken},
		{"7900x7900 bent", bent(picture(7900, 7900, 120, false)), msgWallpaperBroken},
		// under 16 megapixels, in a file of more than 64 MiB
		{"3840x2160 of 65 MiB", bytes.Replace(picture(3840, 2160, 120, true), piece("IEND", nil), append(piece("juNk", make([]byte, 65<<20)), piece("IEND", nil)...), 1), msgWallpaperLarge},
		{"7900x7900 past IEND", append(picture(7900, 7900, 120, false), make([]byte, 5000)...), msgWallpaperBroken},
	} {
		path := filepath.Join(home, test.name+".png")
		if err := os.WriteFile(path, test.body, 0o644); err != nil {
			t.Fatal(err)
		}
		if why := noWallpaper(context.Background(), path); why != test.want {
			t.Errorf("%s: %q, want %q", test.name, why, test.want)
		}
	}
}

// The check a wallpaper is given is a read the reader waits for. It renders past a
// head that tiles hold, and the stopped render of a tile is not taken as its answer,
// or a damaged picture would reach the desktop.
func TestWallpaperCheckNeedsNoHead(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
	t.Setenv("RYOFILES_SLOW_MOUNT", dir)
	oldDisks := disks
	t.Cleanup(func() { disks = oldDisks })
	disks = &spindles{slow: func(string) bool { return false }}
	var data bytes.Buffer
	if err := png.Encode(&data, testImage(64, 32)); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(dir, "bent.png")
	bent := strings.Replace(data.String(), "IDAT", "IDAT\x01\x02", 1)
	if err := os.WriteFile(source, []byte(bent), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(holdHead(t, spindleFor(source)))
	tile, leave := context.WithCancel(context.Background())
	left := make(chan struct{})
	go func() {
		thumbnailForContext(tile, source, 0)
		close(left)
	}()
	time.Sleep(100 * time.Millisecond) // the tile now waits for the head
	time.AfterFunc(200*time.Millisecond, leave)
	ctx, stop := context.WithTimeout(context.Background(), 3*time.Second)
	defer stop()
	if why := noWallpaper(ctx, source); why != msgWallpaperBroken {
		t.Errorf("a damaged picture was answered %q", why)
	}
	<-left
}
