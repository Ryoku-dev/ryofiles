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

// startFolders are the folders the window has a place for, under the names this
// person's system gives them and by the home the window knows.
func startFolders(home string) map[string]string {
	folders := map[string]string{}
	for key, usual := range map[string]string{"DESKTOP": "Desktop", "DOCUMENTS": "Documents", "DOWNLOAD": "Downloads",
		"MUSIC": "Music", "PICTURES": "Pictures", "VIDEOS": "Videos"} {
		folders[usual] = userFolderIn(home, key, usual)
	}
	return folders
}
