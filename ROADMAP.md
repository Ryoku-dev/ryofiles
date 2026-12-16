# ryofiles roadmap

Versioned, maintainer-led through pre-alpha. A pre-alpha package may be public
for review, but it is not ready for everyday use. The rule is the same one
Ryoku uses: **it lands with a test or it does not land.** Every version leaves
the app runnable.

Versions are `vMAJOR.MINOR.PATCH`. While in pre-alpha, versions are `0.x`.
`v1.0.0` is the alpha milestone for wider testing as an optional standalone
package, not a PR into Ryoku. `v1.1.0` is beta and `v2.0.0` is the stable
daily-driver release.

## Status

Stage is a plain-language label, not a version. Pre-alpha means still changing,
not ready for everyday use, and offered for review. Alpha means the first
milestone for wider testing, with rough edges expected. Beta means real users
are daily-driving it and fixes matter more than features. Release means it
ships as its own optional add-on, like Ryotunes.

Version numbers in the table are roadmap labels, and the table runs ahead of
`VERSION`, which still reports 0.13.0. The intended first public package is
`v0.36.0`, after the maintainer hand-tests the release build and bumps
`VERSION`. CI will publish that version as a GitHub pre-release, clearly titled
pre-alpha; it is not the v1.0.0 alpha.

| Version | Name | Stage | Status |
|---|---|---|---|
| v0.0.1 | scaffold | pre-alpha | done |
| v0.1.0 | static list | pre-alpha | done |
| v0.2.0 | real backend | pre-alpha | done |
| v0.3.0 | navigation | pre-alpha | done |
| v0.3.5 | selection and details | pre-alpha | done |
| v0.4.0 | operations | pre-alpha | done |
| v0.5.0 | thumbnails and search | pre-alpha | done |
| v0.6.0 | polish | pre-alpha | done |
| v0.7.0 | security hardening | pre-alpha | done |
| v0.8.0 | backend contract and cancellation | pre-alpha | done |
| v0.9.0 | frame polish | pre-alpha | done |
| v0.10.0 | direct file handling | pre-alpha | done |
| v0.11.0 | work progress | pre-alpha | done |
| v0.12.0 | information and properties | pre-alpha | done |
| v0.13.0 | view sizing | pre-alpha | done |
| v0.14.0 | backend correctness | pre-alpha | done |
| v0.15.0 | standalone package prep | pre-alpha | in progress (package done, security review open) |
| v0.16.0 | custom Places | pre-alpha | done |
| v0.17.0 | symlink awareness | pre-alpha | done |
| v0.18.0 | drag selection and file drops | pre-alpha | done |
| v0.19.0 | file pane spacing and scrollbar | pre-alpha | done |
| v0.20.0 | file and folder creation | pre-alpha | done |
| v0.21.0 | licensing and About | pre-alpha | done |
| v0.22.0 | design token adaptation | pre-alpha | done |
| v0.23.0 | undo and redo | pre-alpha | done |
| v0.24.0 | three-dot menu, view state and Settings window | pre-alpha | done |
| v0.25.0 | desktop file clipboard | pre-alpha | done |
| v0.26.0 | device mount and safe eject | pre-alpha | done |
| v0.27.0 | editable basic permissions | pre-alpha | done |
| v0.28.0 | trash restore and undo | pre-alpha | done |
| v0.29.0 | undo and redo phase 2 | pre-alpha | done |
| v0.30.0 | copy and move conflicts | pre-alpha | done |
| v0.31.0 | preview pane | pre-alpha | done |
| v0.32.0 | folder tabs | pre-alpha | done |
| v0.33.0 | recursive search | pre-alpha | done |
| v0.34.0 | live refresh | pre-alpha | done |
| v0.35.0 | saved tabs | pre-alpha | in progress (awaiting hand-test) |
| v0.36.0 | release tarball and in-app updates | pre-alpha | in progress (awaiting hand-test) |
| v1.0.0 | first alpha | alpha | planned |
| v1.1.0 | beta | beta | planned |
| v2.0.0 | stable daily driver | release | planned |

## Current state

Ryofiles is pre-alpha and has not had an independent security review. The
planned `v0.36.0` package is for experimental Ryoku-dev testing and review, not
everyday use. Until that package is hand-tested and published, only the
maintainer has tested the pending release work.
Every feature through v0.34.0 is hand-tested and committed on `main`.
The Material style tokens were refreshed on 2026-12-15 to match Ryoku's
updated Material style (`667c7ea`), including sidebar icon colour choice,
the tab hover wash, the sidebar staying under the toolbar with tabs open and
sidebar context menus opening at the pointer.
v0.35.0 saved tabs is implemented and waiting for the maintainer's hand
test: the app writes its open tabs to `session.json`, reopens them with
their folders, history, search state and selection, and a cold boot opens
the home folder.
v0.36.0 packaging is implemented and also waiting for a hand test:
`./package.sh --tarball` builds `dist/ryofiles-<version>-x86_64.tar.gz` and
its checksum, CI publishes both when a pushed commit bumps `VERSION`, and a
tarball install checks GitHub, verifies the checksum and swaps the whole
tree in place. The intended first tag is `v0.36.0`; bump `VERSION` only after
the release tarball has passed the maintainer's hand-test.
v0.15.0's
package work is done and the maintainer installed and launched the staged tree,
but its row stays open until the human security review is closed (the checklist
in `docs/hand-test-v1.0.0.md` is unticked). `VERSION` still reports 0.13.0
until the maintainer bumps it. `BACKLOG.md` holds the desired features that are
not yet scheduled into a version.

Shipped in the private branch:

- **Browsing**: real listings, navigation with back/forward and an editable path
  field, Grid/List/Details with seven shared view sizes, sort, hidden files,
  recursive search with a Dolphin-style search bar and name, type, size, date and content filters, live
  refresh of the open folder through inotify, sandboxed thumbnails, three
  responsive frame classes, Places with custom pins, symlinks drawn as their
  target icon under a badge, a right-edge scrollbar, 10 px spacing, drag
  selection and drag-and-drop with Copy/Move/Link, and folder tabs with
  per-tab history, search and selection.
- **Operations**: copy/cut/paste with desktop clipboard and external drops,
  rename, Trash with a merged multi-disk view, Restore from Trash, Empty Trash,
  cross-filesystem move, conflict choices (Skip, Keep Both, Replace to Trash)
  for copy and move, undo/redo for renames, same-filesystem moves, Trash
  actions, Create New, Copy, Link and permission changes, Create New for files
  and folders including blank Word and Excel documents, the sidebar work panel,
  and auto-update.
- **Inspection**: Properties for one item, one folder or a group with recursive
  folder sizes and counts, editable basic permissions for Owner/Group/Others,
  the preview pane with thumbnail, type, size, modified time, folder counts,
  dimensions, duration and EXIF camera and date, the About dialog and GPLv3
  license view.
- **Devices**: mount, unmount and safe eject from the sidebar. The mount icon
  mounts directly, clicking an unmounted row opens a mount prompt, and eject
  asks for confirmation; unmount runs directly. Unmount and eject refuse while
  app tasks are running.
- **Chrome**: the three-dot menu, remembered view state, the Ryofiles Settings
  window (View, Thumbnails, Updates, Shortcuts), folder tabs, the Dolphin-style
  search bar and live folder refresh, and Material/Adwaita/Fluent token
  adaptation with engraved ornaments only in Lithic. Material follows the
  updated Ryoku tokens with `MaterialShape` discs on sidebar subrows,
  icon-free headers, a wallpaper accent or fixed category colour choice for
  sidebar icons in Settings, a rounded tab hover wash, the sidebar anchored
  under the toolbar when tabs are open, and sidebar context menus that open at
  the pointer.
- **Safety**: bwrap and seccomp sandbox for untrusted decoders, in-process Go
  still decoders under caps, private cache, pinned helper tools, protocol
  validation, pinned error messages and licensing notices.

Deferred, deliberately, with a reason:

- **A persistent decoder worker**: backlog. The open folder refreshes live
  through inotify, and touched previews are forgotten when a change event
  arrives; the persistent decoder worker is the large-image fix, where a
  sandbox process per file still costs about 30 ms.
- **Prefetch scheduling hardening**: backlog. A stale prefetch generation,
  reserved slots for visible work, optional preemption and a busy retry would
  keep the queue fair while a fast scroll competes with on-screen tiles.
  Deferred because each one changes queue or concurrency behaviour and needs
  its own tests.
- **Larger in-process still caps**: backlog. Raising the in-process still caps
  to 4 to 8 MP would cover more photos, but it needs a memory budget and a
  security review of the decoder path. Deferred because it changes security
  behaviour.
- **Split view and other daily-driver features**: backlog, promoted only after
  beta. Split view stays missing from the three-dot menu.
- **Reordering custom Places entries**: backlog, unscheduled. Drag a pinned row
  to a new position in Places.
- **LocalSend integration**: backlog, after v1.0.0. Share selected files with
  nearby devices and accept incoming files into the current folder through
  LocalSend itself. The Go backend stays network-free, so this needs a separate
  helper or desktop integration with a test, not new backend network code.
- **Locked folder, app-level encryption**: backlog, unscheduled. A folder whose
  files are encrypted with a vetted library and a password-derived key held
  only while unlocked. Names and metadata are encrypted too, so another file
  manager sees only opaque encrypted files. Decryption goes to a private 0700
  path and is cleaned up on close. This stops other apps from reading the
  files, but they can still delete or rename them. That limit is documented,
  not hidden, and this is never called a delete-protection feature.
- **Protected vault, delete protection**: backlog, unscheduled, with a version
  assigned only after the standalone package and review gates exist. A
  root-owned vault store and a small privileged helper installed by a system
  package. The helper holds the key, checks the password and performs every
  read and write. Ryofiles gets no direct filesystem access to the vault and
  talks over a narrow IPC. Deletion requires sudo or the helper's explicit
  password check. Decoders still run in bwrap and plaintext goes through a
  private fd or temporary mount, never a user-writable path. This needs a
  service unit, privilege-boundary tests and a serious review before shipping.
- **Archive support, browse/extract/create**: backlog, unscheduled. Zip and tar
  browse as virtual folders, extraction into a chosen folder with no overwrite,
  and archive creation in the same feature. All parsing and extraction run
  inside the existing sandbox, with size bounds and refusal of absolute paths,
  `..` and escaping symlinks. Hostile-archive tests are required from the first
  version because the security log already records an Ark path-traversal CVE.
  Archive format details need a primary-source check before implementation.
- **Image upscaling with waifu2x**: backlog, unscheduled. Use the
  `waifu2x-ncnn-vulkan` binary Ryoku already ships, with a fixed argv array and
  no shell built from paths. Always write a new file beside the source and
  never overwrite it. Show progress in the work panel and honour cancel.
  Video upscaling stays separate because it is frame by frame and long-running.
  The exact command behaviour needs a primary-source check before coding.
- **Natural sort**: backlog, unscheduled. Sort names so item2 comes before
  item10 and remember the choice in the private config.
- **Checksum tool**: backlog, unscheduled. Compute SHA-256 for selected files
  with Go's standard library, with bounded reads and cancellation. Copy the
  value to the clipboard and verify a pasted hash. No shell and no network.
- **Manifest export**: backlog, unscheduled. Write a JSON or CSV listing of a
  folder with names, sizes and dates, with hashes opt-in. The reader chooses
  the output path and the app never overwrites an existing file.
- **Operation history**: backlog, unscheduled. Session only, kept in memory
  with timestamps, Undo and Redo actions, and repeat or retry actions. Nothing
  is persisted, so no paths are written to disk by the history feature.
- **Duplicate finder**: backlog, unscheduled. Filter by size first, hash in
  bounded batches, honour cancel and group the matches. Never delete
  automatically.
- **Copy path and copy as URI**: backlog, unscheduled. Context menu actions
  that put the absolute path or the file URI on the system clipboard.
- **Undo and redo beyond Phase 2**: backlog, unscheduled. Renames and
  same-filesystem moves are undoable since v0.23.0, Trash actions since
  v0.28.0, and Create New, Copy, Link and permission changes since v0.29.0.
  Permanent delete and Empty Trash stay not undoable and must never be
  presented as undoable.
- **Skip external-drop confirmation**: backlog, unscheduled. A Settings option
  to skip the confirmation dialog for drops from other apps (maintainer
  decision, 2026-12-15).

## v0.0.1 scaffold

Goal: the project exists and starts.

- directory layout, README, this roadmap
- minimal QML surface showing the app name and version
- minimal Go backend that answers `ping`
- `run.sh` starts the QML surface

Done means: `bash run.sh` opens a window, and `go test ./...` in `backend/` passes.

## v0.1.0 static list

Goal: learn QML lists without any backend.

- `FileManager.qml` with a `ListView`, a `ListModel` and 4 hardcoded entries
- `FileRow.qml` as one delegate showing name and a type glyph
- strings through `I18n.tr` where practical
- styling through `Ryoku.Ui` and Lithic

Done means: the window shows a scrollable list of fake files, and `qmllint` is clean on the QML tree.

## v0.2.0 real backend

Goal: replace fake data with the Go backend.

- add `listDir` to the backend: returns name, path and a coarse kind. Size and
  mtime are deliberately NOT in the listing: they need a stat per file, so a
  separate batched `stat` command handles them (see v0.3.5).
- QML calls it on startup and fills the model from the reply
- a JS helper in `lib/` parses and validates the reply, with a `.test.mjs`

Done means: the list shows the real home directory, and `go test ./...` plus the JS test pass.

## v0.3.0 navigation

Goal: move around the filesystem.

- double-click a directory to enter it
- back and forward with a browser-style history
- location field with a go action (Enter)
- backend sends an event when the directory changes (delivered in v0.34.0)

Done means: navigating a few levels deep and going back works without restarting the app.

## v0.3.5 selection and details

Goal: give the batched `stat` command a UI consumer and prepare for operations.

- single-click selection in list and grid view, shared selection state
- details/status bar at the foot of the file pane: size and modified time for
  the selection, fetched with one batched `stat` request
- `lib/files.js` gains pure size/date formatting with a Node test
- empty selection shows the folder's item count instead

Done means: selecting a file shows its real size and date, the stat request is
one batch, and all Go and Node tests pass.

## v0.4.0 operations

Goal: act on files.

- open a file through the desktop's default handler
- rename, copy, move and trash
- confirmation for destructive actions
- backend reports errors; QML shows them

Done means: each operation works on a test folder, and error cases are tested.

## v0.5.0 thumbnails and search

Goal: make it pleasant to browse.

- thumbnails for images, video and PDF generated by the backend and loaded as
  validated PNGs over `file://` URLs; Qt never decodes source files directly
- search field filtering the current directory
- optional split pane (not implemented; still deferred, see above)

Done means: browsing a folder with 1000 files stays responsive, with no per-delegate filesystem reads.

## v0.6.0 polish

Goal: make it a Ryoku app.

- full Lithic styling, light/dark and all four designs (the Material, Adwaita
  and Fluent pass landed later in v0.22.0)
- keyboard shortcuts and selection
- settings in a Ryofiles-owned window, not a Ryoku Settings page (delivered in
  v0.24.0; no Ryoku Settings page entry by decision)
- i18n for all visible strings
- packaging notes written down

Done means: it looks and behaves like a Ryoku app, not a standalone Qt window.

## v0.7.0 security hardening

Goal: make the app safe to point at a hostile file.

- sandbox image, video and PDF decoding with bwrap, resource limits and a
  cleared environment; refuse to decode unsandboxed
- private 0700/0600 cache with metadata checks and failure markers
- bounded decoder concurrency and in-flight deduplication
- harden path and name validation, protocol limits and fuzz tests
- written threat model and rules in SECURITY.md, kept up to date

Done means: a crafted file cannot reach the filesystem or network outside the
sandbox, a broken file is decoded once, and the app still works when thumbnails
are unavailable. No commit without the maintainer's hand test.

## v0.8.0 backend contract and cancellation

Goal: make in-flight work predictable when the user leaves a folder.

- a stable reply shape for backend commands, validated on the QML side
- cancel queued and running thumbnail decoders when a request is superseded
- prove a cancelled decoder leaves no orphan child process
- keep a failed thumbnail request from replacing the listing with the mockup

Done means: leaving a folder stops both running and queued decoders, and a
broken thumbnail never wipes the listing. Landed in the private Ryoku worktree
(`d2e6f4f10`, `726c8b673`, `4a7c3d918` and `c787ea530`; standalone history
starts at `9e12b91`).

## v0.9.0 frame polish

Goal: make the three frame classes behave like the native apps.

- the toggle closes the 272dp tree fully in Wide and Medium
- Compact hides the tree and opens it as an overlay drawer from the toolbar
- one Places tree shared by the drawer and the inline sidebar
- Devices shows mounted disks and partitions from `lsblk`, with correct names,
  sizes and browsable paths
- RTL languages mirror the frame from `I18n.rtl`, and row hover and selection
  washes span the full row so they stay under the text in both directions

Done means: resizing across the three classes changes structure, not just
spacing, the sidebar has one clean column with a single active wash,
and all four designs still load without QML errors.

## v0.10.0 direct file handling

Goal: act on a group of files without destination text boxes.

- Copy and Cut remember one or many paths in a pure clipboard helper
- Paste copies or moves every remembered path into the folder being viewed
- Ctrl+click toggles a file, Shift+click selects a range, Ctrl+A selects all
- Trash and Empty Trash confirm before permanent deletion
- pure selection and clipboard helpers, each with a Node test

Done means: copy, move and trash work for a group, the folder refreshes once,
and all tests pass. Landed in the private Ryoku worktree (`8bb63d7f5`,
`126077823` and `9b65c4a8f`).

## v0.11.0 work progress

Goal: make every background job visible in one small panel at the bottom of the
sidebar, above the "Folders" label.

- one row per active job: copy, move and move to trash only
- item-count progress for batched operations, driven by backend replies
- no thumbnail or Empty Trash rows; those stay quiet to avoid clutter
- normal fill uses `Tone.accent`, the track uses `Tone.line`, and failed work
  uses `Lithic.jasper`; no hard-coded green bar
- each row is its own card rectangle with a separate hover highlight; text and
  bar are inset so they stay inside the shape in every shell design
- a failed row stays red until it is dismissed, either on its own or through
  Clear completed, so a mid-copy failure is not missed by accident
- every row has a close glyph with its own hover wash; completed, failed and
  running work can all be hidden from the panel
- a Clear completed button in the footer removes every finished job, including
  failed ones, and leaves running work alone
- show at most two rows, with a chevron to expand and collapse when there are
  more than two
- cap the expanded list so it cannot squeeze the nav tree; show a `+N` badge for
  hidden jobs, red if any hidden job failed
- show elapsed seconds and a short translated label such as "Copying 37 / 300"
- add accessible names to each row and to the expand button
- shape the state so a future unzip operation can report byte progress without
  moving the panel

Done means: a 300-item copy moves the bar from zero to 300, a failed copy turns
that row red, and three simultaneous jobs show two rows plus a chevron. No
progress number is invented: the UI only shows counts it actually received.

## v0.12.0 information and properties

Goal: answer "what is this?" for one item or a group.

- the status line keeps the quick summary: size and date for one file, or
  "%1 selected" for a group
- a new `PropertiesDialog.qml` opens from right-click Properties and Alt+Enter
- one file: name, location, kind, size, modified date, owner and permissions
- one folder: the same, plus how many files and subfolders are directly inside
- many items: count, total size, shared parent, file/folder split, and "mixed"
  where owner or permissions differ
- extend the batched `stat` command with owner, permissions and immediate
  folder counts; QML only formats the answer
- add a pure `properties.js` summary helper with a Node test

Done means: selecting a folder shows its direct contents counts, selecting a
group shows a truthful summary, and the properties window opens for both list
and grid without a second stat request per row.

## v0.13.0 view sizing

Goal: let the user choose how much space each item gets.

- seven sizes from compact to about 300 px tiles for list rows and grid tiles
- one toolbar control cycles through them, no settings page yet
- previews grow with the tile and keep an even inner padding
- the chosen size applies to both views and follows Lithic, RTL and all four
  designs
- selection and thumbnails survive a size change

Done means: changing size changes only the space each item takes, not which
items are selected or how they behave.

## v0.14.0 backend correctness

Goal: close the known backend defects before any outside tester sees them.

- fix the cancelled thumbnail flight that wedges a key forever
- make cancel reach operations that are already running
- check paths at the point of use, including symlinks in earlier path parts
- bound trash and open, remove the detached reaper, and report failures honestly
- fix the request-id regex, the 64 KiB boundary and oversized-line handling
- add a deterministic probe for each fixed defect

Done means: no known hang, false cancel or path escape remains, and every
probe passes on the binary the app actually launches.

## v0.15.0 standalone package prep

Goal: make Ryofiles installable as its own optional add-on.

- `VERSION` is the single version source; `Config.qml` reports it and a Node
  guard fails when the two drift, while `nix/package.nix` and `package.sh`
  read `VERSION` directly
- `./package.sh` stages a DESTDIR tree with the launcher, lock helper, QML,
  backend, updater, `VERSION`, desktop entry and icon; the target needs no
  build tools
- the packaged launcher keeps the singleton lock and exports its install
  root, so a tarball install can update itself while a distro package under
  `/usr` reports that the folder is not writable
- a dated hand-test guide covers install, copy, move, trash, properties and
  sizing
- README, SECURITY, ROADMAP and BACKLOG are current
- a human security review is done and its findings are closed

Done means: it installs from the optional package, launches from the app menu,
and needs no build tools on the target machine. The package work is done and
the maintainer installed and launched the staged tree; the row stays open until
the human security review closes.

## v0.16.0 custom Places

Goal: let the user pin their own folders in Places while keeping the tree
usable when Places or Devices grow.

- add and remove custom folder entries in Places from the file pane's
  right-click menu
- custom entries live in the user's Ryofiles config, not in the app source
- paths are shown as folders and open through the same navigation code as built
  in Places
- the backend still validates every path; QML only stores the user's choice
- Devices can be folded into one row when the list grows
- the tree stays scrollable, with a minimum visible height that the work panel
  cannot take
- no external machine or network device is added without the user asking
- reordering pins stays backlog

Done means: a user can pin a folder, see it beside the built-in Places, remove
it again, and still reach Places and Devices by scrolling even with many pins
or connected devices.

## v0.17.0 symlink awareness

Goal: show a symlink for what it is, instead of hiding it behind a normal file
icon.

- `listDir` reports a link kind from the directory entry, plus a display-only
  target kind so the tile can draw the target's icon under the badge
- list and grid rows draw the target's folder or file icon with a link badge
  and a Link detail
- `stat` uses `Lstat` so Properties shows Link and the target path
- opening a symlink follows its target through the same validated path
- the backend still validates every target; no shell text and no network access

Done means: a shortcut is visibly a shortcut in both views and in Properties,
and opening one reaches its target without weakening the path checks from v0.14.

## v0.18.0 drag selection and file drops

Goal: select and move files with the pointer in every layout.

- `FilePointer.qml` handles clicks and drags in Grid, List and Details;
  `SelectionBox.qml` handles blank-space presses and gaps
- drag to select, Ctrl to toggle, Shift to add, Escape cancels; the box scrolls
  at the edges and updates the selection once on release
- `FileDrag.qml` passes the tile's preview to the desktop drag; dropping on
  folders or Places opens `FileDropMenu.qml` for Copy Here, Move Here, Link
  Here or Cancel
- Ctrl at drop copies directly; dropping one folder on the Places heading pins
  it; backend `link` creates an absolute symlink without replacing an existing
  entry
- drags out of Ryofiles are copy-only; incoming copies confirm in
  `TransferDialog.qml`

Done means: selection and drops behave the same in all layouts, a dropped
folder never overwrites, and `tests/file-gestures.sh` passes.

Hand-tested and committed 2026-12-13.

## v0.19.0 file pane spacing and scrollbar

Goal: keep every layout readable at both edges and make long folders scrollable
from the right edge.

- Grid, List and Details leave at least 10 px between items and at both sides
  of the listing; Details uses the same gap for its row highlight and hit area
- `FileScrollBar.qml` attaches to each listing on the right below the Details
  header, hides when all items fit, and leaves the 10 px selection gap
  available beside it
- the 20 px trial was reverted

Done means: `tests/file-gestures.sh` checks both edges at all seven sizes, and
the scrollbar appears only when the listing overflows.

Hand-tested and committed 2026-12-14.

## v0.20.0 file and folder creation

Goal: create files and folders from the file pane.

- blank space and Ctrl+Shift+N target the open folder; a single folder's menu
  targets that folder
- `CreateNewMenu.qml` groups Folder and File; `NewFileMenu.qml` offers Text
  File, Empty File, Word, Excel, Markdown and CSV, with Show More for extra
  formats in the same seven rows
- `CreateDialog.qml` selects the base name and keeps the draft on failure
- `backend/create.go` pins the parent for `createFile`, `createFolder` and
  `createDocument`; `backend/document.go` publishes complete blank Word and
  Excel files from unnamed temporary files

Done means: every format opens in its default app, a failed creation keeps the
draft, and `tests/file-creation.sh` passes.

Hand-tested and committed 2026-12-14.

## v0.21.0 licensing and About

Goal: make the license explicit before any outside distribution.

- Ryofiles uses GPL-3.0-only; `LICENSE` is verbatim, new source files carry
  SPDX headers, and `docs/licensing.md` covers third-party notices
- the three-dot menu opens `AboutDialog.qml` with the version, the license
  viewer and a source link
- both packages link the local license beside the QML directory for
  `LicenseView.qml`
- `reuse lint` and `tests/licensing.sh` guard the tree

Done means: `tests/licensing.sh` passes and the About dialog shows the version,
license and repository.

Hand-tested and committed 2026-12-14.

## v0.22.0 design token adaptation

Goal: follow every Ryoku design, not only Lithic.

- `Tone.qml` reads `Lithic.style` and `Lithic.paint` roles for surfaces,
  washes, selection ink, nav metrics, menu sizes and scroll thumbs
- engraved ornaments stay gated on `Tone.engraved`; round designs get plain
  label typography
- the file pane, sidebar, menus, dialogs and settings follow `Tone` instead of
  hardcoded Lithic cuts
- sidebar headers drop icons, non-engraved headers use group typography and
  `Tone.line` dividers, and subrow icons avoid duplicates

Done means: `tests/FileCreation.qml`, `tests/file-gestures.sh` and
`tests/licensing.sh` pass across `lithic`, `material`, `adwaita` and `fluent`
(each script takes one design per run through `LITHIC_DESIGN`).

Hand-tested and committed 2026-12-15.

Refreshed 2026-12-15 for Ryoku's updated Material style tokens (`667c7ea`):
state layers, corners, tab measures, field heights, tooltips and motion come
from the revised tokens, sidebar subrow icons use `MaterialShape` discs with
icon-free headers, Settings → View → Sidebar chooses the wallpaper accent or
fixed category hues, the tab hover wash uses the rounded `nav` part, the
sidebar stays under the toolbar when the tab strip is open, and sidebar
context menus open at the pointer.

## v0.23.0 undo and redo

Goal: recover accidental renames and moves.

- `quickshell/lib/history.js` keeps an in-memory session undo/redo stack (up to
  50 entries) for renames and same-filesystem moves
- `move` replies report `source` and `crossDevice`; undo/redo moves honour
  `noCrossDevice` with `msgCrossDeviceMove`
- Ctrl+Z and Ctrl+Shift+Z plus descriptive menu items (Undo Rename, Undo Move,
  Redo Rename, Redo Move), disabled when unavailable
- permanent delete and Empty Trash are never undoable

Done means: undo and redo restore names and same-filesystem moves from the
menus and shortcuts, and cross-device moves refuse cleanly.

Hand-tested and committed 2026-12-15.

## v0.24.0 three-dot menu, view state and Settings window

Goal: put every app-level control in one menu and a real settings window.

- `ViewMenu.qml` adds Sort, Show hidden files (Ctrl+H), Refresh (F5 / Ctrl+R),
  Keyboard shortcuts (Ctrl+/) and Settings (Ctrl+,)
- `Config.qml` persists `viewSize`, `sortAscending`, `showHidden` and
  `autoUpdate` in `ryofiles/view.ini`
- `SettingsWindow.qml` and `quickshell/settings/` mirror Ryoku Settings: a
  searchable sidebar, section outline, `CutRect` pane, masthead, folio and
  colophon, with pages for View, Thumbnails, Updates and Shortcuts
- refreshing one thumbnail and clearing the cache go through `Confirm`
  dialogs; the updater gains `checkNow()` and `autoUpdateEnabled`

Done means: every setting is reachable from the menu and Settings window,
persists across launches, and `tests/SettingsAndMenu.qml` passes.

Hand-tested and committed 2026-12-15.

## v0.25.0 desktop file clipboard

Goal: copy and cut files between Ryofiles and other desktop apps.

- `backend/clipboard.go` and `backend/clipboard_wayland.go` speak Wayland
  `ext_data_control_v1` / `zwlr_data_control_v1` with `AF_UNIX` and no `net`
  imports
- publishes `text/uri-list`, `x-special/gnome-copied-files`,
  `application/x-kde-cutselection` and `text/plain`; parses incoming local
  `file://` offers with strict caps and URI checks
- external clipboard updates sync into the app; incoming transfers confirm in
  `TransferDialog.qml` with a P3 fallback
- drops from other apps open the same `FileDropMenu` and confirm before running;
  drags out stay copy-only
- file shortcuts (Ctrl+C, Ctrl+X, Ctrl+V, Ctrl+A, Ctrl+H) are window-level and
  guarded from text fields, dialogs, menus and active drags

Done means: copy/cut/paste works across Ryofiles and another Wayland app,
external drops confirm before running, and `tests/desktop-clipboard.sh` passes.

Hand-tested and committed 2026-12-15.

## v0.26.0 device mount and safe eject

Goal: mount unmounted filesystems and eject removable drives from the sidebar.

- `backend/devices.go` lists unmounted filesystems on removable drives and
  secondary disks, keeps mounted system partitions visible, hides boot, swap,
  encrypted and kernel volume members and unmounted OS-disk partitions, and
  reports `mounted`, `removable` and `unmountable`
- `backend/device_actions.go` adds `mountDevice`, `unmountDevice` and
  `ejectDevice` over the pinned `/usr/bin/udisksctl` with fixed argv, no shell
  and a 15 s deadline
- `Sidebar.qml` opens a device menu with Mount, Unmount and Eject and shows
  mount, unmount and eject icons beside the size with hover tooltips
- eject unmounts every mounted filesystem on the drive, then powers it off;
  unmount and eject refuse system partitions and running app work
- devices refresh on focus and every two seconds while active

Done means: mounting opens the filesystem, unmount refuses system partitions,
eject powers off a removable drive, and `tests/device-mount.sh` passes.

Hand-tested and committed 2026-12-15.

## v0.27.0 editable basic permissions

Goal: change basic file permissions from Properties without a terminal.

- `backend/permissions.go` adds `setPermissions` using
  `openat2(RESOLVE_NO_SYMLINKS)`, `openat(O_PATH | O_NOFOLLOW)` and `Chmod` on
  `/proc/self/fd/<fd>`; edits only `0o777` bits, preserves `0o7000`, refuses
  symlinks, special files, `trash:`, `/` and out-of-range modes, and never
  changes ownership or elevates privileges
- `stat` reports a numeric `mode`; `protocol.js` defaults a missing `mode` to
  `-1` for P3 fallback
- `PropertiesDialog.qml` adds the Access card with Owner/Group/Others
  Read/Write/Execute toggles for files, folders and uniform-mode groups; the
  card always shows and names the reason when editing is unavailable
- Properties follows the shared Dialog chrome and `Tone` tokens; engraved
  ornaments are gated on `Tone.engraved`
- `tests/PermissionsEdit.qml` covers editable files, folders and uniform-mode
  groups plus read-only symlink and mixed selections; Trash read-only is
  covered by `properties.test.mjs`

Done means: toggles update the mode on disk and show the kernel's answer,
read-only cases explain themselves, and `tests/permissions-edit.sh` passes on
all four designs (one design per run through `LITHIC_DESIGN`).

Hand-tested and committed 2026-12-15.

## v0.28.0 trash restore and undo

Goal: put Trashed items back where they came from and make Trash actions
undoable.

- `backend/trash_info.go` reads `.trashinfo` records with bounded,
  `O_NOFOLLOW` reads and strict Path parsing: absolute or relative paths,
  percent escapes, no `..`, no root and never a path inside Trash storage
- `listTrash` reports `originalPath`; `protocol.js`, `files.js` and Properties
  show the original location, and older backends leave Restore disabled
- `backend/trash_restore.go` adds `restoreTrashItem` with pinned source and
  destination directories, no-overwrite rename plus the cross-device copy
  fallback, a real-directory check on the original folder, and removal of the
  matching `.trashinfo` record; `trash` returns the new Trash path so undo can
  find it, and `deleteTrashItem` cleans its record too
- `FileContextMenu.qml` adds Restore for one item or a group in Trash;
  `history.js` and `MainWindow.qml` add Undo/Redo Trash and Undo/Redo Restore
  labels and actions; permanent delete and Empty Trash stay not undoable
- new pinned failures: `errTrashInfo` / `msgTrashInfo` and `msgRestoreFolder`

Done means: Restore returns an item to its original name and folder without
overwriting, corrupted or symlinked Trash records are refused, Trash and
Restore round-trip through Undo and Redo, and `tests/undo-redo.sh` passes.

Hand-tested and committed 2026-12-15.

## v0.29.0 undo and redo phase 2

Goal: extend Undo and Redo to Create New, Copy, Link and permission edits while
keeping permanent delete and Empty Trash non-undoable.

- `history.js` adds create, copy, link and permissions entries; undo of a
  created item, copy or link moves the created path to Trash through the
  existing `trash` command, and redo recreates it with the original command
- `CreateDialog.qml` reports the created path and command; `MainWindow.qml`
  records successful creates, copies, links and permission edits
- permission edits record the previous and new modes from Properties and
  restore or reapply them through the existing `setPermissions` command
- labels and notices cover Undo/Redo Create, Copy, Link and Permissions;
  clipboard pruning removes only the trashed created path and keeps copy
  sources available
- permanent delete and Empty Trash stay not undoable
- the Delete shortcut in Trash permanently deletes selected items or opens
  Empty Trash when nothing is selected, with confirmation; outside Trash it
  still moves selected items to Trash

Done means: Create New, Copy, Link and permission edits round-trip through
Undo and Redo from shortcuts and menus, clipboard and file state stay honest,
and `tests/undo-redo.sh`, `tests/file-creation.sh` and
`tests/permissions-edit.sh` pass.

Hand-tested and committed 2026-12-15.

## v0.30.0 copy and move conflicts

Goal: handle an occupied destination name during copy and move without silent
overwrites.

- `Request` gains `conflict` (`skip`, `keep-both`, `replace`; the empty default
  still refuses with the existing name message) and reuses `name` as the
  chosen keep-both name (validated and checked free; empty auto-numbers)
- `backend/operations.go` resolves occupied names inside the pinned destination
  root: Skip leaves both sides alone, Keep Both uses the chosen name or picks
  the first free `name (n).ext` without overwriting and retries on a race, and
  Replace moves the existing item to Trash first and refuses replacing the
  source with itself
- `ConflictDialog.qml` asks Skip, Keep Both or Replace for each clash, with a
  prefilled New name field for Keep Both; an occupied or invalid name keeps the
  dialog open with the cause; closing it skips; `MainWindow.qml` queues
  clashes, keeps skipped cut items in the clipboard, and records Keep Both and
  Replace results in Undo/Redo
- Replace is never the default and requires an explicit choice; link conflicts
  still fail with the existing name message

Done means: copy and move clashes can be skipped, kept as a numbered or chosen
name, or replaced only after confirmation; skipped items stay put and cut items
stay in the clipboard; `tests/conflict.sh`, `tests/file-gestures.sh` and
`go test ./...` pass.

Hand-tested and committed 2026-12-15.

## v0.31.0 preview pane

Goal: show a preview and honest file details beside the listing for the
selected item.

- `mediaInfo` returns width, height, duration and EXIF make, model, date and
  orientation with zero values for unknown fields; directories and non-media
  files succeed with zeros, and only a bad source or cancellation fails
- Go still decoders read PNG, JPEG, GIF, BMP and static WebP dimensions in
  process under existing caps; JPEG EXIF parses Make, Model, DateTime,
  DateTimeOriginal and DateTimeDigitized through bounded IFD reads
- video and audio duration and image dimensions fall back to the pinned
  `ffprobe` inside the bwrap sandbox with fixed argv, no shell, no unsandboxed
  fallback, and bounded metadata reads; dimensions and durations are clamped
- `PreviewPane.qml` shows the thumbnail or icon, type, recursive size, modified
  time, folder counts and the available media rows; placeholder text explains
  empty, unavailable and multi-selection states
- `Config.showPreview` persists the pane in `ryofiles/view.ini`, off by
  default; the View menu, Ctrl+I and Settings → View → Listing → Preview pane
  toggle it, the shortcut is listed in Settings, and compact windows hide it
- metadata requests stay separate from the thumbnail queue and cancel when the
  selection changes or the pane closes

Done means: selecting a still, video, audio file, folder or text file shows
accurate preview and metadata without invented values, unknown or malformed
EXIF never fails the request, toggling persists across restarts, and
`go test ./...`, `node quickshell/lib/preview.test.mjs` and
`tests/preview-pane.sh` pass.

Hand-tested and committed 2026-12-15.

## v0.32.0 folder tabs

Goal: keep several folders open at once without losing each tab's place,
history, filter or selection.

- `TabBar.qml` draws a horizontal strip of tabs with a New Tab button once a
  second tab exists; the strip hides again with one tab, the sidebar stays
  flush under the toolbar, and only the file pane moves down while it shows
- the strip lines up with the file list pane, spanning the same left edge and
  width as the listing, and tabs can be dragged to reorder the strip while the
  active tab keeps its folder; the strip only rebuilds when tab ids, order or
  titles change so a listing refresh under a click cannot drop it
- right-clicking a folder in the file pane, or a place, pinned folder or
  mounted device in the sidebar, offers Open in New Tab and opens that folder
  in a new tab; only one context menu is open at a time, sidebar menus open at
  the pointer, and a right-click on another sidebar item outside the open menu
  switches the menu in one click
- `MainWindow.qml` keeps each tab's folder, history, listing, search bar state,
  selection and anchor in `window.tabs`; the active tab's copy stays in the
  live properties and is written back on every change
- listings carry the tab that requested them, so a reply for an inactive tab
  updates that tab's stored listing and can never overwrite the active tab
- the three-dot menu gains New Tab, Ctrl+T opens a tab in the current folder,
  Ctrl+W closes the active tab, and Settings lists both shortcuts; the last
  tab cannot be closed
- closing an inactive tab keeps the active tab, and closing the active tab
  switches to its neighbor

Done means: tabs open from the menu and shortcuts, keep separate folders,
history, search and selection across switches, align with the file list pane,
keep the sidebar under the toolbar, reorder by drag, open folders and sidebar
places in new tabs from right-click menus that open at the pointer, switch
between menus in one click, update inactive tabs without disturbing the active
one, and `tests/tabs.sh` passes across all four designs.

Hand-tested and committed 2026-12-15.

## v0.33.0 recursive search

Goal: find files below the open folder by name, type, size, date and content
without leaving the window.

- `backend/search.go` adds a cancellable `search` command that walks the open
  folder with `filepath.WalkDir` without following symlinks, skips dot-named
  entries unless `showHidden` is set, filters by case-insensitive name
  substring, type, minimum and maximum size in bytes, modified time range and
  optional content substring, and caps results at 500 with a visited-entry cap
  of 200,000 and a `truncated` flag; when the root is `/` (Everywhere), it
  skips top-level virtual folders (`/proc`, `/sys`, `/dev`, `/run`)
- content search reads regular files through an `os.Root` with `O_NOFOLLOW`,
  `O_NONBLOCK` and `O_CLOEXEC`, skips binary files and files over 8 MiB, and
  reports how many files were skipped for size
- `SearchResult` entries carry `relative` paths so results show where they sit
  below the search root; empty criteria return `msgSearchEmpty` and invalid
  filters return `msgBadSearch`
- `SearchBar.qml` sits above the file list pane when open and follows
  Dolphin's search bar: a search field with clear, a filter button and a close
  button on the first row, and Here / Everywhere scope buttons plus active
  filter chips on the second; typing is debounced by 500 ms, Enter or Down
  commits and moves focus to the list, Escape clears the text then closes the
  bar, and an empty query returns to the folder listing
- `SearchFilterPopup.qml` collects content, size, type and modified-date
  filters, validates sizes inline with a pinned reason while keeping the
  previous filter, and offers Clear filters; `Config.qml` remembers the
  Here / Everywhere scope
- the toolbar's sort button becomes a search button, Ctrl+F, Ctrl+Shift+F and
  Search files in the three-dot menu open the same bar, and Settings lists the
  shortcuts; `RailHead.qml` and `Sidebar.qml` remove the sidebar search field
  and move the tree rows up to fill the freed space
- each tab keeps its own search bar open state, query, filters and results;
  search is cancellable, reports failures in the notice, and activating a
  folder result leaves search and navigates to that folder

Done means: name, type, size, date and content filters find nested matches
with honest truncation and skip counts, invalid input shows a reason and keeps
the previous filter, clearing returns to the folder listing, Here and
Everywhere switch roots with the choice remembered, the sidebar rows fill the
old head space, each tab keeps its search, and `tests/search.sh` passes across
all four designs.

Hand-tested and committed 2026-12-15.

## v0.34.0 live refresh

Goal: keep the open folder, preview and search results current when another
app changes files.

- `backend/watch.go` adds `watchDir` and `unwatchDir` over a single inotify
  descriptor with `IN_NONBLOCK | IN_CLOEXEC`, watching one cleaned folder for
  create, delete, move, close-write, modify, attrib, self-delete, self-move,
  unmount and queue-overflow events
- changes arrive as unsolicited `dirChanged` lines with id 0, the watched
  path, up to 128 touched names, and `listing` and `content` flags; output is
  written under the existing reply mutex so lines never interleave
- `quickshell/lib/protocol.js` validates the event and the watch replies;
  `Backend.qml` adds `watchDir`, `unwatchDir`, `dirChanged` and `started`
- `MainWindow.qml` watches the active local folder, ignores Trash, forgets
  touched thumbnails, refreshes the selected stats and preview when the
  selection changed, and debounces listing or search refreshes by 150 ms;
  navigating away cancels a pending refresh and moves the watch, and a
  background refresh never clears a notice from an explicit action
- an older backend that does not know `watchDir` leaves refresh manual

Done means: files created, renamed, deleted and edited outside Ryofiles appear
in the open folder, preview and selection details without pressing Refresh,
search results refresh live, Trash is unwatched, navigating moves the watch,
and `tests/live-refresh.sh` passes across all four designs.

Hand-tested and committed 2026-12-15.

## v0.35.0 saved tabs

Goal: reopen Ryofiles where the maintainer left it.

- `quickshell/lib/session.js` (pure JS with Node tests) parses and
  serializes the saved session: a 256 KB cap, at most 64 tabs, 100 history
  entries and 500 selected paths per tab, only absolute paths, `~` forms and
  the `trash:` sentinel, NUL rejected, text fields capped, filter values
  normalized against a fixed allowlist, duplicate or missing tab ids
  reassigned, and any structural failure nulls the whole document so the app
  falls back to home; `~` is expanded against `HOME` so history entries match
  the backend's resolved paths
- `MainWindow.qml` writes `~/.config/ryofiles/session.json` with each tab's
  folder, history and index, search bar state, filters and selection plus
  the tab order and active tab — debounced 500 ms after changes, on window
  close and at destruction — and restores it at launch, rerunning an active
  search and keeping the restored selection instead of trusting saved
  results; a saved session is navigation hints only, the backend re-checks
  every path it is asked to list or act on
- `backend/userdirs.go` `startPath` answers home always, so a cold boot —
  first launch, or a missing, unreadable or malformed session — opens `~`
  instead of Documents, and the XDG user-dirs parsing from the v0.31.0-era
  start-folder fix is gone

Done means: `node --test quickshell/lib/session.test.mjs`, `go test ./...`
and `tests/session.sh` pass, `tests/session.sh` restores tabs, order,
active tab, history, rerun search and per-tab selection across launches and
reads back what the close-time save wrote, every other QML test seeds a
session pointing at its scratch Documents folder, and the maintainer
reopens the app on the same tabs after closing it.

## v0.36.0 release tarball and in-app updates

Goal: install and update Ryofiles without a git checkout or a compiler.

- `./package.sh --tarball` builds
  `dist/ryofiles-<version>-x86_64.tar.gz` from one `ryofiles-<version>/`
  directory holding the launcher, lock helper, QML, backend, updater,
  `VERSION`, licenses and icon, plus a `.sha256`
- `packaging/install.sh`, shipped as `install.sh` in the archive, copies the
  tree to `${XDG_DATA_HOME:-~/.local/share}/ryofiles` with two renames, links
  `~/.local/bin/ryofiles` and writes the desktop entry and icon
- `.github/workflows/release.yml` runs the Go and Node tests on a push to
  `main`, then publishes the tarball and checksum as `v<VERSION>` when that
  release does not exist yet; the release stays a draft until both assets
  are attached
- `scripts/release.sh` updates `VERSION` and `Config.qml` together and can
  commit and push the bump
- the updater reads GitHub's latest release, compares versions, downloads
  the tarball and `.sha256` through https GitHub hosts only, verifies the
  size and SHA-256, unpacked only regular files and directories, checks the
  staged layout and version, then swaps the whole install tree with two
  renames and rollback
- the window polls every 30 minutes, waits for running operations, shows the
  remote version in Settings, and reloads the shell onto the new QML after
  a successful swap
- source checkouts, NixOS and distro packages under `/usr` do not self-update

Done means: a tarball install updates itself from a published release, a
failed download or swap leaves the previous tree running and names the
cause, and the maintainer hand-tests both a first install and one in-app
update.

## v1.0.0 first alpha

Goal: let the first outside testers use it.

- feature set is frozen at this point, rough edges are allowed
- known limitations are written down, not hidden
- findings go into the backlog and are triaged, not added ad hoc

Done means: trusted testers can browse, copy, move, trash, search and inspect
properties without crashes or data loss.

## v1.1.0 beta

Goal: real users daily-driving it while we only fix bugs.

- no new features after alpha, except fixes required by testers
- tester findings are either fixed or explicitly moved to the post-beta backlog
- every fix lands with a test and a plain-language note

Done means: no blocking findings remain, no data loss is known, and users can
rely on it for a normal workday. That is the finished state of beta.

## v2.0.0 stable daily driver

Goal: ship the stable optional add-on after beta.

- promote only the backlog items that beta users actually need
- release notes are harvested from the commit trailers
- the package follows Ryoku's release flow without becoming part of Ryoku

Done means: a stable Ryofiles package exists beside Ryotunes and Ryoport, with
a clear version and a maintained backlog for what comes next.
