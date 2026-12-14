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
	os.Exit(m.Run())
}
