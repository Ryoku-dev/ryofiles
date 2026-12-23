// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fixture is one installed release tree and one local release server. Every
// test starts from the same 0.13.0 tree and publishes whatever it needs.
type fixture struct {
	t         *testing.T
	root      string
	server    *httptest.Server
	published string
	tarball   []byte
	sumBody   []byte
	releases  []*releaseInfo
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	// A real tarball install sits inside the user's data directory; the
	// fixture must too, or the per-user tree guard refuses it.
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	root := filepath.Join(home, ".local", "share", "ryofiles")
	writeInstallTree(t, root, "0.13.0")
	t.Setenv(envInstallRoot, root)

	originalMarker := nixosMarker
	originalAPI := releaseAPI
	originalAPIClient, originalAssetClient := apiClient, assetClient
	originalAllowed, originalRename := assetURLAllowed, renameEntry
	t.Cleanup(func() {
		nixosMarker = originalMarker
		releaseAPI = originalAPI
		apiClient, assetClient = originalAPIClient, originalAssetClient
		assetURLAllowed, renameEntry = originalAllowed, originalRename
	})
	nixosMarker = filepath.Join(t.TempDir(), "absent")

	f := &fixture{t: t, root: root}
	f.server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.server.Close)
	releaseAPI = f.server.URL
	apiClient, assetClient = f.server.Client(), f.server.Client()
	// The real gate is tested on its own; the fixture speaks plain HTTP on
	// loopback, which the production allowlist must refuse.
	assetURLAllowed = func(*url.URL) bool { return true }
	return f
}

func (f *fixture) serve(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/releases":
		if err := json.NewEncoder(w).Encode(f.releases); err != nil {
			f.t.Errorf("write releases: %v", err)
		}
	case "/asset/archive":
		w.Write(f.tarball)
	case "/asset/sha":
		if f.sumBody != nil {
			w.Write(f.sumBody)
			return
		}
		sum := sha256.Sum256(f.tarball)
		fmt.Fprintf(w, "%s  %s\n", hex.EncodeToString(sum[:]), tarballName(f.published))
	default:
		http.NotFound(w, r)
	}
}

func (f *fixture) releaseFor(version string) *releaseInfo {
	return &releaseInfo{
		Tag: "v" + version,
		Assets: []releaseAsset{
			{Name: tarballName(version), Size: int64(len(f.tarball)), URL: f.server.URL + "/asset/archive"},
			{Name: tarballName(version) + ".sha256", Size: 200, URL: f.server.URL + "/asset/sha"},
		},
	}
}

func (f *fixture) publish(version string) {
	f.published = version
	f.tarball = buildTarball(f.t, version, nil)
	f.sumBody = nil
	f.releases = []*releaseInfo{f.releaseFor(version)}
}

// add publishes another release beside the ones already listed. The fixture
// serves only one download body, so the newest added release is the one an
// apply can install.
func (f *fixture) add(version string, prerelease, draft bool) {
	f.published = version
	f.tarball = buildTarball(f.t, version, nil)
	f.sumBody = nil
	release := f.releaseFor(version)
	release.Prerelease = prerelease
	release.Draft = draft
	f.releases = append(f.releases, release)
}

func (f *fixture) publishArchive(version string, archive []byte) {
	f.published = version
	f.tarball = archive
	f.sumBody = nil
	f.releases = []*releaseInfo{f.releaseFor(version)}
}

func writeInstallTree(t *testing.T, root, version string) {
	t.Helper()
	files := map[string]string{
		"bin/ryofiles": "#!/bin/sh\nold launcher\n",
		filepath.Join(appDir, "quickshell", "shell.qml"):     "// old shell\n",
		filepath.Join(appDir, "backend", "ryofiles-backend"): "old backend\n",
		filepath.Join(appDir, "updater", "ryofiles-updater"): "old updater\n",
		filepath.Join(appDir, versionFile):                   version + "\n",
	}
	for rel, content := range files {
		target := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			t.Fatal(err)
		}
		mode := os.FileMode(0o644)
		if strings.HasSuffix(rel, "ryofiles") || strings.Contains(rel, "backend") || strings.Contains(rel, "updater") {
			mode = 0o755
		}
		if err := os.WriteFile(target, []byte(content), mode); err != nil {
			t.Fatal(err)
		}
	}
}

func buildTarball(t *testing.T, version string, extra map[string]string) []byte {
	t.Helper()
	files := map[string]string{
		"bin/ryofiles":                                       "#!/bin/sh\nnew launcher\n",
		filepath.Join(appDir, versionFile):                   version + "\n",
		filepath.Join(appDir, "quickshell", "shell.qml"):     "// new shell\n",
		filepath.Join(appDir, "backend", "ryofiles-backend"): "new backend\n",
		filepath.Join(appDir, "updater", "ryofiles-updater"): "new updater\n",
		"marker.txt": "updated\n",
	}
	for name, content := range extra {
		files[name] = content
	}
	return tarBytes(t, version, files)
}

func tarBytes(t *testing.T, version string, files map[string]string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	compressed := gzip.NewWriter(&buffer)
	writer := tar.NewWriter(compressed)
	for name, content := range files {
		mode := int64(0o644)
		if strings.HasSuffix(name, "ryofiles") || strings.Contains(name, "backend") || strings.Contains(name, "updater") {
			mode = 0o755
		}
		header := &tar.Header{
			Name:     "ryofiles-" + version + "/" + name,
			Mode:     mode,
			Size:     int64(len(content)),
			Typeflag: tar.TypeReg,
		}
		if err := writer.WriteHeader(header); err != nil {
			t.Fatal(err)
		}
		if _, err := writer.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := compressed.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func checkResultOf(t *testing.T, value any) checkResult {
	t.Helper()
	result, ok := value.(checkResult)
	if !ok {
		t.Fatalf("result is %T, want checkResult", value)
	}
	return result
}

func assertNoLeftovers(t *testing.T, parent string) {
	t.Helper()
	entries, err := os.ReadDir(parent)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".ryofiles-") {
			t.Errorf("leftover update path %q", entry.Name())
		}
	}
}

func TestCheckWithoutReleaseIsQuiet(t *testing.T) {
	newFixture(t)
	value, fail := runCheck(context.Background())
	if fail != nil {
		t.Fatalf("check failed: %+v", fail)
	}
	result := checkResultOf(t, value)
	if result.Update || result.Current != "0.13.0" || result.Remote != "0.13.0" {
		t.Fatalf("result = %+v", result)
	}
}

func TestCheckSeesNewerRelease(t *testing.T) {
	f := newFixture(t)
	f.publish("0.14.0")
	value, fail := runCheck(context.Background())
	if fail != nil {
		t.Fatalf("check failed: %+v", fail)
	}
	result := checkResultOf(t, value)
	if !result.Update || result.Current != "0.13.0" || result.Remote != "0.14.0" {
		t.Fatalf("result = %+v", result)
	}
}

// Every 0.x release is published as a GitHub pre-release, and /releases/latest
// would hide all of them. The list is the channel, so a pre-release must be
// picked exactly like a normal one.
func TestCheckUsesNewestPrerelease(t *testing.T) {
	f := newFixture(t)
	f.publish("0.14.0")
	f.add("0.15.0", true, false)
	value, fail := runCheck(context.Background())
	if fail != nil {
		t.Fatalf("check failed: %+v", fail)
	}
	result := checkResultOf(t, value)
	if !result.Update || result.Remote != "0.15.0" {
		t.Fatalf("result = %+v", result)
	}
}

func TestCheckSkipsDraftAndBadTags(t *testing.T) {
	f := newFixture(t)
	f.publish("0.14.0")
	f.add("0.16.0", true, true)
	f.releases = append(f.releases, &releaseInfo{Tag: "nightly"})
	value, fail := runCheck(context.Background())
	if fail != nil {
		t.Fatalf("check failed: %+v", fail)
	}
	result := checkResultOf(t, value)
	if !result.Update || result.Remote != "0.14.0" {
		t.Fatalf("result = %+v", result)
	}
}

func TestCheckIgnoresOldAndSameVersions(t *testing.T) {
	for _, version := range []string{"0.13.0", "0.12.9"} {
		t.Run(version, func(t *testing.T) {
			f := newFixture(t)
			f.publish(version)
			value, fail := runCheck(context.Background())
			if fail != nil {
				t.Fatalf("check failed: %+v", fail)
			}
			if result := checkResultOf(t, value); result.Update {
				t.Fatalf("result = %+v", result)
			}
		})
	}
}

func TestCheckRefusesSourceBuild(t *testing.T) {
	newFixture(t)
	t.Setenv(envInstallRoot, "")
	_, fail := runCheck(context.Background())
	if fail == nil || fail.code != codeSourceBuild {
		t.Fatalf("failure = %+v", fail)
	}
}

func TestCheckRefusesReadOnlyInstall(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	f := newFixture(t)
	parent := filepath.Dir(f.root)
	if err := os.Chmod(parent, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(parent, 0o755) })
	_, fail := runCheck(context.Background())
	if fail == nil || fail.code != codeNotWritable {
		t.Fatalf("failure = %+v", fail)
	}
}

func TestCheckRefusesSystemInstall(t *testing.T) {
	f := newFixture(t)
	// The same tree, but no longer inside the running user's home: this is
	// the /usr shape, and a swap would rename it away.
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", "")
	_, fail := runCheck(context.Background())
	if fail == nil || fail.code != codeSystemInstall {
		t.Fatalf("failure = %+v", fail)
	}
	if version, _ := installedVersion(f.root); version != "0.13.0" {
		t.Fatalf("installed version = %q", version)
	}
}

func TestSystemInstallBoundaries(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", "")
	tree := filepath.Join(home, ".local", "share", "ryofiles")
	writeInstallTree(t, tree, "0.13.0")
	if systemInstall(tree) {
		t.Fatal("a tree inside the user's data directory was refused")
	}
	shared := filepath.Join(home, ".local")
	writeInstallTree(t, shared, "0.13.0")
	if !systemInstall(shared) {
		t.Fatal("a prefix shared with other programs was allowed as an install root")
	}
	if !systemInstall(home) {
		t.Fatal("the home directory itself was allowed as an install root")
	}
	outside := filepath.Join(t.TempDir(), "usr")
	writeInstallTree(t, outside, "0.13.0")
	if !systemInstall(outside) {
		t.Fatal("a tree outside the user's directories was allowed")
	}
}

func TestApplyDownloadsAndSwaps(t *testing.T) {
	f := newFixture(t)
	f.publish("0.14.0")
	value, fail := runApply(context.Background())
	if fail != nil {
		t.Fatalf("apply failed: %+v", fail)
	}
	if result := checkResultOf(t, value); !result.Update || result.Remote != "0.14.0" {
		t.Fatalf("result = %+v", result)
	}
	version, err := installedVersion(f.root)
	if err != nil {
		t.Fatal(err)
	}
	if version != "0.14.0" {
		t.Fatalf("installed version = %q", version)
	}
	data, err := os.ReadFile(filepath.Join(f.root, "marker.txt"))
	if err != nil || string(data) != "updated\n" {
		t.Fatalf("marker = %q, %v", data, err)
	}
	state := readState()
	if state.State != stateDone || state.From != "0.13.0" || state.To != "0.14.0" {
		t.Fatalf("state = %+v", state)
	}
	assertNoLeftovers(t, filepath.Dir(f.root))
}

func TestApplyWithoutUpdateIsDone(t *testing.T) {
	newFixture(t)
	value, fail := runApply(context.Background())
	if fail != nil {
		t.Fatalf("apply failed: %+v", fail)
	}
	if result := checkResultOf(t, value); result.Update {
		t.Fatalf("result = %+v", result)
	}
	state := readState()
	if state.State != stateDone || state.From != "0.13.0" || state.To != "" {
		t.Fatalf("state = %+v", state)
	}
}

func TestChecksumMismatchChangesNothing(t *testing.T) {
	f := newFixture(t)
	f.publish("0.14.0")
	f.sumBody = []byte(strings.Repeat("0", 64) + "  " + tarballName("0.14.0") + "\n")
	_, fail := runApply(context.Background())
	if fail == nil || fail.code != codeChecksum {
		t.Fatalf("failure = %+v", fail)
	}
	if version, _ := installedVersion(f.root); version != "0.13.0" {
		t.Fatalf("installed version = %q", version)
	}
	if _, err := os.Stat(filepath.Join(f.root, "marker.txt")); !os.IsNotExist(err) {
		t.Fatalf("marker exists after a failed update: %v", err)
	}
	state := readState()
	if state.State != stateFailed || state.Code != codeChecksum {
		t.Fatalf("state = %+v", state)
	}
	assertNoLeftovers(t, filepath.Dir(f.root))
}

func TestTraversalArchiveIsRefused(t *testing.T) {
	f := newFixture(t)
	malicious := tarBytes(t, "0.14.0", map[string]string{"../../evil.txt": "evil\n"})
	f.publishArchive("0.14.0", malicious)
	_, fail := runApply(context.Background())
	if fail == nil || fail.code != codeUnpack {
		t.Fatalf("failure = %+v", fail)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(f.root), "evil.txt")); !os.IsNotExist(err) {
		t.Fatalf("traversal file exists: %v", err)
	}
	if version, _ := installedVersion(f.root); version != "0.13.0" {
		t.Fatalf("installed version = %q", version)
	}
	assertNoLeftovers(t, filepath.Dir(f.root))
}

func TestLinkInArchiveIsRefused(t *testing.T) {
	f := newFixture(t)
	var buffer bytes.Buffer
	compressed := gzip.NewWriter(&buffer)
	writer := tar.NewWriter(compressed)
	header := &tar.Header{Name: "ryofiles-0.14.0/sneaky", Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd", Mode: 0o777}
	if err := writer.WriteHeader(header); err != nil {
		t.Fatal(err)
	}
	writer.Close()
	compressed.Close()
	f.publishArchive("0.14.0", buffer.Bytes())
	_, fail := runApply(context.Background())
	if fail == nil || fail.code != codeUnpack {
		t.Fatalf("failure = %+v", fail)
	}
}

func TestDirectoryDataInArchiveIsRefused(t *testing.T) {
	var raw bytes.Buffer
	writer := tar.NewWriter(&raw)
	header := &tar.Header{Name: "ryofiles-0.14.0/unexpected", Mode: 0o755, Size: 1}
	if err := writer.WriteHeader(header); err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	archiveBytes := raw.Bytes()
	archiveBytes[156] = tar.TypeDir
	for index := 148; index < 156; index++ {
		archiveBytes[index] = ' '
	}
	checksum := 0
	for _, value := range archiveBytes[:512] {
		checksum += int(value)
	}
	copy(archiveBytes[148:156], fmt.Sprintf("%06o\x00 ", checksum))

	var buffer bytes.Buffer
	compressed := gzip.NewWriter(&buffer)
	if _, err := compressed.Write(archiveBytes); err != nil {
		t.Fatal(err)
	}
	if err := compressed.Close(); err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	archive := filepath.Join(dir, "directory-data.tar.gz")
	if err := os.WriteFile(archive, buffer.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := unpackRelease(archive, filepath.Join(dir, "out")); err == nil {
		t.Fatal("archive directory with data was accepted")
	}
}

func TestUnpackBoundsTotalDecompressedArchive(t *testing.T) {
	rawGzip := tarBytes(t, "0.14.0", map[string]string{"small.txt": "ok\n"})
	compressed, err := gzip.NewReader(bytes.NewReader(rawGzip))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(compressed)
	if err != nil {
		t.Fatal(err)
	}
	if err := compressed.Close(); err != nil {
		t.Fatal(err)
	}
	raw = append(raw, bytes.Repeat([]byte("x"), 2048)...)

	var expanded bytes.Buffer
	writer := gzip.NewWriter(&expanded)
	if _, err := writer.Write(raw); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	archive := filepath.Join(dir, "oversized-expanded.tar.gz")
	if err := os.WriteFile(archive, expanded.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := unpackReleaseWithLimit(archive, filepath.Join(dir, "out"), int64(len(raw)-2048)); err == nil {
		t.Fatal("archive larger than the decompressed limit was accepted")
	}
}

func TestMissingChecksumAssetIsBadRelease(t *testing.T) {
	f := newFixture(t)
	f.publish("0.14.0")
	f.releases[0].Assets = f.releases[0].Assets[:1]
	_, fail := runApply(context.Background())
	if fail == nil || fail.code != codeBadRelease {
		t.Fatalf("failure = %+v", fail)
	}
}

func TestSwapFailureRestoresOldTree(t *testing.T) {
	f := newFixture(t)
	f.publish("0.14.0")
	calls := 0
	renameEntry = func(oldpath, newpath string) error {
		calls++
		if calls == 2 {
			return errors.New("injected rename failure")
		}
		return os.Rename(oldpath, newpath)
	}
	_, fail := runApply(context.Background())
	if fail == nil || fail.code != codeInstallFailed {
		t.Fatalf("failure = %+v", fail)
	}
	if version, _ := installedVersion(f.root); version != "0.13.0" {
		t.Fatalf("installed version = %q", version)
	}
	if _, err := os.Stat(filepath.Join(f.root, "marker.txt")); !os.IsNotExist(err) {
		t.Fatalf("marker exists after a failed swap: %v", err)
	}
	assertNoLeftovers(t, filepath.Dir(f.root))
}

func TestApplyLockRejectsSecondRun(t *testing.T) {
	newFixture(t)
	release, err := acquireLock()
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	_, fail := runApply(context.Background())
	if fail == nil || fail.code != codeBusy {
		t.Fatalf("failure = %+v", fail)
	}
}

func TestStatusAckLifecycle(t *testing.T) {
	newFixture(t)
	if state := readState(); state.State != stateNone {
		t.Fatalf("initial state = %+v", state)
	}
	if err := writeState(UpdateState{State: stateStaged, From: "0.13.0", To: "0.14.0"}); err != nil {
		t.Fatal(err)
	}
	state := readState()
	if state.State != stateStaged || state.To != "0.14.0" || state.AtUnix == 0 {
		t.Fatalf("state = %+v", state)
	}
	if err := clearState(); err != nil {
		t.Fatal(err)
	}
	if state := readState(); state.State != stateNone {
		t.Fatalf("ack left state = %+v", state)
	}
	if err := clearState(); err != nil {
		t.Fatalf("second ack: %v", err)
	}
}

func TestReleaseURLGate(t *testing.T) {
	allowed := []string{
		"https://api.github.com/repos/clem612/ryofiles/releases?per_page=100",
		"https://github.com/clem612/ryofiles/releases/download/v0.14.0/ryofiles-0.14.0-x86_64.tar.gz",
		"https://objects.githubusercontent.com/github-production-release-asset-2e65be/x",
		"https://release-assets.githubusercontent.com/github-production-release-asset/x",
	}
	for _, address := range allowed {
		parsed, err := url.Parse(address)
		if err != nil {
			t.Fatal(err)
		}
		if !releaseURLAllowed(parsed) {
			t.Errorf("%s was refused", address)
		}
	}
	refused := []string{
		"http://github.com/x",
		"https://evil.example/x",
		"https://github.com.evil.example/x",
		"https://github.com:8443/x",
		"https://raw.githubusercontent.com/x",
	}
	for _, address := range refused {
		parsed, err := url.Parse(address)
		if err != nil {
			t.Fatal(err)
		}
		if releaseURLAllowed(parsed) {
			t.Errorf("%s was allowed", address)
		}
	}
}

func TestVersionOrdering(t *testing.T) {
	for _, valid := range []string{"0.13.0", "1.0.0", "10.20.30"} {
		if _, ok := parseVersion(valid); !ok {
			t.Errorf("%q was refused", valid)
		}
	}
	for _, invalid := range []string{"", "0.13", "0.13.0.1", "v0.13.0", "0.13.x", "0..1", "0.13.-1"} {
		if _, ok := parseVersion(invalid); ok {
			t.Errorf("%q was accepted", invalid)
		}
	}
	newer, _ := parseVersion("0.14.0")
	older, _ := parseVersion("0.13.9")
	if !newer.newerThan(older) || older.newerThan(newer) {
		t.Fatal("version ordering is wrong")
	}
	same, _ := parseVersion("0.13.9")
	if same.newerThan(older) {
		t.Fatal("equal versions compare as newer")
	}
	if text, ok := versionFromTag("v0.14.0"); !ok || text != "0.14.0" {
		t.Fatalf("tag parse = %q, %v", text, ok)
	}
	if _, ok := versionFromTag("0.14.0"); ok {
		t.Fatal("tag without v was accepted")
	}
}

func TestParseChecksum(t *testing.T) {
	digest := strings.Repeat("ab", 32)
	got, name, err := parseChecksum([]byte(digest + "  ryofiles-0.14.0-x86_64.tar.gz\n"))
	if err != nil || got != digest || name != "ryofiles-0.14.0-x86_64.tar.gz" {
		t.Fatalf("parse = %q, %q, %v", got, name, err)
	}
	if _, _, err := parseChecksum(nil); err == nil {
		t.Fatal("empty checksum was accepted")
	}
	if _, _, err := parseChecksum([]byte("not-a-checksum")); err == nil {
		t.Fatal("short checksum was accepted")
	}
	if _, _, err := parseChecksum([]byte(strings.Repeat("z", 64))); err == nil {
		t.Fatal("non-hex checksum was accepted")
	}
}
