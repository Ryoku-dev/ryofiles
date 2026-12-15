<div align="center">

<img src="assets/logo-mark-v2.png" alt="Ryoku" width="140" />

# Ryofiles

**力と美のために** · *For the sake of power and beauty.*

A private-first file manager for Ryoku, drawn in the desktop's live design
language. A Quickshell frontend over a small Go backend. Pre-alpha, public so
it can be security reviewed, and not packaged yet.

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
security design can be reviewed. It is still unreviewed and nothing is packaged
yet, so treat it as a project to try and to pick apart, not a daily driver.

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
| A thumbnail decoder runs with the app's permissions | Every C decoder runs in bwrap behind a syscall allowlist; small stills use Go's memory-safe decoders under fixed caps, with no unsandboxed fallback |
| A corrupt image can hang or escape the previewer | Signatures are checked first, output is read without following links, and a failed preview never replaces the listing |
| The app may have network code you did not notice | The Go backend has no network code at all |
| Delete is final and overwrites are easy | Trash comes first, overwrite is refused by default, and destructive actions confirm |
| The window looks like a separate program | It uses Ryoku's own modules and design tokens, so it reads as part of the desktop |

## Install

Open a terminal and run these one at a time:

1. `git clone https://github.com/clem612/ryofiles.git`
2. `cd ryofiles`
3. `./install.sh`
4. If it asks for missing tools, copy and run the `sudo pacman` command it
   prints, then run `./install.sh` again.
5. Open your app menu and search for **Ryofiles**.

That is the whole install. The desktop entry points at the folder you cloned.

### Package build

`./package.sh` builds a relocatable tree under
`dist/ryofiles-$(cat VERSION)/usr` without writing outside the checkout. It
holds the launcher, the lock helper, the QML, the backend, the desktop entry
and the icon, so the target machine needs no Go or Node toolchain. A distro
package passes its staging root:

```sh
./package.sh --destdir "$pkgdir" --prefix /usr
```

A packaged install updates through the package manager, so the checkout
updater stays off. `VERSION` is the single version source, and
`quickshell/lib/version.test.mjs` fails when `Config.qml` drifts from it.
The release hand-test list is in `docs/hand-test-v1.0.0.md`.

> [!WARNING]
> Ryofiles is pre-alpha and has not had a human security review. Try it on a
> machine you can afford to reinstall, and keep backups of anything important.
> See [known limitations](docs/known-limitations.md) for what it does not do
> yet.

### What install.sh does

- checks for Quickshell, Go, `gio` and `flock`, and prints the exact install
  command if one is missing
- builds `backend/ryofiles-backend` from this checkout (on NixOS it builds
  the flake package instead). The app-menu entry runs that built binary, so
  re-run `./install.sh` after updating the checkout; a stale binary would
  otherwise be paired with the newer UI
- writes a desktop entry with absolute paths to this clone and links the
  singleton lock helper into `~/.local/bin`

## NixOS

NixOS has no `/usr/bin`, so there `./install.sh` builds the flake package
instead. It links the build to `.nix-ryofiles` in this checkout and points the
app menu entry at it. Run `./install.sh` again after pulling changes. The
flake builds the backend with every helper tool pinned to its Nix store path,
and the launcher uses Ryoku's QML modules (Lithic, Ryoku.Ui) from the Ryoku
flake.

| Platform | How it runs |
| :--- | :--- |
| Arch and CachyOS | `./install.sh` builds the backend from this checkout |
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
| Ctrl+L | Jump to a path |
| Ctrl+F | Open the search bar |
| Ctrl+Shift+F | Search files (opens the search bar) |
| Ctrl+T / Ctrl+W | Open a new tab / close the active tab |
| Alt+Left / Alt+Right | Back and forward through history |
| F5 / Ctrl+R | Refresh the open folder |
| Ctrl+Shift+N | New folder in the open location |
| F2 | Rename |
| Delete | Move to Trash |
| Ctrl+Z / Ctrl+Shift+Z | Undo / redo |
| Ctrl+I | Show or hide the preview pane |
| Ctrl+/ | Keyboard shortcuts |
| Ctrl+, | Settings |
| Escape | Dismiss |
| Ctrl+H | Show or hide dot-prefixed files |

Folder tabs open from **New Tab** in the three-dot menu or **Ctrl+T** and
appear once a second tab exists. Each tab keeps its own folder, back and
forward history, search bar state and selection; the strip lines up with the
file list pane and tabs can be dragged to reorder. Right-click a folder, a
sidebar place or a mounted device to open it in a new tab. Sidebar context
menus open at the pointer.

Tabs and their state are saved when the app closes and restored the next time
it opens: folders, order, active tab, history, search bar state and
selection, with an active search rerun on restore. The very first launch —
or a session file that is missing or unreadable — opens the home folder.

Search opens from the toolbar button, **Ctrl+F**, **Ctrl+Shift+F** or
**Search files** in the three-dot menu. **Here** searches the open folder and
its subfolders; **Everywhere** searches from the filesystem root, skipping
system virtual folders. Filters narrow results by type, size, modified date
and text content, and the scope choice is remembered.

The open folder refreshes when another app creates, renames, deletes or edits
a file, including selection details, previews and open search results. Trash
is not watched; **F5** or **Ctrl+R** still refreshes manually.

**Settings** covers View defaults including sidebar icon colours (the
wallpaper accent or fixed Material category hues), the preview cache, updates
and keyboard shortcuts. With `LITHIC_DESIGN=material`, `adwaita` or `fluent`
the window follows that design; engraved ornaments appear only in Lithic.

In any layout, **Ctrl+click** toggles individual items and **Shift+click**
selects a range. Click blank space to clear the selection.

When a folder extends past the bottom of the pane, drag the scrollbar on
the right or scroll over it with the mouse wheel. This keeps your selection.

- **Drag from blank space** or a gap between items to draw a selection box.
  At all seven sizes, each layout leaves at least 10 px between items
  and along the left and right edges of the file pane.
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
- Drop one folder on the **Places** heading to pin it.
- Drag out of the window to offer local files to another app. Drop local
  files from another app onto a folder, a Place or the open pane and confirm
  **Copy**. Transfers between apps are copy-only. Trash takes no drops.

Right-click a file for Open, Rename, Copy, Cut, Properties and Trash. Properties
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

Open the **three-dot menu** and click **Layout**. The submenu opens to the
left, or to the right in right-to-left interfaces. Ryofiles remembers your
layout between launches. The toolbar's layout button cycles through
**List → Grid → Details → List**. Its icon shows the next view, and returning
to List restores your preferred column count.

- **List** shows **1, 2 or 3 files across**, each with an icon or preview
  and its name. Narrow panes temporarily show fewer files across. Widen the
  pane or reduce the icon size to bring the remaining columns back.
- **Grid** shows preview tiles. A single row stays compact. With multiple
  rows, the gaps between tiles match the space along both sides of the pane.
  Names wrap across up to three lines. If a name still needs more space,
  the middle of the last line becomes an ellipsis so you can see the ending.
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

While the app runs it watches the checkout's GitHub origin about once a
minute. When a new commit lands on `main` and the checkout is clean, a
prompt asks what to do. **Update now** builds the new version in a scratch
worktree, swaps both binaries atomically, fast-forwards, live-reloads the
window and restarts the backend; a running copy or move finishes first.
**Later** closes the prompt, and it asks again at the next launch, so an
update can never be lost. Any failure changes nothing, and the notice names
the cause. The prompt is the temporary shape; a proper updates section with
a check-now button arrives with the settings window.

- Turn it off for one run: `RYOFILES_AUTOUPDATE=0 ./run.sh`
- Require a good signature on every incoming commit:
  `RYOFILES_UPDATER_REQUIRE_SIGNATURES=1` (git must trust the signing key)
- The updater refuses non-https remotes, dirty or diverged checkouts, and
  NixOS installs, where the flake owns updates
- The menu launcher needs no extra step after an auto-update: it runs this
  same checkout. Re-run `./install.sh` only when `run.sh` or `install.sh`
  themselves changed.

## Checks

- `cd backend && go test ./...` (on NixOS, `nix build` runs the suite with
  the pinned tools, or use the dev shell command above)
- `node --test quickshell/lib/*.test.mjs`
- `tests/file-gestures.sh` runs the app offscreen with QtTest and a disposable home
- `tests/tabs.sh`, `tests/search.sh` and `tests/live-refresh.sh` cover folder tabs, recursive search and live refresh
- `tests/session.sh` covers cold boot on the home folder and tabs restoring across launches
- `tests/file-creation.sh` checks creation, collisions and cancellation in a disposable home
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
| `flake.nix`, `nix/` | NixOS package, dev shell and checks. |
| `run.sh`, `install.sh` | Private run and launcher install. |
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
