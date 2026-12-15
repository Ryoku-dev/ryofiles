# ryofiles roadmap

Versioned, private-first until v1.0.0. The rule is the same one Ryoku uses: **it lands with a test or it does not land.** Every version leaves the app runnable.

Versions are `vMAJOR.MINOR.PATCH`. While private, all versions are `0.x`. `v1.0.0` is the first alpha offered outside the private branch as an optional standalone package, not a PR into Ryoku. `v1.1.0` is beta and `v2.0.0` is the stable daily-driver release.

## Status

Stage is a plain-language label, not a version. Pre-alpha means private, still
changing, and tested only by the maintainer. Alpha means the first version
offered outside the private branch, with rough edges expected. Beta means real
users are daily-driving it and fixes matter more than features. Release means
it ships as its own optional add-on, like Ryotunes.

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
| v0.15.0 | standalone package prep | pre-alpha | in progress |
| v0.16.0 | custom Places | pre-alpha | done |
| v0.17.0 | symlink awareness | pre-alpha | done |
| v1.0.0 | first alpha | alpha | planned |
| v1.1.0 | beta | beta | planned |
| v2.0.0 | stable daily driver | release | planned |

## Current state

Ryofiles is pre-alpha. v0.14.0, v0.16.0 and v0.17.0 are complete. v0.15.0's
package work is done and hand-tested; it stays open until its human security
review is closed. The version string still reports 0.13.0 until the maintainer
bumps it. It is private, unreviewed and untested by anyone outside the
maintainer. `BACKLOG.md` holds every desired feature that is not yet
scheduled into a version.

The maintainer hand-tested v0.13.0 and confirmed it is good. The app reports
version 0.13.0.

Shipped in the private branch: the QML frontend and Go backend (protocol,
`listDir`, batched `stat`), real listings, navigation with back/forward and an
editable path field, selection and a details bar, file operations, thumbnails
and search, list/grid views, sort, i18n and shortcuts, live shell styling, the
bwrap sandbox with a seccomp allowlist, the three responsive frame classes with
a sidebar and mounted devices, copy/cut/paste, multi-select, trash and Empty
Trash, and a sidebar work panel with a scrolling six-row expanded list, bulk
Clear completed, and a footer that reads as clickable. The properties dialog
shows one item, a folder or a group with recursive folder sizes and counts.
Seven view sizes run from compact to about 300 px tiles, with previews and
type that grow in list, grid and Details.
Backend replies have a stable contract, and leaving a folder cancels queued
thumbnail decoders. Every version lands with tests and leaves the app runnable.

Hand-tested and committed, 2026-12-13. The three-dot menu shows the preferred
layout in one row. Click Layout to open a submenu to the left, mirrored for
right-to-left interfaces. Choose Details, Grid or List with one, two or three
files across. Each List item shows only its icon or preview and name. Type
belongs in Details. Ryofiles remembers the choice across restarts. Narrow
panes temporarily show fewer columns.

Details is hand-tested and committed too. Each file has one row with Name,
Type, Size and Modified. Folder sizes show immediate item counts. Headers
sort, resize and reorder columns, with Name first. Right-click the header
or open Layout → Choose columns to change the visible columns, add Owner
and Permissions or reset the defaults. The visible columns, order and
widths persist between launches. The Details preview, row height and type
take the same seven view sizes as List and Grid. Grid tiles share even gaps,
wrap names across up to three lines and keep the highlight on their content.
The size button opens a slider, and the three-dot menu has a View size row
that opens the same panel.

Custom Places are hand-tested and committed. Right-click blank space in the
file pane to pin the open folder, or right-click a folder to pin that folder;
a folder already in Places shows the entry disabled. Right-click a pinned row
to remove it. Pins live in the private config, open through the same
navigation as the built-ins, and sit before Trash. Drag one folder onto
the Places heading to pin it. Reordering pins stays backlog.

Symlink awareness is hand-tested and committed. A link row is still a link,
but its tile draws the target's folder or file icon with a small badge in the
corner, and Details says Link. `stat` uses `Lstat`, so Properties shows the
link's own size and mode plus its target. Double-clicking a link opens the
target in place when it is a folder, and through the guarded open path
otherwise.

Deferred, deliberately, with a reason:

- **Backend correctness**: v0.14.0 is complete. The seed audit set is clear
  and the fixes are recorded in `FIXES.md` and `SECURITY.md`.
- **Standalone packaging and a human security review**: v0.15.0, before alpha.
- **Custom Places and a collapsible Devices section**: v0.16.0, before alpha.
  Users can pin the open folder or any folder from the file pane's right-click
  menu and remove a pinned row again. Pins live in the private config, and
  removing one never removes its folder. Reordering pins by dragging rows
  stays backlog. A long device list can be folded
  without leaving the tree.
- **Symlink display and link target**: v0.17.0 is complete. Links draw the
  target's icon under a badge, Properties shows the target, and opening one
  resolves the chain without weakening the path checks.
- **Filesystem change events (inotify) and a persistent decoder worker**:
  backlog. Refresh on navigation is adequate; the persistent decoder worker is
  the large-image fix, where a sandbox process per file still costs about
  30 ms.
- **Prefetch scheduling hardening**: backlog. A stale prefetch generation,
  reserved slots for visible work, optional preemption and a busy retry would
  keep the queue fair while a fast scroll competes with on-screen tiles.
  Deferred because each one changes queue or concurrency behaviour and needs
  its own tests.
- **Larger in-process still caps**: backlog. Raising the in-process still caps
  to 4 to 8 MP would cover more photos, but it needs a memory budget and a
  security review of the decoder path. Deferred because it changes security
  behaviour.
- **Tabs, split view, recursive search, trash restore, icon theme and other
  daily-driver features**: backlog, promoted only after beta.
- **File drag and drop** works in Grid, List and Details. Ctrl+click toggles
  selection. Each layout leaves at least 10 px between items to start a
  selection box. The box scrolls at the edges. Dragging an item carries
  its icon or thumbnail.
  Drop on a folder or Place to choose Copy Here, Move Here, Link Here or
  Cancel. Hold Ctrl at drop to copy without the menu. Drop one folder on the
  Places heading to pin it. Drops from another app show the same menu and
  confirm before running.
  Transfers are local; drags out of Ryofiles are copy-only. Tabs, split panes
  and reordering custom Places remain in the backlog.
- **Context menu creation** is implemented. Right-click blank
  space or a single folder for Create New → Folder or File. File offers
  Text File, Empty File, Word, Excel, Markdown and CSV. Show More opens
  code and configuration presets in the same panel.
  Ctrl+Shift+N targets the open folder.
  Paste remains available with a clipboard.
- **Undo and redo (Phase 1)** is done for renames and same-filesystem moves,
  offered in the three-dot and item menus, disabled when unavailable. History
  stays in memory for the current session. Never present permanent delete or
  Empty Trash as undoable; Trash undo depends on the planned restore support.
- **Desktop file clipboard** is done. File Copy and Cut work between Ryofiles
  and other desktop apps over Wayland data-control, in addition to the in-app
  clipboard. Drops from other apps offer the same drop menu and confirm before
  running; skipping that confirmation from Settings stays backlog.
- **Mounting removable devices, safe eject and live device refresh** are done.
  Unmounted filesystems on removable drives and secondary disks appear in
  Devices with their size and a mount icon; clicking the icon mounts and opens
  them, while clicking the row asks to mount first. Mounted user
  filesystems show an unmount icon and removable drives also show an eject
  icon beside the size; both actions remain in the right-click menu. Unmount
  refuses system partitions and running app work. Mounted system partitions
  such as Ryoku stay visible,
  while boot partitions, swap, encrypted and kernel volume members, and
  unmounted partitions on the operating-system disk stay hidden. Right-click a
  removable drive, or click the eject icon beside its size, to eject after
  confirmation, which unmounts every mounted
  filesystem on the drive and powers it off, and refuses non-removable drives
  or running app work. Devices refresh on focus and every two seconds while the
  window is active.
- **Editable file permissions** is done. Properties lets the user toggle basic
  Read, Write and Execute permissions (`0o777`) for Owner, Group and Others on
  files, folders and uniform-mode groups without elevating the app or changing
  ownership. Symlinks, Trash entries and mixed-mode groups remain read-only.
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
- **Natural sort** remains unscheduled. Sort names so item2 comes before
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
- **Three-dot menu and app settings** are implemented except New Tab and Split
  View, which stay backlog. The menu offers Sort, Show Hidden Files, Refresh,
  Undo, Redo, Settings, Keyboard Shortcuts and About. Settings opens a separate
  Ryofiles-owned window holding view and layout defaults, sort direction,
  hidden-files choice, thumbnail refresh and cache clear, updates controls and
  the shortcut sheet. Creation actions stay in the right-click context menu.
  A Settings option to skip the external-drop confirmation is backlog
  (maintainer decision, 2026-12-15).
- **Remembered view state** is saved: layout, List column count, Details
  columns, size step, sort direction and Ctrl+H hidden-files choice.
- **Copy path and copy as URI**: backlog, unscheduled. Context menu actions
  that put the absolute path or the file URI on the system clipboard.
- **Thumbnail controls** are done in the Settings window: refresh one preview
  or clear the thumbnail cache, both with confirmation.
- **Safe eject** is done in the sidebar device menu with confirmation and a
  running-work guard.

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

## Design preview (static, not a version)

`DesignPreview.qml` + `PreviewRow.qml` + `PreviewRow` + `SidebarSection.qml` +
`DesignMenu.qml` show the intended final frontend in all four designs before
the backend is built. The sidebar is collapsible groups (Places, Remote,
Recent, Devices) using Ryoku's real expander (Lithic `+`/`×`, round designs a
rotating chevron); the toolbar has search and a three-dot overflow; a static
file context menu is shown over the list. `shell.qml` currently shows this
mock. It uses `image://icon` from the system icon theme and Lithic's
`planes()` / `cornerRadius()` so it follows the desktop's design live. The
five-button switcher is preview-only and will not ship as a setting.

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
- backend sends an event when the directory changes, deferred with inotify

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

- image thumbnails loaded directly from `file://` URLs
- backend-generated thumbnails for video and PDF
- search field filtering the current directory
- optional split pane

Done means: browsing a folder with 1000 files stays responsive, with no per-delegate filesystem reads.

## v0.6.0 polish

Goal: make it a Ryoku app.

- full Lithic styling, light/dark and all four designs
- keyboard shortcuts and selection
- settings under Ryoku Settings, if needed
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
broken thumbnail never wipes the listing. Landed in `d2e6f4f10`, `726c8b673`,
`4a7c3d918` and `c787ea530`.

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
and all tests pass. Landed in `8bb63d7f5`, `126077823` and `9b65c4a8f`.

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

- `VERSION` is the single version source; `Config.qml` and `nix/package.nix`
  reflect it, and a Node guard fails when they drift
- `./package.sh` stages a DESTDIR tree with the launcher, lock helper, QML,
  backend, desktop entry and icon; the target needs no build tools
- the packaged launcher keeps the singleton lock and leaves the checkout
  updater off, because updates come from the package manager
- a dated hand-test guide covers install, copy, move, trash, properties and
  sizing
- README, SECURITY, ROADMAP and BACKLOG are current
- a human security review is done and its findings are closed

Done means: it installs from the optional package, launches from the app menu,
and needs no build tools on the target machine.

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
