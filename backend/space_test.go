// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func spaceNames(parts []SpacePart) (names []string) {
	for _, part := range parts {
		names = append(names, part.Name)
	}
	return names
}

func TestSpaceOf(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	put := func(name string, size int) string {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		data := make([]byte, size)
		for i := range data {
			data[i] = byte(i) | 1
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	film := put("Films/Old/a.mkv", 90000)
	put("Films/b.txt", 100)
	put(".hidden/deep/deeper/c.png", 40000)
	song := put("song.mp3", 20000)
	put("Other disk/d.bin", 500000)
	put("Closed/e.bin", 10)
	// one file with two names, a file of holes, and a link that leads back up
	if err := os.Link(song, filepath.Join(dir, "Films", "same song.mp3")); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(put("holes.img", 0), 1<<30); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(dir, filepath.Join(dir, "Films", "up")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(dir, "Closed"), 0); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(filepath.Join(dir, "Closed"), 0o755)
	mounts := filepath.Join(t.TempDir(), "mountinfo")
	if err := os.WriteFile(mounts, []byte("36 35 98:0 / "+filepath.Join(dir, `Other\040disk`)+" rw - ext4 /dev/x rw\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	defer func(old string) { mountinfoPath = old }(mountinfoPath)
	mountinfoPath = mounts

	got, apiErr := spaceOf(context.Background(), dir)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	link := int64(0)
	for _, part := range got.Parts[0].Parts {
		if part.Kind == KindLink {
			link = part.Size
		}
	}
	if want := int64(90000+100+40000+20000) + link; got.Size != want {
		t.Errorf("size = %d, want %d", got.Size, want)
	}
	if got.Files != 7 || got.Folders != 6 || got.Count != 5 || got.Apart != 1 {
		t.Errorf("files %d folders %d count %d apart %d", got.Files, got.Folders, got.Count, got.Apart)
	}
	if os.Getuid() != 0 && got.Unread != 1 {
		t.Errorf("unread = %d", got.Unread)
	}
	if names := spaceNames(got.Parts); !slices.Equal(names[:2], []string{"Films", ".hidden"}) {
		t.Errorf("parts = %v", names)
	}
	if films := got.Parts[0]; films.Most != KindVideo || films.Parts[0].Name != "Old" || films.Parts[0].Most != KindVideo {
		t.Errorf("films = %+v", films)
	}
	if hidden := got.Parts[1]; hidden.Size != 40000 || hidden.Files != 1 || hidden.Most != KindImage || hidden.Count != 1 {
		t.Errorf("hidden = %+v", hidden)
	}
	if got.Largest[0].Path != film || got.Largest[0].Size != 90000 || got.Largest[0].Kind != KindVideo {
		t.Errorf("largest = %+v", got.Largest[0])
	}

	// through a link it keeps the names the reader came by
	door := filepath.Join(t.TempDir(), "door")
	if err := os.Symlink(dir, door); err != nil {
		t.Fatal(err)
	}
	if got, apiErr = spaceOf(context.Background(), door); apiErr != nil || got.Largest[0].Path != filepath.Join(door, "Films/Old/a.mkv") {
		t.Errorf("through a link: %+v %v", got.Largest, apiErr)
	}

	stopped, stop := context.WithCancel(context.Background())
	stop()
	if _, apiErr = spaceOf(stopped, dir); apiErr == nil || apiErr.Code != errCancelled {
		t.Errorf("stopped: %v", apiErr)
	}
	for _, bad := range []string{song, filepath.Join(dir, "none"), trashLocation} {
		if _, apiErr = spaceOf(context.Background(), bad); apiErr == nil {
			t.Errorf("%s was measured", bad)
		}
	}
}

// Btrfs gives the home folders a place of their own on the same disk.
func TestOtherDisks(t *testing.T) {
	mounts := parseMounts([]byte(`35 2 0:32 /@ / rw - btrfs /dev/a rw
58 35 0:32 /@snapshots /.snapshots rw - btrfs /dev/a rw
59 35 0:32 /@home /home rw - btrfs /dev/a rw
60 35 0:32 /@home/x/Films /srv/films rw - btrfs /dev/a rw
61 35 0:32 / /mnt/all rw - btrfs /dev/a rw
62 35 0:32 /@home /mnt/again rw - btrfs /dev/a rw
63 35 0:32 /@/opt /mnt/opt rw - btrfs /dev/a rw
64 35 0:40 / /tmp rw - tmpfs tmpfs rw
65 35 8:1 / /boot rw - vfat /dev/b rw
`))
	got := []string{}
	for point := range otherDisks(mounts, "/") {
		got = append(got, point)
	}
	slices.Sort(got)
	if want := []string{"/", "/.snapshots", "/boot", "/mnt/again", "/mnt/all", "/mnt/opt", "/srv/films", "/tmp"}; !slices.Equal(got, want) {
		t.Errorf("from the top: %v", got)
	}
	// from within the home folders their own place is where the walk begins
	if other := otherDisks(mounts, "/home/x"); !other["/tmp"] || !other["/srv/films"] {
		t.Errorf("from a home: %v", other)
	}
}

// Many folders at once, for the race detector, and only the largest are told.
func TestSpaceOfManyFolders(t *testing.T) {
	dir := t.TempDir()
	for i := range spaceParts + 20 {
		sub := filepath.Join(dir, "d"+string(rune('a'+i%26))+string(rune('0'+i%10))+string(rune('a'+i/26)), "in")
		if err := os.MkdirAll(sub, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(sub, "f.txt"), make([]byte, 100+i), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, apiErr := spaceOf(context.Background(), dir)
	if apiErr != nil || got.Count != spaceParts+20 || len(got.Parts) != spaceParts || len(got.Largest) != spaceLargest || got.Files != got.Count {
		t.Fatalf("count %d parts %d largest %d files %d %v", got.Count, len(got.Parts), len(got.Largest), got.Files, apiErr)
	}
	if got.Largest[0].Size != int64(100+spaceParts+19) || !slices.IsSortedFunc(got.Parts, func(a, b SpacePart) int { return int(b.Size - a.Size) }) {
		t.Errorf("not the largest first: %+v", got.Largest[0])
	}
}
