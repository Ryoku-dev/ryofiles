// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const nixStore = "/nix/store/"

var (
	closureOnce  sync.Once
	closurePaths []string
	closureErr   error
)

// sandboxStoreBinds returns the extra read-only binds a Nix build needs so a
// decoder can load its own libraries. It binds only the decoders' runtime
// closure, not all of /nix/store, so the sandbox sees no unrelated packages.
// The list is read once from the immutable store and cached.
func sandboxStoreBinds() ([]string, error) {
	if sandboxClosure == "" {
		return nil, nil
	}
	closureOnce.Do(func() {
		closurePaths, closureErr = readClosure(sandboxClosure)
	})
	if closureErr != nil {
		return nil, closureErr
	}
	binds := make([]string, 0, 3*len(closurePaths))
	for _, path := range closurePaths {
		binds = append(binds, "--ro-bind", path, path)
	}
	return binds, nil
}

// readClosure accepts only clean, top-level store paths from a list that
// itself lives in the store. Anything else means the build is wrong, and the
// sandbox refuses to start rather than guess.
func readClosure(list string) ([]string, error) {
	if !isStorePath(list, false) {
		return nil, fmt.Errorf("sandbox closure %q is not in the Nix store", list)
	}
	file, err := os.Open(list)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	paths, err := parseClosure(file)
	if err != nil {
		return nil, fmt.Errorf("sandbox closure %q: %w", list, err)
	}
	return paths, nil
}

// parseClosure reads one store path per line, as Nix closureInfo writes them.
func parseClosure(input io.Reader) ([]string, error) {
	var paths []string
	scanner := bufio.NewScanner(input)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if !isStorePath(line, true) {
			return nil, fmt.Errorf("entry %q is not a store path", line)
		}
		paths = append(paths, line)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("no store paths")
	}
	return paths, nil
}

// isStorePath reports whether path is clean and inside /nix/store. With
// topLevel it must name a store entry itself, not a file within one.
func isStorePath(path string, topLevel bool) bool {
	if filepath.Clean(path) != path || !strings.HasPrefix(path, nixStore) {
		return false
	}
	rest := strings.TrimPrefix(path, nixStore)
	if rest == "" || strings.HasPrefix(rest, ".") {
		return false
	}
	return !topLevel || !strings.Contains(rest, "/")
}
