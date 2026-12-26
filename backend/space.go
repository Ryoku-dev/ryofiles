// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"cmp"
	"container/heap"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"

	"golang.org/x/sys/unix"
)

const (
	spaceParts   = 200 // told of the folder itself
	spaceInner   = 40  // and of each large thing in it
	spaceLargest = 60
	spaceWalkers = 8
)

// SpacePart is what one thing in a folder takes on the disk, with everything
// in it. Most is the kind of file that fills a folder, Count the things that
// lie directly in it.
type SpacePart struct {
	Name  string      `json:"name"`
	Kind  Kind        `json:"kind"`
	Most  Kind        `json:"most,omitempty"`
	Size  int64       `json:"size"`
	Files int         `json:"files"`
	Count int         `json:"count"`
	Parts []SpacePart `json:"parts,omitempty"`
}

// SpaceFile is one of the largest files below a folder.
type SpaceFile struct {
	Path     string `json:"path"`
	Kind     Kind   `json:"kind"`
	Size     int64  `json:"size"`
	Modified int64  `json:"modified"`
}

// SpaceResult is the reply to space. Unread counts the folders that would not
// open and Apart the other disks in there, so a sum that is too small can say so.
type SpaceResult struct {
	Path    string      `json:"path"`
	Size    int64       `json:"size"`
	Files   int         `json:"files"`
	Folders int         `json:"folders"`
	Unread  int         `json:"unread"`
	Apart   int         `json:"apart"`
	Count   int         `json:"count"`
	Parts   []SpacePart `json:"parts"`
	Largest []SpaceFile `json:"largest"`
}

// spaceNode adds up one thing of the two upper levels.
type spaceNode struct {
	name  string
	kind  Kind
	mu    sync.Mutex
	size  int64
	files int
	kinds map[Kind]int64
	parts []*spaceNode
}

func (n *spaceNode) add(files int, kinds map[Kind]int64) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.files += files
	for kind, size := range kinds {
		n.size += size
		n.kinds[kind] += size
	}
}

func newSpaceNode(name string, kind Kind) *spaceNode {
	return &spaceNode{name: name, kind: kind, kinds: map[Kind]int64{}}
}

type smallestFirst []SpaceFile

func (h smallestFirst) Len() int           { return len(h) }
func (h smallestFirst) Less(a, b int) bool { return h[a].Size < h[b].Size }
func (h smallestFirst) Swap(a, b int)      { h[a], h[b] = h[b], h[a] }
func (h *smallestFirst) Push(x any)        { *h = append(*h, x.(SpaceFile)) }
func (h *smallestFirst) Pop() any {
	last := (*h)[len(*h)-1]
	*h = (*h)[:len(*h)-1]
	return last
}

type spaceWalk struct {
	ctx     context.Context
	mounts  map[string]bool
	free    chan struct{}
	all     sync.WaitGroup
	folders atomic.Int64
	unread  atomic.Int64
	apart   atomic.Int64
	linked  sync.Map // files with several names, counted once
	mu      sync.Mutex
	largest smallestFirst
	floor   atomic.Int64
	// the folder as it was asked for, and where it is
	asked, root string
	// files by their length, when copies are looked for
	alike map[int64][]SpaceFile
	// the small ones of the folder itself too
	alikeAll bool
}

func newSpaceWalk(ctx context.Context) *spaceWalk {
	return &spaceWalk{ctx: ctx, mounts: map[string]bool{}, free: make(chan struct{}, spaceWalkers)}
}

// spaceOf measures everything below a folder. It follows no link, stays off
// other disks mounted in there, and counts what a file takes on the disk: a
// file with holes is as large as its data.
func spaceOf(ctx context.Context, path string) (SpaceResult, *APIError) {
	walk := newSpaceWalk(ctx)
	clean, top, apiErr := walk.start(path)
	if apiErr != nil {
		return SpaceResult{}, apiErr
	}

	slices.SortFunc(walk.largest, func(a, b SpaceFile) int {
		return compareSpace(a.Size, b.Size, a.Path, b.Path)
	})
	result := SpaceResult{
		Path: clean, Size: top.size, Files: top.files, Folders: int(walk.folders.Load()), Unread: int(walk.unread.Load()), Apart: int(walk.apart.Load()),
		Count: len(top.parts), Parts: top.told(spaceParts, top.size/200), Largest: walk.largest,
	}
	if result.Largest == nil {
		result.Largest = []SpaceFile{}
	}
	for i := range result.Largest {
		result.Largest[i].Path = walk.named(result.Largest[i].Path)
	}
	return result, nil
}

// start walks everything below path and waits for the end.
func (w *spaceWalk) start(path string) (string, *spaceNode, *APIError) {
	if path == trashLocation {
		return "", nil, apiError(errBadPath, msgBadPath)
	}
	clean, pathErr := expandPath(path)
	if pathErr != nil {
		return "", nil, pathErr
	}
	root, err := filepath.EvalSymlinks(clean)
	if err != nil {
		return "", nil, apiError(errReadFailed, msgCouldNotOpenFolder)
	}
	w.asked, w.root = clean, root
	if data, err := os.ReadFile(mountinfoPath); err == nil {
		w.mounts = otherDisks(parseMounts(data), root)
	}
	top := newSpaceNode("", KindDir)
	if !w.read(root, []*spaceNode{top}) {
		return "", nil, apiError(errReadFailed, msgCouldNotOpenFolder)
	}
	w.all.Wait()
	if w.ctx.Err() != nil {
		return "", nil, apiError(errCancelled, msgCancelled)
	}
	return clean, top, nil
}

// otherDisks gives the mount points a walk from root stays out of. A part of the
// same disk with a place of its own, as Btrfs keeps the home folders, is walked
// like any folder. A folder shown at a second place is not counted twice, and
// neither are snapshots, which share what they hold.
func otherDisks(mounts []mountEntry, root string) map[string]bool {
	// the last one at a place is the one that is seen
	seen := map[string]mountEntry{}
	for _, mount := range mounts {
		seen[mount.point] = mount
	}
	var own mountEntry
	for point, mount := range seen {
		if within(root, point) && len(point) > len(own.point) {
			own = mount
		}
	}
	other, parts := map[string]bool{}, []mountEntry{}
	for point, mount := range seen {
		other[point] = true
		if point != own.point && within(point, root) && mount.device == own.device && !within(own.root, mount.root) &&
			!within(mount.root, own.root) && filepath.Base(point) != ".snapshots" {
			parts = append(parts, mount)
		}
	}
	slices.SortFunc(parts, func(a, b mountEntry) int {
		return cmp.Or(len(a.root)-len(b.root), strings.Compare(a.point, b.point))
	})
	var counted []string
	for _, part := range parts {
		if !slices.ContainsFunc(counted, func(root string) bool { return within(part.root, root) }) {
			counted = append(counted, part.root)
			delete(other, part.point)
		}
	}
	return other
}

func within(path, folder string) bool {
	return folder != "" && (path == folder || strings.HasPrefix(path, strings.TrimSuffix(folder, "/")+"/"))
}

// named gives a path the names the reader came by, not where a link led.
func (w *spaceWalk) named(path string) string {
	return filepath.Join(w.asked, strings.TrimPrefix(path, w.root))
}

func compareSpace(a, b int64, nameA, nameB string) int {
	if a != b {
		return int(max(-1, min(1, b-a)))
	}
	return strings.Compare(nameA, nameB)
}

// told gives the largest parts, and what is in those that matter.
func (n *spaceNode) told(most int, matters int64) []SpacePart {
	slices.SortFunc(n.parts, func(a, b *spaceNode) int { return compareSpace(a.size, b.size, a.name, b.name) })
	parts := make([]SpacePart, 0, min(most, len(n.parts)))
	for _, part := range n.parts[:cap(parts)] {
		told := SpacePart{Name: part.name, Kind: part.kind, Size: part.size, Files: part.files, Count: len(part.parts)}
		var top int64
		for kind, size := range part.kinds {
			if part.kind == KindDir && (size > top || size == top && kind < told.Most) {
				top, told.Most = size, kind
			}
		}
		if len(part.parts) > 0 && part.size > matters {
			told.Parts = part.told(spaceInner, part.size)
		}
		parts = append(parts, told)
	}
	return parts
}

// into reads a folder beside the others while a walker is free, or here.
func (w *spaceWalk) into(path string, above []*spaceNode) {
	select {
	case w.free <- struct{}{}:
		w.all.Add(1)
		go func() {
			defer func() { <-w.free; w.all.Done() }()
			w.read(path, above)
		}()
	default:
		w.read(path, above)
	}
}

// above holds the folder's node and those over it, the two upper levels at most.
func (w *spaceWalk) read(path string, above []*spaceNode) bool {
	if w.ctx.Err() != nil {
		return true
	}
	folder, err := os.OpenFile(path, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		w.unread.Add(1)
		return false
	}
	entries, err := folder.ReadDir(-1)
	if err != nil {
		w.unread.Add(1)
	}
	here := above[len(above)-1]
	var inside []*spaceNode
	var folders []string
	files, kinds := 0, map[Kind]int64{}
	for _, entry := range entries {
		if entry.IsDir() {
			folders = append(folders, entry.Name())
			continue
		}
		var st unix.Stat_t
		if unix.Fstatat(int(folder.Fd()), entry.Name(), &st, unix.AT_SYMLINK_NOFOLLOW) != nil {
			continue
		}
		size, kind := min(st.Size, st.Blocks*512), kindOf(entry)
		if st.Nlink > 1 {
			if _, counted := w.linked.LoadOrStore([2]uint64{st.Dev, st.Ino}, true); counted {
				size = 0
			}
		}
		if w.alike != nil && size > 0 && (st.Size >= copiesLeast || w.alikeAll && path == w.root) && entry.Type().IsRegular() {
			w.mu.Lock()
			w.alike[st.Size] = append(w.alike[st.Size], SpaceFile{Path: filepath.Join(path, entry.Name()), Kind: kind, Size: st.Size, Modified: st.Mtim.Sec})
			w.mu.Unlock()
		}
		files++
		kinds[kind] += size
		if len(above) <= 2 {
			inside = append(inside, &spaceNode{name: entry.Name(), kind: kind, size: size, files: 1})
		}
		if size > w.floor.Load() {
			w.offer(SpaceFile{Path: filepath.Join(path, entry.Name()), Kind: kind, Size: size, Modified: st.Mtim.Sec})
		}
	}
	folder.Close()
	for _, node := range above {
		node.add(files, kinds)
	}
	for _, name := range folders {
		below := filepath.Join(path, name)
		if w.alike != nil && leftAlone(below, name) {
			continue
		}
		if w.mounts[below] {
			w.apart.Add(1)
			continue
		}
		w.folders.Add(1)
		next := above
		if len(above) <= 2 {
			node := newSpaceNode(name, KindDir)
			inside = append(inside, node)
			next = append(slices.Clone(above), node)
		}
		w.into(below, next)
	}
	if inside != nil {
		here.mu.Lock()
		here.parts = inside
		here.mu.Unlock()
	}
	return true
}

func (w *spaceWalk) offer(file SpaceFile) {
	w.mu.Lock()
	defer w.mu.Unlock()
	heap.Push(&w.largest, file)
	if len(w.largest) > spaceLargest {
		heap.Pop(&w.largest)
		w.floor.Store(w.largest[0].Size)
	}
}
