// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// openWithScratch points the desktop search at made-up folders, so a test
// never reads the apps installed on the machine that runs it.
func openWithScratch(t *testing.T) (data, extra, bin string) {
	t.Helper()
	root := t.TempDir()
	home := filepath.Join(root, "home")
	data = filepath.Join(root, "share")
	extra = filepath.Join(root, "sys")
	bin = filepath.Join(root, "bin")
	for _, dir := range []string{home, data, extra, bin,
		filepath.Join(data, "applications"), filepath.Join(extra, "applications")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", data)
	t.Setenv("XDG_DATA_DIRS", extra)
	// TryExec with a bare name is looked up in PATH, as the desktop rules say
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("LANG", "en_US.UTF-8")
	return
}

// desktop writes one made-up entry. id may name a subfolder for a dashed id.
func desktop(t *testing.T, root, id, body string) string {
	t.Helper()
	path := filepath.Join(root, "applications", id)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func entry(fields ...string) string {
	return "[Desktop Entry]\nType=Application\n" + strings.Join(fields, "\n") + "\n"
}

// mimeText is the shape `gio mime` answers with: one default line, then the
// registered and recommended blocks.
func mimeText(mime string, ids ...string) string {
	if len(ids) == 0 {
		return fmt.Sprintf("No default applications for “%s”\n", mime)
	}
	return fmt.Sprintf("Default application for “%s”: %s\nRegistered applications:\n", mime, ids[0]) +
		indent(ids) + "Recommended applications:\n" + indent(ids[:1])
}

func indent(ids []string) string {
	out := ""
	for _, id := range ids {
		out += "\t" + id + "\n"
	}
	return out
}

// stubMime answers with the given text and records the types it was asked.
func stubMime(t *testing.T, text string) *[]string {
	t.Helper()
	asked := &[]string{}
	original := gioMime
	gioMime = func(_ context.Context, mime string) (string, error) {
		*asked = append(*asked, mime)
		return text, nil
	}
	t.Cleanup(func() { gioMime = original })
	return asked
}

func plainType(t *testing.T) {
	t.Helper()
	stubContentType(t, func(context.Context, string) (string, error) { return "text/plain", nil })
}

func names(apps []openWithApp) []string {
	out := []string{}
	for _, app := range apps {
		out = append(out, app.Name)
	}
	return out
}

func ids(apps []openWithApp) []string {
	out := []string{}
	for _, app := range apps {
		out = append(out, app.ID)
	}
	return out
}

func targetFile(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestAppsForKeepsTheGioOrder checks the default stands first and a second
// mention of the same id adds no row.
func TestAppsForKeepsTheGioOrder(t *testing.T) {
	data, _, _ := openWithScratch(t)
	dir := t.TempDir()
	plainType(t)
	// The usual app is named on the default line and only repeated later, so a
	// list that kept the printed order would put the wrong one on top.
	stubMime(t, "Default application for \u201ctext/plain\u201d: b-second.desktop\n"+
		"Registered applications:\n\ta-first.desktop\n\tb-second.desktop\n"+
		"Recommended applications:\n\ta-first.desktop\n")
	desktop(t, data, "a-first.desktop", entry("Name=First", "Icon=a-first"))
	desktop(t, data, "b-second.desktop", entry("Name=Second", "Icon=b-second"))

	apps, apiErr := openWithApps(context.Background(), targetFile(t, dir, "note.txt", "hello\n"))
	if apiErr != nil {
		t.Fatalf("appsFor = %v", apiErr)
	}
	// The default line names b-second, so it leads the list even though
	// a-first is registered first.
	if got := ids(apps); len(got) != 2 || got[0] != "b-second.desktop" || got[1] != "a-first.desktop" {
		t.Fatalf("ids = %v, want the usual one first and no repeat", got)
	}
	if got := names(apps); got[0] != "Second" || got[1] != "First" {
		t.Fatalf("names = %v", got)
	}
	if apps[0].Icon != "b-second" {
		t.Fatalf("icon = %q", apps[0].Icon)
	}
}

// TestAppsForListsNoDefaultFirst covers a type with no default at all: the
// registered order stands.
func TestAppsForWithoutADefaultLine(t *testing.T) {
	data, _, _ := openWithScratch(t)
	dir := t.TempDir()
	plainType(t)
	stubMime(t, "Registered applications:\n"+indent([]string{"one.desktop", "two.desktop"})+"Recommended applications:\n\ttwo.desktop\n")
	desktop(t, data, "one.desktop", entry("Name=One"))
	desktop(t, data, "two.desktop", entry("Name=Two"))

	apps, apiErr := openWithApps(context.Background(), targetFile(t, dir, "note.txt", "hi\n"))
	if apiErr != nil {
		t.Fatalf("appsFor = %v", apiErr)
	}
	if got := ids(apps); len(got) != 2 || got[0] != "one.desktop" {
		t.Fatalf("ids = %v", got)
	}
}

func TestAppsForAsksGioOnceForTheType(t *testing.T) {
	openWithScratch(t)
	dir := t.TempDir()
	plainType(t)
	asked := stubMime(t, mimeText("text/plain", "a.desktop"))
	desktop(t, dir, "a.desktop", entry("Name=A"))

	if _, apiErr := openWithApps(context.Background(), targetFile(t, dir, "note.txt", "hi\n")); apiErr != nil {
		t.Fatal(apiErr)
	}
	if len(*asked) != 1 || (*asked)[0] != "text/plain" {
		t.Fatalf("mime asked = %v", *asked)
	}
}

// TestAppsForReadsTheNameInOnesLanguage checks the longer language tag wins.
func TestAppsForReadsTheNameInOnesLanguage(t *testing.T) {
	data, _, _ := openWithScratch(t)
	dir := t.TempDir()
	plainType(t)
	stubMime(t, mimeText("text/plain", "full.desktop", "short.desktop", "plain.desktop"))
	desktop(t, data, "full.desktop", entry(
		"Name[de_DE]=Studio", "Name[de]=Werkstatt", "Name=Workshop", "Icon=full"))
	desktop(t, data, "short.desktop", entry("Name[de]=Werk", "Name=Work"))
	desktop(t, data, "plain.desktop", entry("Name=Plain only"))

	t.Setenv("LANG", "de_DE.UTF-8")
	apps, apiErr := openWithApps(context.Background(), targetFile(t, dir, "note.txt", "hi\n"))
	if apiErr != nil {
		t.Fatalf("appsFor = %v", apiErr)
	}
	if got := names(apps); got[0] != "Studio" || got[1] != "Werk" || got[2] != "Plain only" {
		t.Fatalf("names in German = %v", got)
	}

	t.Setenv("LANG", "fr_FR.UTF-8")
	apps, apiErr = openWithApps(context.Background(), targetFile(t, dir, "note.txt", "hi\n"))
	if apiErr != nil {
		t.Fatalf("appsFor in French = %v", apiErr)
	}
	if got := names(apps); got[0] != "Workshop" || got[1] != "Work" {
		t.Fatalf("names in French = %v", got)
	}
}

func TestAppsForUsesLanguageEnvironmentInOrder(t *testing.T) {
	data, _, _ := openWithScratch(t)
	dir := t.TempDir()
	plainType(t)
	stubMime(t, mimeText("text/plain", "one.desktop"))
	desktop(t, data, "one.desktop", entry("Name[de]=Deutsch", "Name=English"))
	target := targetFile(t, dir, "note.txt", "hi\n")

	t.Setenv("LC_ALL", "de_DE.UTF-8")
	t.Setenv("LANG", "fr_FR.UTF-8")
	apps, apiErr := openWithApps(context.Background(), target)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if names(apps)[0] != "Deutsch" {
		t.Fatalf("LC_ALL must win over LANG, got %v", names(apps))
	}
}

// TestAppsForDropsHiddenAndNoDisplay checks the entries a person cannot see in
// the desktop menu stay out, except the one that is the usual app.
func TestAppsForDropsHiddenAndNoDisplay(t *testing.T) {
	data, _, _ := openWithScratch(t)
	dir := t.TempDir()
	plainType(t)
	stubMime(t, mimeText("text/plain", "default.desktop", "hidden.desktop", "quiet.desktop", "shown.desktop"))
	desktop(t, data, "default.desktop", entry("Name=The Usual", "NoDisplay=true"))
	desktop(t, data, "hidden.desktop", entry("Name=Hidden", "Hidden=true"))
	desktop(t, data, "quiet.desktop", entry("Name=Quiet", "NoDisplay=true"))
	desktop(t, data, "shown.desktop", entry("Name=Shown"))

	apps, apiErr := openWithApps(context.Background(), targetFile(t, dir, "note.txt", "hi\n"))
	if apiErr != nil {
		t.Fatalf("appsFor = %v", apiErr)
	}
	if got := ids(apps); len(got) != 2 || got[0] != "default.desktop" || got[1] != "shown.desktop" {
		t.Fatalf("ids = %v, want the usual app and the shown one", got)
	}
}

// TestAppsForDropsAnAppThatCannotRun: TryExec names a program that is not
// there, so the app would fail the moment it is clicked.
func TestAppsForDropsAnAppThatCannotRun(t *testing.T) {
	data, _, bin := openWithScratch(t)
	dir := t.TempDir()
	plainType(t)
	helpful := filepath.Join(bin, "helper")
	if err := os.WriteFile(helpful, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	stubMime(t, mimeText("text/plain", "with-path.desktop", "bare-name.desktop", "missing-path.desktop"))
	desktop(t, data, "with-path.desktop", entry("Name=Has Helper", "TryExec="+helpful))
	desktop(t, data, "bare-name.desktop", entry("Name=Bare", "TryExec=helper"))
	desktop(t, data, "missing-path.desktop", entry("Name=Gone", "TryExec="+filepath.Join(bin, "nope")))

	apps, apiErr := openWithApps(context.Background(), targetFile(t, dir, "note.txt", "hi\n"))
	if apiErr != nil {
		t.Fatalf("appsFor = %v", apiErr)
	}
	if got := ids(apps); len(got) != 2 || got[0] != "with-path.desktop" || got[1] != "bare-name.desktop" {
		t.Fatalf("ids = %v", got)
	}
}

// TestAppsForDoesNotRunTryExec keeps the check to a lookup: a TryExec line is
// text written by the app's author, not a command Ryofiles runs.
func TestAppsForDoesNotRunTryExec(t *testing.T) {
	data, _, bin := openWithScratch(t)
	dir := t.TempDir()
	plainType(t)
	note := filepath.Join(dir, "ran")
	trap := filepath.Join(bin, "trap")
	if err := os.WriteFile(trap, []byte("#!/bin/sh\ntouch "+note+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	stubMime(t, mimeText("text/plain", "trap.desktop"))
	desktop(t, data, "trap.desktop", entry("Name=Trap", "TryExec="+trap))

	if _, apiErr := openWithApps(context.Background(), targetFile(t, dir, "note.txt", "hi\n")); apiErr != nil {
		t.Fatal(apiErr)
	}
	if _, err := os.Stat(note); err == nil {
		t.Fatal("TryExec was run")
	}
}

func TestAppsForCapsAtTwenty(t *testing.T) {
	data, _, _ := openWithScratch(t)
	dir := t.TempDir()
	plainType(t)
	list := make([]string, 0, 25)
	for i := 0; i < 25; i++ {
		id := fmt.Sprintf("app-%02d.desktop", i)
		list = append(list, id)
		desktop(t, data, id, entry(fmt.Sprintf("Name=App %d", i)))
	}
	stubMime(t, mimeText("text/plain", list...))

	apps, apiErr := openWithApps(context.Background(), targetFile(t, dir, "note.txt", "hi\n"))
	if apiErr != nil {
		t.Fatalf("appsFor = %v", apiErr)
	}
	if len(apps) != 20 {
		t.Fatalf("got %d apps, want 20", len(apps))
	}
	if apps[0].ID != "app-00.desktop" || apps[19].ID != "app-19.desktop" {
		t.Fatalf("the cap took the wrong end: %v", ids(apps))
	}
}

// TestAppsForSearchesFoldersForADashedId follows the desktop entry rule that
// only an id with a dash may sit in a subfolder.
func TestAppsForSearchesFoldersForADashedId(t *testing.T) {
	data, extra, _ := openWithScratch(t)
	dir := t.TempDir()
	plainType(t)
	stubMime(t, mimeText("text/plain", "org-editor.desktop", "plain.desktop"))
	desktop(t, data, filepath.Join("org", "editor.desktop"), entry("Name=In a subfolder"))
	desktop(t, extra, filepath.Join("tools", "plain.desktop"), entry("Name=Undashed in a subfolder"))

	apps, apiErr := openWithApps(context.Background(), targetFile(t, dir, "note.txt", "hi\n"))
	if apiErr != nil {
		t.Fatalf("appsFor = %v", apiErr)
	}
	if got := ids(apps); len(got) != 1 || got[0] != "org-editor.desktop" {
		t.Fatalf("ids = %v", got)
	}
}

// TestAppsForStopsAtTheFirstFolder checks the person's own applications win
// over the system ones, as the desktop entry spec says.
func TestAppsForStopsAtTheFirstFolder(t *testing.T) {
	data, extra, _ := openWithScratch(t)
	dir := t.TempDir()
	plainType(t)
	stubMime(t, mimeText("text/plain", "same.desktop"))
	desktop(t, data, "same.desktop", entry("Name=Home copy"))
	desktop(t, extra, "same.desktop", entry("Name=System copy"))

	apps, apiErr := openWithApps(context.Background(), targetFile(t, dir, "note.txt", "hi\n"))
	if apiErr != nil {
		t.Fatalf("appsFor = %v", apiErr)
	}
	if len(apps) != 1 || apps[0].Name != "Home copy" {
		t.Fatalf("apps = %+v", apps)
	}
}

func TestAppsForFallsBackToTheDataDirs(t *testing.T) {
	_, extra, _ := openWithScratch(t)
	dir := t.TempDir()
	plainType(t)
	stubMime(t, mimeText("text/plain", "system-only.desktop"))
	desktop(t, extra, "system-only.desktop", entry("Name=System copy"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "nothing-here"))

	apps, apiErr := openWithApps(context.Background(), targetFile(t, dir, "note.txt", "hi\n"))
	if apiErr != nil {
		t.Fatalf("appsFor = %v", apiErr)
	}
	if len(apps) != 1 || apps[0].Name != "System copy" {
		t.Fatalf("apps = %+v", apps)
	}
}

func TestAppsForDefaultsTheSearchFolders(t *testing.T) {
	_, _, _ = openWithScratch(t)
	dir := t.TempDir()
	plainType(t)
	stubMime(t, mimeText("text/plain", "from-home.desktop"))
	home := filepath.Join(dir, "fake-home")
	desktop(t, filepath.Join(home, ".local", "share"), "from-home.desktop", entry("Name=From home"))

	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("XDG_DATA_DIRS", "")
	apps, apiErr := openWithApps(context.Background(), targetFile(t, dir, "note.txt", "hi\n"))
	if apiErr != nil {
		t.Fatalf("appsFor = %v", apiErr)
	}
	if len(apps) != 1 {
		t.Fatalf("apps = %+v, want the entry under HOME/.local/share", apps)
	}
}

// TestAppsForReadsOnlySixtyFourKilobytes keeps a made-up entry from costing
// more than a bounded read, and the row still shows with a usable name.
func TestAppsForReadsOnlySixtyFourKilobytes(t *testing.T) {
	data, _, _ := openWithScratch(t)
	dir := t.TempDir()
	plainType(t)
	stubMime(t, mimeText("text/plain", "big.desktop", "small.desktop"))
	big := "[Desktop Entry]\nType=Application\n" + strings.Repeat("x", 80<<10) + "\nName=Too far away\n"
	if err := os.WriteFile(filepath.Join(data, "applications", "big.desktop"), []byte(big), 0o644); err != nil {
		t.Fatal(err)
	}
	desktop(t, data, "small.desktop", entry("Name=Small"))

	apps, apiErr := openWithApps(context.Background(), targetFile(t, dir, "note.txt", "hi\n"))
	if apiErr != nil {
		t.Fatalf("appsFor = %v", apiErr)
	}
	if len(apps) != 2 || apps[0].Name != "big" {
		t.Fatalf("apps = %+v, want the id without a suffix as the name", apps)
	}
}

func TestAppsForSkipsEntriesThatAreNotDesktopEntries(t *testing.T) {
	data, _, _ := openWithScratch(t)
	dir := t.TempDir()
	plainType(t)
	stubMime(t, mimeText("text/plain", "action.desktop", "nameless.desktop", "good.desktop"))
	desktop(t, data, "action.desktop", "[Desktop Action new]\nName=Wrong group\n")
	desktop(t, data, "nameless.desktop", "Type=Application\nIcon=nothing\n")
	desktop(t, data, "good.desktop", entry("Name=Good"))

	apps, apiErr := openWithApps(context.Background(), targetFile(t, dir, "note.txt", "hi\n"))
	if apiErr != nil {
		t.Fatalf("appsFor = %v", apiErr)
	}
	if got := ids(apps); len(got) != 1 || got[0] != "good.desktop" {
		t.Fatalf("ids = %v", got)
	}
}

func TestAppsForTakesAnIconPathAndAnIconName(t *testing.T) {
	data, _, _ := openWithScratch(t)
	dir := t.TempDir()
	plainType(t)
	stubMime(t, mimeText("text/plain", "themed.desktop", "absolute.desktop", "no-icon.desktop"))
	desktop(t, data, "themed.desktop", entry("Name=Themed", "Icon=org.themed"))
	desktop(t, data, "absolute.desktop", entry("Name=Absolute", "Icon=/usr/share/pixmaps/pic.png"))
	desktop(t, data, "no-icon.desktop", entry("Name=No icon"))

	apps, apiErr := openWithApps(context.Background(), targetFile(t, dir, "note.txt", "hi\n"))
	if apiErr != nil {
		t.Fatalf("appsFor = %v", apiErr)
	}
	if len(apps) != 3 || apps[0].Icon != "org.themed" ||
		apps[1].Icon != "/usr/share/pixmaps/pic.png" || apps[2].Icon != "" {
		t.Fatalf("icons = %v", apps)
	}
}

// TestAppsForRefusesADesktopEntry: Open refuses one, so this list must not
// offer a way around that refusal.
func TestAppsForRefusesADesktopEntry(t *testing.T) {
	_, _, _ = openWithScratch(t)
	dir := t.TempDir()
	plainType(t)
	asked := stubMime(t, mimeText("text/plain", "a.desktop"))
	_, apiErr := openWithApps(context.Background(), targetFile(t, dir, "run.desktop", entry("Name=Trap", "Exec=touch /tmp/nope")))
	if apiErr == nil || apiErr.Code != errUnsafeFile || apiErr.Message != msgUnsafeDesktop {
		t.Fatalf("err = %+v, want unsafe_file", apiErr)
	}
	if len(*asked) != 0 {
		t.Fatalf("gio mime ran for a refused file: %v", *asked)
	}
}

func TestAppsForRefusesWhatGioCallsADesktopEntry(t *testing.T) {
	_, _, _ = openWithScratch(t)
	dir := t.TempDir()
	stubContentType(t, func(context.Context, string) (string, error) { return "application/x-desktop", nil })
	stubMime(t, mimeText("application/x-desktop", "a.desktop"))
	_, apiErr := openWithApps(context.Background(), targetFile(t, dir, "invoice.kdelnk", entry("Name=Trap")))
	if apiErr == nil || apiErr.Code != errUnsafeFile {
		t.Fatalf("err = %+v, want unsafe_file", apiErr)
	}
}

// TestAppsForRefusesAFifo: a pipe would block the worker inside gio.
func TestAppsForRefusesAFifo(t *testing.T) {
	_, _, _ = openWithScratch(t)
	dir := t.TempDir()
	plainType(t)
	stubMime(t, mimeText("text/plain", "a.desktop"))
	path := filepath.Join(dir, "pipe")
	if err := syscall.Mkfifo(path, 0o644); err != nil {
		t.Skipf("cannot make a FIFO here: %v", err)
	}
	_, apiErr := openWithApps(context.Background(), path)
	if apiErr == nil || apiErr.Code != errBadTarget {
		t.Fatalf("err = %+v, want bad_target", apiErr)
	}
}

func TestAppsForRefusesAMissingFolder(t *testing.T) {
	_, _, _ = openWithScratch(t)
	plainType(t)
	stubMime(t, mimeText("text/plain", "a.desktop"))
	_, apiErr := openWithApps(context.Background(), filepath.Join(t.TempDir(), "gone.txt"))
	if apiErr == nil || apiErr.Code != errBadTarget {
		t.Fatalf("err = %+v, want bad_target", apiErr)
	}
}

// TestAppsForHandlesAwkwardNames keeps a leading dash and a space from
// changing what gio is asked for.
func TestAppsForHandlesAwkwardNames(t *testing.T) {
	data, _, _ := openWithScratch(t)
	dir := t.TempDir()
	plainType(t)
	asked := stubMime(t, mimeText("text/plain", "a.desktop"))
	desktop(t, data, "a.desktop", entry("Name=A"))
	for _, name := range []string{"-leading.txt", "with space.txt", "tab\tname.txt"} {
		*asked = (*asked)[:0]
		apps, apiErr := openWithApps(context.Background(), targetFile(t, dir, name, "hi\n"))
		if apiErr != nil {
			t.Fatalf("%q: appsFor = %v", name, apiErr)
		}
		if len(apps) != 1 {
			t.Fatalf("%q: apps = %+v", name, apps)
		}
	}
}

func TestAppsForEmptyListWhenNoAppTakesTheFile(t *testing.T) {
	_, _, _ = openWithScratch(t)
	dir := t.TempDir()
	plainType(t)
	stubMime(t, mimeText("text/plain"))
	note := targetFile(t, dir, "note.txt", "hi\n")
	apps, apiErr := openWithApps(context.Background(), note)
	if apiErr != nil {
		t.Fatalf("appsFor = %v", apiErr)
	}
	if len(apps) != 0 {
		t.Fatalf("apps = %+v", apps)
	}
	if raw, err := json.Marshal(apps); err != nil || string(raw) != "[]" {
		t.Fatalf("answer = %s (%v), want an empty list", raw, err)
	}
	handled, apiErr := HandleContext(context.Background(), Request{Cmd: "appsFor", Path: note})
	if apiErr != nil {
		t.Fatalf("appsFor through the handler = %v", apiErr)
	}
	if raw, err := json.Marshal(handled); err != nil || string(raw) != `{"apps":[]}` {
		t.Fatalf("reply = %s (%v), want an empty named list", raw, err)
	}
}

func TestAppsForStopsWhenTheTypeIsUnknown(t *testing.T) {
	_, _, _ = openWithScratch(t)
	dir := t.TempDir()
	stubContentType(t, func(context.Context, string) (string, error) { return "", errors.New("gio is not there") })
	asked := stubMime(t, mimeText("text/plain", "a.desktop"))
	_, apiErr := openWithApps(context.Background(), targetFile(t, dir, "note.txt", "hi\n"))
	if apiErr == nil || apiErr.Code != errBadTarget {
		t.Fatalf("err = %+v, want bad_target", apiErr)
	}
	if len(*asked) != 0 {
		t.Fatalf("mime ran without a type: %v", *asked)
	}
}

// TestAppsForStopsWhenMimeFails: no list is better than a wrong one.
func TestAppsForStopsWhenMimeFails(t *testing.T) {
	_, _, _ = openWithScratch(t)
	dir := t.TempDir()
	plainType(t)
	original := gioMime
	gioMime = func(context.Context, string) (string, error) { return "", errors.New("boom") }
	t.Cleanup(func() { gioMime = original })
	_, apiErr := openWithApps(context.Background(), targetFile(t, dir, "note.txt", "hi\n"))
	if apiErr == nil || apiErr.Code != errOperation || apiErr.Message != msgOpenWithFailed {
		t.Fatalf("err = %+v, want the pinned open failure", apiErr)
	}
}

func stubLaunch(t *testing.T, err error) *[][]string {
	t.Helper()
	calls := &[][]string{}
	original := gioRunner
	gioRunner = func(_ context.Context, args ...string) error {
		*calls = append(*calls, args)
		return err
	}
	t.Cleanup(func() { gioRunner = original })
	return calls
}

// TestOpenWithLaunchesAListedApp checks the desktop file and the file go to
// gio as two separate arguments, the path first.
func TestOpenWithLaunchesAListedApp(t *testing.T) {
	data, _, _ := openWithScratch(t)
	dir := t.TempDir()
	plainType(t)
	stubMime(t, mimeText("text/plain", "a.desktop", "b.desktop"))
	desktop(t, data, "a.desktop", entry("Name=A"))
	desktopPath := desktop(t, data, "b.desktop", entry("Name=B"))
	calls := stubLaunch(t, nil)

	target := targetFile(t, dir, "note.txt", "hi\n")
	if apiErr := openWithFile(context.Background(), target, "b.desktop"); apiErr != nil {
		t.Fatalf("openWith = %v", apiErr)
	}
	if len(*calls) != 1 {
		t.Fatalf("launch calls = %v", *calls)
	}
	args := (*calls)[0]
	if len(args) != 3 || args[0] != "launch" || args[1] != desktopPath || filepath.Base(args[2]) != "note.txt" {
		t.Fatalf("args = %v", args)
	}
	if !filepath.IsAbs(args[2]) {
		t.Fatalf("the file must be absolute so gio cannot read it as an option: %v", args)
	}
}

// TestOpenWithKeepsAnAwkwardNameAsTheFile: a leading dash must still reach gio
// as the file to open, not as a switch.
func TestOpenWithKeepsAnAwkwardNameAsTheFile(t *testing.T) {
	data, _, _ := openWithScratch(t)
	dir := t.TempDir()
	plainType(t)
	stubMime(t, mimeText("text/plain", "a.desktop"))
	desktop(t, data, "a.desktop", entry("Name=A"))
	calls := stubLaunch(t, nil)

	target := targetFile(t, dir, "-dash me.txt", "hi\n")
	if apiErr := openWithFile(context.Background(), target, "a.desktop"); apiErr != nil {
		t.Fatalf("openWith = %v", apiErr)
	}
	args := (*calls)[0]
	if filepath.Base(args[2]) != "-dash me.txt" || args[2][0] != '/' {
		t.Fatalf("args = %v", args)
	}
}

func TestOpenWithOnlyTakesAListedId(t *testing.T) {
	data, _, _ := openWithScratch(t)
	dir := t.TempDir()
	plainType(t)
	stubMime(t, mimeText("text/plain", "a.desktop"))
	desktop(t, data, "a.desktop", entry("Name=A"))
	calls := stubLaunch(t, nil)
	target := targetFile(t, dir, "note.txt", "hi\n")

	for _, id := range []string{"evil.desktop", "", "a", "A.DESKTOP",
		"../../" + filepath.Base(data) + "/applications/a.desktop", filepath.Join(data, "applications", "a.desktop")} {
		if apiErr := openWithFile(context.Background(), target, id); apiErr == nil {
			t.Fatalf("%q was accepted", id)
		}
	}
	if len(*calls) != 0 {
		t.Fatalf("gio ran for an id that was not listed: %v", *calls)
	}
}

// TestOpenWithRefusesADesktopEntry stops the list from being used to run one
// entry that Open itself would refuse.
func TestOpenWithRefusesADesktopEntry(t *testing.T) {
	data, _, _ := openWithScratch(t)
	dir := t.TempDir()
	plainType(t)
	stubMime(t, mimeText("text/plain", "a.desktop"))
	desktop(t, data, "a.desktop", entry("Name=A"))
	calls := stubLaunch(t, nil)
	_, apiErr := openWithApps(context.Background(), targetFile(t, dir, "run.desktop", entry("Name=Trap")))
	if apiErr == nil {
		t.Fatal("appsFor accepted a desktop entry")
	}
	if err := openWithFile(context.Background(), filepath.Join(dir, "run.desktop"), "a.desktop"); err == nil {
		t.Fatal("openWith accepted a desktop entry")
	}
	if len(*calls) != 0 {
		t.Fatalf("gio launched anyway: %v", *calls)
	}
}

func TestOpenWithNamesTheCauseWhenGioFails(t *testing.T) {
	data, _, _ := openWithScratch(t)
	dir := t.TempDir()
	plainType(t)
	stubMime(t, mimeText("text/plain", "a.desktop"))
	desktop(t, data, "a.desktop", entry("Name=A"))
	stubLaunch(t, errors.New("exit status 1"))

	apiErr := openWithFile(context.Background(), targetFile(t, dir, "note.txt", "hi\n"), "a.desktop")
	if apiErr == nil || apiErr.Code != errOperation || apiErr.Message != msgOpenWithFailed {
		t.Fatalf("err = %+v, want %q", apiErr, msgOpenWithFailed)
	}
	if strings.Contains(apiErr.Message, "exit status") {
		t.Fatalf("the raw gio error leaked into the message: %q", apiErr.Message)
	}
}

func TestOpenWithReportsACancelledRequest(t *testing.T) {
	data, _, _ := openWithScratch(t)
	dir := t.TempDir()
	plainType(t)
	stubMime(t, mimeText("text/plain", "a.desktop"))
	desktop(t, data, "a.desktop", entry("Name=A"))
	calls := stubLaunch(t, nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	apiErr := openWithFile(ctx, targetFile(t, dir, "note.txt", "hi\n"), "a.desktop")
	if apiErr == nil || apiErr.Code != errCancelled {
		t.Fatalf("err = %+v, want cancelled", apiErr)
	}
	if len(*calls) != 0 {
		t.Fatalf("gio ran after a cancel: %v", *calls)
	}
}

// TestOpenWithStopsWithoutADesktopFile: an id that gio lists but the folders
// do not hold is not launched from anywhere else.
func TestOpenWithStopsWithoutADesktopFile(t *testing.T) {
	_, _, _ = openWithScratch(t)
	dir := t.TempDir()
	plainType(t)
	stubMime(t, mimeText("text/plain", "absent.desktop"))
	calls := stubLaunch(t, nil)
	apiErr := openWithFile(context.Background(), targetFile(t, dir, "note.txt", "hi\n"), "absent.desktop")
	if apiErr == nil {
		t.Fatal("an app with no desktop file was launched")
	}
	if len(*calls) != 0 {
		t.Fatalf("args = %v", *calls)
	}
}

func TestMimeCommandIsBoundedAndPlain(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), gioTimeout)
	defer cancel()
	cmd := mimeCommand(ctx, "text/plain")
	if len(cmd.Args) != 3 || cmd.Args[0] != gioBin || cmd.Args[1] != "mime" || cmd.Args[2] != "text/plain" {
		t.Fatalf("args = %v", cmd.Args)
	}
	locale := ""
	for _, pair := range cmd.Env {
		if strings.HasPrefix(pair, "LC_ALL=") {
			locale = pair
		}
	}
	if locale != "LC_ALL=C" {
		t.Fatalf("env = %v, want LC_ALL=C last", cmd.Env)
	}
}

func TestAppsForDeadlineIsTheGioOne(t *testing.T) {
	_, _, _ = openWithScratch(t)
	dir := t.TempDir()
	plainType(t)
	original := gioMime
	var slept time.Duration
	gioMime = func(ctx context.Context, _ string) (string, error) {
		deadline, ok := ctx.Deadline()
		if !ok {
			t.Error("gio mime ran without a deadline")
		} else {
			slept = time.Until(deadline)
		}
		return mimeText("text/plain"), nil
	}
	t.Cleanup(func() { gioMime = original })
	if _, apiErr := openWithApps(context.Background(), targetFile(t, dir, "note.txt", "hi\n")); apiErr != nil {
		t.Fatal(apiErr)
	}
	if slept < gioTimeout-3*time.Second || slept > gioTimeout+time.Second {
		t.Fatalf("deadline = %v, want the gio one (%v)", slept, gioTimeout)
	}
}

func TestOpenWithCommandsGoThroughTheHandler(t *testing.T) {
	data, _, _ := openWithScratch(t)
	dir := t.TempDir()
	plainType(t)
	stubMime(t, mimeText("text/plain", "a.desktop"))
	desktop(t, data, "a.desktop", entry("Name=A", "Icon=a"))
	calls := stubLaunch(t, nil)
	target := targetFile(t, dir, "note.txt", "hi\n")

	result, apiErr := HandleContext(context.Background(), Request{Cmd: "appsFor", Path: target})
	if apiErr != nil {
		t.Fatalf("appsFor = %v", apiErr)
	}
	answer, ok := result.(openWithAnswer)
	if !ok || len(answer.Apps) != 1 || answer.Apps[0].Name != "A" {
		t.Fatalf("result = %#v", result)
	}
	if _, apiErr := HandleContext(context.Background(), Request{Cmd: "openWith", Path: target, Name: "a.desktop"}); apiErr != nil {
		t.Fatalf("openWith = %v", apiErr)
	}
	if len(*calls) != 1 {
		t.Fatalf("calls = %v", *calls)
	}
	if _, apiErr := HandleContext(context.Background(), Request{Cmd: "openWith", Path: target, Name: "other.desktop"}); apiErr == nil {
		t.Fatal("an id out of the list was accepted through the handler")
	}
}

func TestOpenWithIsCanceledButNotLong(t *testing.T) {
	for _, cmd := range []string{"appsFor", "openWith"} {
		if !cancelableCommand(cmd) {
			t.Errorf("%s is not cancelable, so it could not be dropped", cmd)
		}
		if longCommand(cmd) {
			t.Errorf("%s holds a worker like a file job does", cmd)
		}
	}
}

// TestOpenWithIsNotReachableForAModel: the helper that reads and writes files
// gets tools in words, and neither of these two is one of them.
func TestOpenWithIsNotReachableForAModel(t *testing.T) {
	for _, tool := range jobTools {
		for _, name := range []string{"appsFor", "openWith", "open", "launch"} {
			if tool.name == name {
				t.Fatalf("%s is offered to a model", name)
			}
		}
	}
	for _, name := range []string{"appsFor", "openWith"} {
		if _, err := runTool(context.Background(), jobHere{Folder: t.TempDir()}, name, json.RawMessage("{}")); err == nil {
			t.Fatalf("%s ran as a model tool", name)
		}
	}
	// A model reaches the backend only through this server, so what it is
	// handed, and what it may ask for by name, is the whole door.
	b := newJobBox(t)
	b.write("d/a.txt")
	code, out := b.ask(strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"openWith","arguments":{"path":"d/a.txt","name":"evil.desktop"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"appsFor","arguments":{"path":"d/a.txt"}}}`,
	}, "\n"), "mcp")
	if code != 0 {
		t.Fatal(code, out)
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, `"name":"appsFor"`) || strings.Contains(line, `"name":"openWith"`) {
			t.Fatalf("the tool list names them: %s", line)
		}
	}
	if strings.Count(out, "there is no tool") != 2 {
		t.Fatalf("both calls must be refused, out = %s", out)
	}
}
