// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"os"
	"testing"
)

// TestMain gives every test a neutral content-type answer, so the Open tests
// do not depend on the host's MIME database. TestGioClassifiesKdelnk runs the
// real query on its own.
func TestMain(m *testing.M) {
	gioContentType = func(context.Context, string) (string, error) {
		return "text/plain", nil
	}
	// serve watches the jobs folder, which must not be the person's own
	state, err := os.MkdirTemp("", "ryofiles-test-*")
	if err != nil {
		panic(err)
	}
	os.Setenv("XDG_STATE_HOME", state)
	code := m.Run()
	os.RemoveAll(state)
	os.Exit(code)
}
