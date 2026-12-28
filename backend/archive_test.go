// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func needUnpacker(t *testing.T) {
	t.Helper()
	if err := sandboxReady("bsdtar"); err != nil {
		t.Skip("no sandboxed bsdtar here")
	}
}

// tree lists what is under a folder: links with their target, files with their
// words, and nothing that a stage would have left.
func tree(t *testing.T, dir string) string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil || path == dir {
			return err
		}
		name, _ := filepath.Rel(dir, path)
		switch {
		case entry.IsDir():
			name += "/"
		case entry.Type()&os.ModeSymlink != 0:
			to, _ := os.Readlink(path)
			name += " -> " + to
		default:
			words, _ := os.ReadFile(path)
			name += "=" + string(words)
		}
		out = append(out, name)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(out, "\n")
}

func packTree(t *testing.T) (dir string) {
	t.Helper()
	dir = t.TempDir()
	for _, name := range []string{"empty", "sub dir"} {
		if err := os.MkdirAll(filepath.Join(dir, "box", name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeTestFile(t, filepath.Join(dir, "box", "sub dir", "b [1]*.txt"), "bee")
	writeTestFile(t, filepath.Join(dir, "box", "a\nb é.txt"), "ay")
	if err := os.Symlink("sub dir", filepath.Join(dir, "box", "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(dir, "box", "sub dir", "b [1]*.txt"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(dir, "one.txt"), "1")
	return dir
}

// What is packed comes out as it was, in both kinds, whole and one at a time.
func TestArchiveRoundTrip(t *testing.T) {
	needUnpacker(t)
	for _, end := range []string{".zip", ".tar.gz"} {
		dir := packTree(t)
		made, apiErr := compressEntries(t.Context(), []string{filepath.Join(dir, "box")}, dir, "box"+end)
		if apiErr != nil || made != filepath.Join(dir, "box"+end) {
			t.Fatal(made, apiErr)
		}
		list, apiErr := listArchive(t.Context(), made)
		if apiErr != nil {
			t.Fatal(apiErr)
		}
		var names []string
		for _, entry := range list.Entries {
			names = append(names, entry.Name)
		}
		slices.Sort(names)
		want := []string{"box", "box/a\nb é.txt", "box/empty", "box/link", "box/sub dir", "box/sub dir/b [1]*.txt"}
		if !slices.Equal(names, want) || list.Files != 3 || list.Size < 5 || list.Partial {
			t.Fatalf("%s: %q %+v", end, names, list)
		}
		// the folder is still there, so the new one gets a number
		got, apiErr := extractArchive(t.Context(), made, dir, "", "")
		if apiErr != nil || got != filepath.Join(dir, "box (2)") {
			t.Fatal(got, apiErr)
		}
		if a, b := tree(t, filepath.Join(dir, "box")), tree(t, got); a != b {
			t.Fatalf("%s:\n%s\nis not\n%s", end, b, a)
		}
		if info, err := os.Stat(filepath.Join(got, "sub dir", "b [1]*.txt")); err != nil || info.Mode().Perm() != 0o755 {
			t.Fatal(info, err)
		}
		one, apiErr := extractArchive(t.Context(), made, dir, "box/sub dir/b [1]*.txt", "")
		if words, _ := os.ReadFile(one); apiErr != nil || one != filepath.Join(dir, "b [1]*.txt") || string(words) != "bee" {
			t.Fatal(one, apiErr)
		}
		// several things at the top get a folder with the archive's name
		both, apiErr := compressEntries(t.Context(), []string{filepath.Join(dir, "box"), filepath.Join(dir, "one.txt")}, dir, "both"+end)
		if apiErr != nil {
			t.Fatal(apiErr)
		}
		got, apiErr = extractArchive(t.Context(), both, dir, "", "")
		if apiErr != nil || got != filepath.Join(dir, "both") || !strings.Contains(tree(t, got), "one.txt=1") {
			t.Fatal(got, apiErr)
		}
		noStage(t, dir)
	}
}

// bsdtar 3.7 ends its lines with a full stop, 3.8 does not.
func TestArchiveOldNamesAsBsdtarSaysThem(t *testing.T) {
	for _, stop := range []string{"", "."} {
		log := &unpackLog{}
		for range 200 {
			fmt.Fprintf(log, "bsdtar: Pathname can't be converted from UTF-8 to current locale%s\n", stop)
		}
		fmt.Fprintf(log, "bsdtar: Error exit delayed from previous errors%s\n", stop)
		if !log.oldNames || !oldNameEnd.Match(log.said) {
			t.Errorf("%q: %v %q", stop, log.oldNames, log.said)
		}
		fmt.Fprintln(log, "bsdtar: Truncated input file")
		if oldNameEnd.Match(log.said) {
			t.Errorf("%q hides damage", stop)
		}
	}
}

// Names from an old disk need not be UTF-8. They pack and unpack like others,
// also from a tar that says they are UTF-8, as Ryofiles wrote them before.
func TestArchiveOldNames(t *testing.T) {
	needUnpacker(t)
	dir := t.TempDir()
	box := filepath.Join(dir, "box")
	if err := os.Mkdir(box, 0o755); err != nil {
		t.Fatal(err)
	}
	var old []tar.Header
	for i := range 200 {
		name := fmt.Sprintf("caf\xe9 %03d.txt", i)
		writeTestFile(t, filepath.Join(box, name), "evil")
		old = append(old, tar.Header{Name: "box/" + name, Typeflag: tar.TypeReg, Mode: 0o644})
	}
	long := strings.Repeat("\xfc", 150)
	writeTestFile(t, filepath.Join(box, long), "evil")
	writeTestFile(t, filepath.Join(box, "é.txt"), "evil")
	if err := os.Symlink("caf\xe9 000.txt", filepath.Join(box, "link")); err != nil {
		t.Skip("names here must be UTF-8")
	}
	old = append(old, tar.Header{Name: "box/" + long, Typeflag: tar.TypeReg, Mode: 0o644},
		tar.Header{Name: "box/é.txt", Typeflag: tar.TypeReg, Mode: 0o644},
		tar.Header{Name: "box/link", Linkname: "caf\xe9 000.txt", Typeflag: tar.TypeSymlink, Mode: 0o777})

	made, apiErr := compressEntries(t.Context(), []string{box}, dir, "new.tar.gz")
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	before := filepath.Join(dir, "old.tar.gz")
	tarGz(t, before, old...)
	for _, path := range []string{made, before} {
		if _, apiErr := listArchive(t.Context(), path); apiErr != nil {
			t.Fatal(path, apiErr)
		}
		got, apiErr := extractArchive(t.Context(), path, dir, "", "")
		if apiErr != nil {
			t.Fatal(path, apiErr)
		}
		if a, b := tree(t, box), tree(t, got); a != b {
			t.Fatalf("%s:\n%q\nis not\n%q", path, b, a)
		}
	}
	// a name like that hides no damage
	whole, err := os.ReadFile(before)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(before, whole[:len(whole)/2], 0o644); err != nil {
		t.Fatal(err)
	}
	if got, apiErr := extractArchive(t.Context(), before, dir, "", ""); apiErr == nil || apiErr.Message != msgArchiveBroken {
		t.Fatal(got, apiErr)
	}
	noStage(t, dir)
}

func noStage(t *testing.T, dir string) {
	t.Helper()
	left, _ := filepath.Glob(filepath.Join(dir, stagePrefix+"*"))
	if len(left) > 0 {
		t.Fatal("left behind:", left)
	}
}

func tarGz(t *testing.T, path string, headers ...tar.Header) {
	t.Helper()
	var data bytes.Buffer
	gz := gzip.NewWriter(&data)
	out := tar.NewWriter(gz)
	for _, header := range headers {
		header.Size = 0
		if header.Typeflag == tar.TypeReg {
			header.Size = 4
		}
		header.ModTime = time.Unix(1, 0)
		if err := out.WriteHeader(&header); err != nil {
			t.Fatal(err)
		}
		if header.Size > 0 {
			_, _ = out.Write([]byte("evil"))
		}
	}
	_ = out.Close()
	_ = gz.Close()
	if err := os.WriteFile(path, data.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Nothing in an archive can reach out of the folder it is unpacked in.
func TestArchiveStaysInside(t *testing.T) {
	needUnpacker(t)
	base := t.TempDir()
	dir, other := filepath.Join(base, "in"), filepath.Join(base, "other")
	for _, one := range []string{dir, other} {
		if err := os.Mkdir(one, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	bad := filepath.Join(dir, "bad.tar.gz")
	tarGz(t, bad,
		tar.Header{Name: "ok.txt", Typeflag: tar.TypeReg, Mode: 0o4777},
		tar.Header{Name: "../../other/up.txt", Typeflag: tar.TypeReg, Mode: 0o644},
		tar.Header{Name: other + "/abs.txt", Typeflag: tar.TypeReg, Mode: 0o644},
		tar.Header{Name: "door", Linkname: other, Typeflag: tar.TypeSymlink, Mode: 0o777},
		tar.Header{Name: "door/through.txt", Typeflag: tar.TypeReg, Mode: 0o644},
	)
	got, apiErr := extractArchive(t.Context(), bad, dir, "", "")
	if words := tree(t, other); words != "" {
		t.Fatal("reached out:", words)
	}
	// bsdtar refuses such an archive as a whole, so nothing of it lands
	if apiErr == nil {
		if info, err := os.Stat(filepath.Join(got, "ok.txt")); err != nil || info.Mode()&os.ModeSetuid != 0 {
			t.Fatal(info, err)
		}
	}
	for _, name := range []string{"../ok.txt", "/etc/passwd", ".."} {
		if _, apiErr := extractArchive(t.Context(), bad, dir, name, ""); apiErr == nil {
			t.Fatal("took", name)
		}
	}
	// a link inside is no way to name something outside either
	tarGz(t, bad, tar.Header{Name: "door", Linkname: other, Typeflag: tar.TypeSymlink, Mode: 0o777})
	writeTestFile(t, filepath.Join(other, "mine.txt"), "mine")
	if got, apiErr := extractArchive(t.Context(), bad, dir, "door/mine.txt", ""); apiErr == nil {
		t.Fatal("moved", got)
	}
	if tree(t, other) != "mine.txt=mine" {
		t.Fatal(tree(t, other))
	}
	noStage(t, dir)
}

// Folders nobody may write in still move to their place, and out of the way.
func TestArchiveShutFolder(t *testing.T) {
	needUnpacker(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "shut.tar.gz")
	tarGz(t, file,
		tar.Header{Name: "shut/", Typeflag: tar.TypeDir, Mode: 0o555},
		tar.Header{Name: "shut/a", Typeflag: tar.TypeReg, Mode: 0o444})
	got, apiErr := extractArchive(t.Context(), file, dir, "", "")
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if info, err := os.Stat(got); err != nil || info.Mode().Perm() != 0o555 {
		t.Fatal(info, err)
	}
	if err := os.Chmod(got, 0o755); err != nil {
		t.Fatal(err)
	}
	if one, apiErr := extractArchive(t.Context(), file, dir, "shut/a", ""); apiErr != nil || one != filepath.Join(dir, "a") {
		t.Fatal(one, apiErr)
	}
	noStage(t, dir)
}

// lockedZip holds secret.txt with the words "hush", locked with "sesame".
const lockedZip = "UEsDBBQAAQAAADJ9l10UaZfKEAAAAAQAAAAKAAAAc2VjcmV0LnR4dLytfpfcKcQ5UGT1Y9a+HVtQSwECPwMUAAEAAAAyfZddFGmXyhAAAAAEAAAACgAkAAAAAAAAACCApIEAAAAAc2VjcmV0LnR4dAoAIAAAAAAAAQAYAIH0lP8dk90BAAAAAAAAAAAAAAAAAAAAAFBLBQYAAAAAAQABAFwAAAA4AAAAAAA="

func TestArchiveFaults(t *testing.T) {
	needUnpacker(t)
	dir := t.TempDir()
	put := func(name string, data []byte) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	want := func(path, password, message string) {
		t.Helper()
		if got, apiErr := extractArchive(t.Context(), path, dir, "", password); apiErr == nil || apiErr.Message != message {
			t.Fatalf("%s: %s %v", path, got, apiErr)
		}
		noStage(t, dir)
	}
	data, err := base64.StdEncoding.DecodeString(lockedZip)
	if err != nil {
		t.Fatal(err)
	}
	locked := put("locked.zip", data)
	if list, apiErr := listArchive(t.Context(), locked); apiErr != nil || len(list.Entries) != 1 || list.Entries[0].Name != "secret.txt" {
		t.Fatal(list, apiErr)
	}
	want(locked, "", msgPassword)
	want(locked, "wrong", msgWrongPassword)
	if got, apiErr := extractArchive(t.Context(), locked, dir, "", "sesame"); apiErr != nil || tree(t, filepath.Dir(got)) == "" {
		t.Fatal(got, apiErr)
	} else if words, _ := os.ReadFile(got); string(words) != "hush" {
		t.Fatal(string(words))
	}
	want(put("words.zip", []byte("only words")), "", msgArchiveUnknown)

	var whole bytes.Buffer
	pack := zip.NewWriter(&whole)
	out, _ := pack.Create("a.bin")
	noise := make([]byte, 100000)
	for i := range noise {
		noise[i] = byte(i * i >> 3)
	}
	_, _ = out.Write(noise)
	_ = pack.Close()
	broken := whole.Bytes()
	copy(broken[200:], "XXXXXXXXXXXXXXXXXXXX")
	want(put("broken.zip", broken), "", msgArchiveBroken)

	// one squeezed file is no archive of files, and opens all the same
	var small bytes.Buffer
	gz := gzip.NewWriter(&small)
	_, _ = gz.Write([]byte("log"))
	_ = gz.Close()
	single := put("app.log.gz", small.Bytes())
	list, apiErr := listArchive(t.Context(), single)
	if apiErr != nil || len(list.Entries) != 1 || list.Entries[0].Name != "app.log" {
		t.Fatal(list, apiErr)
	}
	got, apiErr := extractArchive(t.Context(), single, dir, "", "")
	if words, _ := os.ReadFile(got); apiErr != nil || got != filepath.Join(dir, "app.log") || string(words) != "log" {
		t.Fatal(got, apiErr)
	}
}

// The listing shows what has such a name, and each of them comes out alone. A
// folder with one is packed with what is in it, and a shut one leaves no stage.
func TestArchiveOldNamesAreListed(t *testing.T) {
	needUnpacker(t)
	for _, end := range []string{".zip", ".tar.gz"} {
		dir := t.TempDir()
		deep := filepath.Join(dir, "box", "\xfcber", "\xe4 [1]")
		if err := os.MkdirAll(deep, 0o755); err != nil {
			t.Skip("names here must be UTF-8")
		}
		writeTestFile(t, filepath.Join(deep, "\x93\x8c*.txt"), "tokyo")
		made, apiErr := compressEntries(t.Context(), []string{filepath.Join(dir, "box")}, dir, "box"+end)
		if apiErr != nil {
			t.Fatal(end, apiErr)
		}
		list, apiErr := listArchive(t.Context(), made)
		if apiErr != nil || len(list.Entries) != 4 {
			t.Fatalf("%s: %q %v", end, list.Entries, apiErr)
		}
		only := "box/\xfcber/\xe4 [1]/\x93\x8c*.txt"
		if !slices.ContainsFunc(list.Entries, func(one ArchiveEntry) bool { return one.Name == only }) {
			t.Fatalf("%s: %q", end, list.Entries)
		}
		one, apiErr := extractArchive(t.Context(), made, dir, only, "")
		if words, _ := os.ReadFile(one); apiErr != nil || string(words) != "tokyo" || filepath.Base(one) != "\x93\x8c*.txt" {
			t.Fatalf("%s: %q %v", end, one, apiErr)
		}
		// a thing alone at the top keeps its own name
		top, apiErr := compressEntries(t.Context(), []string{filepath.Join(dir, "box", "\xfcber")}, dir, "top"+end)
		if apiErr != nil {
			t.Fatal(end, apiErr)
		}
		if got, apiErr := extractArchive(t.Context(), top, dir, "", ""); apiErr != nil || got != filepath.Join(dir, "\xfcber") || tree(t, got) != tree(t, filepath.Dir(deep)) {
			t.Fatalf("%s: %q %v", end, got, apiErr)
		}
		noStage(t, dir)
	}
	dir := t.TempDir()
	stage := filepath.Join(dir, stagePrefix+"x")
	shut := filepath.Join(stage, "\xfcber")
	if err := os.MkdirAll(shut, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(shut, "a"), "a")
	if err := os.Chmod(shut, 0o500); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	dropStage(root, filepath.Base(stage))
	noStage(t, dir)
}

// A list of words or a row of zeros in a .gz is one file, whatever bsdtar takes
// it for, and a damaged one is still damaged.
func TestArchiveSingleFile(t *testing.T) {
	needUnpacker(t)
	for name, words := range map[string]string{
		"one": "hello\n", "fruit": "apple\nbanana\ncherry\n", "files": "a type=file\nb type=dir\n", "zeros": strings.Repeat("\x00", 20000),
	} {
		dir := t.TempDir()
		var data bytes.Buffer
		gz := gzip.NewWriter(&data)
		_, _ = gz.Write([]byte(words))
		_ = gz.Close()
		path := filepath.Join(dir, name+".txt.gz")
		writeTestFile(t, path, data.String())
		if list, apiErr := listArchive(t.Context(), path); apiErr != nil || len(list.Entries) != 1 || list.Entries[0].Name != name+".txt" {
			t.Errorf("%s: list %+v %v", name, list, apiErr)
		}
		for _, only := range []string{"", name + ".txt"} {
			got, apiErr := extractArchive(t.Context(), path, dir, only, "")
			if out, _ := os.ReadFile(got); apiErr != nil || string(out) != words {
				t.Errorf("%s %q: %q %v", name, only, got, apiErr)
			}
		}
		writeTestFile(t, path, data.String()[:data.Len()-6])
		if got, apiErr := extractArchive(t.Context(), path, dir, "", ""); apiErr == nil || apiErr.Message != msgArchiveBroken {
			t.Errorf("%s cut: %q %v", name, got, apiErr)
		}
		noStage(t, dir)
	}
	// a tar stays a tar without the word in its name, also one empty file of it
	dir := t.TempDir()
	path := filepath.Join(dir, "backup.gz")
	tarGz(t, path, tar.Header{Name: "full", Typeflag: tar.TypeReg, Mode: 0o644}, tar.Header{Name: "bare/", Typeflag: tar.TypeDir, Mode: 0o755},
		tar.Header{Name: "link", Linkname: "full", Typeflag: tar.TypeSymlink, Mode: 0o777})
	if got, apiErr := extractArchive(t.Context(), path, dir, "", ""); apiErr != nil || tree(t, got) != "bare/\nfull=evil\nlink -> full" {
		t.Error(got, apiErr)
	}
	if got, apiErr := extractArchive(t.Context(), path, dir, "bare", ""); apiErr != nil || got != filepath.Join(dir, "bare") {
		t.Error(got, apiErr)
	}
}

// A stop leaves nothing, on the way in and on the way out.
func TestArchiveStop(t *testing.T) {
	needUnpacker(t)
	dir := packTree(t)
	stopped, cancel := context.WithCancel(t.Context())
	cancel()
	if _, apiErr := compressEntries(stopped, []string{filepath.Join(dir, "box")}, dir, "x.zip"); apiErr == nil || apiErr.Code != errCancelled {
		t.Fatal(apiErr)
	}
	made, apiErr := compressEntries(t.Context(), []string{filepath.Join(dir, "box")}, dir, "x.zip")
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if _, apiErr := extractArchive(stopped, made, dir, "", ""); apiErr == nil || apiErr.Code != errCancelled {
		t.Fatal(apiErr)
	}
	noStage(t, dir)
}

// A file that cannot be read fails the archive, and a taken name gets a number.
func TestCompressRefusesGaps(t *testing.T) {
	dir := packTree(t)
	if os.Geteuid() != 0 {
		shut := filepath.Join(dir, "box", "one.txt")
		writeTestFile(t, shut, "x")
		if err := os.Chmod(shut, 0); err != nil {
			t.Fatal(err)
		}
		if _, apiErr := compressEntries(t.Context(), []string{filepath.Join(dir, "box")}, dir, "x.zip"); apiErr == nil || apiErr.Message != msgPackUnreadable {
			t.Fatal(apiErr)
		}
		noStage(t, dir)
		_ = os.Remove(shut)
	}
	for _, want := range []string{"x.tar.gz", "x (2).tar.gz", "x (3).tar.gz"} {
		if got, apiErr := compressEntries(t.Context(), []string{filepath.Join(dir, "one.txt")}, dir, "x.tar.gz"); apiErr != nil || filepath.Base(got) != want {
			t.Fatal(got, apiErr)
		}
	}
	for _, name := range []string{"x", "x.rar", "../x.zip", ""} {
		if _, apiErr := compressEntries(t.Context(), []string{filepath.Join(dir, "one.txt")}, dir, name); apiErr == nil {
			t.Fatal("took", name)
		}
	}
	// nobody learns from the archive who made it
	data, _ := os.ReadFile(filepath.Join(dir, "x.tar.gz"))
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	header, err := tar.NewReader(gz).Next()
	if err != nil || header.Uname != "" || header.Gname != "" || header.Uid != 0 {
		t.Fatal(header, err)
	}
}

func TestProgressTells(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "big.bin")
	if err := os.WriteFile(source, make([]byte, 40<<20), 0o644); err != nil {
		t.Fatal(err)
	}
	var last, total int64
	calls := 0
	ctx := withProgress(t.Context(), func(done, all int64) {
		if done < last || done > all {
			t.Error("went back", last, done, all)
		}
		last, total = done, all
		calls++
	})
	if _, apiErr := compressEntries(ctx, []string{source}, dir, "big.zip"); apiErr != nil {
		t.Fatal(apiErr)
	}
	if calls == 0 || total != 40<<20 {
		t.Fatal(calls, total)
	}
}

// A copy learns its total while it runs.
func TestCopyTells(t *testing.T) {
	far := &progress{tell: func(done, total int64) {}}
	ctx := context.WithValue(t.Context(), progressKey{}, far)
	from, to := t.TempDir(), t.TempDir()
	for _, name := range []string{"a", "b", "in/c"} {
		file := filepath.Join(from, "tree", name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, make([]byte, 1000), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	stop := measure(ctx, filepath.Join(from, "tree"))
	defer stop()
	for start := time.Now(); far.total.Load() != 3000; time.Sleep(time.Millisecond) {
		if time.Since(start) > 5*time.Second {
			t.Fatal(far.total.Load())
		}
	}
	if _, apiErr := copyEntry(ctx, filepath.Join(from, "tree"), to); apiErr != nil || far.done.Load() != 3000 {
		t.Fatal(apiErr, far.done.Load())
	}
}

// A look at one file writes nothing beside the archive, and is gone with the window.
func TestLookInto(t *testing.T) {
	needUnpacker(t)
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	dir := packTree(t)
	if err := os.Symlink("/etc/hostname", filepath.Join(dir, "box", "out")); err != nil {
		t.Fatal(err)
	}
	made, apiErr := compressEntries(t.Context(), []string{filepath.Join(dir, "box")}, dir, "box.tar.gz")
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	before := tree(t, dir)
	for range 2 {
		entry, apiErr := lookInto(t.Context(), made, "box/sub dir/b [1]*.txt", "")
		if apiErr != nil || entry.Name != "b [1]*.txt" || entry.Kind != KindText || !strings.HasPrefix(entry.Path, cache) {
			t.Fatal(entry, apiErr)
		}
		info, err := os.Stat(entry.Path)
		if words, _ := os.ReadFile(entry.Path); err != nil || info.Mode().Perm() != 0o400 || string(words) != "bee" {
			t.Fatal(info, err)
		}
	}
	// somebody empties the cache, and the next look still works
	all := filepath.Join(cache, "ryofiles", "looks")
	if err := os.RemoveAll(all); err != nil {
		t.Fatal(err)
	}
	if entry, apiErr := lookInto(t.Context(), made, "box/sub dir/b [1]*.txt", ""); apiErr != nil {
		t.Fatal(entry, apiErr)
	}
	// what a killed window left goes, what an open one has stays
	if err := os.MkdirAll(filepath.Join(all, "left", "1"), 0o700); err != nil {
		t.Fatal(err)
	}
	clearOldLooks()
	if rest, _ := os.ReadDir(all); len(rest) != 1 || rest[0].Name() == "left" {
		t.Fatal(rest)
	}
	// a link would show a file of the reader's, not one of the archive
	for _, name := range []string{"box/out", "box/sub dir", "box/none", "../one.txt", ""} {
		if entry, apiErr := lookInto(t.Context(), made, name, ""); apiErr == nil {
			t.Fatal(name, entry)
		}
	}
	if after := tree(t, dir); after != before {
		t.Fatalf("%s\nis not\n%s", after, before)
	}
	dropLooks()
	if left := tree(t, all); left != "" {
		t.Fatal(left)
	}
}

// bsdtar is stopped without a word there, and people threw good archives away.
func TestUnpackingOntoAFullDiskSaysSo(t *testing.T) {
	needUnpacker(t)
	dir := t.TempDir()
	must(t, os.Mkdir(filepath.Join(dir, "in"), 0o755))
	must(t, os.WriteFile(filepath.Join(dir, "in", "big"), bytes.Repeat([]byte("x"), 1<<20), 0o644))
	pack, apiErr := compressEntries(testCtx, []string{filepath.Join(dir, "in")}, dir, "in.zip")
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	was := spareOn
	t.Cleanup(func() { spareOn = was })
	spareOn = func(string) int64 { return 64 << 10 }
	if _, apiErr := extractArchive(testCtx, pack, dir, "", ""); apiErr == nil || apiErr.Message != msgNoSpace {
		t.Errorf("unpacking said %v", apiErr)
	}
}
