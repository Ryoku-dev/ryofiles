// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"os"
	"strings"
	"testing"
)

// What a person reads when a yes comes too late: which file, why, and what now.
func TestRefusalsNameTheFile(t *testing.T) {
	plans := func(b *jobBox) string {
		b.write("d/a.txt", "d/b.txt", "d/c.txt", "x/.keep")
		return b.plan(rename("d/a.txt", "d/1.txt"), rename("d/b.txt", "d/2.txt"), rename("d/c.txt", "d/3.txt"))
	}
	for name, c := range map[string]struct {
		meanwhile func(b *jobBox)
		want      string
	}{
		"gone":       {func(b *jobBox) { _ = os.Remove(b.path("d/b.txt")) }, "b.txt is not there any more. Nothing was done. Ask again"},
		"written":    {func(b *jobBox) { _ = os.WriteFile(b.path("d/a.txt"), []byte("new words"), 0o600) }, "a.txt was changed in the meantime. Nothing was done. Ask again"},
		"name taken": {func(b *jobBox) { b.write("d/3.txt") }, "c.txt cannot get its new name, something else has it now. Nothing was done. Ask again"},
		"two of them": {func(b *jobBox) { _ = os.Remove(b.path("d/a.txt")); _ = os.Remove(b.path("d/b.txt")) },
			"a.txt is not there any more, and 1 more like it. Nothing was done. Ask again"},
	} {
		t.Run(name, func(t *testing.T) {
			b := newJobBox(t)
			id := plans(b)
			c.meanwhile(b)
			_, out := b.ask("", "apply", id)
			if !strings.Contains(out, `"said":"`+c.want+`"`) {
				t.Fatalf("%s", out)
			}
		})
	}
}
