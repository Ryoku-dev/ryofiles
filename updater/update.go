// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
)

// checkResult is the answer to one poll. Versions, not commit ids: a release
// is what the updater installs, so that is what the window names.
type checkResult struct {
	Update  bool   `json:"update"`
	Current string `json:"current"`
	Remote  string `json:"remote"`
}

// inspect runs every gate check and apply share, then asks GitHub for the
// latest release. It never writes anything, so a poll can never disturb a
// running copy, a partial download or the installed tree.
func inspect(ctx context.Context) (*updateInfo, *failure) {
	if _, err := os.Stat(nixosMarker); err == nil {
		return nil, &failure{codeNixos, "the flake owns updates on NixOS"}
	}
	root, err := installRoot()
	if err != nil {
		return nil, &failure{codeSourceBuild, err.Error()}
	}
	if systemInstall(root) {
		return nil, &failure{codeSystemInstall, "the install tree is not under your home directory"}
	}
	if !writable(root) {
		return nil, &failure{codeNotWritable, "the install directory is not writable"}
	}
	if _, err := statePath(); err != nil {
		return nil, &failure{codeNoRuntimeDir, err.Error()}
	}
	currentText, err := installedVersion(root)
	if err != nil {
		return nil, &failure{codeBadInstall, err.Error()}
	}
	current, ok := parseVersion(currentText)
	if !ok {
		return nil, &failure{codeBadInstall, "VERSION is not a version"}
	}
	release, absent, err := fetchLatest(ctx)
	if err != nil {
		return nil, &failure{codeNetwork, err.Error()}
	}
	info := &updateInfo{root: root, current: currentText, remote: currentText}
	if absent || release == nil {
		return info, nil
	}
	remoteText, ok := versionFromTag(release.Tag)
	if !ok {
		return nil, &failure{codeBadRelease, "release tag is not a version"}
	}
	// Pre-releases are the channel while the app is 0.x, so only a draft is
	// refused. fetchLatest already filters both, but a future caller must not
	// install a draft by accident.
	if release.Draft {
		return nil, &failure{codeBadRelease, "release is a draft"}
	}
	remote, _ := parseVersion(remoteText)
	if !remote.newerThan(current) {
		return info, nil
	}
	asset, ok := findAsset(release, tarballName(remoteText))
	if !ok {
		return nil, &failure{codeBadRelease, "release has no asset for this machine"}
	}
	sum, ok := findAsset(release, tarballName(remoteText)+".sha256")
	if !ok {
		return nil, &failure{codeBadRelease, "release has no checksum asset"}
	}
	info.remote = remoteText
	info.asset = asset
	info.sum = sum
	return info, nil
}

// runCheck answers one poll without writing anything.
func runCheck(ctx context.Context) (any, *failure) {
	info, fail := inspect(ctx)
	if fail != nil {
		return nil, fail
	}
	return checkResult{Update: info.pending(), Current: info.current, Remote: info.remote}, nil
}

// runApply downloads, verifies, unpacks and swaps one release. Order matters:
// every step that can fail happens before the live tree moves, and the swap
// keeps the previous tree until the new one is in place and verified. The
// frontend launches this detached, because the swap makes the shell reload
// the QML that started it.
func runApply(ctx context.Context) (any, *failure) {
	release, err := acquireLock()
	if err != nil {
		return nil, &failure{codeBusy, err.Error()}
	}
	defer release()

	info, fail := inspect(ctx)
	if fail != nil {
		failApply(fail)
		return nil, fail
	}
	if !info.pending() {
		writeState(UpdateState{State: stateDone, From: info.current})
		return checkResult{Update: false, Current: info.current, Remote: info.remote}, nil
	}
	writeState(UpdateState{State: stateStaged, From: info.current, To: info.remote})

	stage, err := os.MkdirTemp(filepath.Dir(info.root), ".ryofiles-update-")
	if err != nil {
		fail := &failure{codeInstallFailed, err.Error()}
		failApply(fail)
		return nil, fail
	}
	defer os.RemoveAll(stage)

	if fail := downloadRelease(ctx, info, stage); fail != nil {
		failApply(fail)
		return nil, fail
	}
	if fail := installRelease(info, stage); fail != nil {
		failApply(fail)
		return nil, fail
	}
	writeState(UpdateState{State: stateDone, From: info.current, To: info.remote})
	return checkResult{Update: true, Current: info.current, Remote: info.remote}, nil
}

// downloadRelease fetches the checksum first, then the archive, and refuses
// the archive unless its size and SHA-256 both match the published release.
func downloadRelease(ctx context.Context, info *updateInfo, stage string) *failure {
	body, status, err := getBounded(ctx, apiClient, info.sum.URL, checksumMaxBytes, "")
	if err != nil {
		return &failure{codeNetwork, err.Error()}
	}
	if status != http.StatusOK {
		return &failure{codeBadRelease, fmt.Sprintf("checksum answered %d", status)}
	}
	want, name, err := parseChecksum(body)
	if err != nil {
		return &failure{codeBadRelease, err.Error()}
	}
	if name != "" && name != info.asset.Name {
		return &failure{codeBadRelease, "checksum names another file"}
	}
	archive := filepath.Join(stage, tarballName(info.remote))
	size, err := downloadToFile(ctx, info.asset.URL, archive, archiveMaxBytes)
	if err != nil {
		return &failure{codeNetwork, err.Error()}
	}
	if info.asset.Size > 0 && size != info.asset.Size {
		return &failure{codeChecksum, "download size does not match the release"}
	}
	got, err := fileSHA256(archive)
	if err != nil {
		return &failure{codeChecksum, err.Error()}
	}
	if got != want {
		return &failure{codeChecksum, "download does not match its checksum"}
	}
	return nil
}

// installRelease unpacks the verified archive and swaps it into place.
func installRelease(info *updateInfo, stage string) *failure {
	top, err := unpackRelease(filepath.Join(stage, tarballName(info.remote)), stage)
	if err != nil {
		return &failure{codeUnpack, err.Error()}
	}
	if top != "ryofiles-"+info.remote {
		return &failure{codeUnpack, "release directory is named for another version"}
	}
	if err := swapInstall(info.root, filepath.Join(stage, top), info.remote); err != nil {
		return &failure{codeInstallFailed, err.Error()}
	}
	return nil
}

// failApply records the failure for whichever frontend instance reads the
// state next. A state channel that is itself broken has no reader to inform;
// the envelope on stdout is the last resort.
func failApply(fail *failure) {
	writeState(UpdateState{State: stateFailed, Code: fail.code, Error: fail.detail})
}
