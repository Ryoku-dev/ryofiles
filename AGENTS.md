# Ryofiles agent handoff

This is the standalone Ryofiles repo, extracted from the Ryoku worktree. Paths
to the parent Ryoku repo and its tools no longer apply here; the source of
truth is this repository.

This file is the entry point for any agent or AI that picks up this project.
Read it before changing anything. It is written so Rashin can continue the
work without asking the user to retell the history.

## What this is

Ryofiles is a private-first file manager for Ryoku. It is a Quickshell frontend
in `quickshell/` over a Go backend in `backend/`, which speaks line-delimited
JSON over stdin and stdout. This standalone repo at
`/home/clem/Projects/ryofiles-app`, branch `unstable`, is the source of truth. It is
mirrored at `https://github.com/clem612/ryofiles`. Push only when the maintainer
asks.

The app is local and has one user. It is pre-alpha, public for review, and
still unreviewed. The
maintainer said a file manager "must never break" and warned that a decoder bug
reached by a crafted image can become code execution. Treat security as a hard
requirement, not a final pass.

## Read first, in this order

1. `SECURITY.md` threat model, hard rules, research and dated change log.
2. `ROADMAP.md` for the version plan and what is deferred.
3. `README.md` for the tester install steps, private run and checks.
4. `POLICIES.md` for the engineering policies: error messages, honest UI,
   protocol skew and destructive phases.
5. This file for who does what and where work stands.
6. The role file in `agents/` for the task you are about to do.

## Non-negotiable rules

- No commit or push until the user has hand-tested the change and said it is
  good. Prepare changes, leave them uncommitted, and report what you did. An
  explicit push request overrides this only for that push.
- No network code in the backend. No shell built from a path or name.
- Untrusted C decoders never run in the backend process; they run in the
  bwrap sandbox. The only in-process decoders are the fixed Go still decoders
  under their caps (64 MiB, 2 MP, 1 MP for JPEG). Never fall back to an
  unsandboxed C decoder. `go test -count=1 ./...` must pass, including the
  isolation test.
- Never overwrite by default. Trash before delete. Confirm destructive
  actions. A thumbnail failure must never replace the directory listing.
- Every user-visible failure names its cause with a pinned, safe message,
  and the UI never shows invented or stale data as real. The engineering
  policies, including these two, live in `POLICIES.md`.
- One concern per file. Small files with tests. A reviewer must be able to
  read the code quickly.
- Prefer the strongest safe fix within scope, not the first one that works.
  State the minimal fix and the stronger option, pick the strongest that adds
  no new risk, and ask before a wider refactor.
- Fact-check claims that depend on an external API or protocol against primary
  documentation. If a behavior is shown only by a local probe, record it as
  pending verification, not verified.
- When you finish, write a dated entry in `SECURITY.md` if security changed,
  and update the "current state" section below.

## Agent roster

The roles are prompt contracts, not installed binaries. Any agent can adopt
one by reading its file. Use the matching role for the task; do not mix roles.

| Role | File | Owns |
|---|---|---|
| security-reviewer | `agents/security-reviewer.md` | adversarial review, findings only, never edits |
| backend | `agents/backend.md` | protocol, paths, operations, serve loop |
| updater | `agents/updater.md` | fetch gates, transactional build swap, state handshake |
| thumbnails | `agents/thumbnails.md` | sandbox, cache, decoder pipeline |
| frontend | `agents/frontend.md` | QML, responsive frames, listing fallback |
| handoff | `agents/handoff.md` | docs, vault memory, Rashin memory and index |
| user-liaison | `agents/user-liaison.md` | hand tests, plain-language reports, commit gate |

## Commit and PR rules

These are the commit rules for this standalone repo. Earlier Ryofiles commits
did not follow all of them.

- Subject: `[area] scope: imperative summary`, 72 characters or fewer, no
  trailing period. Areas are `global`, `installation`, `system`, `ryoku`,
  `docs`, `test`, `tooling`, `release`. For this app use `[ryoku] apps:` or
  `[ryoku] ryofiles:`.
- No em-dash anywhere in text. No authorship or attribution trailers. No AI or
  bot co-author trailers. No filler.
- One logical change per commit. Update `CHANGELOG.md` under `## Unreleased`.
- User-visible changes need a plain-language trailer:
  `Note: New: ...`, `Note: Fixed: ...` or `Note: Removed: ...`, optionally with
  ` | <media path>`. Write it the way you would tell a friend.
- Never use `--no-verify`. All hooks must pass. This includes no em-dash in
  staged text, valid shell syntax, no duplicated QML property or handler,
  gofmt on added Go lines, and the delivery check.
- Work on a branch off `unstable`, keep it to one focused change with its
  changelog entry, and verify it on a running system before proposing it.
- Do not push until the maintainer says to.

## Current state of the Ryoku fork, 2026-12-24

`Ryoku-dev/ryofiles`, branch `unstable-dev`, holds Clem's `v0.36.1` plus
Ryoku's own work. `clem612/ryofiles` is upstream: merge from it, never push.

- File jobs, 2026-12-26: `backend/job*.go` work out changes a helper asks for in words
  and keep them as plans. `docs/file-jobs.md` has the rules: tools only look or plan,
  `ask apply` belongs to the person's yes, everything can be put back. Documents are
  opened only after a yes the backend keeps (Settings, Ask). `lib/job.js`
  and the `_job…` functions of `MainWindow` draw a plan, `tests/job.sh` tests that. A
  plan is drawn in the window or listed in the bubble, never both (`drawnHere`). `tests/jobs.py BACKEND FOLDER` walks every tool from the command
  line in a home of its own, `tests/jobs-killed.py` kills jobs halfway. It waits on the
  words "still busy with this": change both. `tests/closing.sh` closes the window during a job
  and during a question, `tests/backend-restart.sh` kills its backend between jobs.
- The window shows first. Its code compiles at every start (0.4 s; Quickshell's own
  addresses are not cached by Qt), so `shell.qml` begins with `MainWindow` only when
  the window has all it needs, and `tests/launch.sh` holds that. Each file `MainWindow`
  names is compiled with it, also inside a `Loader`; the Settings are read when the menu
  opens (`warmSettings`). Anything heavy is built when it is first needed, so
  bindings that reach into a lazy part must wait for its items to exist.
- The frame, 2026-12-23: `Sidebar` is the rail of places, `Spine` the long line
  at the left with the other tabs, `PathStrip` the way to the open folder beside
  its tab, one line with a step for each folder and each a place to drop, `FindBar` the one bar at the
  foot and `Answer` the sheet it grows into. `lib/ask.js` reads what is typed.
  `lib/folio.js` holds every outline. The owner wants no panels, meters or
  lists at the left unless the reader opens the sidebar (2026-12-26): it is
  closed by default and `Config.sideOpen` and `sideShut` remember the choice.
  `lib/side.js` says where each icon stands bare and as a row, and one item
  travels between the two. The right-click menu lies over the bar on purpose.
- The files: `Stage` holds two `Paper`s (a `Sheet` with its tab, bay and
  `Board`) and moves one into or out of the folder that was drawn on the other.
  `Board` places `FileTile`s by `lib/board.js`: tiles, list and days are three
  plans for the same items, so a new view is a move. `Home` is the overview.
- All motion runs on `Clock`: `Clock.run(name, spring, step)`. It ends at once
  with reduced motion. Never animate a file with its own `Behavior` on x or y.
- `Print` fills an outline with a picture. Its `fillTransform` counts in screen
  pixels, so it multiplies by `Backend.pixelRatio`. Give it `asked`, the pixels
  asked for: the backend never enlarges, so a smaller answer is a small picture
  and is drawn at its own size.
- A folder opens once, in its order. `onListing` waits a moment for the shapes of
  pictures and for what the order needs; `listDir` brings the dates along when it
  is asked to (`dates`, `entry.modified`). `Board._fill` and its `surroundings`
  timer make tiles for a few milliseconds a frame, and a sheet that comes back
  keeps its own. A tile has one art size and is scaled to its row: a new size
  cuts every outline anew and loads its fonts. Words in it are `QtRendering`.
- The engine's `Array.sort` takes a second for some lists of thousands that are
  nearly in order. Sort a folder with `Details.inOrder`.
- Measure a pause as the longest gap between two frames (`FrameAnimation`), not as
  the time of a frame: a blocked window draws none.
- `outsideClickArea` in `MainWindow` decides a double click, because the panel
  moves the files after the first one. `tests/home.sh` covers it.
- Thumbnails, 2026-12-27: `backend/rescale.go` makes a smaller one from the largest kept
  one of the same file, where a decoder process would start; a small still is read again.
  It takes only entries that came from the file itself (`rescaledMark`), never those of a
  PDF, and looks up the sizes `Backend.pixels` rounds to (`thumbnailStep`): change both
  together.
- `Home` keeps one search for its latest files at a time (`_lookLately`) and
  ends it when it leaves the screen (2026-12-27).
- `FilePreview` draws a file in every view; `rich` is the tile. A picture asks
  for `pictureSize`, and `Backend.pixelRatio` turns that into screen pixels.
- Qt's JavaScript engine searches `Map` and `Set` one entry at a time. Never
  look things up in one inside a sort or a loop over a folder; a plain object
  is fast. `tests/Keyboard.qml` times this in the real engine, Node hides it.
- Its `sort` is not stable: name every order you count on, down to the last one.
- Its `for (key in object)` skips entries of a long-lived object while the loop
  deletes from it. Loop over `Object.keys()` there; `lib/forin.test.mjs` checks.
- `FocusRing` has no size of its own: `anchors.fill: parent; anchors.margins:
  -outset`. Enter presses the button the ring is on (`MainWindow.fileKey`).
- What stays on screen keeps its place on a click and between folders: the way,
  the view buttons, the panel. `tests/layout.sh` holds that and every view at
  every window size, `tests/home.sh` that no words lie on words, also from right
  to left. Place things with anchors, never `x`, or they do not mirror.
- `PadScroll` with `lib/coast.js` moves a list by touchpad pixels; a wheel goes
  through `WheelScroll`. A small preview must not hold a wheel handler of its
  own, it takes the turn from the list. A real touchpad is untested.
- `FileScrollBar` with `lib/rail.js` says where the reader is. `lib/home.js`
  gives the tiles of Home their room.
- While something is dragged the list waits with its refresh. A drop on the same
  disk moves at once; `lib/drop.js` says when it asks.
- The drawer: `sidePane` in `MainWindow` is the panel and what grows out of it.
  `window.drawer` names what it shows, `openDrawer`, `lookAt` and `closeDrawer`
  change it, and all of them go through `textPane.leave()`, which asks about
  words that are not saved. `lookLarge` is for pictures only.
- `Editor` draws its own rows over a `TextEdit`. That field turns a hard blank
  into a plain one, so `editor.words` is put together from the old words and the
  change (`lib/editor.js`); never save `field.text`. A signal may not be named
  `left` nor a function `escape`, and a `new Array(n)` in a property is empty.
- Archives: `backend/archive.go` with `bsdtar` in the sandbox, `ArchivePane` in the
  drawer. `sandboxWith` takes limits and extra system calls; a new tool that dies
  with exit 159 lacks one (`gdb`, `catch syscall`). `progress` in the context
  tells the window how far a job is: set a total, add bytes. `lookInto` puts one
  file into the cache to be read, and `Backend.quit()` lets the backend clear that
  away: Quickshell kills its processes, so `Qt.quit()` alone would leave it there.
- Git: `Repository` is the state, `ChangesPane` the drawer, `BranchList` its page of
  branches and `Refusal` the words of git when it said no. `_applyGit` in `MainWindow`
  is what Undo and Redo do. A new command that can start programs of the
  repository has to be in `gitHooks` or the filter check of `backend/git.go`.
- The shelf: `Shelf` keeps the paths in `Config.shelf`, `lib/shelf.js` has the
  rules, `ShelfPane` stands in the panel's place with the panel's width. A drag
  out of it passes its paths to `FileDrag.begin` and sets `origin`, since those
  files are not the selection. `pruneClipboard` also takes paths off the shelf.
- The second folder: `BesidePane` has its own path, files and choice on a `Board`.
  `besideLeads` tells which side had the keyboard last; `chosenPaths`,
  `workPath` and `operationPaths` answer for that side, so keys, menus and
  dialogs need no second version. It reads with a callback of its own
  (`Backend.listDir(path, callback, onFailure)`) and is watched by `watchBeside`.
  `lib/beside.js` compares. `_back` brings it back after a look at a file.
- Many new names: `lib/names.js` works them out, `RenamePane` shows them and
  `renameAll` in the backend does them. `naming` in `MainWindow` is the list, in
  the shown order. A `rename` in the history with several items is one request.
- Recipes: `lib/recipe.js` reads a kept one tolerantly, works out what it does
  (`plan`, on a made-up disk) and does it (`execute`, the same flow with the real
  operations); `RecipeRun` sends them, `RecipePane` with `RecipeStep`, `RecipePick`
  and `RecipePlan` shows them. The draft lives in `MainWindow` (`recipeSteps`),
  not in the pane. A run is one history entry of kind `recipe` whose parts are the
  entries each step would have made; `_applyRecipe` takes them back last first
  and stops at the first that fails. `backend/shrink.go` makes the smaller picture.
- What is kept under a name: `Kept` holds searches, workspaces and recipes in
  `kept.json`, `lib/kept.js` has the rules and reads a damaged file tolerantly.
  `KeptShelf` with `KeptCard` shows them in the sheet of the bar, `Home` the
  searches as folders. A workspace opens through `_setWindow` like a session.
  A pane that takes keys belongs in `drawerHasKeys`: the window's shortcuts for
  Delete, F2 and Escape come before any `Keys` handler.
- The window never waits for the disk. What it keeps goes through `Singletons/Store.qml`,
  one write after the other: `session.json`, `kept.json` and `view.json`, the settings
  (`view.ini` is read once when there is no `view.json` yet, and then left as it was).
  `Settings` and a `FileView` with `blockWrites` flush the disk on the window's own
  thread, which is a second or more while gigabytes are written. `tests/disk.sh` counts
  such waits with a slow disk of its own. `settle()` is for a window that closes.
- A folder that is gone answers `no_folder`. `_stepUp` then opens the nearest one above
  it that is still there, and the way back forgets the lost one.
- While a recipe runs, the folder is not read again until it is through, and its row
  counts files, not steps (`RecipeRun.all`).
- Pause: `backend/pause.go` has a gate that every loop asks (`waitWhilePaused`) and stops
  the sandboxed tools as a group. A paused job gives its seat to the next one.
  `WorkRow` is one job, `OperationProgress` all of them, `lib/progress.js` the
  speed and the time left.
- The rail asks for the drives every two seconds: give each list its own rows
  (`RailGroup`), or all of it is built anew under the pointer.
- What fills a folder: `backend/space.go` adds up with eight walkers and tells two
  levels, `copies.go` walks the same way and then compares. `lib/space.js` turns
  the answer into fields, `SpacePane` draws them. Going in shows the parent's word
  for a folder (`Space.inside`, `early`) until it is measured. An id in QML may
  not be `layer`.
- The window mirrors anchors and rows by itself (`LayoutMirroring`). Only a plain
  `x` asks `I18n.rtl`; an anchor or `layoutDirection` that does is turned twice,
  and the style gate refuses it.
- A listing says nothing about size or time, so a file that only got other words
  leaves its tile as it is. `Backend.noteWritten` waits until the writing ends and
  `changed` tells every `FilePreview` to ask again.
- `drawerHasKeys` keeps Delete and the like from the files while a list in the
  drawer has the keyboard.
- Git: `backend/git.go` asks in the sandbox and writes outside of it, after the
  reader allowed the programs a repository names (`Config.trusted`). `Repository`
  asks and queues the writes, since git locks its index; `BranchChip`, `GitSign`
  and `ChangesPane` only draw. `lib/git.js` shapes the answers.
- `Backend` compares its version with the window's and starts the right one.
  Tests that build their own backend never meet an old one: `tests/old-backend.sh`.
- Tarball installs still update from Clem's releases, which lack this work,
  and `scripts/release.sh --push` targets that repo. Ryoku users get the
  package the desktop repo pins.
- `tests.yml` runs the Go, JS, release helper and icon tests on every push to
  `unstable-dev`. That is 2 of the 49 `tests/*.sh`; the window tests are not in
  it, run those here.

## Upstream state, 2026-12-16

`unstable` is the default branch and the target for development PRs. GitHub
requires a passing `test` check on an up-to-date branch. The protected
`main` is read-only at `bbc710e` (`v0.36.0`, the first public pre-alpha).
There is no stable release. Recheck live branch and tag state before release
work since this handoff is a snapshot.

Only a change to `VERSION` on `unstable` publishes a pre-release. The tag
stays numeric so existing tarball installs can find it. From `unstable`,
`scripts/release.sh VERSION --push` creates and pushes a release branch for
review. Before a stable promotion, separate the update channels, verify the
stable updater excludes pre-releases, and review the workflow on the target
branch before unlocking `main`.

PR #13 targets `unstable` for `v0.36.1`. It brings together the updater, the
shortcut and Lithic fixes, the Ink icons, and both documentation branches.
The two Go suites, 24 JS tests, 16 shell checks and workflow lint passed
locally. A disposable Quickshell test of the packaged UI exercised Ctrl+scroll
and tab cycling in light and dark modes for all four styles. The published
`v0.36.0` UI fails to load `MaterialShape` on this machine. Its updater can
still check releases. Users unable to start it can reinstall from the new
tarball.

The maintainer chose the four transparent Ink folders in
`assets/icons/`. The window sets `AppId ryofiles` to match its desktop entry.
The user installers select the current folder once. `--adaptive-icon` opts
into a systemd user path watch that also works while the app is closed.
The local desktop uses that watch and one pin. Its existing launch command
still points at the maintainer's original checkout.
At the maintainer's request the old gray user SVG was removed. The plain
`ryofiles.svg` name now links to the selected Ink folder. The helper only
retargets links to the four known files and preserves custom artwork.

The packaged window launched with Wayland app ID `ryofiles` under headless
Weston. One isolated Quickshell session picked up all four icon names on
settings changes. The real launcher also followed Material to Lithic.
The adaptive launcher is installed separately from the update tree.

Updater feedback in v0.36.1. Settings shows the cause of failed checks
and installations, clears the stale Ready status, and offers Retry update for
retryable install failures. The existing package install stays in place if
the download fails. The maintainer confirmed the version and source checkout
message in the running app. The retry regression passed with a local helper
fixture.
Shortcut polish on `feature/shortcut-polish`, based on
`fix/update-failure-feedback` at `df8f031`, hand-tested by the maintainer.
Ctrl+scroll in the file listing changes the shared item size, and Ctrl+Tab /
Ctrl+Shift+Tab switch folder tabs. The Settings shortcut guide includes the
Settings search and page shortcuts and describes the expanded undo/redo
history. README and the v1.0.0 hand-test checklist were updated. The sidebar
startup compatibility fix falls back to Lithic's semantic colours when the
installed build lacks `Lithic.tonal`; the maintainer relaunched and confirmed
the TypeError is gone. The shortcut commit is `35842af`.

Move failure hand tests, 2026-12-16. `docs/hand-test-v1.0.0.md` now covers a
destination that runs out of space and one that disconnects during the copy
phase of a move between filesystems. Both cases use a disposable destination
and verify the original by SHA-256. The cases are pending execution.

Release tarball and in-app updates, 2026-12-16, both package hand-tests
passed; the v0.36.0 archive installed in a scratch home, launched, and showed
the bumped version. PR #12 merged and GitHub published `v0.36.0` as the first
public pre-alpha. The downloaded archive passed its published SHA-256 check.
The README now links to both assets and shows which launcher to use when an
older Ryoku system package is already installed.
`package.sh --tarball` stages one `ryofiles-<version>/` tree (launcher, lock
helper, QML, backend, updater, `VERSION`, licenses, icon, `install.sh`) and
writes `dist/ryofiles-<version>-<arch>.tar.gz` plus `.sha256`;
`packaging/install.sh` installs to `${XDG_DATA_HOME:-~/.local/share}/ryofiles`,
links `~/.local/bin/ryofiles` and writes the desktop entry and icon. The
launcher exports `RYOFILES_INSTALL_ROOT` and no longer forces
`RYOFILES_AUTOUPDATE=0`. `.github/workflows/release.yml` runs Go and Node
tests on PRs into both branches and version changes on `unstable`. Every
testing build is a GitHub pre-release, titled `Ryofiles <version> (pre-alpha)`
for the 0.x series.
Both CI jobs use the pinned Ubuntu 24.04 LTS runner so the sandbox test and
release build share a stable environment. Isolation now passes there, but the
FFmpeg and FFprobe media tests found the read-only sandbox lacked
`/etc/alternatives`, required by Ubuntu's `libblas.so.3` dependency. The FHS
sandbox now binds that directory read-only; local full and race tests, `go vet`
and the focused isolation probe pass. The maintainer ran `./run.sh` and reports
the video check passed, with no media errors in the app log. CI on `c473df0`
resolved the library error but both media tests still exited 159 (`SIGSYS`).
The failure-only trace on `a92a600` identified `mlock` in both tools. The
filter now returns `ENOSYS` for that call without granting memory locking.
Local backend, race, isolation, and media tests pass, and the maintainer
confirmed the preview works with a fresh screen recording. CI passed on
`c59612a` in PR #12 and on `main`.
The same CI run reported surviving processes after the teardown test cancelled
on a command-line match. The test now waits for the child to signal from
inside the sandbox. Early cancellation during Bubblewrap startup is tracked
as OB-037.
At that release `VERSION` and `Config.qml` read `0.36.0`. The built
`dist/ryofiles-0.36.0-x86_64.tar.gz` checksum, scratch install, launch and
version display passed. The maintainer also checked and browsed the 0.13.0
tarball in a scratch home after standard place folders were added.
The system Quickshell warning about Qt 6.12.0 vs 6.12.1 is from the installed
Quickshell build, not a Ryofiles package failure. The updater
reads the release list and picks the highest version, because GitHub's
`/releases/latest` hides pre-releases. `scripts/release.sh` bumps `VERSION`
and `Config.qml`. The updater is rewritten
from git fast-forward to release mode: `updater/release.go`, `download.go`,
`unpack.go`, `swap.go`, `version.go` and `layout.go` replace the git and build
files, allow only https GitHub hosts, compare `vX.Y.Z`, verify size and
SHA-256, reject links, traversal, data-bearing directories and extra top
directories, cap the expanded archive at 528 MiB, verify the staged layout
and `VERSION`, and swap the whole install with two renames and rollback. New
codes are `source_build`, `nixos`, `system_install`,
`not_writable`, `no_runtime_dir`, `bad_install`, `network`, `bad_release`,
`checksum`, `unpack`, `install_failed`, `busy` and `bad_usage`. The swap is
refused unless the tree sits inside the running user's home or data directory
and is owned by them, so a distro package's `/usr` is never renamed away, even
by a root process. `Updater.qml` polls every
30 minutes, tracks `remoteVersion`, and reloads the shell after a successful
swap; `MainWindow.qml` and `SettingsWindow.qml` use version wording.
`quickshell/lib/update.js` validates the envelopes and `update.test.mjs`
covers them. An end-to-end upgrade from an older updater-enabled tarball
remains to be hand-tested. Backend and updater Go tests, `go vet`,
the Node tests, `./package.sh --tarball`, a real-archive unpack check, a
scratch-home `install.sh` run and all 14 `tests/*.sh` scripts pass.
`tests/licensing.sh` now removes the app's copied `LICENSE` for the missing
state, because the package ships a copy instead of a symlink so an update
archive never needs links.
Ryoku-dev's separate experimental package is currently `v0.13.0.r89`, built
from fork commit `5f29cee` with Go modules for Ryoku's package build. A release
on `clem612/ryofiles` does not update that system package; the Ryoku-dev fork
and package need a separate sync and release after testing.

Material style token update, 2026-12-15, hand-tested and committed.
Ryoku updated the Material style tokens and spec, so `Tone.qml` now reads the
style's hover and press alphas, tab measure and mark, field heights and
reveal, spatial, unfold and navigate motion, while the sidebar and Settings
sidebar keep their previous layout: icons on subrows and none on headers, the
travelling mark, dividers and `planes.side` background that matches the
toolbar. The sidebar icons are being ported one piece at a time: Material's
subrow icons now stand on the style's `MaterialShape` discs with the glyph
filled when selected (`Sidebar.qml` passes the hue, `TreeRow.qml` draws the
disc); Settings → View → Sidebar (`Config.sidebarIconColours`, default
`wallpaper`) chooses between the wallpaper's accent and Material's fixed
category hues, and the rows and headers stay unchanged. TabBar's hover wash
uses the rounded `nav` part rather than Material's square `tab` part. `TabBar.qml` uses the
style's tab height, label-width mark and
divider, with a state layer instead of a pill. `RyokuBrand.qml` and
`RailHead.qml` use the mixed-case `RyokuMark` outside Lithic, `RowTooltip.qml`
drops its custom enter animation, icon-only `Plaque`s across the window take
`part: "iconButton"`, `FileContextMenu.qml` adds the focus state layer,
`SidebarToggle.qml` uses the style's state fill, `SearchBar.qml` uses
`Segmented` for scope and `Filters` for active chips, and `SettingsWindow.qml`
plays `Reveal` per section once per page open or tab switch. `MainWindow.qml`
keeps the panes row at `tabBarTop` so the sidebar starts under the toolbar
while `fileColumn` alone moves down for the open tab strip. `Sidebar.qml`
anchors its place and device popovers to a zero-size cursor item at the click
point. `tests/Search.qml`
finds the scope choices through the `Segmented` control. All 13 `tests/*.sh`
pass in material dark and light, lithic, adwaita and fluent dark;
`go test -count=1 ./...`, `go vet ./...` and
`node --test quickshell/lib/*.test.mjs` pass.

Live refresh, 2026-12-15, hand-tested and committed. `backend/watch.go` adds
`dirWatcher` with a single inotify watch (`IN_NONBLOCK | IN_CLOEXEC`) over
create, delete, move, close-write, modify, attrib, self-delete, self-move,
unmount and queue-overflow events, replacing the previous watch on a new
`watchDir` and stopping cleanly on `unwatchDir` or shutdown. `serve.go` wraps
the handler for `watchDir`/`unwatchDir` and emits unsolicited `dirChanged`
lines (id 0, watched path, up to 128 touched names, `listing` and `content`
flags) through the reply output mutex. New pinned error `errWatch` /
`msgWatchFailed`; `trash:` is refused with `errBadPath`. `protocol.js`,
`Backend.qml` (`watchDir`, `unwatchDir`, `dirChanged`, `started`) and
`MainWindow.qml` watch the active local folder, forget touched thumbnails,
refresh selected stats and preview when the selection changed, debounce
listing or search refreshes by 150 ms, cancel a pending refresh when
navigating away, move the watch with navigation, and keep notices from being
cleared by background refreshes. `backend/watch_test.go`,
`tests/LiveRefresh.qml` and `tests/live-refresh.sh` cover the watcher and UI.

Recursive search, 2026-12-15, hand-tested and committed. `backend/search.go` adds
the cancellable `search` command walking with `filepath.WalkDir` without
following symlinks, skipping top-level virtual folders (`/proc`, `/sys`,
`/dev`, `/run`) when the root is `/`, skipping dot-named entries unless
`showHidden`, filtering by name substring, type, size range, modified range
and optional content substring, capping at 500 results and 200,000 visited
entries with `truncated`, and counting large skipped content files in
`contentSkipped`. Content reads go through `os.Root.OpenFile` with
`O_NOFOLLOW`, `O_NONBLOCK` and `O_CLOEXEC`, skip binary files and files over
8 MiB. `SearchResult` and `Entry.Relative` are in `backend/model.go`; new
pinned messages `msgSearchEmpty` and `msgBadSearch`. `quickshell/lib/search.js`
builds and validates requests and exposes `emptyFilters`/`hasFilters`.
`SearchBar.qml` is the Dolphin-style bar above the file list pane with the
search field, filter button, close button, Here / Everywhere scope buttons and
filter chips; `SearchFilterPopup.qml` collects content, size, type and
modified-date filters with inline validation and Clear filters; `Config.qml`
persists `searchScope`. The toolbar sort button is replaced by a search
button, Ctrl+F, Ctrl+Shift+F and `ViewMenu.qml`'s Search files item open the
bar, and `protocol.js`/`Backend.qml` add `search`/`cancel`. `MainWindow.qml`
keeps per-tab search bar open state, query, filters and results, debounces
typing by 500 ms, commits on Enter or Down, clears then closes on Escape,
shows status counts with truncation and skipped-file notices, and navigates
to folder results. `RailHead.qml` keeps only the compact-drawer brand and
collapse-all action, and `Sidebar.qml` drops its search field and starts the
tree at the top. `SearchDialog.qml` is removed. `backend/search_test.go`,
`tests/Search.qml`, `tests/search.sh`, `search.test.mjs`, `files.test.mjs`
and `protocol.test.mjs` cover it. See the 2026-12-15 entry in `SECURITY.md`.

Folder tabs, 2026-12-15, hand-tested and committed. `quickshell/TabBar.qml` draws the
tab strip once a second tab exists, aligned to the file list pane's left edge
and width, and adds a New Tab button; tabs reorder by dragging
with a drop marker, driven by a lightweight `{id, title}` model so snapshots
replaced by the window never reset the strip's layout under a click. `MainWindow.qml`
stores each tab's folder, history, listing, search bar state, selection and anchor
in `window.tabs`, writes the active tab's live properties back on change, and
routes each listing reply to the tab that requested it so an inactive reply
never overwrites the active tab. `FileContextMenu.qml` offers Open in New Tab
for folders and `MainWindow.startOperation` handles it with `newTab(path)`.
`Sidebar.qml` right-click menus offer Open in New Tab for places, pinned
folders and mounted devices through `newTabRequested`, wired to `MainWindow`
for both the inline rail and the compact drawer; both sidebar menus use
`placementSide: "right"` so they sit beside the rows instead of covering them,
and `contextMenuOpened` plus `MainWindow.closeAllMenus`/`closeOtherMenus` keep
only one menu open at a time. `ViewMenu.qml` adds New Tab
above Layout and keeps the Layout, View size and Sort submenu row offsets
aligned; `MainWindow` adds Ctrl+T and Ctrl+W (the last tab cannot be closed);
`SettingsWindow.qml` lists both shortcuts. `tests/Tabs.qml` and `tests/tabs.sh`
cover the menu entry, per-tab folder, history, search, selection, shortcuts,
closing, strip alignment, drag reordering and right-click Open in New Tab
across all four designs; `tests/DeviceMount.qml` covers the mounted device
menu entry.

v1.0.0 alpha hand-test checklist, 2026-12-15, hand-tested and committed.
`docs/hand-test-v1.0.0.md` replaces the stale v0.15.0 list with 204 unticked
checks covering install from the package, browse, views and sizing, selection
and drag, Create New, copy, move, conflicts, Trash, desktop clipboard, Undo
and Redo, Properties and permissions, devices, preview pane, Settings and
menu, previews, designs and the report footer. References in `README.md`,
`ROADMAP.md` and `AGENTS.md` point to the new file, and `CHANGELOG.md`
records it under Unreleased.

Known limitations doc, 2026-12-15, hand-tested and committed.
`docs/known-limitations.md` lists what Ryofiles does not do yet and where a
feature has a deliberate limit, covering refresh and outside changes,
navigation and search, file operations and Trash, viewing and previews,
devices, desktop and updates, and security and privacy. `README.md` links it
from the pre-alpha warning and the guide table, and `CHANGELOG.md` records it
under Unreleased.

Preview pane with metadata, 2026-12-15, hand-tested and committed.
`backend/media.go` adds the `mediaInfo`
command (`{cmd:"mediaInfo", path}` -> `path`, `width`, `height`, `duration`,
`exif{make,model,date,orientation}`), where zero values mean unknown and never
invented. Directories and non-media files succeed with zeros; only a bad source
(`msgBadSource`) or cancellation fails. Go still decoders read dimensions for
PNG, JPEG, GIF, BMP and static WebP in process under the existing caps, and
`backend/exif.go` now parses Make, Model, DateTime, DateTimeOriginal and
DateTimeDigitized through bounded IFD reads (orientation kept as a wrapper).
Video and audio duration, and image dimensions the Go probe cannot read, use
the pinned `ffprobe` in the bwrap sandbox through `sandboxCommand` with fixed
argv, no shell and no unsandboxed fallback, reading only the bounded JSON
output; dimensions and durations are clamped (`mediaMaxDimension`,
`mediaMaxDuration`). `tools.go` pins `ffprobeBin`, `decoderPath` allows
`ffprobe`, and `nix/package.nix` pins it from `ffmpeg-headless`.
`quickshell/lib/protocol.js` validates the result, `Backend.qml` adds
`mediaInfo`, and `MainWindow.qml` ignores `mediaInfo` failures in the global
error notice. `Config.qml` persists `showPreview` in `ryofiles/view.json` (off
by default); `ViewMenu.qml` adds Preview pane, `MainWindow.qml` wires Ctrl+I and
narrows the listing when the pane shows (hidden in compact windows), and
`SettingsWindow.qml` adds the View > Listing row and shortcut entry.
`PreviewPane.qml` and pure `quickshell/lib/preview.js` render the thumbnail or
icon, type, recursive size, modified time, folder counts and available media
rows (dimensions, duration, camera, capture date) with honest placeholders for
empty, unavailable and multi-selection states. `backend/media_test.go`,
`backend/exif_test.go`, `quickshell/lib/preview.test.mjs`,
`protocol.test.mjs`, `tests/PreviewPane.qml` and `tests/preview-pane.sh` cover
the backend, validators and UI. Rebuild `backend/ryofiles-backend` before
hand-testing. See the 2026-12-15 entry in `SECURITY.md`.

Conflict handling for copy and move, 2026-12-15, hand-tested and committed.
`Request` adds `conflict` with `skip`, `keep-both` and `replace`; the empty
default still refuses an occupied destination with `msgExists`. `name` is the
chosen keep-both name, validated and required free inside the pinned root
(empty auto-numbers). `backend/operations.go`
resolves the name inside the pinned destination root: skip changes nothing,
keep-both uses the chosen name or picks the first free `name (n).ext` within
`NAME_MAX` bytes and retries on a race, and replace moves the existing item to
Trash through `trashEntry` first and refuses when the source and destination
are the same item (`msgSameItem`). New pinned messages are `msgBadConflict`,
`msgNoFreeName` and `msgSameItem`. `quickshell/lib/conflict.js` identifies copy
and move name clashes and suggests the same numbered name, `ConflictDialog.qml`
asks Skip, Keep Both or Replace for each clash with an editable New name field
prefilled with the suggestion (empty lets the backend auto-number; an occupied
or invalid name reopens with the cause; closing it skips), and
`MainWindow.qml` queues clashes, keeps skipped cut
items in the clipboard, keeps the skipped notice visible across the refresh,
and records keep-both and replace results in Undo/Redo. `tests/Conflict.qml`
and `tests/conflict.sh` cover all three choices, chosen and automatic keep-both
names, occupied-name retry, clipboard retention, multiple
clashes and dismissing the dialog; `tests/FileGestures.qml` now chooses Skip
for its clash case. See the 2026-12-15 entry in `SECURITY.md`.

Trash Delete shortcut, 2026-12-15, hand-tested and committed. In Trash,
the Delete shortcut permanently deletes the selected items through
`deleteTrashItem` after confirmation, or opens Empty Trash when nothing is
selected; outside Trash it still moves selected items to Trash. The shortcut
uses `fileShortcutsEnabled`, so text fields, menus and dialogs keep their own
Delete behavior. `SettingsWindow.qml` updates the Keyboard shortcuts row.
`tests/UndoRedo.qml` and `tests/undo-redo.sh` cover permanent delete and Empty
Trash from the Delete shortcut in Trash.

Undo and Redo Phase 2, 2026-12-15, hand-tested and committed.
`quickshell/lib/history.js` adds `create`, `copy`, `link` and `permissions`
entries alongside rename, move, trash and restore. Undo of a created item,
copy or link moves the created path to Trash through the existing `trash`
command; redo recreates it with the original `createFile` / `createFolder` /
`createDocument`, `copy` or `link` command. Permission entries store each
item's previous and new `0o777` mode and undo/redo through the existing
`setPermissions` command. `CreateDialog.qml` reports the created path and
command; `MainWindow.qml` records successful creates, copies, links and
permission edits (using the Properties summary's previous mode), shows
Undo/Redo Create, Copy, Link and Permissions labels, and prunes only the
trashed created path from the clipboard. Permanent delete and Empty Trash stay
not undoable. `history.test.mjs`, `tests/UndoRedo.qml` and
`tests/undo-redo.sh` cover the new round-trips, clipboard retention and group
permission undo/redo. See the 2026-12-15 Undo and Redo Phase 2 entry in
`SECURITY.md`.

Trash restore and Trash undo, 2026-12-15, hand-tested and committed.
`backend/trash_info.go` reads `.trashinfo` records with bounded `O_NOFOLLOW`
reads and strict parsing: first line `[Trash Info]`, first `Path=` wins,
percent escapes decoded, relative paths resolved from the Trash directory's
parent, and `..`, root, NUL and paths inside Trash storage refused. `listTrash`
adds `originalPath` to entries; `protocol.js`, `files.js` and Properties carry
and show it, and older backends leave Restore disabled. `backend/trash_restore.go`
adds `restoreTrashItem` over pinned source and destination directories with a
real-directory check on the original folder, a free-name check plus
`RENAME_NOREPLACE`, the existing cross-device copy fallback, and removal of the
matching `.trashinfo` record; `trash` now returns the new Trash path found by
diffing Trash entries, and `deleteTrashItem` removes the matching record too.
New pinned errors: `errTrashInfo`, `msgTrashInfo` and `msgRestoreFolder`.
`FileContextMenu.qml` adds Restore for one item or a group in Trash;
`history.js` and `MainWindow.qml` add Undo/Redo Trash and Undo/Redo Restore
labels and actions, updating the Trash path after a redo or undo restore, while
permanent delete and Empty Trash stay not undoable. `progress.js` tracks
`restoreTrashItem`. Backend tests live in `backend/trash_restore_test.go`;
`tests/UndoRedo.qml` and `tests/undo-redo.sh` cover Trash undo/redo, Restore,
Undo/Redo Restore, permanent delete and Empty Trash. See the 2026-12-15 entry
in `SECURITY.md`.

Editable basic permissions in Properties, 2026-12-15, hand-tested and committed.
`backend/permissions.go` adds `setPermissions` using `openat2(RESOLVE_NO_SYMLINKS)`
and `openat(O_PATH | O_NOFOLLOW)` plus `Chmod` on `/proc/self/fd/<fd>` to edit
`0o777` access bits on regular files and directories while preserving `0o7000`
bits, refusing symlinks (`msgPermSymlink`), special files (`msgPermUnsupported`),
`trash:`, `/` and out-of-range modes (`msgInvalidPerm`), and never changing
ownership or elevating privileges. `backend/stat.go` and `backend/model.go`
report `mode` (`-1` on error rows; `protocol.js` defaults missing `mode` to `-1`
for P3 fallback). `quickshell/lib/properties.js`, `PropertiesDialog.qml` and
`MainWindow.qml` add interactive Owner/Group/Others Read/Write/Execute toggles
for files, folders and uniform-mode groups outside Trash, keeping symlinks,
Trash items and mixed-mode groups read-only with inline hints and errors. The
Access card always appears in Properties and names the reason when editing is
unavailable, including a stale backend or errored stats ("Permissions are not
available for this selection"). PropertiesDialog and PropertiesSection follow
the shared Dialog chrome (`title`, a gold Close action) and the Tone tokens:
mono proofs, letter spacing and the kanji gloss are gated on `Tone.engraved`,
so the round designs get plain label typography instead of engraved ornaments.
`tests/PermissionsEdit.qml` looks toggles up with a local `deepFind` (QtTest
`findChild` cannot enter the Popup's contentItem) and waits for the dialog to
finish hiding between sections.

Device mount and safe eject, 2026-12-15, hand-tested and committed on
`feature/device-mount-eject`. `backend/devices.go` lists unmounted filesystems
with a filesystem type on removable drives and secondary disks, keeps mounted
system partitions such as Ryoku visible (opening the root filesystem at `/`),
hides boot mounts and EFI/BIOS boot and swap partition types, kernel volume
filesystems (`linux_raid_member`, `LVM2_member`, `crypto_LUKS`, `swap`) and
unmounted partitions on the disk that hosts the operating system, and reports
`mounted`, `removable` and `unmountable` flags, propagating removability from
the parent drive. `backend/device_actions.go` adds `mountDevice`,
`unmountDevice` and `ejectDevice` over the pinned `/usr/bin/udisksctl` helper
(`udisksctlBin`, also pinned in `nix/package.nix`) with fixed argv, no shell
and a 15 s deadline. Mount, unmount and eject require a listed node; unmount
refuses system partitions and unmounted targets; eject refuses non-removable
drives, unmounts every mounted filesystem on the drive (including hidden boot
partitions), then powers off the drive node. New pinned messages in
`backend/errors.go`: `msgDeviceNotFound`, `msgDeviceNotMountable`,
`msgDeviceSystem`, `msgDeviceSystemMount`, `msgDeviceNotMounted`,
`msgDeviceNotRemovable`, `msgDeviceMountFailed`, `msgDeviceUnmountFailed` and
`msgDeviceEjectFailed`. `quickshell/lib/protocol.js` validates `mounted`,
`removable` and `unmountable` (old backends infer mounted from path and offer
no actions), plus the mount/unmount/eject action results. `Sidebar.qml` keeps
the running-system partition first and always shows each device's size, opens
a device menu with Mount, Unmount and Eject, and opens a mount prompt when an
unmounted row is clicked; unmounted rows show a clickable mount icon, mounted
user rows an unmount icon and removable rows an eject icon beside their size
(`TreeRow.qml` `mountable`, `unmountable` and `ejectable`), each with a hover
tooltip naming the action (`nav/RowTooltip.qml`). `MainWindow.qml` wires
`Confirm` for mount prompts and eject, blocks unmount and eject while app tasks
run, navigates away from an unmounted or ejected mount and refreshes devices on
focus and every two seconds while active.

Press and pace outside Lithic, 2026-12-15, hand-tested and committed on
`unstable-dev`, not pushed. A file item's `StateWash` takes its `FilePointer` as
`pressSource`: outside Lithic a held file shows the style's press layer and
ripple. `Tone.quick`, `move` and `unfold` take the style's own durations
outside Lithic. Properties, the rail head and the brand drop the spaced
capitals and rules outside Lithic. Run `tests/style-gate.sh`; on a machine
with Lithic under `~/.local`, point `RYOKU_QS` at a `qs` wrapper that sets
`QML_IMPORT_PATH`, because the test scripts clear the environment.

Desktop file clipboard, 2026-12-15, hand-tested and committed. `backend/clipboard.go` and
`backend/clipboard_wayland.go` add `setClipboard`, `getClipboard` and
`clearClipboard` over Wayland `ext_data_control_v1` / `zwlr_data_control_v1`
(`AF_UNIX`, zero `net` imports), publishing `text/uri-list`,
`x-special/gnome-copied-files`, `application/x-kde-cutselection` and `text/plain`
and parsing incoming local `file://` offers with strict caps and URI checks.
`quickshell/lib/protocol.js`, `Backend.qml`, `TransferDialog.qml` and
`MainWindow.qml` sync external clipboard updates, confirm incoming copy/cut
transfers in `TransferDialog` (with P3 fallback to the in-app clipboard when
unavailable or on older backends), and prune/clear the desktop selection on
consume or deletion. Drops from other apps open the same `FileDropMenu` as
in-app drags (Copy Here, Move Here, Link Here, Cancel) and confirm the sanitized
source list and destination in `TransferDialog` before running the chosen
backend operation; drags out of Ryofiles remain copy-only. File shortcuts
(`Ctrl+C`, `Ctrl+X`, `Ctrl+V`, `Ctrl+A`, `Ctrl+H`) are window-level shortcuts
guarded away from text fields, dialogs, menus and active drags so focus loss
does not disable them.

Three-dot menu, remembered view state and Settings window, 2026-12-15,
hand-tested and committed. `ViewMenu.qml` adds a Sort submenu, Show hidden
files (`Ctrl+H`), Refresh (`F5` / `Ctrl+R`), Keyboard shortcuts (`Ctrl+/`) and
Settings (`Ctrl+,`). `Config.qml` persists `viewSize`, `sortAscending`,
`showHidden` and `autoUpdate` in `ryofiles/view.json`. `SettingsWindow.qml` and
`quickshell/settings/` mirror Ryoku Settings (`Hub`): searchable sidebar with
travelling selection wash and section outline, `CutRect` pane with `RegSheet`,
`SettingsMasthead` (engraved masthead + tick ruler / non-engraved TopBar),
`SettingsFolio`, `SettingsColophon`, `ScrollRail`, `SettingsPageHeader` and
`Section` + `Slab` + `SettingRow` groups across View, Thumbnails, Updates and a
filterable Shortcuts page with `ShortcutCaps` keycaps. Uses `Confirm` dialogs for
`refreshThumbnail` and `clearThumbnailCache` in `backend/thumbnails.go`,
`backend/cacheindex.go` and `backend/handler.go` (with P3 fallback against older
backends), plus `Updater.checkNow()` and `autoUpdateEnabled` controls in
`Updater.qml`.

Undo and Redo (Phase 1), 2026-12-15, hand-tested and committed.
`quickshell/lib/history.js` keeps an in-memory session undo/redo stack (up to
50 entries) for renames and same-filesystem moves. `backend/operations.go`,
`backend/protocol.go` and `backend/handler.go` report `source` and
`crossDevice` on `move` replies while keeping `result` as a string, and honour
`noCrossDevice` on undo/redo moves with pinned `msgCrossDeviceMove` in
`backend/errors.go`. `ViewMenu.qml`, `FileContextMenu.qml` and `MainWindow.qml`
wire `Ctrl+Z` / `Ctrl+Shift+Z` (without overriding text fields) and descriptive
`Undo Rename` / `Undo Move` / `Redo Rename` / `Redo Move` items across the
three-dot and right-click menus, disabled when unavailable, and never mark
permanent delete or Empty Trash as undoable.

Sidebar headers and icon deduplication, 2026-12-15, hand-tested and committed. `Sidebar.qml`, `TreeRow.qml` and `Tone.qml` remove icons from all
collapsible section headers (`Places`, `Remote`, `Recent`, `Devices`), style
non-engraved headers with `"group"` typography, muted `fg3` ink, `Tone.navHeader`
height and `Tone.line` section dividers, and indent subrows by
`Tone.navSubIndent` while keeping `Lithic` (`Tone.engraved`) unchanged. Subrow
icons now avoid duplicates (`description` for Documents, `today` vs `history`
for Recent, and `storage`/`hard_drive` by device kind in `symbolFor`).

Material, Adwaita and Fluent token adaptation, 2026-12-15, hand-tested and
committed. `Tone.qml` reads `Lithic.style` and `Lithic.paint` roles
for design-specific surfaces, washes, selection ink, nav metrics, menu sizes
and scroll thumbs while keeping engraved ornaments gated on `Tone.engraved`.
`FileMasthead.qml`, `FileScrollBar.qml`, `FileContextMenu.qml`,
`FileSubmenu.qml`, `CreateNewMenu.qml`, `NewFileMenu.qml`, `ViewMenu.qml`,
`ViewSizePopup.qml`, `StateWash.qml`, `DetailsRow.qml`, `RailHead.qml`, `Sidebar.qml`,
`TreeRow.qml` and `MainWindow.qml` follow `Tone` instead of hardcoded Lithic
cuts or menu dimensions. `tests/FileCreation.qml`, `tests/file-gestures.sh`
and `tests/licensing.sh` pass across `lithic`, `material`, `adwaita` and
`fluent`.

Licensing and About, 2026-12-14, approved for delivery to `main`.
Ryofiles uses `GPL-3.0-only`. Keep `LICENSE` verbatim, add SPDX headers to
new source files and follow `docs/licensing.md` for third-party notices.
The three-dot menu opens `AboutDialog.qml`. Both packages link the local
license beside the QML directory for `LicenseView.qml`. Run `reuse lint`
and `tests/licensing.sh` before shipping.

File and folder creation, 2026-12-14, approved for commit on
`feature/create-file-folder`. Blank space targets the open folder, as does
Ctrl+Shift+N. A single folder's menu targets that folder. `CreateNewMenu.qml`
groups Folder and File. `NewFileMenu.qml` shows Text File, Empty File, Word,
Excel, Markdown and CSV. Show More switches to a scrollable list of extra
formats in the same seven rows. Closing resets the menu. `CreateDialog.qml`
selects just the base name and keeps the draft on failure. `backend/create.go`
pins the parent for `createFile`, `createFolder` and `createDocument`.
`backend/document.go` publishes complete blank Word and Excel files from
unnamed temporary files. Run `tests/file-creation.sh`. Undo and Redo are next.

File pane scrollbar, 2026-12-14, approved for delivery to `main`.
`FileScrollBar.qml` attaches to each listing and uses a separate track
on the right below the Details header. The pane checks for overflow at
full width so the scrollbar disappears when all items fit. The 10 px
selection gap stays available beside it.

File pane spacing, 2026-12-14, approved for delivery to `main`.
The 20 px trial was reverted. Grid, List and Details leave at least 10 px
between items and at both sides of the listing. Details uses the same gap
for its row highlight and hit area. The gesture test checks both edges at
all seven sizes.

File drag and selection, 2026-12-13, approved for delivery to `main`.
`FilePointer.qml` handles clicks and drags in all layouts. `SelectionBox.qml`
handles presses in blank space and gaps. `viewsize.js` keeps at least 10 px
between hit areas in every layout without changing the icon-to-name spacing.
Drag to select, hold Ctrl to toggle or Shift to add, and press Escape to
cancel. The box measures the visible hit areas as it scrolls and updates
the selection once on release. `FileDrag.qml` passes the tile's preview to
the desktop drag. Dropping on folders or Places opens `FileDropMenu.qml` for Copy Here,
Move Here, Link Here or Cancel. Ctrl at drop copies directly. The backend
`link` command creates an absolute symlink without replacing an existing
entry. Dropping one folder on the Places heading pins it. Desktop transfers
are copy-only and incoming copies use `TransferDialog.qml`. Run
`tests/file-gestures.sh` with QtTest and Quickshell installed.

Symlink awareness, 2026-12-13, hand-tested and committed. `listDir` reports a
link as `link` and adds a display-only `linkKind` from one stat per link, so
the tile draws the target's folder or file icon under a badge in the corner.
`stat` uses `Lstat` and returns the absolute `target` plus `targetKind`.
Double-clicking any item, or Enter, opens it: folders and links to folders
navigate, the rest goes through the guarded open, which never runs a
`.desktop` file. `properties.js` adds a Target row.

Custom Places, 2026-12-13, hand-tested and committed. Right-click blank space
in the file pane to pin the open folder, or right-click a folder to pin that
folder; a folder already in Places shows the entry disabled, and right-clicking
a pinned row removes it. Pins live in `ryofiles/view.json` as an absolute-path
list, and `places.js` parses and dedupes them. Pinned rows open through the
same navigate call as the built-ins, so the backend validates every path, and
they sit before Trash. Reordering pins stays backlog.

Standalone package prep, 2026-12-13, hand-tested. `VERSION` is the single
version source; `Config.qml` and `nix/package.nix` reflect it and
`version.test.mjs` guards the pair. `package.sh` stages a DESTDIR tree with
the launcher, lock helper, QML, backend, desktop entry and icon. The desktop
entry and launcher keep the singleton lock, pin qs and set
`RYOFILES_AUTOUPDATE=0`, so packaged installs update through the package
manager. The maintainer installed the
staged tree under `/usr` and launched it from there. The hand-test list is
`docs/hand-test-v1.0.0.md`; the review packet is
`docs/security-review-v0.15.0.md`, and the human review is still open.

View size controls, 2026-12-13, hand-tested and committed. `ViewSizePopup.qml` is a
popup with the current step, a slider and minus/plus buttons. The toolbar
size button opens it underneath, and the three-dot menu's View size row
opens the same panel beside the menu. Both read and write
`Config.setSizeStep`, which clamps one-based steps onto the seven view
modes in `viewsize.js`. Escape or an outside click closes the panel; the
toolbar popup leaves the file selection alone.

Item highlights, 2026-12-13, hand-tested and committed. `viewsize.js` sets the
inner padding from the preview size in all three layouts. The clickable
Grid highlight wraps the preview and both text lines,
and the row height follows the content as the column count changes.
List and Details still highlight the full row.

The toolbar layout button cycles through List, Grid and Details, returning
to the preferred List count. Its icon and accessible name describe the next
view. Use the Layout submenu to choose a specific List column count.

Details sizing, 2026-12-13, hand-tested and committed. All three views share one
seven-step ladder: `viewsize.js` has a `detailsMetrics` rung beside the list
and grid ones, and the Details preview, row height and text each take exactly
one step per mode, so the size button changes every view in the same order.
Details stays a table at every step, so its preview is a quarter of the shared
icon plus a menu-icon base rather than a full tile. The header keeps its 36 px
strip; only its label text follows the step.

Details resizing, 2026-12-13, hand-tested and committed. The header has a resize
target between each pair of columns. A drag redistributes their shared width.
`details.js` fits the saved widths to the pane without changing preferences
on window resize. Keep the outside-click overlay's cursor unset so the
horizontal resize cursor can appear above the dividers.

Details, 2026-12-13, hand-tested and committed. Choose Layout → Details for one
row per file. Name stays first. The other columns can be moved or hidden.
Drag a divider to resize. Right-click the header or use Choose columns for
Owner, Permissions and Reset columns. The chooser stays open across toggles
and resets. Press Escape, click outside or click the header button to close
it. Private view settings save the visible columns, order and widths.
`DetailsModel.qml` requests metadata in
batches, prioritises visible rows and ignores replies for old listings.
Size shows immediate item counts for folders. Recursive byte totals remain
in Properties and the selection footer. The launcher test now checks both
the backend and updater builds.

List rows, 2026-12-13, hand-tested and committed. All three List layouts show only
the icon or preview and the name inside the highlight. Details has a Type
column. Grid retains its captions.

List layouts, 2026-12-13, hand-tested and committed. The three-dot menu shows the
preference on a single Layout row. Click it to open the submenu to the left
(right in RTL) with Grid, List and Details choices. List defaults to two files across
and also offers one or three. Config saves
the view and preferred List count in `ryofiles/view.json` under the config home.
`viewsize.js` fits the pane without updating that preference. The rest of
the three-dot menu is still open.

Feature planning, 2026-12-07: `ROADMAP.md` and `BACKLOG.md` now spell out the
planned one-, two- and three-column List layouts, a separate resizable Details
table, Places and file drag-and-drop behavior, desktop file clipboard support,
context-menu creation, Undo/Redo surfaces, mounting unmounted devices, and
basic permission editing. This records planned behavior only; no app features
were implemented in this documentation update.

The standalone history starts with snapshot commit `9e12b91`; older commit
IDs in `FIXES.md` belong to the private Ryoku worktree. Check `git log` and
`git status` before acting; this section goes stale.

v0.8.0 phase 3 added UI cancellation in `serve.go` and `Backend.qml`. Cancel is
registered when a request is queued, so leaving a folder stops both running
and queued decoders.

v0.9.0 frame polish added `Sidebar.qml` and `RailHead.qml`. The toggle closes
the tree fully in Wide and Medium, Compact opens it as an overlay drawer, and
`backend/devices.go` supplies mounted disks and partitions.

The fast-scroll bug: any backend failure used to emit `failed` without a kind,
and the main window replaced the listing with the static mockup. Thumbnail
failures and queue overflow during fast scrolling triggered it. The failure
signal now carries a kind. Since the 2026-12-03 start-folder fix no failure
draws the mockup at all: a failed read leaves the listing empty and shows the
notice. Verified with 285 files in `/mnt/storage/Pictures/Wallpaper &
PFP/ReZero`: a simulated thumbnail failure kept all 285 files.

Start folder, 2026-12-03: issue #10, a machine without `~/Documents` started
on a failed listing that showed the static mockup rows as if they were real
files. `backend/userdirs.go` adds a `startPath` command (XDG
`XDG_DOCUMENTS_DIR`, then `~/Documents`, `~/Pictures`, `~/Downloads`, then
home, first existing directory wins) and `MainWindow.qml` asks for it at
startup instead of hardcoding a guess. No failure draws the mockup: a failed
read leaves the pane empty and shows "This folder cannot be opened" (or, since
2026-12-23, "There is no folder at that path") in the
pane and the status strip, and the next good listing clears the notice. A
`startPath` failure, for example an installed backend older than the command,
silently falls back to listing the default folder, so new QML never dies
against a stale binary; the menu launcher runs the binary built at install
time, which is why the README tells testers to re-run `./install.sh` after
updating. The `staticFiles` block stays only as the sentinel-path fixture the
backend test guards.

Session restore and home cold start, 2026-12-15: the app remembers the tabs
it had open. `MainWindow.qml` writes `~/.config/ryofiles/session.json`
(debounced 500 ms after changes, on window close and at destruction) holding
each tab's folder, history, index, search bar state, filters and selection,
the tab order and the active tab. `quickshell/lib/session.js` (pure JS with
Node tests) validates the file on read: 256 KB max, 64 tabs, 100 history
entries, 500 selected paths, only absolute paths, `~` forms and the `trash:`
sentinel, no NUL, text fields capped, filter values normalized against a
fixed allowlist, duplicate ids reassigned, and any structural failure yields
null so the app falls back to `startPath`. It also expands `~` against HOME
so history entries match the backend's resolved paths. A saved session is
only navigation hints: the backend validates every path again when it lists
or acts, and a restored search reruns rather than trusting saved results.
`startPath` now answers home always, so cold boot opens `~` instead of
Documents and the XDG user-dirs parsing from 2026-12-03 is gone;
`backend/userdirs.go` is a few lines again. `tests/session.sh` drives three
launches against one disposable home: cold boot lands on home, a built
session restores (order, active tab, history, rerun search, per-tab
selection), and the close-time save is what the third launch reads. Every
other QML test seeds a session pointing at its scratch Documents folder,
because the old tests assumed the app starts there.

Thumbnail lifetime: decoded paths now live in `Backend.thumbnails`, a map
that lasts until the folder changes, instead of in each tile.
`Backend.earlier` keeps what a folder last showed as a stand-in until each file
is checked again, and `Board` makes one screen and a bit of tiles. This stops scrolling from re-requesting
previews and stops tiles that flash past from losing their thumbnail.
Verified with a probe that a rendered path survives toggling grid view off
and on.

Thumbnail refresh, 2026-12-03: issue #9, an edited image kept its old
preview for the rest of the session. The QML map survived navigation, and
the backend cache name ignored the source mtime, so even a re-render served
the same URL and Qt's per-URL image cache kept the old pixels.
`thumbnailKey` now folds the source mtime nanoseconds into the entry name,
and `Backend.resetThumbnails()` drops the resolved QML entries on navigate,
goBack and goForward. Known limit: an edit noticed while staying in one
folder refreshes only after a navigation; live invalidation landed later with
the v0.34.0 live refresh watch.

File operations, 2026-12-03: four reported bugs fixed. Move falls back to
copy-then-remove on EXDEV, with an fd-pinned removal that never follows
symlinks, honest cancel semantics and `move` added to the cancelable
commands. Operation failures carry distinct pinned messages per cause
(write-denied, no-space, source-gone) instead of one "Operation failed".
The clipboard is pruned when a trash, permanent delete, rename or Empty
Trash succeeds, pasting into the Trash is refused, and cutting into the
folder the items already live in says so. The Trash view is a merged
`listTrash` over the home trash plus gated per-mount `.Trash-$uid` roots
(`backend/trash_roots.go`), addressed by the `trash:` sentinel path; the
`trashPath` command was removed with its only consumer. See the 2026-12-03
entries in `SECURITY.md`.

Auto-update, 2026-12-04, awaiting the maintainer's hand-test: the app
watches the origin's `main` once a minute and updates itself
transactionally. `updater/` is its own Go module and the only component
that talks to the network, so the backend keeps hard rule 1. An apply
gates (https-only remote, clean tree, fast-forward only, NixOS refused,
runtime lock), builds both binaries in a scratch worktree, swaps them
atomically with rollback copies, and only then fast-forwards; the shell
live-reloads the QML, and the detached apply reports through a 0600 state
file that whichever frontend instance survives reads and acknowledges.
`Updater.qml` polls once a minute; instead of applying silently the window
prompts "Update now / Later" (the temporary shape until the settings window
grows its updates section), Later snoozes only until the next launch, apply
waits for running operations, and every failure code maps to a notice that
names the cause (POLICIES.md P5). The commit-signature gate exists and
ships off. See the 2026-12-04 entry in `SECURITY.md`.

Thumbnail performance, 2026-12-01, uncommitted until hand-tested: small stills
(PNG, JPEG, GIF, BMP, static WebP) decode in process with Go's `image`
packages under fixed caps (64 MiB, 2 MP, JPEG 1 MP), while AVIF, video, PDF,
animated WebP and oversized stills stay in the sandbox with no fallback.
Thumbnails have their own visible-first queue (1024 jobs, 8 workers, 6 Go and
6 sandbox slots) and a bulk cancel. Cache hits stream the PNG metadata with
`O_NOFOLLOW`, and eviction uses an in-memory LRU and byte index instead of
scanning the directory. Measured cold at 128 px: 1456 wallpapers in 44 to 52 s,
1833 small pins in 18 to 21 s, first 60 wallpapers in 1.3 to 1.8 s, warm
protocol hits 0.06 ms. Dolphin's Qt decoder path is still faster per large
image; the persistent decoder worker remains the next step. See the 2026-12-01
entry in `SECURITY.md`.

Predictive prefetch, 2026-12-01, uncommitted until hand-tested: the listing
warms a view-driven window three screens ahead and one behind the viewport on
a 100 ms throttle, nearest rows first, and a visible request promotes a queued
prefetch job for the same path. Prefetch skips a file that is already ready or
pending. Scheduling hardening (stale generation, reserved slots, preemption,
busy retry) and larger in-process still caps stay deferred in `ROADMAP.md`.

Backend correctness pass, 2026-11-29: the seed audit set in `OPEN-BUGS.md` is
clear, with OB-001 through OB-020 and OB-021 through OB-025 recorded in
`FIXES.md`. Path checks pin directories and symlinks, protocol replies carry
safe messages, cancel and timeouts are honest, the launcher lock is per-user,
trusted binaries are pinned by absolute path and both sandbox tmpfs mounts are
capped. The Lithic XHR flag and the `ryoku-summon` PATH lookup remain as
documented residuals. Check `git log` for the commit chain; this section goes
stale.

Pentest, 2026-11-29: OB-026 (actions reached selected files a search filter
hid), OB-027 (the Open guard missed `.kdelnk` desktop entries; it now also
asks GIO for the content type) and OB-028 (decoder output was read through
symlinks) were fixed in their own changes with tests. OB-029, a partial tree
left by a failed copy, is open.
NixOS support, branch `nixos-flake`, uncommitted until hand-tested:
`flake.nix` and `nix/package.nix` build the app with every helper tool
pinned to a store path at link time (`backend/tools.go`). The decoder sandbox
binds only the decoders' store closure (`backend/sandbox_closure.go`). Seccomp
answers `get_mempolicy` with ENOSYS, which the Nix ffmpeg needs. `nix build`
runs the full suite, sandbox probes included. On NixOS run the tests with
`nix develop`, then `go test -ldflags "$RYOFILES_TEST_LDFLAGS" ./...`. A plain
`go test` there fails on the `/usr/bin` defaults. Only x86_64 is built. See
the dated SECURITY.md entry.

Open security work: a persistent decoder worker for speed, the two residuals
above, and a human security review before any upstream PR.
v0.8.0 phase 1 added `backend/orphan_test.go` to prove a cancelled decoder
leaves no children. Phase 2 added a cBPF syscall allowlist in
`backend/seccomp.go` plus two arch files, passed to bwrap with
`--add-seccomp-fd`, with a second filter that kills TIOCSTI and TIOCSCTTY.
Both phases pass all tests and are committed in `c787ea530`.

## Handoff to Rashin

Rashin can index this standalone repo as `ryofiles` and project memories under
the `projects` scope. The vault map is at
`/home/clem/.local/share/ryoku/vault/AGENTS.md`; durable notes live in
`memory/ryofiles-security.md` and `memory/ryofiles-project.md`, and the dated
work is in `journal/YYYY-MM-DD.md`. If the index is missing, run
`rashin index add /home/clem/Projects/ryofiles-app --name ryofiles`.

To resume: read the five files listed above, check `git status`, run
`cd backend && go test -count=1 ./...`, then pick the next item from the road
map or the open security list. Never infer that work was committed from this
file alone.
