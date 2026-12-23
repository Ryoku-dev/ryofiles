// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// named writes files whose words are their first names, and tells after a
// rename which name each of them has.
func named(t *testing.T, names ...string) (string, func() string) {
	t.Helper()
	dir := t.TempDir()
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir, func() string {
		t.Helper()
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, entry := range entries {
			was, err := os.ReadFile(filepath.Join(dir, entry.Name()))
			if err != nil {
				t.Fatal(err)
			}
			out = append(out, string(was)+">"+entry.Name())
		}
		return strings.Join(out, " ")
	}
}

func TestRenameAll(t *testing.T) {
	for _, c := range []struct{ name, from, to, want string }{
		{"plain", "a b", "c d", "a>c b>d"},
		{"one stays", "a b", "a c", "a>a b>c"},
		{"a chain, the wrong way round", "1 2 3", "2 3 4", "1>2 2>3 3>4"},
		{"a chain, the right way round", "3 2 1", "4 3 2", "1>2 2>3 3>4"},
		{"two change places", "a b", "b a", "b>a a>b"},
		{"a ring, and one beside it", "a b c x", "b c a y", "c>a a>b b>c x>y"},
	} {
		t.Run(c.name, func(t *testing.T) {
			from, to := strings.Fields(c.from), strings.Fields(c.to)
			dir, now := named(t, from...)
			paths := make([]string, len(from))
			for i := range from {
				paths[i] = filepath.Join(dir, from[i])
			}
			got, apiErr := renameAll(paths, to)
			if apiErr != nil {
				t.Fatal(apiErr)
			}
			if now() != c.want {
				t.Fatalf("got %s, want %s", now(), c.want)
			}
			for i := range to {
				if filepath.Base(got[i]) != to[i] {
					t.Fatalf("answers %v", got)
				}
			}
		})
	}
}

// Whatever goes wrong, every item has the name it had, and nothing that was
// there is written over.
func TestRenameAllIsAllOrNothing(t *testing.T) {
	dir, now := named(t, "a", "b", "c", "taken")
	before := now()
	at := func(name string) string { return filepath.Join(dir, name) }
	for _, c := range []struct {
		name  string
		paths []string
		names []string
		code  string
	}{
		{"the last name is taken", []string{at("a"), at("b"), at("c")}, []string{"b", "x", "taken"}, errExists},
		{"in a ring", []string{at("a"), at("gone")}, []string{"gone", "a"}, errBadSource},
		{"the same name twice", []string{at("a"), at("b")}, []string{"x", "x"}, errExists},
		{"the same item twice", []string{at("a"), at("a")}, []string{"x", "y"}, errBadRequest},
		{"out of the folder", []string{at("a"), at("b")}, []string{"x", "../y"}, errBadName},
		{"no name", []string{at("a")}, []string{" "}, errBadName},
		{"too few names", []string{at("a"), at("b")}, []string{"x"}, errBadRequest},
		{"nothing", nil, nil, errBadRequest},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, apiErr := renameAll(c.paths, c.names); apiErr == nil || apiErr.Code != c.code {
				t.Fatalf("got %v, want %s", apiErr, c.code)
			}
			if now() != before {
				t.Fatalf("left %s", now())
			}
		})
	}
}
