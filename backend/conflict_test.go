// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

// fakeTrash moves the trashed path into a scratch folder and records the
// argv the backend handed to gio, so replace tests prove the existing item
// goes to Trash without touching the real user trash.
func fakeTrash(t *testing.T, trashDir string, seen *string) {
	t.Helper()
	useFakeGio(t, func(ctx context.Context, args ...string) error {
		if len(args) != 3 || args[0] != "trash" || args[1] != "--" {
			return errors.New("unexpected gio args")
		}
		if seen != nil {
			*seen = args[2]
		}
		return os.Rename(args[2], filepath.Join(trashDir, filepath.Base(args[2])))
	})
}

func TestConflictChoiceValidation(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "file.txt")
	writeTestFile(t, source, "new")
	target := filepath.Join(dir, "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(target, "file.txt"), "old")

	if _, apiErr := copyEntryWithConflict(testCtx, source, target, "bogus", ""); apiErr == nil || apiErr.Code != errBadRequest {
		t.Fatalf("copy conflict error = %+v", apiErr)
	}
	if _, _, _, apiErr := moveEntryChecked(testCtx, source, target, false, "bogus", ""); apiErr == nil || apiErr.Code != errBadRequest {
		t.Fatalf("move conflict error = %+v", apiErr)
	}
	if _, apiErr := Handle(Request{Cmd: "copy", Path: source, Target: target, Conflict: "bogus"}); apiErr == nil || apiErr.Code != errBadRequest || apiErr.Message != msgBadConflict {
		t.Fatalf("handler conflict error = %+v", apiErr)
	}
}

func TestCopyConflictDefaultStillRefuses(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "file.txt")
	writeTestFile(t, source, "new")
	target := filepath.Join(dir, "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	existing := filepath.Join(target, "file.txt")
	writeTestFile(t, existing, "old")

	if _, apiErr := copyEntry(testCtx, source, target); apiErr == nil || apiErr.Code != errExists || apiErr.Message != msgExists {
		t.Fatalf("default conflict error = %+v", apiErr)
	}
	body, err := os.ReadFile(existing)
	if err != nil || string(body) != "old" {
		t.Fatalf("existing destination changed: %q %v", body, err)
	}
}

func TestCopyConflictSkip(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "file.txt")
	writeTestFile(t, source, "new")
	target := filepath.Join(dir, "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	existing := filepath.Join(target, "file.txt")
	writeTestFile(t, existing, "old")

	got, apiErr := copyEntryWithConflict(testCtx, source, target, conflictSkip, "")
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if got != "" {
		t.Fatalf("skipped copy result = %q, want empty", got)
	}
	body, err := os.ReadFile(existing)
	if err != nil || string(body) != "old" {
		t.Fatalf("existing destination changed: %q %v", body, err)
	}
	sourceBody, err := os.ReadFile(source)
	if err != nil || string(sourceBody) != "new" {
		t.Fatalf("source changed: %q %v", sourceBody, err)
	}
}

func TestCopyConflictKeepBoth(t *testing.T) {
	dir := t.TempDir()
	sourceDir := filepath.Join(dir, "src")
	target := filepath.Join(dir, "target")
	if err := os.MkdirAll(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(sourceDir, "file.txt")
	writeTestFile(t, source, "new")
	writeTestFile(t, filepath.Join(target, "file.txt"), "old")
	writeTestFile(t, filepath.Join(target, "file (1).txt"), "older")

	got, apiErr := copyEntryWithConflict(testCtx, source, target, conflictKeepBoth, "")
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	want := filepath.Join(target, "file (2).txt")
	if got != want {
		t.Fatalf("keep-both destination = %q, want %q", got, want)
	}
	body, err := os.ReadFile(want)
	if err != nil || string(body) != "new" {
		t.Fatalf("copied body = %q, %v", body, err)
	}
	if kept, err := os.ReadFile(filepath.Join(target, "file.txt")); err != nil || string(kept) != "old" {
		t.Fatalf("original changed: %q %v", kept, err)
	}
	if kept, err := os.ReadFile(filepath.Join(target, "file (1).txt")); err != nil || string(kept) != "older" {
		t.Fatalf("existing copy changed: %q %v", kept, err)
	}
}

func TestMoveConflictSkipAndKeepBoth(t *testing.T) {
	t.Run("skip", func(t *testing.T) {
		dir := t.TempDir()
		source := filepath.Join(dir, "file.txt")
		writeTestFile(t, source, "new")
		target := filepath.Join(dir, "target")
		if err := os.Mkdir(target, 0o755); err != nil {
			t.Fatal(err)
		}
		existing := filepath.Join(target, "file.txt")
		writeTestFile(t, existing, "old")

		full, origin, cross, apiErr := moveEntryChecked(testCtx, source, target, false, conflictSkip, "")
		if apiErr != nil || full != "" || origin != "" || cross {
			t.Fatalf("skipped move = %q %q %v %+v", full, origin, cross, apiErr)
		}
		if _, err := os.Stat(source); err != nil {
			t.Fatal("skipped move removed the source")
		}
		body, err := os.ReadFile(existing)
		if err != nil || string(body) != "old" {
			t.Fatalf("existing destination changed: %q %v", body, err)
		}
	})

	t.Run("keep both", func(t *testing.T) {
		dir := t.TempDir()
		source := filepath.Join(dir, "file.txt")
		writeTestFile(t, source, "new")
		target := filepath.Join(dir, "target")
		if err := os.Mkdir(target, 0o755); err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, filepath.Join(target, "file.txt"), "old")

		full, origin, cross, apiErr := moveEntryChecked(testCtx, source, target, false, conflictKeepBoth, "")
		if apiErr != nil || cross {
			t.Fatalf("keep-both move = %q %q %v %+v", full, origin, cross, apiErr)
		}
		want := filepath.Join(target, "file (1).txt")
		if full != want {
			t.Fatalf("destination = %q, want %q", full, want)
		}
		if _, err := os.Stat(source); !os.IsNotExist(err) {
			t.Fatal("moved source still exists")
		}
		body, err := os.ReadFile(want)
		if err != nil || string(body) != "new" {
			t.Fatalf("moved body = %q %v", body, err)
		}
	})

	t.Run("keep both across devices", func(t *testing.T) {
		dir := t.TempDir()
		forceExdev(t)
		source := filepath.Join(dir, "file.txt")
		writeTestFile(t, source, "new")
		target := filepath.Join(dir, "target")
		if err := os.Mkdir(target, 0o755); err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, filepath.Join(target, "file.txt"), "old")

		full, _, cross, apiErr := moveEntryChecked(testCtx, source, target, false, conflictKeepBoth, "")
		if apiErr != nil || !cross {
			t.Fatalf("keep-both cross-device move = %q %v %+v", full, cross, apiErr)
		}
		if full != filepath.Join(target, "file (1).txt") {
			t.Fatalf("destination = %q", full)
		}
		if _, err := os.Stat(source); !os.IsNotExist(err) {
			t.Fatal("cross-device move left the source")
		}
	})
}

func TestReplaceTrashesExistingDestination(t *testing.T) {
	t.Run("copy", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		dir := t.TempDir()
		source := filepath.Join(dir, "src", "file.txt")
		if err := os.MkdirAll(filepath.Dir(source), 0o755); err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, source, "new")
		target := filepath.Join(dir, "target")
		if err := os.Mkdir(target, 0o755); err != nil {
			t.Fatal(err)
		}
		existing := filepath.Join(target, "file.txt")
		writeTestFile(t, existing, "old")
		trashDir := filepath.Join(dir, "trash")
		if err := os.Mkdir(trashDir, 0o755); err != nil {
			t.Fatal(err)
		}
		var trashed string
		fakeTrash(t, trashDir, &trashed)

		got, apiErr := copyEntryWithConflict(testCtx, source, target, conflictReplace, "")
		if apiErr != nil {
			t.Fatal(apiErr)
		}
		if got != existing {
			t.Fatalf("destination = %q, want %q", got, existing)
		}
		if trashed != existing {
			t.Fatalf("trashed path = %q, want %q", trashed, existing)
		}
		body, err := os.ReadFile(existing)
		if err != nil || string(body) != "new" {
			t.Fatalf("replaced body = %q %v", body, err)
		}
		old, err := os.ReadFile(filepath.Join(trashDir, "file.txt"))
		if err != nil || string(old) != "old" {
			t.Fatalf("trashed body = %q %v", old, err)
		}
		if kept, err := os.ReadFile(source); err != nil || string(kept) != "new" {
			t.Fatalf("source changed: %q %v", kept, err)
		}
	})

	t.Run("move", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		dir := t.TempDir()
		source := filepath.Join(dir, "src", "file.txt")
		if err := os.MkdirAll(filepath.Dir(source), 0o755); err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, source, "new")
		target := filepath.Join(dir, "target")
		if err := os.Mkdir(target, 0o755); err != nil {
			t.Fatal(err)
		}
		existing := filepath.Join(target, "file.txt")
		writeTestFile(t, existing, "old")
		trashDir := filepath.Join(dir, "trash")
		if err := os.Mkdir(trashDir, 0o755); err != nil {
			t.Fatal(err)
		}
		fakeTrash(t, trashDir, nil)

		got, _, _, apiErr := moveEntryChecked(testCtx, source, target, false, conflictReplace, "")
		if apiErr != nil {
			t.Fatal(apiErr)
		}
		if got != existing {
			t.Fatalf("destination = %q, want %q", got, existing)
		}
		if _, err := os.Stat(source); !os.IsNotExist(err) {
			t.Fatal("move left the source behind")
		}
		body, err := os.ReadFile(existing)
		if err != nil || string(body) != "new" {
			t.Fatalf("replaced body = %q %v", body, err)
		}
		old, err := os.ReadFile(filepath.Join(trashDir, "file.txt"))
		if err != nil || string(old) != "old" {
			t.Fatalf("trashed body = %q %v", old, err)
		}
	})

	t.Run("move across devices", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		dir := t.TempDir()
		forceExdev(t)
		source := filepath.Join(dir, "src", "file.txt")
		if err := os.MkdirAll(filepath.Dir(source), 0o755); err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, source, "new")
		target := filepath.Join(dir, "target")
		if err := os.Mkdir(target, 0o755); err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, filepath.Join(target, "file.txt"), "old")
		trashDir := filepath.Join(dir, "trash")
		if err := os.Mkdir(trashDir, 0o755); err != nil {
			t.Fatal(err)
		}
		fakeTrash(t, trashDir, nil)

		got, _, cross, apiErr := moveEntryChecked(testCtx, source, target, false, conflictReplace, "")
		if apiErr != nil || !cross {
			t.Fatalf("replace cross-device move = %q %v %+v", got, cross, apiErr)
		}
		if _, err := os.Stat(source); !os.IsNotExist(err) {
			t.Fatal("cross-device move left the source")
		}
		body, err := os.ReadFile(filepath.Join(target, "file.txt"))
		if err != nil || string(body) != "new" {
			t.Fatalf("replaced body = %q %v", body, err)
		}
		if old, err := os.ReadFile(filepath.Join(trashDir, "file.txt")); err != nil || string(old) != "old" {
			t.Fatalf("trashed body = %q %v", old, err)
		}
	})
}

func TestReplaceRefusesSameItem(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "file.txt")
	writeTestFile(t, source, "original")
	trashDir := filepath.Join(dir, "trash")
	if err := os.Mkdir(trashDir, 0o755); err != nil {
		t.Fatal(err)
	}
	called := false
	useFakeGio(t, func(ctx context.Context, args ...string) error {
		called = true
		return nil
	})

	if _, apiErr := copyEntryWithConflict(testCtx, source, dir, conflictReplace, ""); apiErr == nil || apiErr.Code != errBadTarget || apiErr.Message != msgSameItem {
		t.Fatalf("same-item copy error = %+v", apiErr)
	}
	if _, _, _, apiErr := moveEntryChecked(testCtx, source, dir, false, conflictReplace, ""); apiErr == nil || apiErr.Code != errBadTarget || apiErr.Message != msgSameItem {
		t.Fatalf("same-item move error = %+v", apiErr)
	}
	if called {
		t.Fatal("same-item replace called gio trash")
	}
	body, err := os.ReadFile(source)
	if err != nil || string(body) != "original" {
		t.Fatalf("source damaged: %q %v", body, err)
	}
}

func TestReplaceKeepsDestinationWhenTrashFails(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "src", "file.txt")
	if err := os.MkdirAll(filepath.Dir(source), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, source, "new")
	target := filepath.Join(dir, "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	existing := filepath.Join(target, "file.txt")
	writeTestFile(t, existing, "old")
	useFakeGio(t, func(context.Context, ...string) error { return errors.New("gio failed") })

	if _, apiErr := copyEntryWithConflict(testCtx, source, target, conflictReplace, ""); apiErr == nil {
		t.Fatal("replace succeeded when gio trash failed")
	}
	if _, _, _, apiErr := moveEntryChecked(testCtx, source, target, false, conflictReplace, ""); apiErr == nil {
		t.Fatal("move replace succeeded when gio trash failed")
	}
	if body, err := os.ReadFile(existing); err != nil || string(body) != "old" {
		t.Fatalf("destination changed after failed trash: %q %v", body, err)
	}
	if body, err := os.ReadFile(source); err != nil || string(body) != "new" {
		t.Fatalf("source changed after failed trash: %q %v", body, err)
	}
}

func TestHandlerConflictSkipResult(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "file.txt")
	writeTestFile(t, source, "new")
	target := filepath.Join(dir, "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(target, "file.txt"), "old")

	copyResult, apiErr := Handle(Request{Cmd: "copy", Path: source, Target: target, Conflict: conflictSkip})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if text, ok := copyResult.(string); !ok || text != "" {
		t.Fatalf("copy skip result = %#v", copyResult)
	}
	moveValue, apiErr := Handle(Request{Cmd: "move", Path: source, Target: target, Conflict: conflictSkip})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	moved, ok := moveValue.(moveResult)
	if !ok || moved.path != "" || moved.source != "" || moved.crossDevice {
		t.Fatalf("move skip result = %#v", moveValue)
	}
}

func TestKeepBothCustomNameCopy(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "src", "file.txt")
	if err := os.MkdirAll(filepath.Dir(source), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, source, "new")
	target := filepath.Join(dir, "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	existing := filepath.Join(target, "file.txt")
	writeTestFile(t, existing, "old")

	got, apiErr := copyEntryWithConflict(testCtx, source, target, conflictKeepBoth, "Renamed.txt")
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	want := filepath.Join(target, "Renamed.txt")
	if got != want {
		t.Fatalf("custom keep-both destination = %q, want %q", got, want)
	}
	body, err := os.ReadFile(want)
	if err != nil || string(body) != "new" {
		t.Fatalf("copied body = %q %v", body, err)
	}
	if kept, err := os.ReadFile(existing); err != nil || string(kept) != "old" {
		t.Fatalf("existing destination changed: %q %v", kept, err)
	}

	// An occupied chosen name is refused, not silently numbered or overwritten.
	if _, apiErr := copyEntryWithConflict(testCtx, source, target, conflictKeepBoth, "file.txt"); apiErr == nil || apiErr.Code != errExists || apiErr.Message != msgExists {
		t.Fatalf("occupied custom name error = %+v", apiErr)
	}
	if kept, err := os.ReadFile(existing); err != nil || string(kept) != "old" {
		t.Fatalf("existing destination changed after refusal: %q %v", kept, err)
	}
	for _, bad := range []string{"../escape", "a/b", ".", "..", " "} {
		if _, apiErr := copyEntryWithConflict(testCtx, source, target, conflictKeepBoth, bad); apiErr == nil || apiErr.Code != errBadName {
			t.Fatalf("bad custom name %q error = %+v", bad, apiErr)
		}
	}
	if _, apiErr := copyEntryWithConflict(testCtx, source, target, conflictSkip, "Ignored.txt"); apiErr == nil || apiErr.Code != errBadRequest || apiErr.Message != msgBadConflict {
		t.Fatalf("name with skip error = %+v", apiErr)
	}
}

func TestKeepBothCustomNameFolder(t *testing.T) {
	dir := t.TempDir()
	folder := filepath.Join(dir, "Foo")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(folder, "a.txt"), "child")

	got, apiErr := copyEntryWithConflict(testCtx, folder, dir, conflictKeepBoth, "Bar")
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	want := filepath.Join(dir, "Bar")
	if got != want {
		t.Fatalf("folder custom destination = %q, want %q", got, want)
	}
	if body, err := os.ReadFile(filepath.Join(want, "a.txt")); err != nil || string(body) != "child" {
		t.Fatalf("copied folder child = %q %v", body, err)
	}
	if _, err := os.Stat(filepath.Join(folder, "a.txt")); err != nil {
		t.Fatal("source folder changed")
	}
	if _, apiErr := copyEntryWithConflict(testCtx, folder, dir, conflictKeepBoth, "Foo"); apiErr == nil || apiErr.Code != errExists {
		t.Fatalf("occupied folder name error = %+v", apiErr)
	}
}

func TestKeepBothCustomNameMove(t *testing.T) {
	t.Run("same device", func(t *testing.T) {
		dir := t.TempDir()
		source := filepath.Join(dir, "src", "file.txt")
		if err := os.MkdirAll(filepath.Dir(source), 0o755); err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, source, "new")
		target := filepath.Join(dir, "target")
		if err := os.Mkdir(target, 0o755); err != nil {
			t.Fatal(err)
		}
		existing := filepath.Join(target, "file.txt")
		writeTestFile(t, existing, "old")

		got, _, cross, apiErr := moveEntryChecked(testCtx, source, target, false, conflictKeepBoth, "Moved.txt")
		if apiErr != nil || cross {
			t.Fatalf("custom move = %q %v %+v", got, cross, apiErr)
		}
		want := filepath.Join(target, "Moved.txt")
		if got != want {
			t.Fatalf("custom move destination = %q, want %q", got, want)
		}
		if _, err := os.Stat(source); !os.IsNotExist(err) {
			t.Fatal("moved source still exists")
		}
		if body, err := os.ReadFile(want); err != nil || string(body) != "new" {
			t.Fatalf("moved body = %q %v", body, err)
		}
		if kept, err := os.ReadFile(existing); err != nil || string(kept) != "old" {
			t.Fatalf("existing destination changed: %q %v", kept, err)
		}
	})

	t.Run("across devices", func(t *testing.T) {
		dir := t.TempDir()
		forceExdev(t)
		source := filepath.Join(dir, "src", "file.txt")
		if err := os.MkdirAll(filepath.Dir(source), 0o755); err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, source, "new")
		target := filepath.Join(dir, "target")
		if err := os.Mkdir(target, 0o755); err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, filepath.Join(target, "file.txt"), "old")

		got, _, cross, apiErr := moveEntryChecked(testCtx, source, target, false, conflictKeepBoth, "Cross.txt")
		if apiErr != nil || !cross {
			t.Fatalf("custom cross-device move = %q %v %+v", got, cross, apiErr)
		}
		want := filepath.Join(target, "Cross.txt")
		if got != want {
			t.Fatalf("custom cross-device destination = %q, want %q", got, want)
		}
		if _, err := os.Stat(source); !os.IsNotExist(err) {
			t.Fatal("cross-device move left the source")
		}
		if body, err := os.ReadFile(want); err != nil || string(body) != "new" {
			t.Fatalf("moved body = %q %v", body, err)
		}
	})
}

func TestHandlerConflictChosenName(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "src", "file.txt")
	if err := os.MkdirAll(filepath.Dir(source), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, source, "new")
	target := filepath.Join(dir, "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(target, "file.txt"), "old")

	result, apiErr := Handle(Request{Cmd: "copy", Path: source, Target: target, Conflict: conflictKeepBoth, Name: "Chosen.txt"})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	want := filepath.Join(target, "Chosen.txt")
	if text, ok := result.(string); !ok || text != want {
		t.Fatalf("copy chosen-name result = %#v, want %q", result, want)
	}
}

func TestKeepBothName(t *testing.T) {
	cases := []struct {
		name string
		n    int
		want string
	}{
		{"file.txt", 1, "file (1).txt"},
		{"archive.tar.gz", 2, "archive.tar (2).gz"},
		{".env", 1, ".env (1)"},
		{"folder", 1, "folder (1)"},
	}
	for _, tc := range cases {
		if got := keepBothName(tc.name, tc.n); got != tc.want {
			t.Errorf("keepBothName(%q, %d) = %q, want %q", tc.name, tc.n, got, tc.want)
		}
	}
	long := strings.Repeat("a", maxNameBytes)
	got := keepBothName(long, 1)
	if len(got) > maxNameBytes || !strings.HasSuffix(got, " (1)") {
		t.Errorf("long name = %q (len %d)", got, len(got))
	}
	multi := strings.Repeat("é", 127)
	got = keepBothName(multi, 1)
	if len(got) > maxNameBytes || !utf8.ValidString(got) || !strings.HasSuffix(got, " (1)") {
		t.Errorf("multibyte name = %q (len %d)", got, len(got))
	}
}

// An undo asks for the old name: a file that had to take another one on its way
// comes back as it was, or stays where it is when the name is taken again.
func TestMoveAndCopyUnderAName(t *testing.T) {
	dir := t.TempDir()
	here, there := filepath.Join(dir, "here"), filepath.Join(dir, "there")
	for path, words := range map[string]string{filepath.Join(here, "x.txt"): "mine", filepath.Join(there, "x.txt"): "theirs"} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(words), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	moved, _, _, apiErr := moveEntryChecked(testCtx, filepath.Join(here, "x.txt"), there, true, conflictKeepBoth, "")
	if apiErr != nil || filepath.Base(moved) != "x (1).txt" {
		t.Fatal(moved, apiErr)
	}
	for _, name := range []string{"../x.txt", "a/b", ".."} {
		if _, _, _, apiErr := moveEntryChecked(testCtx, moved, here, true, conflictRefuse, name); apiErr == nil || apiErr.Code != errBadName {
			t.Fatalf("%q: %v", name, apiErr)
		}
	}
	back, _, _, apiErr := moveEntryChecked(testCtx, moved, here, true, conflictRefuse, "x.txt")
	if apiErr != nil || back != filepath.Join(here, "x.txt") {
		t.Fatal(back, apiErr)
	}
	if _, apiErr := copyEntryWithConflict(testCtx, back, there, conflictRefuse, "x.txt"); apiErr == nil || apiErr.Code != errExists {
		t.Fatal("a taken name was not refused:", apiErr)
	}
	if words, _ := os.ReadFile(filepath.Join(there, "x.txt")); string(words) != "theirs" {
		t.Fatalf("written over: %s", words)
	}
	if again, apiErr := copyEntryWithConflict(testCtx, back, there, conflictRefuse, "x (1).txt"); apiErr != nil || filepath.Base(again) != "x (1).txt" {
		t.Fatal(again, apiErr)
	}
	// names nobody may type here, but that a file may have had
	for _, name := range []string{`a\b.txt`, "  "} {
		if _, _, _, apiErr := moveEntryChecked(testCtx, filepath.Join(there, "x (1).txt"), here, true, conflictRefuse, name); apiErr != nil {
			t.Fatalf("%q: %v", name, apiErr)
		}
		if _, _, _, apiErr := moveEntryChecked(testCtx, filepath.Join(here, name), there, true, conflictRefuse, "x (1).txt"); apiErr != nil {
			t.Fatalf("%q back: %v", name, apiErr)
		}
	}
}
