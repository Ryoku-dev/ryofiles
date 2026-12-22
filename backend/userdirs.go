// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import "os"

// startPath picks the folder the app opens with when there is no saved
// session. Home is the cold-start folder: it always exists, so a fresh
// install never starts on a failed listing (OB-031), and a machine without
// ~/Documents no longer needs a desktop-specific fallback chain.
func startPath() (string, *APIError) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "", apiError(errNoHome, msgNoHome)
	}
	return home, nil
}
