// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFailureRecordsStayBounded(t *testing.T) {
	failed := t.TempDir()
	source := filepath.Join(t.TempDir(), "source.png")
	if err := os.WriteFile(source, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(source)
	if err != nil {
		t.Fatal(err)
	}

	writes := failMax + failurePruneEvery + 1
	for i := 0; i < int(writes); i++ {
		key := fmt.Sprintf("key%04d", i)
		writeFailRecord(failed, key, "file:///"+key, info)
	}

	entries, err := os.ReadDir(failed)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".png") {
			count++
		}
	}
	if count > int(failMax+failurePruneEvery-1) {
		t.Fatalf("failure cache grew to %d entries", count)
	}
}
