// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// An installed release keeps every moving part under these paths:
//
//	<root>/bin/ryofiles
//	<root>/share/ryofiles/VERSION
//	<root>/share/ryofiles/quickshell/shell.qml
//	<root>/share/ryofiles/backend/ryofiles-backend
//	<root>/share/ryofiles/updater/ryofiles-updater
//
// A swap replaces the whole root, so the layout is also the contract the
// staged tree must satisfy before it is allowed anywhere near the live copy.
const (
	appDir      = "share/ryofiles"
	versionFile = "VERSION"
)

// errSourceBuild means this process is not part of an installed release
// tree, so there is nothing it may replace.
var errSourceBuild = errors.New("not an installed release tree")

// errSystemInstall means the tree answers to the system or to another
// account. The swap renames the whole root, so a distro package's /usr must
// be refused even when a root process could write it.
var errSystemInstall = errors.New("not a per-user install tree")

// installRoot finds the tree a release was unpacked into. The launcher names
// it explicitly; without that, the updater's own position answers when it
// sits in the standard layout. A checkout fails both checks.
func installRoot() (string, error) {
	if override := strings.TrimSpace(os.Getenv(envInstallRoot)); override != "" {
		root := filepath.Clean(override)
		if resolved, err := filepath.EvalSymlinks(root); err == nil {
			root = resolved
		}
		if !looksInstalled(root) {
			return "", errSourceBuild
		}
		return root, nil
	}
	exe, err := os.Executable()
	if err != nil {
		return "", errSourceBuild
	}
	resolved, err := filepath.EvalSymlinks(exe)
	if err != nil {
		resolved = exe
	}
	// <root>/share/ryofiles/updater/ryofiles-updater
	root := filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(resolved))))
	if !looksInstalled(root) {
		return "", errSourceBuild
	}
	return root, nil
}

func looksInstalled(root string) bool {
	for _, rel := range []string{
		filepath.Join("bin", "ryofiles"),
		filepath.Join(appDir, versionFile),
		filepath.Join(appDir, "quickshell", "shell.qml"),
		filepath.Join(appDir, "backend", "ryofiles-backend"),
		filepath.Join(appDir, "updater", "ryofiles-updater"),
	} {
		info, err := os.Stat(filepath.Join(root, rel))
		if err != nil || !info.Mode().IsRegular() {
			return false
		}
	}
	return true
}

// installedVersion reads the version of the running tree.
func installedVersion(root string) (string, error) {
	data, err := os.ReadFile(filepath.Join(root, appDir, versionFile))
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(data)), nil
}

// systemInstall reports whether root is a tree the updater must never swap.
// The swap renames the whole root, so a package's /usr, /opt or /nix tree
// stays the package manager's even when a root process could write it. Only
// a tree inside the user's own home or data directory, owned by that user,
// is a candidate.
func systemInstall(root string) bool {
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return true
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); ok && int(stat.Uid) != os.Geteuid() {
		return true
	}
	// A tree staged with --prefix ~/.local has the same files, and swapping it
	// would delete everything else in ~/.local. Only our own folder is ours.
	if !strings.HasPrefix(filepath.Base(root), "ryofiles") {
		return true
	}
	return !insideDir(root, os.Getenv("HOME")) && !insideDir(root, dataHome())
}

// insideDir reports whether root is strictly inside parent. The parent
// itself is refused: renaming a home directory is never an update.
func insideDir(root, parent string) bool {
	if parent == "" {
		return false
	}
	parent = filepath.Clean(parent)
	if resolved, err := filepath.EvalSymlinks(parent); err == nil {
		parent = resolved
	}
	relative, err := filepath.Rel(parent, root)
	if err != nil || relative == "." {
		return false
	}
	return relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

// dataHome is the XDG data directory the tarball installer writes to.
func dataHome() string {
	if dir := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(dir) {
		return dir
	}
	home := os.Getenv("HOME")
	if home == "" {
		return ""
	}
	return filepath.Join(home, ".local", "share")
}

// writable reports whether the tree can be swapped. The swap renames the
// whole root, so the parent directory's write bit is the one that matters;
// the root itself must be readable and traversable.
func writable(root string) bool {
	if syscall.Access(filepath.Dir(root), 2) != nil { // W_OK
		return false
	}
	return syscall.Access(root, 5) == nil // R_OK | X_OK
}
