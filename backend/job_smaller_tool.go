// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// files_smaller: copies small enough to send, as a plan. job_smaller.go looks
// at each file and makes its copy.

package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// Each film or picture is opened to plan it, so a job takes only so many.
const smallerFiles = 200

var smallerTool = jobTool{
	name:  "files_smaller",
	title: "Make files smaller",
	says: "Plans smaller copies of pictures, films, sound and PDFs, to send them. The old files stay. " +
		"Give to_mb or place. Without files it takes the chosen ones, else all files in the folder.",
	schema: object(map[string]any{
		"files":    list("string", jobFilesSay),
		"folder":   text("Folder to work in, if not the open one"),
		"to_mb":    map[string]any{"type": "number", "description": "Largest size in MB"},
		"place":    choice("Where they are to be sent, if no size was said", slices.Sorted(maps.Keys(smallerPlaces))...),
		"together": map[string]any{"type": "boolean", "description": "All of them together stay under the size, not each"},
	}),
	run: planSmallerTool,
}

// smallerItem is one file of the job.
type smallerItem struct {
	path        string
	size, most  int64
	how         *JobMaking
	ending, why string
	failed      *APIError
}

func planSmallerTool(ctx context.Context, here jobHere, raw json.RawMessage) (jobAnswer, error) {
	var a struct {
		Files    []string `json:"files"`
		Folder   string   `json:"folder"`
		ToMB     *float64 `json:"to_mb"`
		Place    string   `json:"place"`
		Together *bool    `json:"together"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return jobAnswer{}, fmt.Errorf("the arguments do not fit: %v", err)
	}
	var limit int64
	switch {
	case (a.ToMB == nil) == (a.Place == ""):
		return jobAnswer{}, errors.New("give to_mb or place, one of the two")
	case a.ToMB != nil:
		if !(*a.ToMB > 0 && *a.ToMB <= 1e6) {
			return jobAnswer{}, errors.New("to_mb is a size in MB, above 0")
		}
		limit = int64(math.Round(*a.ToMB * 1e6))
	default:
		if limit = smallerPlaces[a.Place]; limit == 0 {
			return jobAnswer{}, fmt.Errorf("place is one of: %s", strings.Join(slices.Sorted(maps.Keys(smallerPlaces)), ", "))
		}
	}
	dir, away, err := here.folder(a.Folder)
	if err != nil {
		return jobAnswer{}, err
	}
	paths, err := here.files(dir, a.Folder, a.Files)
	if err != nil {
		return jobAnswer{}, err
	}
	if len(paths) > smallerFiles {
		return jobAnswer{}, fmt.Errorf("that is more than %d files, name fewer", smallerFiles)
	}
	plan := &JobPlan{Tool: "files_smaller", Folder: dir, Away: away, Yes: "Make smaller"}
	leave := func(path, why string) { plan.Left = append(plan.Left, JobLeft{Path: path, Why: why}) }

	var items []*smallerItem
	for _, path := range paths {
		real, why := jobMayTouch(here, path)
		if why != "" {
			leave(path, why)
			continue
		}
		info, err := os.Lstat(real)
		switch {
		case err != nil:
			leave(real, "is not there")
		case info.IsDir():
			leave(real, "is a folder")
		case info.Mode()&os.ModeSymlink != 0:
			leave(real, whyShortcut)
		case !info.Mode().IsRegular():
			leave(real, whyNotPlain)
		default:
			items = append(items, &smallerItem{path: real, size: info.Size(), most: limit})
		}
	}
	together := a.Place == "email" && len(items) > 1
	if a.Together != nil {
		together = *a.Together
	}
	var without []string // what a shared limit does not cover
	if together {
		items, without = shareLimit(items, limit, leave)
	}

	// a few side by side: most of the time is one program for each file
	var wait sync.WaitGroup
	free := make(chan struct{}, 4)
	for _, it := range items {
		free <- struct{}{}
		wait.Go(func() {
			defer func() { <-free }()
			it.how, it.ending, it.why, it.failed = planSmaller(ctx, it.path, it.most)
		})
	}
	wait.Wait()
	if ctx.Err() != nil {
		return jobAnswer{}, ctx.Err()
	}

	taken := map[string]bool{}
	var mayNot []string
	for _, it := range items {
		if it.how == nil {
			why := it.why
			if it.failed != nil {
				why = it.failed.Message
			}
			leave(it.path, why)
			if together && why != whySmallEnough {
				without = append(without, filepath.Base(it.path))
			}
			continue
		}
		to, err := smallerName(it.path, it.ending, taken)
		if err != nil {
			leave(it.path, err.Error())
			continue
		}
		c := JobChange{Do: jobMake, Path: it.path, To: to, Most: it.most, How: it.how, Why: it.why}
		switch ext := strings.ToLower(filepath.Ext(it.path)); it.how.What {
		case smallerPDF:
			c.Why = ""
			mayNot = append(mayNot, filepath.Base(it.path))
		case smallerVideo:
			c.Why = cmp.Or(c.Why, "same size, less detail")
		case smallerSound:
			c.Why = fmt.Sprintf("sound at %d kbit/s", it.how.Sound)
		case smallerPicture:
			if it.ending == ".jpg" && ext != ".jpg" && ext != ".jpeg" {
				c.Why = "saved as a JPG picture"
			}
		}
		plan.Changes = append(plan.Changes, c)
	}

	n := len(plan.Changes)
	rule := "each at most "
	switch {
	case together:
		rule = "all files together at most "
	case n == 1:
		rule = "at most "
	}
	plan.Says = counted(n, "smaller copy", "smaller copies") + ", " + rule + sizeWords(limit)
	plan.Notes = []string{"The files you have stay as they are"}
	if away {
		plan.Notes = append(plan.Notes, fmt.Sprintf("These files are in %q, not in the folder you have open", filepath.Base(dir)))
	}
	if len(without) > 0 {
		names := oneLine(without[0])
		if len(without) > 1 {
			names += " and " + strconv.Itoa(len(without)-1) + " more"
		}
		plan.Notes = append(plan.Notes, "Not everything fits: "+names+" is not counted in the "+sizeWords(limit))
	}
	if len(mayNot) == 1 {
		plan.Notes = append(plan.Notes, oneLine(mayNot[0])+" may not fit, which shows while it is made")
	} else if len(mayNot) > 1 {
		plan.Notes = append(plan.Notes, fmt.Sprintf("%d PDF files may not fit, which shows while they are made", len(mayNot)))
	}
	return jobAnswer{Plan: plan}, nil
}

// shareLimit splits one limit over the files. What cannot be made smaller goes
// as it is, and so does a file within an equal share; both take their size off.
// The rest share what is left by the root of their size, so that a photo beside
// a long film still gets enough to look good. without names what does not fit.
func shareLimit(items []*smallerItem, limit int64, leave func(path, why string)) (shrink []*smallerItem, without []string) {
	rest := limit
	bySize := slices.Clone(items)
	slices.SortStableFunc(bySize, func(a, b *smallerItem) int { return cmp.Compare(a.size, b.size) })
	for _, it := range bySize {
		if canShrink(it.path) {
			continue
		}
		if it.size <= rest {
			rest -= it.size
			leave(it.path, whyCannot+", so it goes as it is")
		} else {
			leave(it.path, whyCannot+" and does not fit")
			without = append(without, filepath.Base(it.path))
		}
	}
	// smallest first: each one kept leaves a larger share for those after it
	left := int64(0)
	for _, it := range bySize {
		if canShrink(it.path) {
			left++
		}
	}
	sum := 0.0
	for _, it := range bySize {
		if !canShrink(it.path) {
			continue
		}
		if sum == 0 && it.size <= rest/left {
			rest, left = rest-it.size, left-1
			leave(it.path, "is small enough and goes as it is")
			continue
		}
		sum += math.Sqrt(float64(it.size))
		shrink = append(shrink, it)
	}
	for _, it := range shrink {
		it.most = int64(float64(rest) * math.Sqrt(float64(it.size)) / sum)
	}
	// back in the order the person has them
	slices.SortStableFunc(shrink, func(a, b *smallerItem) int { return slices.Index(items, a) - slices.Index(items, b) })
	return shrink, without
}

// canShrink tells by the name whether there is a way to make a file smaller.
func canShrink(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	kind := kindOfName(path)
	return stillExt(ext) || ext == ".avif" || ext == ".pdf" || kind == KindVideo || kind == KindAudio
}

// smallerName is the copy's place beside the old file: "clip smaller.mp4", with
// a number when something is there or another copy of this job takes it.
func smallerName(path, ending string, taken map[string]bool) (string, error) {
	dir, base := filepath.Split(path)
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	if stem == "" {
		stem = base
	}
	name := trimNameBytes(stem, maxNameBytes-len(ending)-16) + " smaller" + ending
	for n, to := 2, filepath.Join(dir, name); n < 10000; n, to = n+1, filepath.Join(dir, keepBothName(name, n)) {
		if _, err := os.Lstat(to); os.IsNotExist(err) && !taken[to] {
			taken[to] = true
			return to, nil
		}
	}
	return "", errors.New("no free name was found")
}
