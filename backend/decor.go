// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

// Decoration is the reading that only fills a tile: what a folder holds for its
// icon, the shapes of the pictures in it, the first lines of a text, what a place
// holds on its disk. None of it is what the reader pressed, so it waits in a lane
// of its own behind a small pool, and the whole lane is dropped when the folder it
// was asked for is left.
//
// Thumbnails are decoration too and keep the lane they already had. Which ask is
// decoration is the window's answer, the tile field of the request, and not the
// command's name: the same command reads a tile and reads the file the reader
// opened, and only the tile may be stopped by leaving tiles behind.

// decorQueueLimit bounds queued tile reading. A screen holds some dozens of
// tiles; the rest is a burst from a big folder, which the next press drops.
const decorQueueLimit = 512

// decorCancel names the bulk drop of the decoration lane, as a cancel of the
// thumbnail lane drops the previews. The window sends both when it leaves a
// folder, so an older backend still hears the one it knows.
const decorCancel = "decor"
