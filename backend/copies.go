// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"crypto/sha256"
	"io"
	"os"
	"slices"
	"strings"
	"syscall"
)

const (
	copiesLeast = 1 << 20 // smaller ones give nothing back
	copiesHead  = 64 << 10
	copiesMost  = 200 // groups told of
	copiesEach  = 50  // files told of in each
)

// CopyGroup is one content that lies on the disk more than once, the oldest
// file first. Size is that of one of them.
type CopyGroup struct {
	Size  int64       `json:"size"`
	Files []SpaceFile `json:"files"`
}

// CopiesResult is the reply to copies. Spare is what all but one of each take.
type CopiesResult struct {
	Path   string      `json:"path"`
	Spare  int64       `json:"spare"`
	Groups []CopyGroup `json:"groups"`
}

// copiesIn finds files that are the same byte for byte. Hidden folders and those
// that programs fill are left alone: what lies there twice is meant to.
func copiesIn(ctx context.Context, path string) (CopiesResult, *APIError) {
	walk := newSpaceWalk(ctx)
	walk.alike = map[int64][]SpaceFile{}
	clean, _, apiErr := walk.start(path)
	if apiErr != nil {
		return CopiesResult{}, apiErr
	}
	// The first bytes tell most apart. What is left has to be read whole.
	var close []CopyGroup
	var total int64
	for size, files := range walk.alike {
		if len(files) < 2 {
			continue
		}
		for _, group := range sameContent(ctx, files, size, copiesHead, nil) {
			close = append(close, CopyGroup{Size: size, Files: group})
			total += size * int64(len(group))
		}
	}
	far := progressOf(ctx)
	far.total.Store(total)
	result := CopiesResult{Path: clean, Groups: []CopyGroup{}}
	for _, group := range close {
		for _, files := range sameContent(ctx, group.Files, group.Size, group.Size, far) {
			slices.SortFunc(files, func(a, b SpaceFile) int {
				return compareSpace(b.Modified, a.Modified, a.Path, b.Path)
			})
			result.Spare += group.Size * int64(len(files)-1)
			result.Groups = append(result.Groups, CopyGroup{Size: group.Size, Files: files})
		}
	}
	if ctx.Err() != nil {
		return CopiesResult{}, apiError(errCancelled, msgCancelled)
	}
	slices.SortFunc(result.Groups, func(a, b CopyGroup) int {
		return compareSpace(a.Size*int64(len(a.Files)-1), b.Size*int64(len(b.Files)-1), a.Files[0].Path, b.Files[0].Path)
	})
	result.Groups = result.Groups[:min(copiesMost, len(result.Groups))]
	for i := range result.Groups {
		files := result.Groups[i].Files
		files = files[:min(copiesEach, len(files))]
		for n := range files {
			files[n].Path = walk.named(files[n].Path)
		}
		result.Groups[i].Files = files
	}
	return result, nil
}

// sameContent sorts files by their first bytes and gives the groups of two and
// more. A file that cannot be read, or is not the one that was measured, is in
// none of them.
func sameContent(ctx context.Context, files []SpaceFile, size, most int64, far *progress) [][]SpaceFile {
	groups := map[[sha256.Size]byte][]SpaceFile{}
	for _, file := range files {
		if sum, ok := contentSum(ctx, file.Path, size, most, far); ok {
			groups[sum] = append(groups[sum], file)
		}
	}
	var same [][]SpaceFile
	for _, group := range groups {
		if len(group) > 1 {
			same = append(same, group)
		}
	}
	return same
}

func contentSum(ctx context.Context, path string, size, most int64, far *progress) (sum [sha256.Size]byte, ok bool) {
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return sum, false
	}
	defer file.Close()
	if info, err := file.Stat(); err != nil || !info.Mode().IsRegular() || info.Size() != size {
		return sum, false
	}
	hash, left := sha256.New(), min(most, size)
	for left > 0 {
		if ctx.Err() != nil {
			return sum, false
		}
		n, err := io.CopyN(hash, file, min(left, 4<<20))
		left -= n
		if far != nil {
			far.add(n)
		}
		if err != nil {
			return sum, false
		}
	}
	return [sha256.Size]byte(hash.Sum(nil)), true
}

// leftAlone tells the folders copies does not look into.
func leftAlone(path, name string) bool { return strings.HasPrefix(name, ".") || madeByTools(path) }
