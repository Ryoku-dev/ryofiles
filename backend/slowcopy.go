// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

//go:build slowcopy

package main

import "time"

// The window tests that stop or pause a copy build the backend with this tag:
// each file then takes five milliseconds, so the copy is still running when
// they reach for it, on any computer. Ryofiles itself is never built with it.
func init() {
	hold := func() { time.Sleep(5 * time.Millisecond) }
	testCopyHold.Store(&hold)
	testCopyCount.Store(true)
}
