// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

// How large a file may be to be sent to a known place, looked up on
// 2026-12-26. A MB is a million bytes, so that both ways of counting fit.
// Discord: free accounts, long 10 MB, reported as 20 MB since about August
// 2026, which could not be read at the source, so 10 is used. Email: Gmail and
// Outlook.com take 25 MB, but attachments grow by a third in the mail.
// WhatsApp: a video 64 MB, a file sent as a document 2 GB.
var smallerPlaces = map[string]int64{
	"discord":           10e6,
	"email":             18e6,
	"whatsapp":          64e6,
	"whatsapp-document": 2000e6,
}

const (
	smallerPicture = "picture"
	smallerVideo   = "video"
	smallerSound   = "sound"
	smallerPDF     = "pdf"

	whySmallEnough = "is small enough already"
	whyCannot      = "cannot be made smaller"
	whyNotPlain    = "is not a plain file"
	whyShortcut    = "is a shortcut"
	whyEmpty       = "is empty"
	whyBroken      = "is damaged or not complete"
	whyUnread      = "cannot be read"
	whyHuge        = "is too large to make smaller here"
	whyNoTool      = "needs ffmpeg with an encoder for this"
	whyNoGS        = "needs Ghostscript to make a PDF smaller"

	smallerMinMost   = 16 << 10
	smallerMinVideo  = 100 // kilobits a second, below it a picture is mud
	smallerMinSound  = 48
	smallerMaxSound  = 192
	smallerCPU       = "28800"
	smallerLogRoom   = 1 << 30 // the notes of a first pass, beside the film
	smallerAllDone   = 1000    // progress is told in thousandths
	smallerFirstPass = 400
)

// ── planning ──

// planSmaller looks at one file and says how to make a copy of at most most
// bytes, and the ending of that copy. When there is nothing to make, how is nil
// and why says it. When how is set, why holds what else there is to tell: a
// film's new size, or that a PDF may not fit.
func planSmaller(ctx context.Context, path string, most int64) (how *JobMaking, ending string, why string, err *APIError) {
	clean, pathErr := expandTargetPath(path)
	if pathErr != nil {
		return nil, "", "", pathErr
	}
	file, info, why, err := smallerOpen(clean)
	if file == nil {
		return nil, "", why, err
	}
	defer file.Close()
	switch {
	case info.Size() == 0:
		return nil, "", whyEmpty, nil
	case info.Size() <= most:
		return nil, "", whySmallEnough, nil
	case most < smallerMinMost:
		return nil, "", "cannot be made that small", nil
	}
	ext := strings.ToLower(filepath.Ext(clean))
	switch kind := kindOfName(clean); {
	case stillExt(ext) || ext == ".avif":
		how, ending, why = planPicture(ctx, clean, file, info)
	case ext == ".pdf":
		how, ending, why = planPDF(file, info, most)
	case kind == KindVideo || kind == KindAudio:
		how, ending, why, err = planMedia(ctx, clean, kind, most)
	default:
		why = whyCannot
	}
	if ctx.Err() != nil {
		return nil, "", "", apiError(errCancelled, msgCancelled)
	}
	if how == nil {
		ending = ""
	}
	return how, ending, why, err
}

// smallerOpen opens a plain file, never through a link and never waiting on a
// pipe. Without a file, why or err says what it is instead.
func smallerOpen(path string) (*os.File, os.FileInfo, string, *APIError) {
	file, err := os.OpenFile(path, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	switch {
	case errors.Is(err, unix.ENOENT):
		return nil, nil, "", apiError(errBadSource, msgSourceGone)
	case errors.Is(err, unix.ELOOP):
		return nil, nil, whyShortcut, nil
	case errors.Is(err, unix.ENXIO):
		return nil, nil, whyNotPlain, nil
	case err != nil:
		return nil, nil, whyUnread, nil
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		file.Close()
		return nil, nil, whyNotPlain, nil
	}
	return file, info, "", nil
}

func sizeWords(bytes int64) string {
	if bytes >= 1e9 {
		return strconv.FormatFloat(float64(bytes)/1e9, 'g', 3, 64) + " GB"
	}
	return strconv.FormatFloat(float64(bytes)/1e6, 'g', 3, 64) + " MB"
}

// ── pictures ──

// smallerStill is a picture ready to be encoded, turned the right way.
type smallerStill struct {
	picture image.Image
	through bool // some of it lets the page behind show
}

// planPicture gives the largest size the copy can have. The one that fits the
// limit is found while it is made.
func planPicture(ctx context.Context, path string, file *os.File, info os.FileInfo) (*JobMaking, string, string) {
	still, wide, high, why := smallerLoad(ctx, path, file, info, false)
	if why != "" {
		return nil, "", why
	}
	how := &JobMaking{What: smallerPicture, Wide: wide, High: high}
	if still != nil && still.through {
		return how, ".png", ""
	}
	return how, ".jpg", ""
}

// smallerLoad reads a picture the way shrink does, with its decoders and caps.
// Planning only decodes a picture that may be see-through, which its ending
// hangs on.
func smallerLoad(ctx context.Context, path string, file *os.File, info os.FileInfo, pixels bool) (*smallerStill, int, int, string) {
	if info.Size() > stillMaxFileBytes {
		return nil, 0, 0, whyHuge
	}
	if strings.EqualFold(filepath.Ext(path), ".avif") {
		return smallerLoadAVIF(ctx, path, pixels)
	}
	var signature [12]byte
	n, _ := file.ReadAt(signature[:], 0)
	format, ok := stillFormatMatches(path, signature[:], n, stillUnknown)
	if !ok {
		return nil, 0, 0, whyUnread
	}
	moves, clear := false, format != stillJPEG // may have see-through parts
	switch format {
	case stillPNG:
		moves, clear = pngLook(file, info.Size())
	case stillGIF:
		moves = gifMoves(file, info.Size())
	case stillWebP:
		moves = webpAnimated(file, info.Size())
	}
	if moves {
		return nil, 0, 0, whyCannot
	}
	config, err := stillConfigOf(file, format, ctx)
	if err != nil {
		return nil, 0, 0, whyBroken
	}
	if config.Width < 1 || config.Height < 1 || config.Width > mediaMaxDimension || config.Height > mediaMaxDimension ||
		int64(config.Width)*int64(config.Height) > shrinkMaxPixels {
		return nil, 0, 0, whyHuge
	}
	orientation := 1
	if format == stillJPEG {
		if !jpegWhole(io.NewSectionReader(file, 0, info.Size())) {
			return nil, 0, 0, whyBroken
		}
		orientation = exifOrientation(file, info.Size())
	} else if stillCut(file, format, info.Size()) {
		return nil, 0, 0, whyBroken
	}
	wide, high := fitThumbnail(config.Width, config.Height, viewMaxSize)
	shownWide, shownHigh := wide, high
	if orientation >= 5 {
		shownWide, shownHigh = high, wide
	}
	if !clear && !pixels {
		return nil, shownWide, shownHigh, ""
	}
	var decoded image.Image
	var apiErr *APIError
	if stillConfigInProcess(format, config) {
		decoded, apiErr = shrinkInProcess(ctx, file, format, wide, high)
	} else {
		decoded, apiErr = shrinkInSandbox(ctx, path, format, config, max(wide, high))
	}
	if apiErr != nil {
		return nil, 0, 0, whyBroken
	}
	picture := orientImage(decoded, orientation)
	return &smallerStill{picture, format != stillJPEG && !opaqueImage(picture)}, shownWide, shownHigh, ""
}

// smallerLoadAVIF reads an AVIF through the previews' sandboxed ffmpeg. One
// that moves or has a see-through layer has more than one stream, and ffmpeg
// would drop it, so those are left alone.
func smallerLoadAVIF(ctx context.Context, path string, pixels bool) (*smallerStill, int, int, string) {
	media, ok := smallerProbe(ctx, path)
	if !ok || media.wide < 1 || media.high < 1 {
		return nil, 0, 0, whyCannot
	}
	if media.pictures > 1 || int64(media.wide)*int64(media.high) > shrinkMaxPixels {
		return nil, 0, 0, whyCannot
	}
	wide, high := fitThumbnail(media.wide, media.high, viewMaxSize)
	if !pixels {
		return nil, wide, high, ""
	}
	out, cleanup, apiErr := smallerWorkDir()
	if apiErr != nil {
		return nil, 0, 0, whyCannot
	}
	defer cleanup()
	size := max(wide, high)
	scale := "scale=w='min(" + strconv.Itoa(size) + ",iw)':h='min(" + strconv.Itoa(size) + ",ih)':force_original_aspect_ratio=decrease"
	args := []string{"-nostdin", "-v", "error", "-y", "-i", "/in", "-frames:v", "1", "-vf", scale, "-update", "1", "-f", "image2", "/out/thumb.png"}
	command, err := sandboxCommand(ctx, "ffmpeg", args, path, out, maxViewPNG)
	if err != nil || runSandbox(command) != nil {
		return nil, 0, 0, whyCannot
	}
	data, err := readRendered(filepath.Join(out, "thumb.png"), maxViewPNG)
	if err != nil {
		return nil, 0, 0, whyCannot
	}
	decoded, err := safeDecode(func() (image.Image, error) { return png.Decode(bytes.NewReader(data)) })
	if err != nil {
		return nil, 0, 0, whyCannot
	}
	return &smallerStill{picture: decoded}, wide, high, ""
}

// stillCut is true for a picture whose end is missing: a large one goes to
// ffmpeg, which would fill in the rest and call it done.
func stillCut(file *os.File, format stillFormat, size int64) bool {
	switch format {
	case stillPNG:
		tail := make([]byte, min(size, 4096))
		_, err := file.ReadAt(tail, size-int64(len(tail)))
		return err != nil || !bytes.Contains(tail, []byte("IEND"))
	case stillBMP, stillWebP:
		var head [8]byte
		if _, err := file.ReadAt(head[:], 0); err != nil {
			return true
		}
		at, extra := 2, int64(0)
		if format == stillWebP {
			at, extra = 4, 8
		}
		said := int64(head[at]) | int64(head[at+1])<<8 | int64(head[at+2])<<16 | int64(head[at+3])<<24
		return said+extra > size
	}
	return false
}

// pngLook walks the chunks before the pixels: whether it is animated, which Go
// would read as its first frame, and whether any of it can be see-through.
func pngLook(file *os.File, size int64) (moves, clear bool) {
	var head [8]byte
	var kind [1]byte // the colour type in IHDR: 4 and 6 have alpha
	_, err := file.ReadAt(kind[:], 25)
	clear = err != nil || kind[0] >= 4
	for at := int64(8); at+8 <= size; {
		if _, err := file.ReadAt(head[:], at); err != nil {
			break
		}
		switch string(head[4:]) {
		case "acTL":
			return true, clear
		case "tRNS":
			clear = true
		case "IDAT":
			return false, clear
		}
		at += 12 + int64(binary.BigEndian.Uint32(head[:4]))
	}
	return false, clear
}

// gifMoves walks the blocks of a GIF, without decoding, to a second picture.
func gifMoves(file *os.File, size int64) bool {
	read := func(at int64) int {
		var one [1]byte
		if at >= size {
			return -1
		}
		if _, err := file.ReadAt(one[:], at); err != nil {
			return -1
		}
		return int(one[0])
	}
	table := func(flags int) int64 {
		if flags < 0 || flags&0x80 == 0 {
			return 0
		}
		return 3 << (flags&7 + 1)
	}
	blocks := func(at int64) int64 {
		for length := read(at); length > 0; length = read(at) {
			at += int64(length) + 1
		}
		return at + 1
	}
	frames := 0
	for at := 13 + table(read(10)); ; {
		switch read(at) {
		case 0x21: // an extension
			at = blocks(at + 2)
		case 0x2c: // a picture
			if frames++; frames > 1 {
				return true
			}
			at = blocks(at + 11 + table(read(at+9)))
		default:
			return false
		}
	}
}

// fitPicture finds the largest size and then the best quality that stay at or
// below most. The size is kept while quality can give way, down to 75.
func fitPicture(ctx context.Context, picture image.Image, asPNG bool, most int64) ([]byte, *APIError) {
	if !asPNG && !opaqueImage(picture) {
		flat := image.NewRGBA(picture.Bounds())
		draw.Draw(flat, flat.Bounds(), image.White, image.Point{}, draw.Src)
		draw.Draw(flat, flat.Bounds(), picture, picture.Bounds().Min, draw.Over)
		picture = flat
	}
	var out bytes.Buffer
	encode := func(img image.Image, quality int) bool {
		out.Reset()
		var err error
		if asPNG {
			err = png.Encode(&out, img)
		} else {
			err = jpeg.Encode(&out, img, &jpeg.Options{Quality: quality})
		}
		return err == nil && ctx.Err() == nil
	}
	bounds := picture.Bounds()
	wide, high := bounds.Dx(), bounds.Dy()
	for {
		if waitWhilePaused(ctx) != nil {
			return nil, apiError(errCancelled, msgCancelled)
		}
		now := shrinkScale(picture, wide, high)
		if !encode(now, 90) {
			return nil, smallerStopped(ctx)
		}
		if int64(out.Len()) <= most {
			return out.Bytes(), nil
		}
		if !asPNG {
			if !encode(now, 75) {
				return nil, smallerStopped(ctx)
			}
			if int64(out.Len()) <= most {
				best := bytes.Clone(out.Bytes())
				for low, top := 76, 89; low <= top; {
					middle := (low + top) / 2
					if !encode(now, middle) {
						return nil, smallerStopped(ctx)
					}
					if int64(out.Len()) <= most {
						best, low = bytes.Clone(out.Bytes()), middle+1
					} else {
						top = middle - 1
					}
				}
				return best, nil
			}
		}
		if max(wide, high) <= shrinkLongestMin {
			return nil, apiError(errOperation, msgSmallerTooBig)
		}
		scale := min(0.95, math.Sqrt(float64(most)/float64(out.Len())))
		wide, high = max(1, int(float64(wide)*scale)), max(1, int(float64(high)*scale))
	}
}

func smallerStopped(ctx context.Context) *APIError {
	if ctx.Err() != nil {
		return apiError(errCancelled, msgCancelled)
	}
	return apiError(errOperation, msgSmallerFailed)
}

// ── films and sound ──

type smallerMedia struct {
	seconds            float64
	format             string
	wide, high         int // as shown: turned and with square pixels
	fps                float64
	film, sound        bool
	channels, pictures int
}

// smallerWorkDir is a folder of its own in the cache for one sandbox.
func smallerWorkDir() (string, func(), *APIError) {
	normal, _, apiErr := thumbnailDirs()
	if apiErr != nil {
		return "", nil, apiErr
	}
	// what a killed run left; no run takes this long
	old, _ := filepath.Glob(filepath.Join(normal, ".smaller-*"))
	for _, left := range old {
		if info, err := os.Lstat(left); err == nil && time.Since(info.ModTime()) > 3*24*time.Hour {
			_ = os.RemoveAll(left)
		}
	}
	dir, err := os.MkdirTemp(normal, ".smaller-")
	if err != nil {
		return "", nil, apiError(errCache, msgCacheFailed)
	}
	return dir, func() { os.RemoveAll(dir) }, nil
}

// smallerProbe asks the sandboxed ffprobe what is in a file. A file it cannot
// read, or one that only claims to be a film, gives false.
func smallerProbe(ctx context.Context, source string) (smallerMedia, bool) {
	var media smallerMedia
	if sandboxReady("ffprobe") != nil || !acquireSlot(ctx, sandboxSlots) {
		return media, false
	}
	defer func() { <-sandboxSlots }()
	out, cleanup, apiErr := smallerWorkDir()
	if apiErr != nil {
		return media, false
	}
	defer cleanup()
	ctx, cancel := context.WithTimeout(ctx, thumbnailTimeout)
	defer cancel()
	args := []string{"-v", "error", "-print_format", "json", "-show_entries",
		"format=duration,format_name:stream=codec_type,width,height,avg_frame_rate,sample_aspect_ratio,channels" +
			":stream_disposition=attached_pic:stream_side_data=rotation",
		"-o", "/out/meta.json", "/in"}
	command, err := sandboxCommand(ctx, "ffprobe", args, source, out, maxCachedPNG)
	if err != nil || runSandbox(command) != nil {
		return media, false
	}
	data, err := readRendered(filepath.Join(out, "meta.json"), maxCachedPNG)
	if err != nil {
		return media, false
	}
	var said struct {
		Streams []struct {
			Type        string      `json:"codec_type"`
			Width       probeNumber `json:"width"`
			Height      probeNumber `json:"height"`
			Rate        string      `json:"avg_frame_rate"`
			Aspect      string      `json:"sample_aspect_ratio"`
			Channels    int         `json:"channels"`
			Disposition struct {
				Picture int `json:"attached_pic"`
			} `json:"disposition"`
			Side []struct {
				Rotation float64 `json:"rotation"`
			} `json:"side_data_list"`
		} `json:"streams"`
		Format struct {
			Duration probeNumber `json:"duration"`
			Name     string      `json:"format_name"`
		} `json:"format"`
	}
	if json.Unmarshal(data, &said) != nil {
		return media, false
	}
	media.seconds, media.format = sanitizeDuration(said.Format.Duration.float()), said.Format.Name
	for _, stream := range said.Streams {
		switch {
		case stream.Type == "audio" && !media.sound:
			media.sound, media.channels = true, stream.Channels
		case stream.Type == "video" && stream.Disposition.Picture == 0:
			if media.pictures++; media.film {
				continue
			}
			media.film = true
			wide, high := stream.Width.float(), stream.Height.float()
			if aspect := ratio(stream.Aspect, ":"); aspect > 0.1 && aspect < 10 {
				wide *= aspect
			}
			media.wide, media.high = clampDimensionFloat(wide), clampDimensionFloat(high)
			for _, side := range stream.Side {
				if int(math.Abs(side.Rotation))%180 == 90 {
					media.wide, media.high = media.high, media.wide
				}
			}
			media.fps = ratio(stream.Rate, "/")
		}
	}
	return media, true
}

func ratio(text, between string) float64 {
	top, bottom, _ := strings.Cut(text, between)
	a, _ := strconv.ParseFloat(top, 64)
	b, _ := strconv.ParseFloat(bottom, 64)
	if b == 0 {
		return 0
	}
	return a / b
}

var encodersOnce struct {
	sync.Mutex
	have map[string]bool
}

// listEncoders asks ffmpeg once what it can write: Fedora's has no libx264.
// A var for tests.
var listEncoders = func() map[string]bool {
	encodersOnce.Lock()
	defer encodersOnce.Unlock()
	if encodersOnce.have != nil {
		return encodersOnce.have
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, ffmpegBin, "-hide_banner", "-encoders")
	command.Env = []string{}
	out, err := command.Output()
	if err != nil {
		return nil
	}
	have := map[string]bool{}
	for _, line := range strings.Split(string(out), "\n") {
		if fields := strings.Fields(line); len(fields) > 1 {
			have[fields[1]] = true
		}
	}
	encodersOnce.have = have
	return have
}

// filmCodecs picks what a smaller film is written with, best first.
func filmCodecs() (video, sound, ending string) {
	have := listEncoders()
	for _, one := range [][3]string{
		{"libx264", "aac", ".mp4"}, {"libopenh264", "aac", ".mp4"},
		{"libvpx-vp9", "libopus", ".webm"}, {"libsvtav1", "libopus", ".webm"},
	} {
		if have[one[0]] && have[one[1]] {
			return one[0], one[1], one[2]
		}
	}
	return "", "", ""
}

func planMedia(ctx context.Context, path string, kind Kind, most int64) (*JobMaking, string, string, *APIError) {
	if err := sandboxReady("ffmpeg"); err != nil {
		return nil, "", "", err
	}
	media, ok := smallerProbe(ctx, path)
	switch {
	case !ok:
		return nil, "", whyBroken, nil
	case kind == KindVideo && (!media.film || media.wide < 1 || media.high < 1), kind == KindAudio && !media.sound:
		return nil, "", whyCannot, nil
	case media.seconds <= 0:
		return nil, "", whyBroken, nil
	}
	// a twentieth stays free for the box around the streams
	total := int(float64(most) * 0.95 * 8 / media.seconds / 1000)
	long := "too long to fit in " + sizeWords(most)
	if kind == KindAudio {
		if total < smallerMinSound {
			return nil, "", long, nil
		}
		how := &JobMaking{What: smallerSound, Seconds: media.seconds, Sound: min(total, smallerMaxSound)}
		switch have := listEncoders(); {
		case have["aac"]:
			return how, ".m4a", "", nil
		case have["libopus"]:
			return how, ".opus", "", nil
		}
		return nil, "", whyNoTool, nil
	}
	_, _, ending := filmCodecs()
	if ending == "" {
		return nil, "", whyNoTool, nil
	}
	how := &JobMaking{What: smallerVideo, Seconds: media.seconds}
	if media.sound {
		switch {
		case total >= 1500:
			how.Sound = 128
		case total >= 700:
			how.Sound = 96
		case total >= 300:
			how.Sound = 64
		case total >= 200:
			how.Sound = 48
		default:
			how.Sound = 32
		}
	}
	how.Video = total - how.Sound
	if how.Video < smallerMinVideo {
		return nil, "", long, nil
	}
	how.Wide, how.High = filmSize(media.wide, media.high, how.Video)
	why := ""
	if how.Wide != media.wide/2*2 || how.High != media.high/2*2 {
		why = fmt.Sprintf("%d x %d instead of %d x %d", how.Wide, how.High, media.wide, media.high)
	}
	return how, ending, why, nil
}

// filmSize keeps a film within 1920 by 1080 either way up, and smaller when
// there are few bits for each second. Never larger than it is, always even.
func filmSize(wide, high, kbps int) (int, int) {
	long := 1920.0
	switch {
	case kbps < 180:
		long = 540
	case kbps < 300:
		long = 720
	case kbps < 600:
		long = 960
	case kbps < 2500:
		long = 1280
	}
	scale := min(1, long/float64(max(wide, high)), 1080/float64(min(wide, high)))
	even := func(side int) int { return max(2, int(float64(side)*scale)/2*2) }
	return even(wide), even(high)
}

// ffmpegTold reads ffmpeg's progress lines and moves the count along its part.
// ffmpeg's own time can step back near the end, the count does not.
type ffmpegTold struct {
	far      *progress
	seconds  float64
	from, to int64
	part     float64
	rest     []byte
}

func (t *ffmpegTold) Write(p []byte) (int, error) {
	t.rest = append(t.rest, p...)
	for {
		line, rest, found := bytes.Cut(t.rest, []byte("\n"))
		if !found {
			return len(p), nil
		}
		t.rest = rest
		if value, ok := bytes.CutPrefix(line, []byte("out_time_us=")); ok && t.seconds > 0 {
			if us, err := strconv.ParseInt(string(value), 10, 64); err == nil {
				t.part = min(1, max(t.part, float64(us)/1e6/t.seconds))
				t.far.at(t.from + int64(t.part*float64(t.to-t.from)))
			}
		}
	}
}

// firstWords keeps the start of what a tool complains with.
type firstWords struct{ said []byte }

func (w *firstWords) Write(p []byte) (int, error) {
	if room := 4096 - len(w.said); room > 0 {
		w.said = append(w.said, p[:min(room, len(p))]...)
	}
	return len(p), nil
}

// smallerRun runs one tool in the sandbox, so that it can be paused and stopped.
func smallerRun(ctx context.Context, program string, args []string, source, out string, most int64, told io.Writer) *APIError {
	if waitWhilePaused(ctx) != nil {
		return apiError(errCancelled, msgCancelled)
	}
	limits := sandboxLimits{memory: archiveMemory, cpu: smallerCPU, fileSize: most + most/4 + smallerLogRoom,
		more: []string{"--setenv", "TMPDIR", "/out"}}
	command, err := sandboxWith(ctx, program, args, source, out, limits)
	if err != nil {
		return apiError(errSandbox, msgSandbox)
	}
	words := &firstWords{}
	command.Stdout, command.Stderr, command.WaitDelay = told, words, 5*time.Second
	runErr := runPausable(ctx, command)
	switch {
	case ctx.Err() != nil:
		return apiError(errCancelled, msgCancelled)
	case runErr == nil:
		return nil
	case bytes.Contains(words.said, []byte("No space left")) || spareOn(out) <= 0:
		return apiError(errOperation, msgNoSpace)
	}
	return apiError(errOperation, msgSmallerFailed)
}

// filmThreads is half of the processor and at most 8, more do not fit in the address
// space; a film larger than 1440p takes so much of it that 4 is all there is.
func filmThreads(wide, high int) string {
	if wide*high > 2560*1440 {
		return "4"
	}
	return strconv.Itoa(min(8, max(4, runtime.NumCPU()/2)))
}

// encodeFilm writes a film into out, in two passes where the encoder has them,
// so that the size comes out as asked.
func encodeFilm(ctx context.Context, source, out, name string, how JobMaking, media smallerMedia, most int64, from int64) *APIError {
	video, sound, _ := filmCodecs()
	filter := fmt.Sprintf("scale=%d:%d:flags=lanczos,setsar=1", how.Wide, how.High)
	switch {
	case how.Video < 1500 && media.fps > 31:
		filter = "fps=30," + filter
	case media.fps > 61:
		filter = "fps=60," + filter
	}
	rate, threads := strconv.Itoa(how.Video)+"k", filmThreads(media.wide, media.high)
	common := []string{"-nostdin", "-v", "error", "-y", "-progress", "pipe:1", "-nostats",
		"-threads", threads, "-i", "/in", "-map", "0:V:0", "-sn", "-dn", "-map_metadata", "-1", "-map_chapters", "-1",
		"-vf", filter, "-c:v", video, "-b:v", rate, "-pix_fmt", "yuv420p", "-threads", threads}
	switch video {
	case "libx264":
		common = append(common, "-preset", "medium")
		// a clip of a few seconds gives it no time to even out, and comes out twice the size
		if how.Seconds < 5 {
			common = append(common, "-maxrate", rate, "-bufsize", rate)
		}
	case "libopenh264":
		common = append(common, "-maxrate", rate)
	case "libvpx-vp9":
		common = append(common, "-deadline", "good", "-cpu-used", "4", "-row-mt", "1")
	case "libsvtav1":
		common = append(common, "-preset", "8")
	}
	passes := video == "libx264" || video == "libvpx-vp9"
	far := progressOf(ctx)
	if passes {
		args := append(append([]string{}, common...), "-pass", "1", "-passlogfile", "/out/pass", "-an", "-f", "null", "-")
		told := &ffmpegTold{far: far, seconds: how.Seconds, from: from, to: from + (smallerAllDone-from)*smallerFirstPass/smallerAllDone}
		if err := smallerRun(ctx, ffmpegBin, args, source, out, most, told); err != nil {
			return err
		}
		from = told.to
		common = append(common, "-pass", "2", "-passlogfile", "/out/pass")
	}
	args := common
	if how.Sound > 0 {
		channels := "2"
		if how.Sound <= 48 || media.channels == 1 {
			channels = "1"
		}
		args = append(args, "-map", "0:a:0", "-c:a", sound, "-b:a", strconv.Itoa(how.Sound)+"k", "-ac", channels)
	}
	if strings.HasSuffix(name, ".mp4") {
		args = append(args, "-movflags", "+faststart")
	}
	args = append(args, "/out/"+name)
	return smallerRun(ctx, ffmpegBin, args, source, out, most, &ffmpegTold{far: far, seconds: how.Seconds, from: from, to: smallerAllDone})
}

func encodeSound(ctx context.Context, source, out, name string, how JobMaking, media smallerMedia, most int64) *APIError {
	codec := "aac"
	if strings.HasSuffix(name, ".opus") {
		codec = "libopus"
	}
	channels := "2"
	if how.Sound < 64 || media.channels == 1 {
		channels = "1"
	}
	args := []string{"-nostdin", "-v", "error", "-y", "-progress", "pipe:1", "-nostats", "-i", "/in",
		"-map", "0:a:0", "-vn", "-sn", "-dn", "-map_metadata", "-1", "-map_chapters", "-1",
		"-c:a", codec, "-b:a", strconv.Itoa(how.Sound) + "k", "-ac", channels}
	if codec == "aac" {
		args = append(args, "-movflags", "+faststart")
	}
	told := &ffmpegTold{far: progressOf(ctx), seconds: how.Seconds, to: smallerAllDone}
	return smallerRun(ctx, ffmpegBin, append(args, "/out/"+name), source, out, most, told)
}

// makeMedia encodes, and once more with less when the result came out above the
// limit. A result much shorter than the file means the file is not whole.
func makeMedia(ctx context.Context, source, out, name string, how JobMaking, most int64) *APIError {
	media, ok := smallerProbe(ctx, source)
	if !ok {
		return apiError(errBadSource, msgSmallerBroken)
	}
	for try := range 2 {
		var err *APIError
		if how.What == smallerVideo {
			err = encodeFilm(ctx, source, out, name, how, media, most, int64(try)*smallerAllDone/2)
		} else {
			err = encodeSound(ctx, source, out, name, how, media, most)
		}
		if err != nil {
			return err
		}
		info, statErr := os.Lstat(filepath.Join(out, name))
		if statErr != nil || info.Size() == 0 {
			return apiError(errOperation, msgSmallerFailed)
		}
		if info.Size() <= most {
			// an mp3 only guesses its own length, so it is not held to it
			made, ok := smallerProbe(ctx, filepath.Join(out, name))
			if !ok || media.format != "mp3" && made.seconds < how.Seconds*0.95-1 {
				return apiError(errBadSource, msgSmallerBroken)
			}
			return nil
		}
		less := float64(most) / float64(info.Size()) * 0.95
		if how.What == smallerVideo {
			how.Video = int(float64(how.Video) * less)
		} else {
			how.Sound = int(float64(how.Sound) * less)
		}
		if how.What == smallerVideo && how.Video < smallerMinVideo/2 || how.What == smallerSound && how.Sound < smallerMinSound/2 {
			break
		}
	}
	return apiError(errOperation, msgSmallerTooBig)
}

// ── PDF ──

func planPDF(file *os.File, info os.FileInfo, most int64) (*JobMaking, string, string) {
	var head [5]byte
	if _, err := file.ReadAt(head[:], 0); err != nil || string(head[:]) != "%PDF-" {
		return nil, "", whyUnread
	}
	// gs repairs a cut file and may drop pages without saying so
	tail := make([]byte, min(info.Size(), 4096))
	if _, err := file.ReadAt(tail, info.Size()-int64(len(tail))); err != nil || !bytes.Contains(tail, []byte("%%EOF")) {
		return nil, "", whyBroken
	}
	if bytes.Contains(tail, []byte("/Encrypt")) {
		return nil, "", "is locked"
	}
	if sandboxReady("gs") != nil {
		return nil, "", whyNoGS
	}
	// whether it gets below the limit shows only by doing it, which takes long
	return &JobMaking{What: smallerPDF}, ".pdf", "may not fit in " + sizeWords(most) + ", which shows while it is made"
}

// makePDF lowers the resolution of the pictures in a PDF until it fits.
func makePDF(ctx context.Context, source, out, name string, old, most int64) *APIError {
	if sandboxReady("gs") != nil {
		return apiError(errSandbox, msgSandbox)
	}
	steps := []int{200, 150, 100, 72}
	far := progressOf(ctx)
	for i, dpi := range steps {
		far.at(int64(i) * smallerAllDone / int64(len(steps)))
		r := strconv.Itoa(dpi)
		args := []string{"-q", "-dNOPAUSE", "-dBATCH", "-dSAFER", "-dPDFSTOPONERROR", "-sDEVICE=pdfwrite",
			"-dPDFSETTINGS=/ebook", "-dPassThroughJPEGImages=false",
			"-dDownsampleColorImages=true", "-dColorImageResolution=" + r, "-dColorImageDownsampleThreshold=1.0",
			"-dDownsampleGrayImages=true", "-dGrayImageResolution=" + r, "-dGrayImageDownsampleThreshold=1.0",
			"-dDownsampleMonoImages=true", "-dMonoImageResolution=" + strconv.Itoa(2*dpi),
			"-sOutputFile=/out/" + name, "/in"}
		// stopping at the first error keeps a damaged page from being dropped
		if err := smallerRun(ctx, gsBin, args, source, out, max(old, most), nil); err != nil {
			if err.Code == errCancelled || err.Message == msgNoSpace {
				return err
			}
			return apiError(errBadSource, msgSmallerBroken)
		}
		info, err := os.Lstat(filepath.Join(out, name))
		if err != nil || info.Size() == 0 {
			return apiError(errOperation, msgSmallerFailed)
		}
		if info.Size() <= most && info.Size() < old {
			return nil
		}
	}
	return apiError(errOperation, msgSmallerTooBig)
}

// ── making ──

// makeSmallerFile makes change.To out of change.Path as change.How says, never
// above change.Most and never over something. It counts in thousandths on the
// progress of ctx, waits at its pause gate, and leaves nothing when stopped.
func makeSmallerFile(ctx context.Context, change JobChange) (landed string, err *APIError) {
	if change.How == nil || change.Most <= 0 {
		return "", apiError(errBadRequest, msgInvalidRequest)
	}
	source, err := expandTargetPath(change.Path)
	if err != nil {
		return "", err
	}
	to, err := expandTargetPath(change.To)
	if err != nil {
		return "", err
	}
	file, info, why, err := smallerOpen(source)
	if file == nil {
		if err == nil && why != "" {
			err = apiError(errBadSource, msgBadSource)
		}
		return "", err
	}
	defer file.Close()
	// the folder may be reached through a link, as Pictures on another disk is
	beside, evalErr := filepath.EvalSymlinks(filepath.Dir(to))
	if evalErr != nil {
		return "", apiError(errBadTarget, msgBadFolder)
	}
	root, folder, err := openDestinationFolder(beside)
	if err != nil {
		return "", err
	}
	defer root.Close()
	name := filepath.Base(to)
	if _, statErr := root.Lstat(name); statErr == nil {
		return "", apiError(errExists, msgExists)
	}
	far := progressOf(ctx)
	far.total.Store(smallerAllDone)
	how := *change.How
	ending := strings.ToLower(filepath.Ext(name))

	var from io.Reader
	switch {
	case how.What == smallerPicture && (ending == ".jpg" || ending == ".png"):
		still, _, _, why := smallerLoad(ctx, source, file, info, true)
		if why != "" || ctx.Err() != nil {
			if ctx.Err() == nil {
				return "", apiError(errBadSource, msgSmallerBroken)
			}
			return "", apiError(errCancelled, msgCancelled)
		}
		far.at(smallerAllDone / 3)
		data, err := fitPicture(ctx, still.picture, ending == ".png", change.Most)
		if err != nil {
			return "", err
		}
		from = bytes.NewReader(data)
	case how.What == smallerVideo && (ending == ".mp4" || ending == ".webm"),
		how.What == smallerSound && (ending == ".m4a" || ending == ".opus"),
		how.What == smallerPDF && ending == ".pdf":
		out, cleanup, err := smallerWorkDir()
		if err != nil {
			return "", err
		}
		defer cleanup()
		if spareOn(out) < change.Most {
			return "", apiError(errOperation, msgNoSpace)
		}
		made := "made" + ending
		if how.What == smallerPDF {
			err = makePDF(ctx, source, out, made, info.Size(), change.Most)
		} else {
			err = makeMedia(ctx, source, out, made, how, change.Most)
		}
		if err != nil {
			return "", err
		}
		// never through a link the tool may have left there
		result, openErr := os.OpenFile(filepath.Join(out, made), os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
		if openErr != nil {
			return "", apiError(errOperation, msgSmallerFailed)
		}
		defer result.Close()
		if size, statErr := result.Stat(); statErr != nil || !size.Mode().IsRegular() || size.Size() > change.Most {
			return "", apiError(errOperation, msgSmallerTooBig)
		}
		from = result
	default:
		return "", apiError(errBadRequest, msgInvalidRequest)
	}
	if err := smallerWrite(ctx, root, folder, name, file, info, from); err != nil {
		return "", err
	}
	far.at(smallerAllDone)
	return filepath.Join(folder, name), nil
}

// smallerWrite puts the copy under a hidden name, syncs it and then gives it
// its own, with the old file's date and access.
func smallerWrite(ctx context.Context, root *os.Root, folder, name string, source *os.File, old os.FileInfo, from io.Reader) *APIError {
	allowed, err := rightsBeside(root, source)
	if err != nil {
		return shrinkWriteError(err)
	}
	stage := stagePrefix + rand.Text()
	out, err := root.OpenFile(stage, os.O_WRONLY|os.O_CREATE|os.O_EXCL|unix.O_NOFOLLOW, 0o600)
	if err != nil {
		return shrinkWriteError(err)
	}
	defer root.Remove(stage)
	_, err = io.Copy(out, contextReader{ctx, from})
	if err == nil {
		allowed.give(int(out.Fd()))
		err = out.Sync()
	}
	err = errors.Join(err, out.Close())
	if ctx.Err() != nil {
		return apiError(errCancelled, msgCancelled)
	}
	if err != nil {
		return shrinkWriteError(err)
	}
	_ = root.Chtimes(stage, old.ModTime(), old.ModTime())
	dir, err := openDirNoSymlinks(folder)
	if err != nil {
		return shrinkWriteError(err)
	}
	defer unix.Close(dir)
	err = renameNoReplaceAt(dir, stage, dir, name)
	if errors.Is(err, unix.EEXIST) {
		return apiError(errExists, msgExists)
	}
	if err != nil {
		return shrinkWriteError(err)
	}
	return nil
}
