// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"crypto/rand"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// maxRenames bounds one request, like the largest single operation.
const maxRenames = 16384

type place struct {
	dir  int
	name string
}

type renaming struct {
	place
	to   string
	done bool
}

// renameAll gives many items new names at once: all of them, or none. One item
// may take the name another one gives up, whatever the order they come in.
// It answers with the new paths, in the order of the old ones.
func renameAll(paths, names []string) ([]string, *APIError) {
	for _, name := range names {
		if nameErr := validNewName(name); nameErr != nil {
			return nil, nameErr
		}
	}
	return renameMany(paths, names)
}

// renameMany is renameAll for names files had already, which may hold what a
// new name may not.
func renameMany(paths, names []string) ([]string, *APIError) {
	if len(paths) == 0 || len(paths) != len(names) {
		return nil, apiError(errBadRequest, msgNoPaths)
	}
	if len(paths) > maxRenames {
		return nil, apiError(errBadRequest, msgTooManyPaths)
	}
	folders := map[string]int{}
	defer func() {
		for _, fd := range folders {
			unix.Close(fd)
		}
	}()
	jobs := make([]*renaming, len(paths))
	result := make([]string, len(paths))
	// who has a name now, and who wants it
	holds, wants := map[place]*renaming{}, map[place]*renaming{}
	for i, path := range paths {
		clean, pathErr := expandTargetPath(path)
		if pathErr != nil {
			return nil, pathErr
		}
		if !staysInFolder(names[i]) {
			return nil, apiError(errBadName, msgBadName)
		}
		folder, err := filepath.EvalSymlinks(filepath.Dir(clean))
		if err != nil {
			return nil, apiError(errBadSource, msgBadSource)
		}
		dir, known := folders[folder]
		if !known {
			if dir, err = openDirNoSymlinks(folder); err != nil {
				return nil, apiError(errBadSource, msgBadSource)
			}
			folders[folder] = dir
		}
		job := &renaming{place: place{dir, filepath.Base(clean)}, to: names[i]}
		target := place{dir, job.to}
		if holds[job.place] != nil {
			return nil, apiError(errBadRequest, msgSameItem)
		}
		if wants[target] != nil {
			return nil, apiError(errExists, msgExists)
		}
		holds[job.place], wants[target] = job, job
		job.done = job.name == job.to
		jobs[i], result[i] = job, filepath.Join(folder, job.to)
	}

	type step struct {
		dir      int
		from, to string
	}
	var made []step
	rename := func(job *renaming, to string) error {
		if err := renameNoReplaceAt(job.dir, job.name, job.dir, to); err != nil {
			return err
		}
		made = append(made, step{job.dir, job.name, to})
		delete(holds, job.place)
		return nil
	}
	// one gets its name, then the one that waited for its old name, and so on
	settle := func(job *renaming) error {
		for job != nil && !job.done {
			if err := rename(job, job.to); err != nil {
				return err
			}
			job.done = true
			job = wants[job.place]
		}
		return nil
	}
	run := func() error {
		for _, job := range jobs {
			if !job.done && holds[place{job.dir, job.to}] == nil {
				if err := settle(job); err != nil {
					return err
				}
			}
		}
		// only rings are left, where everyone waits: one steps aside
		for _, job := range jobs {
			if job.done {
				continue
			}
			aside, next := ".ryofiles-name-"+rand.Text(), wants[job.place]
			if err := rename(job, aside); err != nil {
				return err
			}
			job.name = aside
			if err := settle(next); err != nil {
				return err
			}
		}
		return nil
	}
	if err := run(); err != nil {
		for i := len(made) - 1; i >= 0; i-- {
			if back := renameNoReplaceAt(made[i].dir, made[i].to, made[i].dir, made[i].from); back != nil {
				return nil, apiError(errOperation, msgRenamedPartly)
			}
		}
		return nil, renameError(err)
	}
	return result, nil
}
