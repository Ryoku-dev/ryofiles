// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"
)

// halves is a picture whose left half is red and right half blue.
func halves(width, height int, alpha uint8) *image.NRGBA {
	picture := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			if x < width/2 {
				picture.SetNRGBA(x, y, color.NRGBA{R: 230, A: alpha})
			} else {
				picture.SetNRGBA(x, y, color.NRGBA{B: 230, A: alpha})
			}
		}
	}
	return picture
}

func jpegBytes(t *testing.T, picture image.Image, orientation int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, picture, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	if orientation > 1 {
		return jpegWithOrientation(buf.Bytes(), orientation)
	}
	return buf.Bytes()
}

func pngBytes(t *testing.T, picture image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, picture); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func shrinkFixture(t *testing.T, name string, data []byte) (string, string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
	folder := filepath.Join(dir, "pictures")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(folder, name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return folder, path
}

func listNames(t *testing.T, folder string) string {
	t.Helper()
	entries, err := os.ReadDir(folder)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	return strings.Join(names, "|")
}

func readPicture(t *testing.T, path string) (image.Image, string) {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	picture, format, err := image.Decode(file)
	if err != nil {
		t.Fatal(err)
	}
	return picture, format
}

func near(got color.Color, want color.NRGBA) bool {
	r, g, b, _ := got.RGBA()
	return abs(int(r>>8)-int(want.R)) < 40 && abs(int(g>>8)-int(want.G)) < 40 && abs(int(b>>8)-int(want.B)) < 40
}

func abs(value int) int {
	if value < 0 {
		return -value
	}
	return value
}

// A picture that was taken sideways is turned by its tag, the first one stays
// as it was, and the copy carries nothing but the pixels.
func TestShrinkTurnsAPictureAndKeepsTheFirst(t *testing.T) {
	original := jpegBytes(t, halves(60, 30, 255), 6)
	folder, path := shrinkFixture(t, "photo.jpg", original)
	// its list names somebody and denies the group, which the bits do not show
	rightsSet(t, path, aclXattrAccess, rightsACL(rightsFixed(0x01, 6), rightsEnt(0x02, 4, rightsNamed),
		rightsFixed(0x04, 0), rightsFixed(0x10, 4), rightsFixed(0x20, 0)))
	got, apiErr := shrinkPicture(context.Background(), path, 40, 80)
	if apiErr != nil {
		t.Fatal(apiErr.Message)
	}
	if want := filepath.Join(folder, "photo 40.jpg"); got != want {
		t.Fatalf("made %q, want %q", got, want)
	}
	picture, format := readPicture(t, got)
	if format != "jpeg" || picture.Bounds().Dx() != 20 || picture.Bounds().Dy() != 40 {
		t.Fatalf("got %s %v, want a jpeg of 20 by 40", format, picture.Bounds())
	}
	// turned a quarter clockwise, the red half is at the top
	if !near(picture.At(10, 5), color.NRGBA{R: 230}) || !near(picture.At(10, 35), color.NRGBA{B: 230}) {
		t.Fatal("the picture was not turned by its tag")
	}
	data, _ := os.ReadFile(got)
	if bytes.Contains(data, []byte("Exif")) || bytes.Contains(data, []byte("ICC_PROFILE")) {
		t.Fatal("the copy holds metadata")
	}
	if after, _ := os.ReadFile(path); !bytes.Equal(after, original) {
		t.Fatal("the first picture changed")
	}
	// it has the date and the access of the first, as a copy has
	one, _ := os.Stat(path)
	two, _ := os.Stat(got)
	if !two.ModTime().Equal(one.ModTime()) || two.Mode().Perm()&0o022 != 0 {
		t.Fatalf("the copy has the date %v and mode %v", two.ModTime(), two.Mode())
	}
	rightsSameList(t, path, got, false)
	if names := listNames(t, folder); names != "photo 40.jpg|photo.jpg" {
		t.Fatalf("folder holds %s", names)
	}
}

// Nothing is blown up: a picture that is small enough comes back at its own size.
func TestShrinkNeverEnlarges(t *testing.T) {
	folder, path := shrinkFixture(t, "small.jpeg", jpegBytes(t, halves(30, 20, 255), 1))
	got, apiErr := shrinkPicture(context.Background(), path, 1920, 82)
	if apiErr != nil {
		t.Fatal(apiErr.Message)
	}
	picture, _ := readPicture(t, got)
	if picture.Bounds().Dx() != 30 || picture.Bounds().Dy() != 20 || filepath.Base(got) != "small 1920.jpg" {
		t.Fatalf("got %s at %v", filepath.Base(got), picture.Bounds())
	}
	if names := listNames(t, folder); names != "small 1920.jpg|small.jpeg" {
		t.Fatal(names)
	}
}

// What can be seen through stays a PNG; what cannot is a JPEG.
func TestShrinkKeepsTransparencyInAPNG(t *testing.T) {
	_, path := shrinkFixture(t, "icon.png", pngBytes(t, halves(80, 40, 128)))
	got, apiErr := shrinkPicture(context.Background(), path, 40, 80)
	if apiErr != nil {
		t.Fatal(apiErr.Message)
	}
	picture, format := readPicture(t, got)
	if format != "png" || filepath.Base(got) != "icon 40.png" || picture.Bounds().Dx() != 40 || picture.Bounds().Dy() != 20 {
		t.Fatalf("got %s %s at %v", filepath.Base(got), format, picture.Bounds())
	}
	if _, _, _, alpha := picture.At(5, 5).RGBA(); alpha>>8 < 100 || alpha>>8 > 160 {
		t.Fatalf("the see-through part is gone: alpha %d", alpha>>8)
	}
	_, flat := shrinkFixture(t, "screen.png", pngBytes(t, halves(80, 40, 255)))
	got, apiErr = shrinkPicture(context.Background(), flat, 40, 80)
	if apiErr != nil {
		t.Fatal(apiErr.Message)
	}
	if _, format := readPicture(t, got); format != "jpeg" || filepath.Ext(got) != ".jpg" {
		t.Fatalf("a plain PNG came out as %s", format)
	}
}

// A name that is taken is not touched: the new one takes the next free one.
func TestShrinkNameTaken(t *testing.T) {
	folder, path := shrinkFixture(t, "photo.jpg", jpegBytes(t, halves(60, 30, 255), 1))
	taken := filepath.Join(folder, "photo 40.jpg")
	if err := os.WriteFile(taken, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, apiErr := shrinkPicture(context.Background(), path, 40, 80)
	if apiErr != nil {
		t.Fatal(apiErr.Message)
	}
	if filepath.Base(got) != "photo 40 (1).jpg" {
		t.Fatalf("made %s", filepath.Base(got))
	}
	if data, _ := os.ReadFile(taken); string(data) != "mine" {
		t.Fatal("what was there changed")
	}
}

func pngHeader(t *testing.T, width, height uint32) []byte {
	t.Helper()
	data := pngBytes(t, image.NewNRGBA(image.Rect(0, 0, 1, 1)))
	// the header chunk: 8 signature, 4 length, 4 name, 13 data, 4 check
	binary.BigEndian.PutUint32(data[16:20], width)
	binary.BigEndian.PutUint32(data[20:24], height)
	binary.BigEndian.PutUint32(data[29:33], crc32.ChecksumIEEE(data[12:29]))
	return data
}

// A picture beyond the caps is refused with a sentence, and nothing is made.
func TestShrinkTooLarge(t *testing.T) {
	huge := pngHeader(t, 20000, 20000)
	folder, path := shrinkFixture(t, "wall.png", huge)
	if _, apiErr := shrinkPicture(context.Background(), path, 1920, 82); apiErr == nil || apiErr.Message != msgShrinkLarge {
		t.Fatalf("got %v", apiErr)
	}
	if listNames(t, folder) != "wall.png" {
		t.Fatal("something was made")
	}
	// a file over the cap, whatever it holds
	if err := os.Truncate(path, stillMaxFileBytes+1); err != nil {
		t.Fatal(err)
	}
	if _, apiErr := shrinkPicture(context.Background(), path, 1920, 82); apiErr == nil || apiErr.Message != msgShrinkLarge {
		t.Fatalf("got %v", apiErr)
	}
	if listNames(t, folder) != "wall.png" {
		t.Fatal("something was made")
	}
}

// Stopped, it leaves nothing behind: no half picture, no temporary name.
func TestShrinkCancelLeavesNothing(t *testing.T) {
	folder, path := shrinkFixture(t, "photo.jpg", jpegBytes(t, halves(600, 300, 255), 1))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, apiErr := shrinkPicture(ctx, path, 100, 80); apiErr == nil || apiErr.Code != errCancelled {
		t.Fatalf("got %v", apiErr)
	}
	if listNames(t, folder) != "photo.jpg" {
		t.Fatalf("folder holds %s", listNames(t, folder))
	}
}

// A shortcut is not a picture: it is not followed, and nothing is made.
func TestShrinkRefusesALink(t *testing.T) {
	folder, path := shrinkFixture(t, "photo.jpg", jpegBytes(t, halves(60, 30, 255), 1))
	link := filepath.Join(folder, "link.jpg")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if _, apiErr := shrinkPicture(context.Background(), link, 40, 80); apiErr == nil || apiErr.Message != msgBadSource {
		t.Fatalf("got %v", apiErr)
	}
	if listNames(t, folder) != "link.jpg|photo.jpg" {
		t.Fatalf("folder holds %s", listNames(t, folder))
	}
}

// In a folder nobody may write in, it says so and leaves nothing.
func TestShrinkReadOnlyFolder(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root may write anywhere")
	}
	folder, path := shrinkFixture(t, "photo.jpg", jpegBytes(t, halves(60, 30, 255), 1))
	if err := os.Chmod(folder, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(folder, 0o755) })
	if _, apiErr := shrinkPicture(context.Background(), path, 40, 80); apiErr == nil || apiErr.Message != msgWriteDenied {
		t.Fatalf("got %v", apiErr)
	}
	if listNames(t, folder) != "photo.jpg" {
		t.Fatalf("folder holds %s", listNames(t, folder))
	}
}

func TestShrinkRefusesWhatIsNoPicture(t *testing.T) {
	folder, path := shrinkFixture(t, "notes.txt", []byte("words"))
	for name, want := range map[string]string{"notes.txt": msgShrinkKind, "gone.png": msgSourceGone, "": msgBadPath} {
		target := filepath.Join(folder, name)
		if name == "" {
			target = ""
		}
		if _, apiErr := shrinkPicture(context.Background(), target, 40, 80); apiErr == nil || apiErr.Message != want {
			t.Fatalf("%q: got %v, want %q", name, apiErr, want)
		}
	}
	// a name that says picture over words that are none
	fake := filepath.Join(folder, "fake.png")
	if err := os.WriteFile(fake, []byte("not a picture at all"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, apiErr := shrinkPicture(context.Background(), fake, 40, 80); apiErr == nil || apiErr.Message != msgShrinkKind {
		t.Fatalf("got %v", apiErr)
	}
	_ = path
	if listNames(t, folder) != "fake.png|notes.txt" {
		t.Fatalf("folder holds %s", listNames(t, folder))
	}
}

func TestShrinkRefusesOptionsOutsideTheirLimits(t *testing.T) {
	_, path := shrinkFixture(t, "photo.jpg", jpegBytes(t, halves(60, 30, 255), 1))
	for _, ask := range [][2]int{{15, 80}, {8193, 80}, {0, 80}, {40, 39}, {40, 96}, {40, 0}, {-1, 80}} {
		if _, apiErr := shrinkPicture(context.Background(), path, ask[0], ask[1]); apiErr == nil || apiErr.Code != errBadRequest || apiErr.Message != msgShrinkOptions {
			t.Fatalf("%v: got %v", ask, apiErr)
		}
	}
	for _, ask := range [][2]int{{16, 40}, {8192, 95}} {
		if _, apiErr := shrinkPicture(context.Background(), path, ask[0], ask[1]); apiErr != nil {
			t.Fatalf("%v: %s", ask, apiErr.Message)
		}
	}
}

// A picture of more than a megapixel goes through the sandbox, turned the same way.
func TestShrinkLargePictureThroughTheSandbox(t *testing.T) {
	requireSandbox(t)
	folder, path := shrinkFixture(t, "big.jpg", jpegBytes(t, halves(2400, 1600, 255), 6))
	got, apiErr := shrinkPicture(context.Background(), path, 600, 80)
	if apiErr != nil {
		t.Fatal(apiErr.Message)
	}
	picture, format := readPicture(t, got)
	if format != "jpeg" || picture.Bounds().Dx() != 400 || picture.Bounds().Dy() != 600 {
		t.Fatalf("got %s %v, want a jpeg of 400 by 600", format, picture.Bounds())
	}
	if !near(picture.At(200, 40), color.NRGBA{R: 230}) || !near(picture.At(200, 560), color.NRGBA{B: 230}) {
		t.Fatal("the picture was not turned once")
	}
	data, _ := os.ReadFile(got)
	if bytes.Contains(data, []byte("Exif")) {
		t.Fatal("the copy holds metadata")
	}
	if names := listNames(t, folder); names != "big 600.jpg|big.jpg" {
		t.Fatalf("folder holds %s", names)
	}
	// the sandbox leaves nothing in the cache
	left, _ := filepath.Glob(filepath.Join(os.Getenv("XDG_CACHE_HOME"), "ryofiles", "thumbnails", "normal", ".shrink-*"))
	if len(left) != 0 {
		t.Fatalf("left %v", left)
	}
}

func TestShrinkLargeTransparentPNGThroughTheSandbox(t *testing.T) {
	requireSandbox(t)
	_, path := shrinkFixture(t, "big.png", pngBytes(t, halves(1800, 1200, 100)))
	got, apiErr := shrinkPicture(context.Background(), path, 300, 80)
	if apiErr != nil {
		t.Fatal(apiErr.Message)
	}
	picture, format := readPicture(t, got)
	if format != "png" || picture.Bounds().Dx() != 300 || picture.Bounds().Dy() != 200 {
		t.Fatalf("got %s %v", format, picture.Bounds())
	}
	if _, _, _, alpha := picture.At(10, 10).RGBA(); alpha>>8 < 80 || alpha>>8 > 120 {
		t.Fatalf("alpha %d", alpha>>8)
	}
}

// What the sandbox cannot hand back at that size is said, and nothing is made.
func TestShrinkTooLargeForTheSandbox(t *testing.T) {
	requireSandbox(t)
	folder, path := shrinkFixture(t, "wide.png", pngBytes(t, image.NewNRGBA(image.Rect(0, 0, 4500, 1200))))
	if _, apiErr := shrinkPicture(context.Background(), path, 4400, 80); apiErr == nil || apiErr.Message != msgShrinkLarge {
		t.Fatalf("got %v", apiErr)
	}
	if listNames(t, folder) != "wide.png" {
		t.Fatalf("folder holds %s", listNames(t, folder))
	}
}

// Stopped in the sandbox it still leaves nothing.
// A download that broke off is no picture: not a small copy with half of it grey.
func TestShrinkRefusesAPictureThatWasCutShort(t *testing.T) {
	requireSandbox(t)
	large := jpegBytes(t, halves(2400, 1600, 255), 1)
	for name, data := range map[string][]byte{"large.jpg": large, "small.jpg": jpegBytes(t, halves(900, 900, 255), 1)} {
		folder, path := shrinkFixture(t, name, data[:len(data)*2/3])
		if got, apiErr := shrinkPicture(context.Background(), path, 300, 80); apiErr == nil || apiErr.Message != msgCouldNotRead {
			t.Fatalf("%s cut short: %q %v", name, got, apiErr)
		}
		if names := listNames(t, folder); names != name {
			t.Fatalf("%s cut short left %s", name, names)
		}
	}
	// a film behind the picture is a phone's way, not damage
	_, path := shrinkFixture(t, "moving.jpg", append(slices.Clip(large), bytes.Repeat([]byte("film"), 5000)...))
	if _, apiErr := shrinkPicture(context.Background(), path, 300, 80); apiErr != nil {
		t.Fatal(apiErr)
	}
}

// Pictures may be a link to a folder on another disk.
func TestShrinkInAFolderReachedThroughALink(t *testing.T) {
	folder, _ := shrinkFixture(t, "photo.jpg", jpegBytes(t, halves(60, 30, 255), 1))
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(folder, link); err != nil {
		t.Fatal(err)
	}
	if _, apiErr := shrinkPicture(context.Background(), filepath.Join(link, "photo.jpg"), 40, 80); apiErr != nil {
		t.Fatal(apiErr)
	}
	if names := listNames(t, folder); !strings.Contains(names, "photo 40.jpg") {
		t.Fatal(names)
	}
}

func TestShrinkCancelInTheSandbox(t *testing.T) {
	requireSandbox(t)
	folder, path := shrinkFixture(t, "big.jpg", jpegBytes(t, halves(2400, 1600, 255), 1))
	ctx, cancel := context.WithTimeout(context.Background(), time.Millisecond)
	defer cancel()
	time.Sleep(5 * time.Millisecond)
	if _, apiErr := shrinkPicture(ctx, path, 600, 80); apiErr == nil {
		t.Fatal("stopped, and made one")
	}
	if listNames(t, folder) != "big.jpg" {
		t.Fatalf("folder holds %s", listNames(t, folder))
	}
}

// Through the wire the answer is the path, like copy and compress have it.
func TestShrinkOverTheWire(t *testing.T) {
	folder, path := shrinkFixture(t, "photo.jpg", jpegBytes(t, halves(60, 30, 255), 1))
	line, _ := json.Marshal(map[string]any{"id": 5, "cmd": "shrink", "path": path, "longest": 40, "quality": 70})
	reply, err := HandleLine(string(line))
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		OK     bool   `json:"ok"`
		Result string `json:"result"`
	}
	if err := json.Unmarshal(reply, &got); err != nil || !got.OK || got.Result != filepath.Join(folder, "photo 40.jpg") {
		t.Fatalf("got %s", reply)
	}
	if !cancelableCommand("shrink") || !longCommand("shrink") {
		t.Fatal("a long job that can be stopped must say so")
	}
}
