// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/sys/unix"
)

const (
	// the rows of a listing that reach the window; the totals count them all
	archiveMaxRows = 5000
	// what an archive may never take from a disk, or a fiftieth of a small one
	archiveSpare = 256 << 20
	stagePrefix  = ".ryofiles-"
)

// ArchiveEntry is one item in an archive. Name is its whole path in there.
type ArchiveEntry struct {
	Name string `json:"name"`
	Kind Kind   `json:"kind"`
	Size int64  `json:"size"`
}

// ArchiveResult is the reply to listArchive.
type ArchiveResult struct {
	Path    string         `json:"path"`
	Entries []ArchiveEntry `json:"entries"`
	Files   int            `json:"files"`
	Size    int64          `json:"size"`
	Partial bool           `json:"partial"`
}

// ── reading: libarchive's own tools, always in the sandbox ──

var (
	errArchivePassword = errors.New("password")
	errArchiveSpace    = errors.New("space")
)

// unpackLog keeps the first words a tool complains with, and stops it when it
// asks for a password nobody gave, or asks again.
type unpackLog struct {
	said           []byte
	oldNames       bool
	asked, answers int
	stop           context.CancelCauseFunc
}

// oldName is bsdtar on a name that is not UTF-8. It unpacks the file all the
// same, and only its answer at the end counts it as an error. Up to 3.7 both end
// with a full stop.
var (
	oldName    = regexp.MustCompile(`bsdtar: \w+ can't be converted from UTF-8 to current locale\.?\n`)
	oldNameEnd = regexp.MustCompile(`^bsdtar: Error exit delayed from previous errors\.?\n$`)
)

func (l *unpackLog) Write(p []byte) (int, error) {
	l.asked += bytes.Count(p, []byte("Enter passphrase:"))
	if l.asked > l.answers {
		l.stop(errArchivePassword)
	}
	if len(l.said) < 8192 {
		l.said = append(l.said, p...)
		if oldName.Match(l.said) {
			l.oldNames = true
			l.said = oldName.ReplaceAll(l.said, nil)
		}
		l.said = l.said[:min(8192, len(l.said))]
	}
	return len(p), nil
}

// spareOn says how much a disk has left beyond what an archive must not take.
// A var so a test can play a disk that is nearly full.
var spareOn = func(dir string) int64 {
	var disk unix.Statfs_t
	if unix.Statfs(dir, &disk) != nil {
		return 0
	}
	size := int64(disk.Bsize)
	return int64(disk.Bavail)*size - min(archiveSpare, int64(disk.Blocks)*size/50)
}

// unpack runs one of the pinned tools on an archive. The archive is also its
// standard input, one open file on both sides, so its place there says how far
// the tool is. With a password that place is taken, and nothing is said.
func unpack(ctx context.Context, tool string, args []string, source, outDir, password string, stdout io.Writer) *APIError {
	if err := sandboxReady(tool); err != nil {
		return err
	}
	file, info, err := openSource(source)
	if err != nil {
		return apiError(errBadSource, msgBadSource)
	}
	defer file.Close()

	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	limits := sandboxLimits{memory: archiveMemory, cpu: archiveCPU, fileSize: 1 << 20, calls: unpackSyscalls()}
	if outDir != "" {
		limits.fileSize = spareOn(outDir)
		if limits.fileSize <= 0 {
			return apiError(errOperation, msgNoSpace)
		}
	}
	command, err := sandboxWith(ctx, decoderPath(tool), args, source, outDir, limits)
	if err != nil {
		return apiError(errSandbox, msgSandbox)
	}
	log := &unpackLog{stop: stop}
	command.Stdin, command.Stdout, command.Stderr = file, stdout, log
	if password != "" {
		log.answers = 1
		command.Stdin = strings.NewReader(password + "\n")
	}

	watched := make(chan struct{})
	go func() {
		defer close(watched)
		if outDir == "" {
			return
		}
		far := progressOf(ctx)
		far.total.Store(info.Size())
		tick := time.NewTicker(progressPause)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
			if spareOn(outDir) <= 0 {
				stop(errArchiveSpace)
				return
			}
			if place, err := file.Seek(0, io.SeekCurrent); err == nil && password == "" && place > far.done.Load() {
				far.at(place)
			}
		}
	}()
	runErr := runPausable(ctx, command)
	cause := context.Cause(ctx)
	stop(nil)
	<-watched

	said := string(log.said)
	var exit *exec.ExitError
	switch {
	case errors.Is(cause, errArchivePassword) && password == "":
		return apiError(errPassword, msgPassword)
	case errors.Is(cause, errArchivePassword):
		return apiError(errPassword, msgWrongPassword)
	case errors.Is(cause, errArchiveSpace):
		return apiError(errOperation, msgNoSpace)
	case cause != nil:
		return apiError(errCancelled, msgCancelled)
	case runErr == nil, log.oldNames && oldNameEnd.MatchString(said):
		return nil
	case strings.Contains(strings.ToLower(said), "encrypt"):
		return apiError(errUnsupported, msgArchiveLocked)
	case strings.Contains(said, "Unrecognized archive format"):
		return apiError(errUnsupported, msgArchiveUnknown)
	case strings.Contains(said, "No space left"), strings.Contains(said, "File too large"):
		return apiError(errOperation, msgNoSpace)
	case outDir == "":
	// stopped at the size a file may have here, the room that is left
	case errors.As(runErr, &exit) && exit.ExitCode() == 128+int(unix.SIGXFSZ), spareOn(outDir) <= 0:
		return apiError(errOperation, msgNoSpace)
	}
	return apiError(errOperation, msgArchiveBroken)
}

// squeezed is a single file that was made smaller, not an archive of files.
var squeezed = map[string]bool{".gz": true, ".xz": true, ".zst": true, ".bz2": true, ".lz4": true, ".lzma": true}

func noArchive(source string, apiErr *APIError) bool {
	return apiErr != nil && apiErr.Message == msgArchiveUnknown && squeezed[strings.ToLower(filepath.Ext(source))]
}

// maybeSingle says that a name like notes.txt.gz promises one squeezed file.
// bsdtar takes a list of words for a list of files and a row of zeros for an
// empty archive, so for such a name an archive in which nothing has a size, or
// that is damaged, is taken as the one file. bsdcat still tells real damage.
func maybeSingle(source string) bool {
	ext := filepath.Ext(source)
	return squeezed[strings.ToLower(ext)] && !strings.EqualFold(filepath.Ext(strings.TrimSuffix(source, ext)), ".tar")
}

// archiveStem is the name of an archive without the ends that make it one.
func archiveStem(name string) string {
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	if squeezed[strings.ToLower(ext)] && strings.EqualFold(filepath.Ext(stem), ".tar") {
		stem = stem[:len(stem)-len(".tar")]
	}
	if stem == "" {
		return name
	}
	return stem
}

// One line of bsdtar -tv --numeric-owner: mode, links, owner, group, size, three
// words of a date, and the name as the rest.
var archiveLine = regexp.MustCompile(`^(\S)\S+ +\d+ +\d+ +\d+ +(\S+) +\w+ +\d+ +\S+ (.+)$`)

func listArchive(ctx context.Context, path string) (ArchiveResult, *APIError) {
	source, pathErr := archiveSource(path)
	if pathErr != nil {
		return ArchiveResult{}, pathErr
	}
	result := ArchiveResult{Path: path, Entries: []ArchiveEntry{}}
	reader, writer := io.Pipe()
	read := make(chan struct{})
	go func() {
		defer close(read)
		lines := bufio.NewReader(reader)
		for {
			line, err := lines.ReadString('\n')
			if err != nil {
				_, _ = io.Copy(io.Discard, reader)
				return
			}
			entry, ok := archiveEntry(strings.TrimSuffix(line, "\n"))
			if !ok {
				continue
			}
			if entry.Kind != KindDir {
				result.Files++
				result.Size += entry.Size
			}
			if len(result.Entries) < archiveMaxRows {
				result.Entries = append(result.Entries, entry)
			} else {
				result.Partial = true
			}
		}
	}()
	apiErr := unpack(ctx, "bsdtar", []string{"-t", "-v", "--numeric-owner", "-f", "-"}, source, "", "", writer)
	writer.Close()
	<-read
	broken := apiErr != nil && apiErr.Message == msgArchiveBroken
	if noArchive(source, apiErr) || maybeSingle(source) && (broken || apiErr == nil && result.Size == 0) {
		name := archiveStem(filepath.Base(path))
		return ArchiveResult{Path: path, Files: 1, Size: -1, Entries: []ArchiveEntry{{Name: name, Kind: kindOfName(name), Size: -1}}}, nil
	}
	return result, apiErr
}

// archiveSource follows a link to the archive it names.
func archiveSource(path string) (string, *APIError) {
	clean, pathErr := expandPath(path)
	if pathErr != nil {
		return "", pathErr
	}
	source, err := filepath.EvalSymlinks(clean)
	if err != nil {
		return "", classifyOpError(err)
	}
	return source, nil
}

func archiveEntry(line string) (ArchiveEntry, bool) {
	parts := archiveLine.FindStringSubmatch(line)
	if parts == nil {
		return ArchiveEntry{}, false
	}
	name := parts[3]
	entry := ArchiveEntry{}
	switch parts[1] {
	case "l":
		name, _, _ = strings.Cut(name, " -> ")
	case "h":
		name, _, _ = strings.Cut(name, " link to ")
	}
	name = strings.TrimPrefix(path.Clean("/"+plainName(name)), "/")
	if name == "" {
		return ArchiveEntry{}, false
	}
	entry.Name, entry.Kind = name, kindOfName(name)
	if parts[1] == "d" {
		entry.Kind = KindDir
	}
	if size, err := strconv.ParseInt(parts[2], 10, 64); err == nil && size > 0 && parts[1] != "d" {
		entry.Size = size
	}
	return entry, true
}

// plainName takes back what bsdtar does to a sign that cannot be printed.
func plainName(name string) string {
	if !strings.Contains(name, `\`) {
		return name
	}
	out := make([]byte, 0, len(name))
	for i := 0; i < len(name); i++ {
		if name[i] != '\\' || i+1 == len(name) {
			out = append(out, name[i])
			continue
		}
		i++
		if at := strings.IndexByte(`abfnrtv\`, name[i]); at >= 0 {
			out = append(out, "\a\b\f\n\r\t\v\\"[at])
		} else if value, err := strconv.ParseUint(name[i:min(i+3, len(name))], 8, 8); err == nil {
			out = append(out, byte(value))
			i += 2
		}
	}
	return string(out)
}

var patternSigns = strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`, `^`, `\^`, `$`, `\$`)

// extractArchive unpacks beside everything else in a folder of its own, and
// only a whole result gets a name. An archive with one thing at its top gives
// that thing, any other a folder named after it. only takes out one entry.
func extractArchive(ctx context.Context, archive, target, only, password string) (string, *APIError) {
	source, pathErr := archiveSource(archive)
	if pathErr != nil {
		return "", pathErr
	}
	if only != "" && (!filepath.IsLocal(only) || strings.ContainsRune(only, 0)) || strings.ContainsAny(password, "\n\x00") {
		return "", apiError(errBadName, msgBadName)
	}
	root, folder, apiErr := openDestinationFolder(target)
	if apiErr != nil {
		return "", apiErr
	}
	defer root.Close()
	stage := stagePrefix + rand.Text()
	if err := root.Mkdir(stage, 0o700); err != nil {
		return "", classifyOpError(err)
	}
	defer dropStage(root, stage)
	out := filepath.Join(folder, stage)

	from := "-"
	if password != "" {
		from = "/in"
	}
	args := []string{"-x", "-f", from, "-C", "/out", "--numeric-owner", "--no-same-owner", "--no-same-permissions", "--no-acls", "--no-xattrs", "--no-fflags"}
	if only != "" {
		args = append(args, "--", patternSigns.Replace(only))
	}
	stem := archiveStem(filepath.Base(archive))
	single := false
	if maybeSingle(source) {
		list, listErr := listArchive(ctx, source)
		single = listErr == nil && list.Size < 0
	}
	if !single {
		apiErr = unpack(ctx, "bsdtar", args, source, out, password, nil)
		single = noArchive(source, apiErr)
	}
	if single {
		file, err := root.OpenFile(filepath.Join(stage, stem), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
		if err != nil {
			return "", classifyOpError(err)
		}
		apiErr = unpack(ctx, "bsdcat", []string{"/in"}, source, out, "", file)
		file.Close()
		only = ""
	}
	if apiErr != nil {
		return "", apiErr
	}
	if only != "" {
		name, err := land(filepath.Join(out, filepath.Dir(only)), filepath.Base(only), root, folder, filepath.Base(only))
		return filepath.Join(folder, name), classifyLanding(err)
	}

	inside, err := os.ReadDir(out)
	if err != nil || len(inside) == 0 {
		return "", apiError(errUnsupported, msgArchiveEmpty)
	}
	var name string
	if first := inside[0].Name(); len(inside) == 1 {
		name, err = land(out, first, root, folder, first)
	} else {
		_ = root.Chmod(stage, 0o755)
		name, err = land(folder, stage, root, folder, stem)
	}
	return filepath.Join(folder, name), classifyLanding(err)
}

// ── one file of an archive, to look at ──

// looks is where this backend keeps them, until the window closes. The folder
// stays locked while the backend runs, so the next one can tell what a killed
// one left behind.
var looks struct {
	sync.Mutex
	folder *os.File
}

func looksHome() (string, *APIError) {
	cache, apiErr := thumbnailCacheDir()
	return filepath.Join(filepath.Dir(cache), "looks"), apiErr
}

// lockLooks opens a folder of looks, or gives nothing while another backend has it.
func lockLooks(path string) *os.File {
	folder, err := os.OpenFile(path, os.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW, 0)
	if err != nil {
		return nil
	}
	if unix.Flock(int(folder.Fd()), unix.LOCK_EX|unix.LOCK_NB) != nil {
		_ = folder.Close()
		return nil
	}
	return folder
}

func clearOldLooks() {
	all, apiErr := looksHome()
	if apiErr != nil {
		return
	}
	old, _ := os.ReadDir(all)
	for _, one := range old {
		if left := lockLooks(filepath.Join(all, one.Name())); left != nil {
			_ = os.RemoveAll(left.Name())
			_ = left.Close()
		}
	}
}

func lookFolder() (string, *APIError) {
	looks.Lock()
	defer looks.Unlock()
	all, apiErr := looksHome()
	if apiErr != nil {
		return "", apiErr
	}
	// again, for somebody may have emptied the cache meanwhile
	for range 3 {
		if looks.folder != nil {
			if place, err := os.MkdirTemp(looks.folder.Name(), ""); err == nil {
				return place, nil
			}
			_ = looks.folder.Close()
			looks.folder = nil
		}
		if os.MkdirAll(all, 0o700) != nil {
			break
		}
		if folder, err := os.MkdirTemp(all, ""); err == nil {
			looks.folder = lockLooks(folder)
		}
	}
	return "", apiError(errNoCache, msgNoCache)
}

func dropLooks() {
	looks.Lock()
	defer looks.Unlock()
	if looks.folder != nil {
		_ = os.RemoveAll(looks.folder.Name())
		_ = looks.folder.Close()
		looks.folder = nil
	}
}

// lookInto takes one file out of an archive to be read and nothing more. It
// lies in the cache, and nobody can write in it.
func lookInto(ctx context.Context, archive, only, password string) (Entry, *APIError) {
	if only == "" {
		return Entry{}, apiError(errBadName, msgBadName)
	}
	place, apiErr := lookFolder()
	if apiErr != nil {
		return Entry{}, apiErr
	}
	file, apiErr := extractArchive(ctx, archive, place, only, password)
	if apiErr == nil {
		if info, err := os.Lstat(file); err != nil || !info.Mode().IsRegular() || os.Chmod(file, 0o400) != nil {
			apiErr = apiError(errUnsafeFile, msgArchiveLook)
		}
	}
	if apiErr != nil {
		_ = os.RemoveAll(place)
		return Entry{}, apiErr
	}
	name := filepath.Base(file)
	return Entry{Name: name, Path: file, Kind: kindOfName(name)}, nil
}

func classifyLanding(err error) *APIError {
	if err == nil {
		return nil
	}
	return classifyOpError(err)
}

// land gives something that is ready its name in the folder, or the next free
// one. A folder moves to another place only while its owner may write in it.
func land(dir, from string, root *os.Root, folder, name string) (string, error) {
	fromFd, err := openDirNoSymlinks(filepath.Clean(dir))
	if err != nil {
		return "", err
	}
	defer unix.Close(fromFd)
	toFd, err := openDirNoSymlinks(folder)
	if err != nil {
		return "", err
	}
	defer unix.Close(toFd)
	var stat unix.Stat_t
	shut := unix.Fstatat(fromFd, from, &stat, unix.AT_SYMLINK_NOFOLLOW) == nil && stat.Mode&unix.S_IFMT == unix.S_IFDIR && stat.Mode&0o200 == 0
	if shut {
		_ = unix.Fchmodat(fromFd, from, stat.Mode&0o777|0o200, 0)
	}
	taken := name
	for n := 2; n < 10000; n++ {
		err = renameNoReplaceAt(fromFd, from, toFd, taken)
		if !errors.Is(err, unix.EEXIST) {
			break
		}
		stem := archiveStem(name)
		if info, statErr := os.Lstat(filepath.Join(dir, from)); statErr == nil && info.IsDir() {
			stem = name
		}
		end := name[len(stem):]
		number := " (" + strconv.Itoa(n) + ")"
		taken = trimNameBytes(stem, maxNameBytes-len(end)-len(number)) + number + end
	}
	if err == nil && shut {
		_ = unix.Fchmodat(toFd, taken, stat.Mode&0o777, 0)
	}
	return taken, err
}

// walkRoot is fs.WalkDir in a root. That one refuses a name that is not UTF-8.
func walkRoot(root *os.Root, name string, visit fs.WalkDirFunc) error {
	info, err := root.Lstat(name)
	if err != nil {
		return visit(name, nil, err)
	}
	var walk func(name string, entry fs.DirEntry) error
	walk = func(name string, entry fs.DirEntry) error {
		if err := visit(name, entry, nil); err != nil || !entry.IsDir() {
			return err
		}
		dir, err := root.Open(name)
		if err != nil {
			return visit(name, entry, err)
		}
		inside, err := dir.ReadDir(-1)
		dir.Close()
		if err != nil {
			return visit(name, entry, err)
		}
		slices.SortFunc(inside, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
		for _, one := range inside {
			if err := walk(filepath.Join(name, one.Name()), one); err != nil {
				return err
			}
		}
		return nil
	}
	return walk(name, fs.FileInfoToDirEntry(info))
}

// dropStage removes what was not used, also from folders nobody may write in.
func dropStage(root *os.Root, stage string) {
	_ = walkRoot(root, stage, func(name string, entry fs.DirEntry, err error) error {
		if entry != nil && entry.IsDir() && err == nil {
			_ = root.Chmod(name, 0o700)
		}
		return nil
	})
	_ = root.RemoveAll(stage)
}

// ── writing: these are the reader's own files, so nothing has to be parsed ──

// packer is what the two kinds of archive have in common.
type packer interface {
	add(info fs.FileInfo, name, link string) (io.Writer, error)
	Close() error
}

type zipPacker struct{ *zip.Writer }

func (p zipPacker) add(info fs.FileInfo, name, link string) (io.Writer, error) {
	header, err := zip.FileInfoHeader(info)
	if err != nil {
		return nil, err
	}
	header.Name = name
	if info.IsDir() {
		header.Name += "/"
	} else if !packed(name) {
		header.Method = zip.Deflate
	}
	out, err := p.CreateHeader(header)
	if err == nil && link != "" {
		_, err = io.WriteString(out, link)
	}
	return out, err
}

type tarPacker struct {
	*tar.Writer
	gz *gzip.Writer
}

func (p tarPacker) add(info fs.FileInfo, name, link string) (io.Writer, error) {
	header, err := tar.FileInfoHeader(info, link)
	if err != nil {
		return nil, err
	}
	header.Name = name
	if info.IsDir() {
		header.Name += "/"
	}
	// an archive goes to other people, and who made it is not their business
	header.Uid, header.Gid, header.Uname, header.Gname = 0, 0, "", ""
	// the newer form of a tar only holds names in UTF-8, GNU's takes any
	if !utf8.ValidString(header.Name) || !utf8.ValidString(link) {
		header.Format = tar.FormatGNU
		header.ModTime = header.ModTime.Round(time.Second)
		header.AccessTime, header.ChangeTime = time.Time{}, time.Time{}
	}
	return p.Writer, p.WriteHeader(header)
}

func (p tarPacker) Close() error { return errors.Join(p.Writer.Close(), p.gz.Close()) }

// packed files are small already: trying again costs time and saves nothing.
func packed(name string) bool {
	switch kindOfName(name) {
	case KindVideo, KindArchive:
		return true
	case KindImage, KindAudio:
		ext := strings.ToLower(filepath.Ext(name))
		return ext != ".bmp" && ext != ".wav"
	}
	return false
}

type packItem struct {
	root       *os.Root
	file, name string
	info       fs.FileInfo
}

// compressEntries writes a zip or a tar.gz of the paths into target. Links stay
// links. A file that cannot be read fails the whole: an archive that lacks
// something without a word is worse than none.
func compressEntries(ctx context.Context, paths []string, target, name string) (string, *APIError) {
	if err := checkBatch(paths); err != nil {
		return "", err
	}
	if err := validNewName(name); err != nil {
		return "", err
	}
	asZip := strings.HasSuffix(name, ".zip")
	if !asZip && !strings.HasSuffix(name, ".tar.gz") {
		return "", apiError(errBadName, msgArchiveName)
	}
	root, folder, apiErr := openDestinationFolder(target)
	if apiErr != nil {
		return "", apiErr
	}
	defer root.Close()

	var items []packItem
	far := progressOf(ctx)
	taken := map[string]bool{}
	for _, one := range paths {
		clean, pathErr := expandTargetPath(one)
		if pathErr != nil {
			return "", pathErr
		}
		if gone := checkSourceExists(clean); gone != nil {
			return "", gone
		}
		from, err := os.OpenRoot(filepath.Dir(clean))
		if err != nil {
			return "", apiError(errBadSource, msgPackUnreadable)
		}
		defer from.Close()
		base, top := filepath.Base(clean), filepath.Base(clean)
		for n := 1; taken[top]; n++ {
			top = keepBothName(base, n)
		}
		taken[top] = true
		err = walkRoot(from, base, func(file string, entry fs.DirEntry, err error) error {
			if err == nil {
				err = waitWhilePaused(ctx)
			}
			if err != nil {
				return err
			}
			info, err := entry.Info()
			if err != nil {
				return err
			}
			// a socket or a pipe has nothing in it to pack
			if kind := info.Mode().Type(); kind != 0 && kind != fs.ModeDir && kind != fs.ModeSymlink {
				return nil
			}
			if info.Mode().IsRegular() {
				far.total.Add(info.Size())
			}
			items = append(items, packItem{root: from, file: file, name: top + strings.TrimPrefix(file, base), info: info})
			return nil
		})
		if err != nil {
			return "", packError(ctx, err)
		}
	}

	stage := stagePrefix + rand.Text()
	out, err := root.OpenFile(stage, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
	if err != nil {
		return "", classifyOpError(err)
	}
	defer root.Remove(stage)
	defer out.Close()
	buffered := bufio.NewWriterSize(out, 256<<10)
	var pack packer
	if asZip {
		pack = zipPacker{zip.NewWriter(buffered)}
	} else {
		gz := gzip.NewWriter(buffered)
		pack = tarPacker{tar.NewWriter(gz), gz}
	}
	for _, item := range items {
		if apiErr := packOne(ctx, pack, item); apiErr != nil {
			return "", apiErr
		}
	}
	if err := errors.Join(pack.Close(), buffered.Flush(), out.Close()); err != nil {
		return "", classifyOpError(err)
	}
	landed, err := land(folder, stage, root, folder, name)
	return filepath.Join(folder, landed), classifyLanding(err)
}

func packOne(ctx context.Context, pack packer, item packItem) *APIError {
	if err := waitWhilePaused(ctx); err != nil {
		return packError(ctx, err)
	}
	link := ""
	if item.info.Mode()&fs.ModeSymlink != 0 {
		var err error
		if link, err = item.root.Readlink(item.file); err != nil {
			return apiError(errBadSource, msgPackUnreadable)
		}
	}
	if !item.info.Mode().IsRegular() {
		_, err := pack.add(item.info, item.name, link)
		return classifyLanding(err)
	}
	in, err := item.root.OpenFile(item.file, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return packError(ctx, err)
	}
	defer in.Close()
	// the size of now, since a program may still be writing
	info, err := in.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return apiError(errBadSource, msgPackUnreadable)
	}
	out, err := pack.add(info, item.name, "")
	if err != nil {
		return classifyOpError(err)
	}
	reads := &readFault{from: io.LimitReader(in, info.Size())}
	if err := copyWithContext(ctx, out, reads); err != nil {
		if reads.err != nil {
			err = fs.ErrPermission
		}
		return packError(ctx, err)
	}
	if reads.count != info.Size() {
		return apiError(errBadSource, msgPackUnreadable)
	}
	return nil
}

// readFault tells a file that cannot be read from a disk that is full.
type readFault struct {
	from  io.Reader
	count int64
	err   error
}

func (r *readFault) Read(p []byte) (int, error) {
	n, err := r.from.Read(p)
	r.count += int64(n)
	if err != nil && err != io.EOF {
		r.err = err
	}
	return n, err
}

func packError(ctx context.Context, err error) *APIError {
	switch {
	case ctx.Err() != nil:
		return apiError(errCancelled, msgCancelled)
	case errors.Is(err, fs.ErrPermission), errors.Is(err, fs.ErrNotExist):
		return apiError(errBadSource, msgPackUnreadable)
	}
	return classifyOpError(err)
}
