// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color/palette"
	"image/gif"
	"image/png"
	"math"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func smallerFolder(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(dir, "state"))
	folder := filepath.Join(dir, "files")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	return folder
}

func needMedia(t *testing.T) {
	t.Helper()
	requireSandbox(t)
	if _, err := os.Stat(ffmpegBin); err != nil {
		t.Skip("ffmpeg is not installed")
	}
	if err := sandboxReady("ffprobe"); err != nil {
		t.Skip("ffprobe is not installed")
	}
}

func makeInput(t *testing.T, path string, args ...string) {
	t.Helper()
	args = append([]string{"-nostdin", "-v", "error", "-y"}, args...)
	if out, err := exec.Command(ffmpegBin, append(args, path)...).CombinedOutput(); err != nil {
		t.Skipf("ffmpeg cannot make a test file: %s", out)
	}
}

func noise(width, height int, alpha uint8) *image.NRGBA {
	picture := image.NewNRGBA(image.Rect(0, 0, width, height))
	random := rand.New(rand.NewPCG(1, 2))
	for i := range picture.Pix {
		picture.Pix[i] = uint8(random.Uint32())
		if i%4 == 3 {
			picture.Pix[i] = alpha
		}
	}
	return picture
}

func putFile(t *testing.T, path string, data []byte) string {
	t.Helper()
	if err := os.WriteFile(path, data, 0o640); err != nil {
		t.Fatal(err)
	}
	return path
}

// smaller plans and makes one copy beside the file, and checks what holds for
// every kind: under the limit, the old file as it was, its date, no stage left.
func smaller(t *testing.T, path string, most int64) (string, *JobMaking) {
	t.Helper()
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	old := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	// its list names somebody and denies the group, which the bits do not show
	list := rightsACL(rightsFixed(0x01, 6), rightsEnt(0x02, 4, rightsNamed), rightsFixed(0x04, 0), rightsFixed(0x10, 4), rightsFixed(0x20, 0))
	rightsSet(t, path, aclXattrAccess, list)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	how, ending, why, apiErr := planSmaller(context.Background(), path, most)
	if apiErr != nil || how == nil {
		t.Fatalf("plan: %q %v", why, apiErr)
	}
	to := strings.TrimSuffix(path, filepath.Ext(path)) + " small" + ending
	var told int64
	ctx := withProgress(context.Background(), func(done, total int64) {
		if video, _, _ := filmCodecs(); done < told && video == "libx264" {
			t.Errorf("the count went back from %d to %d", told, done)
		}
		told = done
	})
	landed, apiErr := makeSmallerFile(ctx, JobChange{Do: jobMake, Path: path, To: to, Most: most, How: how})
	if apiErr != nil {
		t.Fatalf("make %+v: %v", how, apiErr)
	}
	info, err := os.Stat(landed)
	if err != nil || landed != to || info.Size() > most || info.Size() == 0 {
		t.Fatalf("landed %s: %v %v, limit %d", landed, info, err, most)
	}
	if !info.ModTime().Equal(old) || info.Mode().Perm() != 0o640 {
		t.Errorf("date or access not kept: %v %v", info.ModTime(), info.Mode())
	}
	if got := rightsGet(t, landed, aclXattrAccess); !bytes.Equal(got, list) {
		t.Errorf("access list not kept: %v", got)
	}
	if after, _ := os.ReadFile(path); !bytes.Equal(before, after) {
		t.Error("the old file changed")
	}
	if names := listNames(t, filepath.Dir(path)); strings.Contains(names, stagePrefix) {
		t.Errorf("a stage was left: %s", names)
	}
	if told <= 0 {
		t.Log("no progress was told")
	}
	t.Logf("%s -> %d of %d bytes, %+v", filepath.Base(path), info.Size(), most, *how)
	return landed, how
}

func sizeOf(t *testing.T, path string) int64 {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Size()
}

func decodedSize(t *testing.T, path string) image.Config {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return config
}

func TestSmallerPictureKeepsItsSizeAndTurnsWithoutPlace(t *testing.T) {
	folder := smallerFolder(t)
	data := jpegBytes(t, noise(600, 400, 255), 6)
	data = jpegWithOrientation(data, 6)
	path := putFile(t, filepath.Join(folder, "photo.jpg"), data)
	most := int64(len(data)) * 2 / 3
	made, _ := smaller(t, path, most)
	// turned, and at its own size since quality was enough
	if config := decodedSize(t, made); config.Width != 400 || config.Height != 600 {
		t.Errorf("size %dx%d", config.Width, config.Height)
	}
	if got := sizeOf(t, made); got < most*8/10 {
		t.Errorf("needlessly small: %d of %d", got, most)
	}
	if out, _ := os.ReadFile(made); bytes.Contains(out, []byte("Exif")) {
		t.Error("the copy has EXIF data")
	}
}

func TestSmallerPictureGoesDownInSize(t *testing.T) {
	folder := smallerFolder(t)
	path := putFile(t, filepath.Join(folder, "photo.png"), pngBytes(t, noise(700, 500, 255)))
	made, _ := smaller(t, path, 60_000)
	if config := decodedSize(t, made); config.Width >= 700 || filepath.Ext(made) != ".jpg" {
		t.Errorf("%s %+v", made, config)
	}
	if got := sizeOf(t, made); got < 45_000 {
		t.Errorf("needlessly small: %d", got)
	}
}

func TestSmallerSeeThroughPictureStaysPNG(t *testing.T) {
	folder := smallerFolder(t)
	path := putFile(t, filepath.Join(folder, "logo.png"), pngBytes(t, noise(400, 300, 128)))
	made, _ := smaller(t, path, 100_000)
	data, _ := os.ReadFile(made)
	picture, err := png.Decode(bytes.NewReader(data))
	if err != nil || opaqueImage(picture) {
		t.Fatalf("lost the see-through parts: %v", err)
	}
}

// Past the in-process caps the picture goes to the sandbox.
func TestSmallerLargePicture(t *testing.T) {
	requireSandbox(t)
	folder := smallerFolder(t)
	path := putFile(t, filepath.Join(folder, "wide.jpg"), jpegBytes(t, noise(1600, 1200, 255), 1))
	smaller(t, path, 200_000)
}

func TestSmallerAVIF(t *testing.T) {
	needMedia(t)
	folder := smallerFolder(t)
	path := filepath.Join(folder, "photo.avif")
	makeInput(t, path, "-f", "lavfi", "-i", "testsrc2=s=1280x720,noise=alls=40:allf=u", "-frames:v", "1", "-c:v", "libaom-av1", "-still-picture", "1", "-cpu-used", "8", "-crf", "20")
	made, how := smaller(t, path, sizeOf(t, path)/3)
	if how.Wide != 1280 || how.High != 720 || filepath.Ext(made) != ".jpg" {
		t.Errorf("%+v %s", how, made)
	}
}

func checkFilm(t *testing.T, made string, seconds float64, wide, high int) {
	t.Helper()
	media, ok := smallerProbe(context.Background(), made)
	if !ok || !media.film {
		t.Fatalf("does not play: %+v", media)
	}
	if math.Abs(media.seconds-seconds) > 0.2 {
		t.Errorf("length %v, want %v", media.seconds, seconds)
	}
	if media.wide != wide || media.high != high {
		t.Errorf("size %dx%d, want %dx%d", media.wide, media.high, wide, high)
	}
}

// On a busy PC ffmpeg told 3.9 seconds and then 3.5 of a film of four.
func TestFilmCountNeverGoesBack(t *testing.T) {
	far := &progress{}
	told := &ffmpegTold{far: far, seconds: 4, from: 400, to: 1000}
	for _, one := range []struct {
		line string
		want int64
	}{{"out_time_us=N/A\n", 0}, {"out_time_us=2000000\n", 700}, {"out_time_us=3900000\n", 985}, {"out_time_us=3500000\n", 985}, {"out_time_us=4100000\n", 1000}} {
		if _, err := told.Write([]byte(one.line)); err != nil || far.done.Load() != one.want {
			t.Errorf("%q: %d %v, want %d", one.line, far.done.Load(), err, one.want)
		}
	}
}

// A phone film: stored lying down, shown upright, with a place in its tags.
func TestSmallerFilm(t *testing.T) {
	needMedia(t)
	folder := smallerFolder(t)
	flat := filepath.Join(folder, "flat.mp4")
	makeInput(t, flat, "-f", "lavfi", "-i", "testsrc2=s=640x360:r=30,noise=alls=30:allf=t", "-f", "lavfi", "-i", "sine",
		"-t", "4", "-c:v", "libx264", "-preset", "ultrafast", "-b:v", "8M", "-c:a", "aac", "-metadata", "location=+52.5+013.4/")
	path := filepath.Join(folder, "phone.mp4")
	makeInput(t, path, "-display_rotation", "90", "-i", flat, "-c", "copy", "-map_metadata", "0")
	os.Remove(flat)
	most := int64(500_000)
	made, _ := smaller(t, path, most)
	checkFilm(t, made, 4, 360, 640)
	if got := sizeOf(t, made); got < most*6/10 {
		t.Errorf("needlessly small: %d of %d", got, most)
	}
	if data, _ := os.ReadFile(made); bytes.Contains(data, []byte("013.4")) {
		t.Error("the copy has the place")
	}
	if how, _, why, _ := planSmaller(context.Background(), path, 40_000); how != nil || why != "too long to fit in 0.04 MB" {
		t.Errorf("hopeless film: %+v %q", how, why)
	}
}

// Fedora's ffmpeg has no libx264.
// a clip of two seconds came out at twice the limit and was made again, and the
// person saw 99% become 50%
func TestSmallerShortFilmIsMadeOnce(t *testing.T) {
	needMedia(t)
	path := filepath.Join(smallerFolder(t), "clip.mp4")
	makeInput(t, path, "-f", "lavfi", "-i", "testsrc2=s=1280x720:r=60,noise=alls=9:allf=t", "-t", "2", "-c:v", "libx264", "-preset", "ultrafast", "-qp", "12")
	smaller(t, path, 5_000_000)
}

func TestSmallerFilmWithoutX264(t *testing.T) {
	needMedia(t)
	if !listEncoders()["libvpx-vp9"] || !listEncoders()["libopus"] {
		t.Skip("ffmpeg has no VP9 or Opus encoder")
	}
	was := listEncoders
	listEncoders = func() map[string]bool { return map[string]bool{"libvpx-vp9": true, "libopus": true} }
	t.Cleanup(func() { listEncoders = was })
	folder := smallerFolder(t)
	path := filepath.Join(folder, "clip.mkv")
	makeInput(t, path, "-f", "lavfi", "-i", "testsrc2=s=320x240:r=30,noise=alls=30:allf=t", "-f", "lavfi", "-i", "sine",
		"-t", "2", "-c:v", "libx264", "-preset", "ultrafast", "-b:v", "4M", "-c:a", "aac")
	made, _ := smaller(t, path, 250_000)
	if filepath.Ext(made) != ".webm" {
		t.Fatal(made)
	}
	checkFilm(t, made, 2, 320, 240)
}

func TestSmallerSound(t *testing.T) {
	needMedia(t)
	folder := smallerFolder(t)
	path := filepath.Join(folder, "talk.wav")
	makeInput(t, path, "-f", "lavfi", "-i", "anoisesrc=d=8:a=0.3", "-ac", "2")
	made, how := smaller(t, path, 100_000)
	media, ok := smallerProbe(context.Background(), made)
	if !ok || !media.sound || math.Abs(media.seconds-8) > 0.2 || filepath.Ext(made) != ".m4a" {
		t.Fatalf("%+v %s", media, made)
	}
	if got := sizeOf(t, made); got < 60_000 || how.Sound >= 192 {
		t.Errorf("%d bytes at %d", got, how.Sound)
	}
	if _, _, why, _ := planSmaller(context.Background(), path, 20_000); why != "too long to fit in 0.02 MB" {
		t.Errorf("hopeless sound: %q", why)
	}
}

// scan is a PDF of one noisy page picture, as a scanner makes it.
func scan(t *testing.T, path string, side int) {
	t.Helper()
	jpg := path + ".jpg"
	putFile(t, jpg, jpegBytes(t, noise(side, side, 255), 1))
	defer os.Remove(jpg)
	out, err := exec.Command(gsBin, "-q", "-dNOPAUSE", "-dBATCH", "-sDEVICE=pdfwrite", "--permit-file-read="+jpg,
		"-dDEVICEWIDTHPOINTS=288", "-dDEVICEHEIGHTPOINTS=288", "-sOutputFile="+path,
		"viewjpeg.ps", "-c", "("+jpg+") viewJPEG showpage").CombinedOutput()
	if err != nil {
		t.Skipf("Ghostscript cannot make a test file: %s", out)
	}
}

func TestSmallerPDF(t *testing.T) {
	if sandboxReady("gs") != nil {
		t.Skip("Ghostscript is not installed")
	}
	folder := smallerFolder(t)
	path := filepath.Join(folder, "scan.pdf")
	scan(t, path, 1600)
	most := sizeOf(t, path) / 3
	made, _ := smaller(t, path, most)
	if data, _ := os.ReadFile(made); !bytes.HasPrefix(data, []byte("%PDF-")) {
		t.Fatal("no PDF")
	}
	how, _, why, _ := planSmaller(context.Background(), path, 20_000)
	if how == nil || why == "" {
		t.Fatalf("a PDF must say it may not fit: %+v %q", how, why)
	}
	to := filepath.Join(folder, "no.pdf")
	_, err := makeSmallerFile(context.Background(), JobChange{Path: path, To: to, Most: 20_000, How: how})
	if err == nil || err.Message != msgSmallerTooBig {
		t.Fatalf("got %v", err)
	}
	if _, statErr := os.Lstat(to); statErr == nil {
		t.Fatal("made one anyway")
	}
	broken := putFile(t, filepath.Join(folder, "cut.pdf"), []byte("%PDF-1.5\n"+strings.Repeat("x", 40_000)))
	if _, _, why, _ := planSmaller(context.Background(), broken, 20_000); why != whyBroken {
		t.Errorf("cut PDF: %q", why)
	}
	was := gsBin
	gsBin = filepath.Join(folder, "no-gs")
	defer func() { gsBin = was }()
	if _, _, why, _ := planSmaller(context.Background(), path, 20_000); why != whyNoGS {
		t.Errorf("without gs: %q", why)
	}
}

func TestSmallerReasons(t *testing.T) {
	folder := smallerFolder(t)
	long := strings.Repeat("words ", 10_000)
	file := func(name, data string) string { return putFile(t, filepath.Join(folder, name), []byte(data)) }
	whole := jpegBytes(t, noise(300, 200, 255), 1)
	wholePNG := pngBytes(t, noise(300, 200, 255))
	var moving bytes.Buffer
	frame := image.NewPaletted(image.Rect(0, 0, 200, 200), palette.Plan9)
	for i := range frame.Pix {
		frame.Pix[i] = uint8(rand.IntN(256))
	}
	if err := gif.EncodeAll(&moving, &gif.GIF{Image: []*image.Paletted{frame, frame}, Delay: []int{5, 5}}); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(folder, "link.jpg")
	if err := os.Symlink(file("real.jpg", string(whole)), link); err != nil {
		t.Fatal(err)
	}
	pipe := filepath.Join(folder, "pipe.mp4")
	if err := syscall.Mkfifo(pipe, 0o600); err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		file("tiny.txt", "a"):                      whySmallEnough,
		file("empty.jpg", ""):                      whyEmpty,
		file("notes.txt", long):                    whyCannot,
		file("things.zip", long):                   whyCannot,
		file("lies.jpg", long):                     whyUnread,
		file("lies.pdf", long):                     whyUnread,
		file("cut.jpg", string(whole[:30_000])):    whyBroken,
		file("cut.png", string(wholePNG[:30_000])): whyBroken,
		file("moving.gif", moving.String()):        whyCannot,
		link:                                       whyShortcut,
		pipe:                                       whyNotPlain,
		folder:                                     whyNotPlain,
	}
	if sandboxReady("ffprobe") == nil && sandboxReady("ffmpeg") == nil {
		cases[file("lies.mp4", long)] = whyBroken
		cases[file("lies.mp3", long)] = whyBroken
		cases[file("lies.avif", long)] = whyCannot
	}
	for path, want := range cases {
		most := int64(20_000)
		done := make(chan struct{})
		go func() {
			defer close(done)
			how, ending, why, err := planSmaller(context.Background(), path, most)
			if how != nil || ending != "" || err != nil || why != want {
				t.Errorf("%s: %+v %q %v, want %q", shownName(path), how, why, err, want)
			}
		}()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Fatalf("%s: no end", path)
		}
	}
	if _, _, _, err := planSmaller(context.Background(), filepath.Join(folder, "gone.jpg"), 1); err == nil || err.Message != msgSourceGone {
		t.Errorf("gone: %v", err)
	}
}

func TestSmallerTakenNameIsAnError(t *testing.T) {
	folder := smallerFolder(t)
	path := putFile(t, filepath.Join(folder, "photo.jpg"), jpegBytes(t, noise(300, 200, 255), 1))
	to := putFile(t, filepath.Join(folder, "taken.jpg"), []byte("mine"))
	change := JobChange{Path: path, To: to, Most: 20_000, How: &JobMaking{What: smallerPicture}}
	if _, err := makeSmallerFile(context.Background(), change); err == nil || err.Code != errExists {
		t.Fatalf("got %v", err)
	}
	if data, _ := os.ReadFile(to); string(data) != "mine" || strings.Contains(listNames(t, folder), "taken (") {
		t.Fatal(listNames(t, folder))
	}
}

func TestSmallerCancelLeavesNothing(t *testing.T) {
	needMedia(t)
	folder := smallerFolder(t)
	path := filepath.Join(folder, "clip.mp4")
	makeInput(t, path, "-f", "lavfi", "-i", "testsrc2=s=1280x720:r=30,noise=alls=30:allf=t", "-t", "3", "-c:v", "libx264", "-preset", "ultrafast")
	how, ending, why, apiErr := planSmaller(context.Background(), path, 600_000)
	if apiErr != nil || how == nil {
		t.Fatal(why, apiErr)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// stopped once the encoder is at work
	ctx = withProgress(ctx, func(done, total int64) { cancel() })
	_, err := makeSmallerFile(ctx, JobChange{Path: path, To: filepath.Join(folder, "small"+ending), Most: 600_000, How: how})
	if err == nil || err.Code != errCancelled {
		line, _ := json.Marshal(err)
		t.Fatalf("got %s", line)
	}
	if names := listNames(t, folder); names != "clip.mp4" {
		t.Fatal(names)
	}
	cache, _ := filepath.Glob(filepath.Join(os.Getenv("XDG_CACHE_HOME"), "*", "*", ".smaller-*"))
	if len(cache) != 0 {
		t.Fatal("left in the cache: ", cache)
	}
}
