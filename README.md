<div align="center">

<img src="assets/logo-mark-v2.png" alt="Ryoku" width="140" />

# Ryofiles

**力と美のために** · *For the sake of power and beauty.*

A private-first file manager for Ryoku, drawn in the desktop's live design
language. A Quickshell frontend over a small Go backend. The public
[pre-alpha builds](https://github.com/clem612/ryofiles/releases) are for
testing and security review only.

[![Status](https://img.shields.io/badge/status-pre--alpha-E2342A?style=for-the-badge)](#install)
[![License: GPLv3 only](https://img.shields.io/badge/license-GPLv3_only-E2342A?style=for-the-badge)](LICENSE)
[![Security](https://img.shields.io/badge/security-review_welcome-E2342A?style=for-the-badge)](SECURITY.md)
[![Go](https://img.shields.io/badge/backend-Go-00ADD8?style=for-the-badge&logo=go&logoColor=white)](backend/)
[![Quickshell](https://img.shields.io/badge/frontend-Quickshell-E2342A?style=for-the-badge)](quickshell/)
[![Arch Linux](https://img.shields.io/badge/Arch_Linux-0d0d0d?style=for-the-badge&logo=archlinux&logoColor=white)](#install)
[![NixOS](https://img.shields.io/badge/NixOS-0d0d0d?style=for-the-badge&logo=nixos&logoColor=white)](#nixos)
[![Discord](https://img.shields.io/badge/Discord-join-5865F2?style=for-the-badge&logo=discord&logoColor=white)](https://discord.gg/8KjBmUEyKA)

<kbd>[Install](#install)</kbd> · <kbd>[What it is](#what-it-is)</kbd> · <kbd>[Security](#security)</kbd> · <kbd>[Roadmap](ROADMAP.md)</kbd> · <kbd>[Where things are](#where-things-are)</kbd>

</div>

<img src="docs/media/hero.png" alt="Ryofiles open on a folder of wallpapers and notes, with the places rail on the left and files in two columns" width="100%" />

<div align="center"><sub>A real window with real files. The rail, the frame and the type all come from the Ryoku desktop.</sub></div>

## What it is

Ryofiles is the file manager for Ryoku. It is not a theme pasted over someone
else's app: the window is drawn in the desktop's own design language, with the
same paper-and-ink feeling as the bar and the Hub, and it reads the same Lithic
and Ryoku.Ui modules the shell uses. It follows the desktop's light or dark
palette, so it does not carry a theme of its own.

Underneath, it is deliberately small. The interface is Quickshell over a Go
backend that speaks line-delimited JSON on stdin and stdout. The backend has no
network code, every thumbnail decoder runs in a bwrap sandbox with a syscall
allowlist, and a broken decoder can never replace the directory listing with a
fallback drawing. Nothing is overwritten by default, Delete goes to Trash, and
destructive actions ask first.

It is a one-user, local app. The code is public while it is pre-alpha so the
security design can be reviewed. It is still unreviewed, so treat it as a
project to try and to pick apart, not a daily driver.

## The interface

<table>
  <tr>
    <td width="50%"><img src="docs/media/list.png" alt="The two-column list view" width="100%" /><br /><sub><b>List view.</b> Choose one, two or three files across. The default shown here is two.</sub></td>
    <td width="50%"><img src="docs/media/grid.png" alt="The grid view" width="100%" /><br /><sub><b>Grid view.</b> Tiles keep even gaps as previews grow. Switching between List and Grid keeps the same icon size.</sub></td>
  </tr>
  <tr>
    <td width="50%"><img src="docs/media/hidden-files.png" alt="Hidden files revealed and dimmed" width="100%" /><br /><sub><b>Hidden files.</b> Ctrl+H reveals dot-prefixed entries. They stay dimmed so they do not look like ordinary files.</sub></td>
    <td width="50%"><img src="docs/media/properties.png" alt="The properties popup with identity and ownership rows" width="100%" /><br /><sub><b>Properties.</b> Right-click a file for size, location, type, modified date, owner, group and permissions.</sub></td>
  </tr>
</table>

<img src="docs/media/light-theme.png" alt="Ryofiles in the desktop's light palette" width="100%" />

<div align="center"><sub>The whole desktop in the light palette, bar and all. Ryofiles inherits light or dark from the desktop instead of shipping a separate theme.</sub></div>

<table>
  <tr>
    <td width="50%"><img src="docs/media/properties.png" alt="Properties in the dark palette" width="100%" /><br /><sub><b>Properties in the dark palette.</b></sub></td>
    <td width="50%"><img src="docs/media/properties-light.png" alt="Properties in the light palette" width="100%" /><br /><sub><b>Properties in the light palette.</b></sub></td>
  </tr>
</table>

## Why it is different

| Others | Ryofiles |
| :--- | :--- |
| Archives open in another program | Look inside, take out one file, extract and compress right here, with one Undo |
| Changes in a repository are seen in a terminal | Marks on the files, the difference line by line, and a commit of the files you tick, with one Undo |
| Another program tells what fills the disk | A map of any folder beside your files, its largest files, and those you have twice |
| The same few steps for every batch of files | Keep them under a name as a recipe: rename, make smaller, copy, move, pack, unpack. It shows what will happen first, and one Undo takes it all back |
| A thumbnail decoder runs with the app's permissions | Every C decoder runs in bwrap behind a syscall allowlist; small stills use Go's memory-safe decoders under fixed caps, with no unsandboxed fallback |
| A corrupt image can hang or escape the previewer | Signatures are checked first, output is read without following links, and a failed preview never replaces the listing |
| The app may have network code you did not notice | The Go backend has no network code at all |
| Delete is final and overwrites are easy | Trash comes first, overwrite is refused by default, and destructive actions confirm |
| A search is typed again every time | Keep it under a name, and open it again from Home or the sheet with live results |
| Your tabs are lost when the window closes | Keep the tabs, the second folder and the shelf as a workspace, and open it with one click |
| The window looks like a separate program | It uses Ryoku's own modules and design tokens, so it reads as part of the desktop |

## Install

### Release tarball (recommended)

Already running the **0.36.0 tarball**? Open **Settings → Updates**, click
**Check for updates**, then **Update now**. If the old window fails to
open on your version of Lithic, install the new tarball directly.

To install **v0.36.1 pre-alpha** on x86_64 Ryoku, close Ryofiles and save the
[tarball](https://github.com/clem612/ryofiles/releases/download/v0.36.1/ryofiles-0.36.1-x86_64.tar.gz)
and its [SHA-256 checksum](https://github.com/clem612/ryofiles/releases/download/v0.36.1/ryofiles-0.36.1-x86_64.tar.gz.sha256)
to the same folder. Open a terminal there and run the following commands.

```sh
sha256sum -c ryofiles-0.36.1-x86_64.tar.gz.sha256 &&
tar -xf ryofiles-0.36.1-x86_64.tar.gz &&
cd ryofiles-0.36.1 &&
./install.sh
```

Open **Ryofiles** from the app menu or run `~/.local/bin/ryofiles` to launch
this copy directly. The installer runs as your user and needs no Go or Node
toolchain. If you already have Ryoku's experimental 0.13 package, the tarball
installs a separate copy under your home folder. Run the launcher above to
select that copy. Ryoku's system package gets its updates through the package
manager.

After the tarball install, use **Settings → Updates** to check for newer
[releases](https://github.com/clem612/ryofiles/releases) and choose **Update now**
when one is available. The updater includes GitHub pre-releases. To install
the new desktop icon after an in-app upgrade, run the new tarball installer
once. See [Ryoku Ink folder icon](#ryoku-ink-folder-icon) for live switching.

### From a source checkout

For development, clone the repository and run the checkout installer:

1. `git clone https://github.com/clem612/ryofiles.git`
2. `cd ryofiles`
3. `./install.sh`
4. If it asks for missing tools, copy and run the `sudo pacman` command it
   prints, then run `./install.sh` again.
5. Open your app menu and search for **Ryofiles**.

The checkout installer:

- checks for Quickshell, Go, `gio` and `flock`, and prints the exact install
  command if one is missing
- builds `backend/ryofiles-backend` and `updater/ryofiles-updater` from this
  checkout (on NixOS it builds the flake package instead). The app-menu entry
  runs those built binaries, so re-run `./install.sh` after pulling changes; a
  stale binary would otherwise be paired with the newer UI
- writes a desktop entry with absolute paths to this clone and links the
  singleton lock helper into `~/.local/bin`

A checkout does not update itself: it has no release tree to swap. The tarball
install is the one that does.

### Ryoku Ink folder icon

The dock and app menu use one **Ryofiles** entry. The folder has a transparent
background and keeps the same orange tab and dark pocket in all four styles.

<p>
  <img src="assets/icons/ryofiles-ink-lithic.svg" width="64" alt="Lithic folder" />
  <img src="assets/icons/ryofiles-ink-material.svg" width="64" alt="Material folder" />
  <img src="assets/icons/ryofiles-ink-adwaita.svg" width="64" alt="Adwaita folder" />
  <img src="assets/icons/ryofiles-ink-fluent.svg" width="64" alt="Fluent folder" />
</p>

To follow **Ryoku Settings → Appearance → Style** even while the app is
closed, run `./install.sh --adaptive-icon` from the checkout or unpacked
tarball. Pin Ryofiles once in **Stage Editor → Dock**. Switching between
Lithic, Material, Adwaita and Fluent keeps that pin.

The optional watch needs `jq` and a systemd user session. It checks the
style at login and when Ryoku saves settings. To keep the current folder
and stop watching, run `systemctl --user disable --now ryofiles-icon.path`.
A plain `./install.sh` picks the current style once, falling back to Lithic
if the setting or `jq` is unavailable. An in-app upgrade leaves your launcher
and watch preference alone.

### Package build

`./package.sh` builds a relocatable tree under
`dist/ryofiles-$(cat VERSION)/usr` without writing outside the checkout. It
holds the launcher, the lock helper, the QML, the backend, the updater,
`VERSION`, the desktop entry and the icon, so the target machine needs no Go
or Node toolchain. A distro package passes its staging root:

```sh
./package.sh --destdir "$pkgdir" --prefix /usr
```

A distro install under `/usr` reports that the copy belongs to the system, so
the in-app updater stays out of the package manager's way.

`./package.sh --tarball` builds the release archive and its `.sha256` under
`dist/`. Use the [hand-test checklist](docs/hand-test-v1.0.0.md) before a release.

### Branches and testing releases

- **`unstable`** is the default development branch. Start short-lived branches
  here and open pull requests back into it. Ordinary merges run checks and
  leave the published version alone.
- **`main`** is frozen at the first pre-alpha, `v0.36.0`. It is reserved for a
  future stable release. There is no stable build yet.
- **`vX.Y.Z`** identifies the exact commit used to build a release. Every
  release from `unstable` is a GitHub pre-release.

For maintainers, `./scripts/release.sh 0.36.2` is an example of preparing the
next version locally. It updates `VERSION` and `Config.qml` together. With
`--push` on a clean, up-to-date `unstable`, the helper creates and pushes a
release branch. On a topic branch it pushes that branch. Review the changes
and merge the version bump into `unstable` when ready. After the tests pass,
GitHub publishes the tag, tarball and checksum.

> [!WARNING]
> Ryofiles is pre-alpha and has not had a human security review. Try it on a
> machine you can afford to reinstall, and keep backups of anything important.
> See [known limitations](docs/known-limitations.md) for what it does not do
> yet.

## NixOS

NixOS has no `/usr/bin`, so there `./install.sh` builds the flake package
instead. It links the build to `.nix-ryofiles` in this checkout and points the
app menu entry at it. Run `./install.sh` again after pulling changes. The
flake builds the backend with every helper tool pinned to its Nix store path,
and the launcher uses Ryoku's QML modules (Lithic, Ryoku.Ui) from the Ryoku
flake. The flake owns updates on NixOS; the in-app updater refuses to run
there.

| Platform | How it runs |
| :--- | :--- |
| Arch and CachyOS | the release tarball, or `./install.sh` for a checkout |
| NixOS | `./install.sh` builds the flake and links `.nix-ryofiles` |

- Install for the app menu: `./install.sh`
- Try it once: `nix run .`
- Install for your user: `nix profile install .#ryofiles`
- Develop: `nix develop`, then `./run.sh` and
  `cd backend && go test -count=1 -ldflags "$RYOFILES_TEST_LDFLAGS" ./...`

In a system flake that already uses Ryoku, add the input and reuse its Ryoku
and nixpkgs, so the compiled QML plugins match the Qt that Quickshell uses:

```nix
inputs.ryofiles = {
  url = "github:clem612/ryofiles";
  inputs.nixpkgs.follows = "nixpkgs";
  inputs.ryoku.follows = "ryoku";
};
```

Then add `inputs.ryofiles.packages.x86_64-linux.ryofiles` to
`environment.systemPackages`, or apply `inputs.ryofiles.overlays.default`.
Only `x86_64-linux` builds for now.

## Day to day

`./run.sh` builds the backend and opens the app from this checkout. Use this
when changing code instead of launching from the app menu.

| Key | What it does |
| :--- | :--- |
| Ctrl+L | Focus the path field |
| Alt+Left / Alt+Right | Back and forward through history |
| Ctrl+T / Ctrl+W | Open a new folder tab / close the active tab |
| Ctrl+Tab / Ctrl+Shift+Tab | Next / previous folder tab |
| Ctrl+F | Open file search; find in the text in the drawer; focus Settings search when Settings is open |
| Ctrl+Shift+F | Search files |
| F5 / Ctrl+R | Refresh the open folder |
| Ctrl+H | Show or hide hidden files |
| Space | Open the chosen file in the drawer, or close it |
| Enter | Open; in the drawer, write in a text or enlarge a picture |
| Ctrl+S | In the drawer: save the text |
| Ctrl+I | Show or hide the details panel |
| F9 | Expand or close the side bar |
| Ctrl+1 / Ctrl+2 / Ctrl+3 / Ctrl+4 | Tiles, List, By day, Details |
| Ctrl+Scroll up / Ctrl+Scroll down | Increase / decrease item size |
| Ctrl+A | Select all visible items |
| Ctrl+C / Ctrl+X / Ctrl+V | Copy / cut / paste |
| Ctrl+B | Keep the chosen files on the shelf; with none chosen, open it |
| F3 | Open a second folder beside this one, or close it |
| F6 | Go to the other of the two folders |
| Ctrl+Shift+N | New folder in the open location |
| F2 | Rename the chosen file, or many at once |
| Ctrl+M | Show what fills the chosen folder, or the open one |
| Alt+Enter | Open Properties |
| Delete | Move to Trash; in Trash, delete selected items or empty Trash |
| Ctrl+Z / Ctrl+Shift+Z | Undo / redo the last supported action |
| Ctrl+/ | Keyboard shortcuts |
| Ctrl+, | Settings |
| Escape | Close what is open, clear the selection, then go back as far as Home |
| In Settings: Ctrl+K / / | Focus Settings search |
| In Settings: Ctrl+Tab / Ctrl+Shift+Tab | Next / previous Settings page |

The open folder is the sheet. The folders above it stand in the long line at
its side, from the root of its place down; click one to go back up to it. Other
tabs stand below them. Open one from the **+** at the foot of the rail, the
three-dot menu or **Ctrl+T**. Each tab keeps its own folder, back and forward
history, search and selection. Drag a tab along the line to reorder it, click it
with the middle button or press its cross to close it. Right-click a folder, a
place or a mounted device to open it in a new tab.

Tabs and their state are saved when the app closes and restored the next time
it opens: folders, order, active tab, history, search bar state and
selection, with an active search rerun on restore. The very first launch —
or a session file that is missing or unreadable — opens the home folder.

Search in the bar at the foot, with **Ctrl+F**, **Ctrl+Shift+F** or
**Search files** in the three-dot menu. **Here** searches the open folder and
its subfolders; **Everywhere** searches from the filesystem root, skipping
system virtual folders. Filters narrow results by type, size, modified date
and text content, and the scope choice is remembered. Text that starts with `/`
or `~` is a path to go to; **Ctrl+L** puts the open folder's path there.

The open folder refreshes when another app creates, renames, deletes or edits
a file, including selection details, previews and open search results. Trash
is not watched; **F5** or **Ctrl+R** still refreshes manually.

**Settings** covers View defaults including sidebar icon colours (the
wallpaper accent or fixed Material category hues), the preview cache, updates
and keyboard shortcuts. With `LITHIC_DESIGN=material`, `adwaita` or `fluent`
the window follows that design.

In any layout, **Ctrl+click** toggles individual items and **Shift+click**
selects a range. Click blank space to clear the selection.

When a folder extends past the bottom of the pane, drag the scrollbar on
the right or scroll over it with the mouse wheel. This keeps your selection.

- **Drag from blank space** or a gap between items to draw a selection box.
  Tiles leave 14 px between them at every size. In a list, start beside
  the lines.
  Hold the pointer near the top or bottom edge to scroll. Release to keep
  the highlighted files, or press **Escape** to restore the original selection.
  Hold **Ctrl** when starting the box to toggle the items it touches, or
  **Shift** to add them.
- Drag any selected item to take the group with you. Its icon or thumbnail
  follows the pointer, including when you drag out of Ryofiles.
- Drop on a folder or a row in Places and choose **Copy Here**, **Move Here**,
  **Link Here** or **Cancel**. A link is a shortcut to the original path.
  Press **Escape** to cancel the drag or dismiss the menu.
- Hold **Ctrl** when dropping to copy without the menu. If a name already
  exists, Ryofiles leaves that item alone. Other items can still succeed.
- Drop one folder on the free space of the rail to pin it.
- Drag out of the window to offer local files to another app. Drop local
  files from another app onto a folder, a Place or the open pane and confirm
  **Copy**. Transfers between apps are copy-only. Trash takes no drops.

Right-click a file for Open, Rename, Copy, Cut, Properties and Trash. On Ryoku a
picture also has **Set as Wallpaper**; the desktop keeps a copy of its own. Properties
also works on a group of selected files and reports the combined size.

Right-click blank space and choose **Create New → Folder** or
**Create New → File**. Right-click a single folder to create inside it
without opening it. Check the destination, type a name and press Enter.
If the name is taken, edit it and try again. Creation is unavailable in
Trash or through shortcuts.

Under **File**, choose **Text File** for a `.txt` name or **Empty File** to
type the entire name yourself, with or without an extension. **Word**,
**Excel**, **Markdown** and **CSV** are also available directly.
**Show More** switches to a scrollable list of code and configuration
formats. Choose **Show Less** or reopen the menu to return to the first list.
Only Word and Excel write document contents. Those two choices need a
filesystem that supports unnamed temporary files.

The buttons beside the folder's name choose **Tiles**, **List** or **By day**.
At Home there is also **Overview**. **Details**, a table with its own columns, is in the menu
next to them under **Layout**. Ryofiles remembers your choice between launches.

- **Tiles** fill the width in rows of one height, each picture in its own shape.
  A long name loses its middle, so you can still see the ending.
- **List** shows one file to a line with its picture, kind, size and date.
- **By day** groups the tiles under the days they changed.
- **Overview** is what Home opens on: where you left off, your disk, old
  downloads, what changed today and the folders you keep close.
- **Details** shows one file per row with **Name, Type, Size and Modified**.
  Size shows file sizes and counts the immediate contents of folders.
  Open Properties for a folder's total size.

In **Details**, click a heading to sort and click it again to reverse the
order. Drag a divider to adjust the widths of the two columns it separates.
All columns stay in view as the window narrows. Widen the window to restore
your preferred widths. Drag a heading to move it. Name stays first.
Right-click the header or use **Layout → Choose columns** to
show or hide columns, including Owner and Permissions. Ryofiles saves the
visible columns, order and widths. **Reset columns** restores the defaults.

## Auto-update

A release tarball install checks GitHub about every half hour. The check
follows the newest published release, including the pre-alpha pre-releases
used for every 0.x version, so every tarball install is offered the same
version. When a newer release exists, the window says so, and Settings →
Updates shows the version with an **Update now** button. Installing is one
click because the swap reloads the app.

Updating waits for running copies and moves to finish, downloads the release
tarball, checks its size and SHA-256 against the published `.sha256`, unpacks
it into a staging folder beside the install, swaps the whole tree with two
renames and reloads the window. The previous tree stays in place until the new
one is verified, so a failed download, checksum or swap changes nothing and
the notice names the cause. The app itself never talks to the network: a small
updater helper does, and the Go backend keeps its no-network rule.

- Turn it off for one run:
  `RYOFILES_AUTOUPDATE=0 ~/.local/bin/ryofiles`
- The updater refuses NixOS, source checkouts, incomplete installs, trees
  outside your home directory and folders your account cannot write. A distro
  package under `/usr` belongs to the package manager, and the app says so
  instead of trying.
- Release assets are `ryofiles-<version>-x86_64.tar.gz` and its `.sha256`.
- The updater offers the highest published numeric version, including
  pre-releases. All builds from `unstable` are for testing only.
- A release is trusted through the GitHub account that publishes it. The
  checksum catches a damaged or partial download, not a compromised release,
  and there are no signed releases yet.

## Checks

- `cd backend && go test ./...` (on NixOS, `nix build` runs the suite with
  the pinned tools, or use the dev shell command above)
- `cd updater && go test ./...`
- `node --test quickshell/lib/*.test.mjs`
- `./package.sh --tarball` builds the release archive and checksum under `dist/`
- `tests/release.sh` tests version bumps against a disposable local Git remote
- `tests/app-icon.sh` checks the four folder icons and launcher handling with `jq` in a disposable directory
- `tests/Case.qml` is the `TestCase` of all window tests: a failure prints the line, the values and how long the window stood still
- `tests/file-gestures.sh` runs the app offscreen with QtTest and a disposable home
- `tests/home.sh` covers Home, the way into a folder and back, and the double click
- `tests/places.sh` checks that the side bar, Home and the search bar find the folders of a home in another language
- `tests/tabs.sh`, `tests/search.sh` and `tests/live-refresh.sh` cover folder tabs, recursive search and live refresh
- `tests/session.sh` covers cold boot on the home folder and tabs restoring across launches
- `tests/file-creation.sh` checks creation, collisions and cancellation in a disposable home
- `tests/disk.sh` checks that the window never waits for a busy disk (needs a C compiler)
- `tests/slow-drive.sh` times a folder press on a spinning disk, with a FUSE filesystem of its own (needs fuse3)
- `tests/tile-drop.sh` presses files while the tiles of such a disk still load, and checks that the words opened come first and every tile gets its picture
- `tests/find-lag.sh` notes the frames while the find bar closes, and says when its rows left before its frame did
- `tests/device-mount.sh` checks device mounting and safe eject with fake pinned helpers
- `reuse lint` checks the repository's copyright and license metadata with the [REUSE tool](https://reuse.software/)
- `tests/licensing.sh` checks the packaged notices and the offline About dialog in a disposable home
- launch the app and confirm there are no QML errors

## Security

Start with [`SECURITY.md`](SECURITY.md): threat model, hard rules, research and
dated change log. [`FIXES.md`](FIXES.md) records each fixed bug,
[`OPEN-BUGS.md`](OPEN-BUGS.md) lists what is still open, and the `obNNN_test.go`
files in [`backend/`](backend/) prove the individual fixes. Reports are
welcome, but there is no disclosure policy beyond the one written in
`SECURITY.md` yet.

## Where things are

| Guide | What it covers |
| :--- | :--- |
| [`SECURITY.md`](SECURITY.md) | Threat model, hard rules and the dated security log. |
| [`ROADMAP.md`](ROADMAP.md) | The version plan, current state and deferred work. |
| [`BACKLOG.md`](BACKLOG.md) | Every planned feature, grouped by area. |
| [`docs/known-limitations.md`](docs/known-limitations.md) | What Ryofiles does not do yet and where a feature has a deliberate limit. |
| [`CHANGELOG.md`](CHANGELOG.md) | User-visible changes, newest first. |
| [`FIXES.md`](FIXES.md) | Each closed bug, with the fix and its proof. |
| [`OPEN-BUGS.md`](OPEN-BUGS.md) | What is still broken or pending. |
| [`quickshell/`](quickshell/) | The Quickshell frontend and pure JS helpers. |
| [`backend/`](backend/) | The Go backend, line-delimited JSON over stdin and stdout. |
| [`updater/`](updater/) | The release updater: check, download, verify and swap. |
| `package.sh`, `packaging/install.sh` | Release tarball build and end-user install. |
| `.github/workflows/release.yml`, `scripts/release.sh` | CI release and the version bump helper. |
| `flake.nix`, `nix/` | NixOS package, dev shell and checks. |
| `run.sh`, `install.sh` | Private run and checkout launcher install. |
| [`agents/`](agents/) | The role contracts used while developing the app. |

## License

Copyright © 2026 Ryofiles contributors.

You can redistribute and modify Ryofiles under the
[GNU General Public License, version 3 only](LICENSE) (`GPL-3.0-only`).
Ryofiles comes without warranty.

Open **⋮ → About Ryofiles → View license** to read the full terms offline.
**Source code** opens the project's GitHub page in your browser.
Standalone and Nix packages install the license and [credits](NOTICE)
under `share/licenses/ryofiles/`.

See the [licensing guide](docs/licensing.md) for source headers, third-party
notices and the checklist for publishing a binary release.

## Project and support

[**Source**](https://github.com/clem612/ryofiles) · [**Report a bug**](https://github.com/clem612/ryofiles/issues) · [**Ryoku Discord**](https://discord.gg/8KjBmUEyKA)

<div align="center">

---

<sub>**力と美のために · For the sake of power and beauty.**</sub>

</div>
