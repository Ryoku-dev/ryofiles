// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"io/fs"
	"path/filepath"
	"strings"
)

// Kind is a coarse file class. The frontend maps it to an icon from the live
// icon theme; the backend never makes GUI decisions.
type Kind string

const (
	KindDir      Kind = "dir"
	KindFile     Kind = "file"
	KindLink     Kind = "link"
	KindText     Kind = "text"
	KindImage    Kind = "image"
	KindAudio    Kind = "audio"
	KindVideo    Kind = "video"
	KindArchive  Kind = "archive"
	KindDocument Kind = "document"
)

// Entry is one row in a directory listing. LinkKind is a display hint for a
// link's target: the row itself is still KindLink, and LinkKind only picks the
// base icon drawn under the link badge.
type Entry struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	Kind     Kind   `json:"kind"`
	LinkKind Kind   `json:"linkKind,omitempty"`
	Relative string `json:"relative,omitempty"`
	Modified int64  `json:"modified,omitempty"`
}

// ListResult is the reply to listDir. Dated means every entry has Modified, in
// Unix seconds; it is 0 for one that could not be read.
type ListResult struct {
	Path    string  `json:"path"`
	Entries []Entry `json:"entries"`
	Dated   bool    `json:"dated,omitempty"`
	Stamp   string  `json:"stamp,omitempty"`
}

// SearchResult is the reply to search. Truncated means the result cap or the
// visited-entry cap stopped the walk; ContentSkipped counts files too large
// for content search.
type SearchResult struct {
	Path           string  `json:"path"`
	Entries        []Entry `json:"entries"`
	Truncated      bool    `json:"truncated"`
	ContentSkipped int     `json:"contentSkipped"`
}

// FileStat is metadata for one path. Times are Unix seconds so the frontend
// can format them in the user's locale. A link keeps its own metadata, and
// Target/TargetKind describe what it points at without opening anything.
type FileStat struct {
	Path        string `json:"path"`
	Kind        string `json:"kind"`
	Size        int64  `json:"size"`
	Modified    int64  `json:"modified"`
	Owner       string `json:"owner"`
	Group       string `json:"group"`
	Permissions string `json:"permissions"`
	Mode        int    `json:"mode"`
	Files       int    `json:"files"`
	Folders     int    `json:"folders"`
	Target      string `json:"target,omitempty"`
	TargetKind  string `json:"targetKind,omitempty"`
	// Type is what a listing calls the kind of a plain file.
	Type string `json:"type,omitempty"`
	// Disk tells file systems apart: a move inside one is a rename.
	Disk  uint64 `json:"disk,omitempty"`
	Error string `json:"error,omitempty"`
	// OriginalPath is where an item of the Trash came from.
	OriginalPath string `json:"originalPath,omitempty"`
}

// StatResult is the reply to a batched stat request.
type StatResult struct {
	Stats []FileStat `json:"stats"`
}

// FolderSize is the recursive size of one directory. Counts cover every
// descendant, unlike the immediate counts in FileStat.
type FolderSize struct {
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	Files   int    `json:"files"`
	Folders int    `json:"folders"`
	Error   string `json:"error,omitempty"`
}

// FolderSizeResult is the reply to a batched folderSize request.
type FolderSizeResult struct {
	Sizes []FolderSize `json:"sizes"`
}

// StartPathResult is the folder the frontend opens with. The backend picks it
// so the XDG and fallback rules stay with the other path policy.
type StartPathResult struct {
	Path    string            `json:"path"`
	Folders map[string]string `json:"folders"`
	// a picture can be made the wallpaper here
	Wallpaper bool `json:"wallpaper"`
}

// CancelResult tells the frontend whether the cancel actually stopped work.
type CancelResult struct {
	Stopped bool `json:"stopped"`
}

// ThumbnailResult is the reply to a thumbnail request. File is a local path
// to a generated PNG in the bounded cache.
type ThumbnailResult struct {
	Path string `json:"path"`
	File string `json:"file"`
}

// ExifInfo is the subset of EXIF metadata the preview pane shows. Orientation
// is 1 to 8 and defaults to 1 when no usable tag exists.
type ExifInfo struct {
	Make        string `json:"make"`
	Model       string `json:"model"`
	Date        string `json:"date"`
	Orientation int    `json:"orientation"`
}

// MediaInfoResult is the reply to mediaInfo. Zero values mean the field is
// unknown for this file, never an invented value.
type MediaInfoResult struct {
	Path     string   `json:"path"`
	Width    int      `json:"width"`
	Height   int      `json:"height"`
	Duration float64  `json:"duration"`
	Exif     ExifInfo `json:"exif"`
}

// apiVersion goes up with every command that is added or changes its shape,
// together with the one in quickshell/lib/protocol.js. A window that meets an
// older backend can then say so instead of failing piece by piece.
const apiVersion = 8

// PingResult is the reply to ping.
type PingResult struct {
	Pong bool `json:"pong"`
	API  int  `json:"api"`
	// Window is the token the window's plans are asked under.
	Window string `json:"window,omitempty"`
}

// PermissionsResult is the reply to setPermissions with the resulting mode
// read back from disk.
type PermissionsResult struct {
	Path        string `json:"path"`
	Permissions string `json:"permissions"`
	Mode        int    `json:"mode"`
}

var kindByExtension = map[string]Kind{
	".txt": KindText, ".md": KindText, ".log": KindText, ".json": KindText,
	".yaml": KindText, ".yml": KindText, ".toml": KindText, ".csv": KindText,
	// SVG stays a plain file. Qt's SVG decoder can follow external
	// references, so we never hand SVG bytes to an image decoder.
	".png": KindImage, ".jpg": KindImage, ".jpeg": KindImage, ".gif": KindImage,
	".webp": KindImage, ".bmp": KindImage, ".avif": KindImage,
	".mp3": KindAudio, ".flac": KindAudio, ".ogg": KindAudio, ".wav": KindAudio,
	".m4a": KindAudio, ".opus": KindAudio,
	".mp4": KindVideo, ".mkv": KindVideo, ".webm": KindVideo, ".avi": KindVideo,
	".mov": KindVideo,
	".zip": KindArchive, ".tar": KindArchive, ".gz": KindArchive, ".7z": KindArchive,
	".rar": KindArchive, ".xz": KindArchive, ".zst": KindArchive, ".bz2": KindArchive,
	".tgz": KindArchive, ".tbz2": KindArchive, ".txz": KindArchive, ".tzst": KindArchive,
	".lz4": KindArchive, ".lzma": KindArchive, ".cab": KindArchive, ".cpio": KindArchive,
	".pdf": KindDocument,
}

// kindOf is pure: no filesystem calls, no MIME database, no stat. A link is
// reported as a link even when it points at a directory, and it is never
// followed here.
func kindOf(entry fs.DirEntry) Kind {
	mode := entry.Type()
	if entry.IsDir() {
		mode |= fs.ModeDir
	}
	return kindOfModeName(mode, entry.Name())
}

// kindOfModeName is kindOf with the two facts a walk already has, so a reader
// of a folder needs no entry of its own. A link is a link whatever it points at.
func kindOfModeName(mode fs.FileMode, name string) Kind {
	if mode&fs.ModeSymlink != 0 {
		return KindLink
	}
	if mode.IsDir() {
		return KindDir
	}
	return kindOfName(name)
}

func kindOfName(name string) Kind {
	if kind, ok := kindByExtension[strings.ToLower(filepath.Ext(name))]; ok {
		return kind
	}
	return KindFile
}
