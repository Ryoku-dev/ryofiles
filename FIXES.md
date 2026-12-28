# Ryofiles fix record

This file records recent bugs with a stable ID. Open bugs live in
`OPEN-BUGS.md`. Older fixes stay in git history; this record starts with the
recent fixes that still have visible code.

Commit IDs in this record refer to the original private Ryoku worktree. They
are not present in this standalone snapshot. Entries from OB-031 on cite
commit IDs of this standalone repository.

Each ID is used once in a one-line code comment at the line that carries the
fix. The full story stays here. Line numbers are deliberately not used because
lines move; file and function names stay useful.

## OB-036 - The Trash view missed items trashed from other disks

Source: user report, 2026-12-03.

Symptom: a folder moved to trash from `/mnt/storage` never appeared in the
app's Trash, although it was still on disk, and permanent delete could not
reach it.

Cause: `trashEntry` runs `gio trash`, which follows the freedesktop trash
spec and puts an item deleted from another mounted filesystem into that
filesystem's top-level `.Trash-$uid` directory, while the app's Trash view
only ever listed `~/.local/share/Trash/files`.

Fix: `backend/trash_roots.go` enumerates the home trash plus every mounted
filesystem's `.Trash-$uid/files` from `/proc/self/mountinfo` (injectable path
for tests, octal escapes undone). Each mount root passes the spec's gates
before it is listed or deleted from: a real directory, not a symlink, owned
by the running uid, mode 0700, with a `files` subdirectory. The new
`listTrash` command answers with the merged entries under the `trash:`
sentinel path, and entries carry real absolute paths, so stat, previews,
open and permanent delete work unchanged. `deleteTrashItem` confines each
item to the one enumerated root that holds it, through `os.Root` as before.
The `trashPath` command was removed with its last consumer.

Files: `backend/trash_roots.go`, `backend/trash_item.go`,
`backend/handler.go`, `backend/model.go`, `quickshell/lib/protocol.js`,
`quickshell/Singletons/Backend.qml`, `quickshell/MainWindow.qml`,
`quickshell/Sidebar.qml`.

Proof: `trash_roots_test.go` (merge, gate rejections, multi-root delete
confinement), a wire probe of the full gio trash, listTrash and
deleteTrashItem loop against the built binary, the full and race suites, the
node suite, and a user hand-test. Commit: `065ac2f` in this repository.

## OB-035 - The clipboard kept offering items that were gone

Source: user report, 2026-12-03.

Symptom: after trashing or renaming an item, Paste still offered it and then
failed on a path that no longer existed, which read like a broken paste.
Pasting into the Trash wrote entries with no trash record, and cutting and
pasting inside the same folder answered with a name-clash error.

Cause: the clipboard note stored plain paths for the whole session and was
only cleared after a successful cut-and-paste. Nothing pruned it when an
operation removed or moved its items, and `paste()` had no guard for the
Trash or for a same-folder cut.

Fix: `Clipboard.prune` is a pure helper that drops consumed paths, wired to
run after a successful trash, permanent delete or rename, and Empty Trash
clears the note. `paste()` refuses the Trash with a plain sentence, from the
menu and from Ctrl+V alike, and a cut whose items already live in the target
folder says so through the new `Files.dirname` helper instead of reaching
the backend's exists-check.

Files: `quickshell/lib/clipboard.js`, `quickshell/lib/files.js`,
`quickshell/MainWindow.qml`, and the two lib test files.

Proof: node tests for `prune` (including an array-like QML-side list) and
`dirname`, the full node suite, and a user hand-test. Commit: `2bcb9c3` in
this repository.

## OB-034 - Cut and paste across filesystems always failed

Source: user report, 2026-12-03.

Symptom: moving any item between `/home` and `/mnt/storage` failed with
"Operation failed", every time, while moves inside one disk worked.

Cause: `moveEntry` was a single `renameat2`, and rename across mounted
filesystems fails with EXDEV (man 2 rename). `renameError` flattened EXDEV
into the generic operation failure.

Fix: on EXDEV the move falls back to copy-then-remove, reusing the guarded
copy walk under the already-open destination root with the OB-029
partial-tree cleanup. The source is removed by `removeTreeAt`, bottom-up
through pinned directory descriptors and `unlinkat`, never following
symlinks, so a link inside the moved tree is removed as a link and its
target survives. Cancel during the copy leaves the source intact; once the
copy has fully landed the removal always proceeds, because stopping there
would silently leave a duplicate, and a removal that fails reports "Copied,
but the original could not be removed". `move` joined `cancelableCommand`,
so cancel tells the truth about a running move.

Files: `backend/operations.go`, `backend/serve.go`, `backend/handler.go`,
`backend/errors.go`, `backend/movedev_test.go` and the tests whose
`moveEntry` call gained the context parameter.

Proof: `movedev_test.go` with an injectable rename seam forcing EXDEV (tree
with nested dirs, files and a symlink whose target must survive), a real
cross-device test between the temp filesystem and `/dev/shm`, cancel and
locked-parent cases, the red demo of both cross-device tests against the
un-fallbacked code, a wire probe moving a file from `/tmp` to `/dev/shm`
through JSON, the full and race suites, and a user hand-test.
Commit: `1a28c08` in this repository.

## OB-033 - Every operation failure said "Operation failed"

Source: user report, 2026-12-03.

Symptom: copying into `/` and copying into a writable folder looked like
the same feature working randomly, because a write-protected destination,
a vanished source and a cross-device move all reported one vague message.

Cause: `copyEntry` and `renameError` collapsed every unrecognized errno
into `errOperation` with `msgOperation`, and a vanished source was masked
by the outside-source guard, whose `EvalSymlinks` failure reads as
"destination inside source".

Fix: `classifyOpError` maps EACCES/EPERM to "You do not have permission to
write there", ENOSPC/EDQUOT to "Not enough space on the destination" and
ENOENT to "That item no longer exists", all pinned and path-free per
OB-009; anything unrecognized stays generic. `checkSourceExists` runs
before the guards in copy and move so a vanished source says so. gio-backed
calls keep the generic message, with a comment recording that gio offers no
reliable errno.

Files: `backend/errors.go`, `backend/operations.go`,
`backend/errors_test.go`, `backend/operrors_test.go`,
`backend/ob009_test.go`.

Proof: the four message tests demonstrated red with the old generic strings
before the fix, the `classifyOpError` table test, `TestErrorMessageContract`
pins, the full and race suites, and a user hand-test. Commit: `e580920` in
this repository.

## OB-032 - An edited image kept its old thumbnail for the session

Source: GitHub issue #9 (neur0map), 2026-12-03.

Symptom: after changing an image, leaving the folder and returning still
showed the old thumbnail; only an app restart refreshed it.

Cause: two caches never learned the file had changed. The QML session map
`Backend.thumbnails` survived navigation, so the backend was never asked
again, and the cache entry name was the plain URI hash, so even a re-render
wrote to the same path and Qt's per-URL image cache kept serving the old
pixels. The backend's own hit validation (URI, mtime seconds, size,
`X-Ryofiles::MTimeNano`) was correct but never ran.

Fix: `thumbnailKey` folds the source mtime nanoseconds into the entry name,
so an edited file is served under a new path and orphans age out under the
existing LRU and byte caps. `Backend.resetThumbnails()` drops the resolved
QML entries on navigate, goBack and goForward; returning re-asks the
backend, which answers unchanged files from a metadata-only cache hit with
no decode. Known limit, recorded in the changelog and AGENTS.md: an edit
noticed while staying in the folder refreshes only after a navigation,
until the inotify roadmap item lands.

Files: `backend/thumbnails.go`, `backend/thumbnails_test.go`,
`quickshell/Singletons/Backend.qml`, `quickshell/MainWindow.qml`.

Proof: `TestEditedSourceGetsNewCacheEntry` (edit means a new entry path,
unchanged means the same one) demonstrated red against a key with the mtime
neutered, the updated key-stability test, the full and race suites, the
sandbox isolation test, the node suite, and a user hand-test.
Commit: `c655a5a` in this repository.

## OB-031 - A missing Documents folder showed the mockup as real files

Source: GitHub issue #10 (neur0map), 2026-12-03.

Symptom: on a machine without `~/Documents` the app started on a failed
listing that showed six sample rows as if they were real files, with only a
thin error at the bottom. Later, a menu-launched app whose installed binary
predated the fix showed a stuck "unknown command" notice and an empty pane.

Cause: the start folder was hardcoded, no XDG user-dirs lookup existed, and
`onFailed` deliberately rendered `staticFiles` when the first directory
read failed before any real listing. The frontend also hard-depended on the
new `startPath` command once added, and nothing ever cleared `window.notice`.

Fix: the backend answers a `startPath` command (XDG `XDG_DOCUMENTS_DIR`
parsed without a shell, then `~/Documents`, `~/Pictures`, `~/Downloads`,
then home; the first existing directory wins) and `MainWindow.qml` asks for
it at startup. No failure renders the mockup anymore: a failed read leaves
the pane empty with "This folder cannot be opened" shown in the pane and
the status strip, a good listing clears the notice, and a `startPath`
failure falls back silently to the default folder so new QML never dies
against a stale binary. The `staticFiles` block stays only as the
sentinel-path fixture its test guards.

Files: `backend/userdirs.go`, `backend/handler.go`, `backend/model.go`,
`backend/errors.go`, `backend/list.go`, `quickshell/MainWindow.qml`,
`quickshell/Singletons/Backend.qml`, `quickshell/lib/protocol.js` and their
tests, plus `README.md` for the rebuild-after-update note.

Proof: `userdirs_test.go` (XDG precedence, `$HOME` literal, fallback order,
malformed lines, file-named-Documents), six protocol scenarios against the
built binary including an old-binary `unknown_command` probe, the full and
race suites, the node suite. The user hand-tested the follow-on behavior.
Commit: `0553a1e` in this repository.

## OB-030 - Clicking empty space kept the path field focused

Source: maintainer report, 2026-11-30.

Symptom: click the path bar or press Ctrl+L, then click an empty part of the
file pane. The field kept focus with its caret or selection still active. The
sidebar search field had the same trouble, and once it had been typed into,
its text stopped following the app's search state.

Cause: the file pane had `focus: true`, but blank pane clicks had no handler
that moved focus, and the only explicit clear ran after Enter submitted a path.
Typing in the search field also broke its binding to the shared search text.

Fix: a press outside a text field ends the edit and gives the file pane
active focus, so the caret does not stay in the toolbar or the sidebar. The
check covers the path field and the search field of both sidebar copies.
Leaving the search field also restores its binding to the shared search text,
and leaving the path field restores its binding to the current path, so an
abandoned edit cannot leave a half-typed path behind or stop following
navigation.

Files: `quickshell/MainWindow.qml`, `quickshell/RailHead.qml`,
`quickshell/Sidebar.qml`.

Proof: QML lint, the node test suite, and a hand check: focus the path field,
click blank pane space, confirm the caret is gone and the path is current.
Focus the sidebar search, type a filter, click blank pane space, confirm the
caret is gone and the filter still applies; navigate, and the field clears.
Commit: `git log --grep OB-030`.

## OB-029 - A failed copy left a partial tree behind

Source: 2026-11-29 pentest.

Symptom: copying a folder with a read-only subfolder failed with "Operation
failed" and left the half-finished copy at the destination, including a
read-only directory with none of its files.

Cause: `copyPathAt` created each directory with the source's permissions before
copying its children, so a read-only destination directory could not receive
its own files. A failed copy also never removed what it had already written.

Fix: directories are created owner-writable while the tree is copied and get
their source permissions once the whole copy has landed. `copyPathAt` reports
whether it created the top-level entry, and `copyEntry` removes that entry on
any failure, so a refused, cancelled or failed copy leaves no partial tree. The
destination name is checked free before the copy starts, so cleanup only
touches what this copy created.

Files: `backend/operations.go`, `backend/ob029_test.go`, `backend/ob004_test.go`.

Proof: `go test -count=1 ./...` and `go test -race -count=1 ./...`.
`TestCopyFillsReadOnlyFolder` copies a folder whose `ro` child is mode 0500,
checks the file inside it and the final mode. `TestFailedCopyRemovesPartialTree`
copies a tree with a FIFO and checks that the destination entry is gone.
Commit: `git log --grep OB-029`.

## OB-028 - Decoder output was read through symlinks

Source: 2026-11-29 pentest of the `nixos-flake` branch.

Symptom: `renderThumbnail` read `out/thumb.png` with `os.Stat` and
`os.ReadFile`, which follow symlinks. The decoder can write that directory,
so a compromised decoder that planted `thumb.png -> ~/private.png` would have
the unsandboxed backend read a file the sandbox never exposed and cache it as
the hostile file's preview.

Cause: decoder output was treated as trusted once the decoder had exited.

Fix: `readRendered` opens the file with `O_NOFOLLOW|O_NONBLOCK`, checks with
fstat on that handle that it is a regular file of sane size, and reads at most
the cache cap. The proof of concept was blocked before this fix only because
the seccomp allowlist kills `symlinkat` (seen with strace); this makes the read
safe on its own.

Files: `backend/rendered.go`, `backend/thumbnails.go`.
Proof: `backend/rendered_test.go` plants a symlink, a FIFO, a directory, an
empty file and an oversized file; each is refused without blocking. The real
image and PDF renders still pass through the sandbox.
Commit: `git log --grep OB-028`.
## OB-027 - The Open guard missed .kdelnk desktop entries

Source: 2026-11-29 pentest of the `nixos-flake` branch.

Symptom: `evil.kdelnk` with a `[KDE Desktop Entry]` header passed the Open
guard. `gio info` on the host classifies it as `application/x-desktop`, the
type the guard exists to refuse. On the tested system the default handler for
that type is a text editor, so nothing ran; with a handler that runs desktop
entries it would.

Cause: the guard knew one extension (`.desktop`) and one header
(`[Desktop Entry]`). shared-mime-info also globs `*.kdelnk` and matches
`[KDE Desktop Entry]` and `[Desktop Action` headers.

Fix: the static checks now cover both extensions and all three headers, and
as a final check the backend asks GIO for the resolved file's content type,
with a fixed argv and `--`, under the same deadline as the open. Anything GIO
calls `application/x-desktop` is refused, and a query that fails refuses the
open instead of guessing.

Files: `backend/desktopentry.go`, `backend/operations.go`.
Proof: `backend/desktopentry_test.go`. `TestGioClassifiesKdelnk` runs the real
gio against the MIME database on both an Arch-style `/usr/bin` layout and the
Nix build. The other tests stub the query from `TestMain`.
Commit: `git log --grep OB-027`.
## OB-026 - A search filter could hide part of a destructive action

Source: 2026-11-29 pentest of the `nixos-flake` branch.

Symptom: select files, then type a search that hides some of them, then
press Delete. Every selected path was acted on, including the hidden ones.
In Trash that is a permanent delete; the dialog showed only a count, so
"Permanently delete 12 items?" could cover ten files the user could not see.

Cause: changing the search text never touched `selectedPaths`, and
`operationPaths` returned the whole selection.

Fix: `Selection.visibleOnly` keeps only selected paths that are on screen.
`operationPaths`, which every action reads, uses it, and a change to the shown
rows prunes the selection so counts and dialogs match what is visible.

Files: `quickshell/lib/selection.js`, `quickshell/MainWindow.qml`.
Proof: `node quickshell/lib/selection.test.mjs` pins that hidden paths are
dropped, order is kept, and inherited object keys never count as visible.
Commit: `git log --grep OB-026`.

## OB-020 - Sleep syscalls were absent from the seccomp allowlist

Source: `OPEN-BUGS.md` OB-020, FINAL-REPORT #21.

Symptom: a decoder or library path that pauses would hit
`SECCOMP_RET_KILL_PROCESS` and fail the thumbnail.

Cause: `commonSeccompSyscalls()` had no `nanosleep` or `clock_nanosleep`, though
both constants exist in the pinned `x/sys v0.27.0`.

Fix: add both syscalls to the common allowlist. This is a narrow widening for
ordinary pauses. Network syscalls and the TIOCSTI/TIOCSCTTY ioctls stay blocked
under the existing tests. Baseline ffmpeg and pdftoppm made no sleep calls, so
this was robustness rather than a visible failure.

Files: `backend/seccomp.go`, `backend/ob020_test.go`.
Proof: `TestSeccompAllowsSleep` checks both numbers are allowed and network
syscalls still killed. `TestSandboxAllowsSleep` runs `/usr/bin/sleep 0.01`
through the real sandbox; against the old filter it exited 159. `go test
-count=1 ./...` passes.
Commit: `5cf4e5b3c`.

## OB-019 - Sandbox /tmp was not covered by the size cap

Source: `OPEN-BUGS.md` OB-019, FINAL-REPORT #20.

Symptom: inside the decoder sandbox, `/dev/shm` reported 64 MiB while `/tmp`
reported the host tmpfs, about 7.7 GiB.

Cause: bwrap's `--size` modifier is consumed by one `--tmpfs` and then cleared.
Only the first mount got the cap. `RLIMIT_AS` bounds address space, not tmpfs
page-cache charging, and `RLIMIT_FSIZE` is per file.

Fix: repeat `--size 67108864` before both `--tmpfs /dev/shm` and
`--tmpfs /tmp`. This is containment in depth; it is gated on a prior decoder
compromise and the same-user boundary, and no decoder was shown to write there.

File: `backend/sandbox.go`, `backend/ob019_test.go`.
Proof: `TestSandboxTmpfsCaps` runs `df` through the exact sandbox a decoder
uses and checks both mounts are at most 64 MiB. Against the old argv it fails
with `/tmp` at 8114768 KiB. `go test -count=1 ./...` passes.
Commit: `1cd676824`.

## OB-018 - Bare binary names resolved unsandboxed

Source: `OPEN-BUGS.md` OB-018, FINAL-REPORT #12.

Symptom: trash, open, Empty Trash and the launcher chain resolved binaries
through `PATH` in the unsandboxed parent, while the decoders and `lsblk` were
pinned by absolute path.

Cause: `gioRunner` called bare `gio`; the desktop file and `run.sh` used bare
`flock` and `qs`. No exploit was demonstrated and no primary source showed a
writable non-dot `PATH` directory on this host.

Fix: `gioBin` pins `/usr/bin/gio` and the named `runGio` uses it, matching
`lsblkBin` and the decoder pins. The lock helper pins `/usr/bin/flock`, and the
desktop file and run script pin `/usr/bin/qs`, both with test-only overrides.
Residual: `ryoku-summon` remains a user-level `PATH` lookup. Its install path
is not stable enough for a portable desktop file, and its own `ryoku` lookup
belongs to shared desktop code outside this app.

Files: `backend/trash.go`, `ryoku-ryofiles-lock`, `ryofiles.desktop`, `run.sh`.
Proof: `TestRunGioIgnoresPlantedPath` plants a fake `gio` earlier in `PATH` and
shows the pinned one wins; the old runner used the planted one. Launcher files
are checked for absolute paths. `go test -count=1 ./...` passes.
Commit: `9d55e2e49`.

## OB-017 - Open returned before activation finished

Source: `OPEN-BUGS.md` OB-017, FINAL-REPORT #11.

Symptom: opening a file reported success before GIO had activated it, so a
failed or hung activation was invisible to the user.

Cause: `openEntry` used `Start()`, detached `Wait()` in a goroutine and
returned nil. There was no deadline and stderr went to `/dev/null`.

Fix: open now reuses the shared `gioContext` and `gioRunner` from trash, so it
waits under a 15 second deadline with fixed argv. Cancellation and timeouts
map to `cancelled`; failures stay generic, with no raw system text on the wire.
The handler passes its context and open is listed as cancelable.

Files: `backend/operations.go`, `backend/handler.go`, `backend/serve.go`.
Proof: a fake GIO runner shows open waits for the reply and covers failure,
cancel and timeout. Against the old code, a fake `gio` that sleeps four
seconds still saw a reply after 200 microseconds. `go test -count=1 ./...`
passes.
Commit: `eca2a8003`.

## OB-016 - `run.sh` was stale

Source: `OPEN-BUGS.md` OB-016, FINAL-REPORT #40.

Symptom: the private run script carried a note that the backend was not ready,
never built the backend, and pointed `qs -p` at the symlink's directory when
invoked through a symlink.

Cause: the script predates the backend and derived its directory from `$0`
without resolving links.

Fix: resolve the script with `readlink -f`, build the backend from the real
checkout before launching, and replace the stale note. This matches the
supported private run path in `README.md`. Developer workflow only, no
user-visible change and no security impact.

File: `run.sh`.
Proof: `TestRunScriptResolvesSymlinkAndBuildsBackend` invokes the script through
a symlink with fake `go` and `qs` on `PATH` and checks both paths and arguments.
`TestRunScriptHasNoStaleBackendNote` checks the old note is gone. Both fail
against the old script. `go test -count=1 ./...` passes.
Commit: `02db2a9fb`.

## OB-015 - XHR file-read capability was process-wide

Source: `OPEN-BUGS.md` OB-015, FINAL-REPORT #31.

Symptom: `shell.qml` enabled `QML_XHR_ALLOW_FILE_READ` for the whole process,
so any JavaScript in the app could read local files.

Cause: shared Lithic reads its palette, environment and config through
`file://` XHR during startup. Qt disables that by default, so the app had to
enable it.

Constraint: Lithic is shared and off limits here. Removing the flag was tested
with a minimal Lithic probe: the palette fell back to `ground: #000000`, source
`signature`, with "local file is disabled" warnings. Ryofiles has no XHR call
site, no web view and no user-supplied HTML, so the audit makes no exfiltration
claim.

Resolution: document that the capability exists only for Lithic startup, and
guard the QML tree so an XHR call site, web view, runtime QML creation, Loader
or a second capability pragma fails a test. Nothing user-visible changes, so
the changelog is untouched.

Files: `quickshell/shell.qml`, `quickshell/lib/trusted-qml.test.mjs`.
Proof: `node trusted-qml.test.mjs` passes here and fails against the old
`shell.qml`, which has no OB-015 documentation.
Commit: `f83ec0ab3`.

## OB-014 - Singleton lock was predictable and followed symlinks

Source: `OPEN-BUGS.md` OB-014, FINAL-REPORT #30.

Symptom: the launcher used `flock -n -o /tmp/ryofiles.lock`, a predictable path
in a world-writable directory that follows a pre-created symlink.

Cause: `flock(1)` has no `O_NOFOLLOW` and creates the file if absent. A local
user could occupy the path to stop the app starting, or redirect the lock to a
different inode. No privilege boundary was crossed and the precondition is
same-user.

Fix: a small executable helper builds the lock path from
`${XDG_RUNTIME_DIR:-/run/user/$(id -u)}`, refuses a runtime directory it does
not own, and refuses a symlink or non-regular lock path before `flock` can
follow it. The desktop file calls the helper. This removes the cross-user
exposure; a same-user attacker is already inside the trusted session. No code
execution claim is made.

Files: `ryoku-ryofiles-lock`, `ryofiles.desktop`.
Proof: `TestLockHelperUsesRuntimeDir`, `TestLockHelperRefusesSymlink`,
`TestLockHelperRefusesNonRegularPath` and `TestDesktopUsesLockHelper` fail
against the old launcher and pass now. `go test -count=1 ./...` passes.
Commit: `2bae2ab2e`.

## OB-013 - Failed cache entries were not pruned

Source: `OPEN-BUGS.md` OB-013, FINAL-REPORT #22.

Symptom: a burst of distinct failing thumbnails grew the failure cache
without bound because pruning ran only on a successful render.

Cause: `pruneThumbnails` was called on the success tail of `renderThumbnail`.
Failure paths wrote markers but never pruned them, and expired markers were
removed only when the same key was queried again.

Fix: `writeFailRecord` counts written markers and prunes the failure directory
once every 64 writes. This keeps the existing 1024-file bound without adding
an O(n) scan to every failed request under a held worker.

File: `backend/thumbnails.go`, `writeFailRecord`.
Proof: `TestFailureRecordsStayBounded` writes more than the bound and checks
the directory stays near it. The old code leaves 1089 entries. `go test
-count=1 ./...` passes.
Commit: `084417892`.

## OB-011 - Cancel acknowledged work it could not stop

Source: `OPEN-BUGS.md` OB-011, FINAL-REPORT #13.

Symptom: every cancel request replied with success even when the target work
kept running.

Cause: `serve.go` fired the context cancel and replied `ok` for any active id,
but most handlers never read the context. QML then retired the pending id while
work continued.

Fix: cancel now replies with `stopped`, and only commands whose work checks the
context claim success. Copy was made cancellable with context checks between
entries and during file copies. QML validates the cancel reply and ignores it
without raising a notice.

Files: `backend/serve.go`, `backend/operations.go`, `backend/handler.go`,
`backend/model.go`, `quickshell/lib/protocol.js`,
`quickshell/Singletons/Backend.qml`.
Proof: serve tests check stopped true for a cancelable command, false for a
non-cancelable command and false for an unknown id. `copyWithContext` stops on
cancel. `go test -count=1 ./...` passes.
Commit: `80dd97cee`.

## OB-010 - Trash could block a worker without a time limit

Source: `OPEN-BUGS.md` OB-010, FINAL-REPORT #10.

Symptom: a slow `gio trash` call could hold one of the four backend workers
indefinitely.

Cause: `trashEntry` used an unbounded `CombinedOutput` call and the handler
did not pass the request context.

Fix: the handler passes its context, and a shared `gioContext` gives both
trash and empty-trash a 15 second deadline. `gioRunner` uses
`exec.CommandContext` with fixed argv arrays. Cancellation and timeouts map to
`cancelled`; other failures stay generic, with no raw system text.

File: `backend/trash.go`, `backend/operations.go`, `backend/handler.go`.
Proof: fake GIO tests cover success, plain failure, cancellation and timeout,
and show the deadline is present. `go test -count=1 ./...` passes.
Commit: `d66744f36`.

## OB-009 - Raw backend error text reached the interface

Source: `OPEN-BUGS.md` OB-009, FINAL-REPORT #9.

Symptom: a failed stat, list or thumbnail request could put filesystem paths
and OS error text into notices and process logs.

Cause: six backend sites copied `err.Error()` into API error messages, and
`errorResponse` sent those messages verbatim to QML.

Fix: every wire message now comes from stable strings in `errors.go`, with a
new safe cache-write message. Machine-readable codes are unchanged, and
internal wrapped errors in the sandbox stay internal because callers no longer
send them on the wire.

File: `backend/errors.go`, `list.go`, `stat.go` and `thumbnails.go`.
Proof: `TestErrorResponseDoesNotCarryRawPath` reproduces the old leak and
passes with safe messages. `TestFailedReadsReturnSafeMessages` checks list and
stat separately. `go test -count=1 ./...` passes.
Commit: `11192dc9e`.

## OB-008 - Open guard did not use its resolved path

Source: `OPEN-BUGS.md` OB-008, FINAL-REPORT #8.

Symptom: the desktop-entry guard checked the name but discarded the resolved
path, and a desktop payload renamed to a harmless extension passed.

Cause: `unsafeToOpen` returned only a boolean. `EvalSymlinks` was computed but
never used by `openEntry`, and the guard checked the extension instead of the
file content.

Fix: `unsafeToOpen` now returns the resolved path GIO should open and refuses
a desktop entry by extension or by content marker. `openEntry` uses that path.
No code-execution claim is made; this closes the check/use gap and the renamed
payload gap while keeping the existing refusal message.

File: `backend/operations.go`, `unsafeToOpen` and `openEntry`.
Proof: `TestUnsafeToOpenCatchesRenamedDesktopPayload` fails against the old
guard. Tests also cover a symlink to a desktop entry, a harmless symlink's
resolved path and plain text. `go test -count=1 ./...` passes.
Commit: `8f21d5fc4`.

## OB-007 - Lookup errors treated as a free name

Source: `OPEN-BUGS.md` OB-007, FINAL-REPORT #7.

Symptom: a destination name could be treated as unused when the lookup failed
for a reason other than not-found, such as an overlong name or a loop.

Cause: `destinationFor` accepted any `Lstat` error as proof that the name was
free, then failed later with a generic operation error.

Fix: only `os.IsNotExist` means the name is free. Any other lookup error closes
the root and returns `bad_target` with a safe message, without raw system text.

File: `backend/operations.go`, `destinationFor`.
Proof: `TestDestinationForPreservesLookupErrors` uses an overlong name and
fails against the old code. `TestDestinationForStillAcceptsMissingName` keeps
the normal free-name path. `go test -count=1 ./...` passes.
Commit: `8f21d5fc4`.

## OB-005 - Copied symlinks could point anywhere

Taken back on 2026-12-28, see SECURITY.md: folders with such links could not be copied at all.

Source: `OPEN-BUGS.md` OB-005, FINAL-REPORT #5.

Symptom: copying a folder could plant a link in the destination pointing
outside that destination.

Cause: `root.Symlink` writes the target verbatim. The old copy accepted
absolute targets and relative targets that climbed above the destination root.

Fix: check the link target before writing it. Absolute links and links that
climb above the destination root are refused with `bad_target`; safe relative
links are copied as links. `copyEntry` now preserves a typed API error from the
walk instead of flattening it into a generic operation failure.

File: `backend/operations.go`, `safeLinkTarget`.
Proof: `TestCopyRefusesLinksThatEscapeDestination` fails against the old copy
and passes now for absolute and escaping relative targets. Existing tests still
copy a safe relative link. `go test -count=1 ./...` passes.
Commit: `426c52c22`.

## OB-004 - Recursive copy read source paths by string

Source: `OPEN-BUGS.md` OB-004, FINAL-REPORT #4.

Symptom: a folder swapped during a copy could make later reads come from a
different place than the source that was checked.

Cause: `copyPath` rebuilt source paths and reopened them with `os.Lstat`,
`os.ReadDir` and `os.OpenFile`. Intermediate symlinks were resolved again at
each call, and `O_NOFOLLOW` protected only the final component.

Fix: walk with pinned directory file descriptors. `Fstatat` and `Readlinkat`
classify entries without following them; nested directories and files are
opened with `openat2` and `RESOLVE_NO_SYMLINKS` relative to the pinned fd. All
destination writes still go through `os.Root`.

File: `backend/operations.go`, `copyPathAt`.
Proof: `TestCopyWalksPinnedDirectories` copies a nested tree and a symlink
without following the link. `TestCopyUsesPinnedDirectoryFd` renames the source
directory after opening its fd and still copies from the pinned directory,
which a reopened path string cannot do. `go test -count=1 ./...` passes.
Commit: `e9086f191`.

## OB-003 - Move validated one path but renamed another

Source: `OPEN-BUGS.md` OB-003, FINAL-REPORT #3.

Symptom: a move or rename could validate one path and then rename through
`AT_FDCWD` absolute paths, which are resolved again at call time.

Cause: `renameNoReplace` used process-relative absolute paths. A parent
component changed between validation and the syscall could make the rename
operate on a different folder.

Fix: pin the source and destination directories with `openat2` and
`RESOLVE_NO_SYMLINKS`, then rename with `renameat2` between those directory
fds. `renameEntry` and `moveEntry` share the dirfd helper. `RENAME_NOREPLACE`
still makes overwrite refusal atomic.

File: `backend/operations.go`, `openDirNoSymlinks` and `renameNoReplaceAt`.
Proof: `TestRenameThroughSymlinkedParentUsesRealFolder` fails against the old
AT_FDCWD path and passes with dirfds. Normal rename, move and existing-target
tests pass. `go test -count=1 ./...` passes.
Commit: `ccf9cc667`.

## OB-002 - Destination check missed symlinked parent folders

Source: `OPEN-BUGS.md` OB-002, FINAL-REPORT #2.

Symptom: a copy destination could open a different folder from the one the
check looked at when a parent component was a symlink.

Cause: `destinationFor` checked the final component with `Lstat`, then opened
the target by its original path. `OpenRoot` follows symlinks in ancestor
directories, so the opened root was not guaranteed by the check.

Fix: reject a symlink as the final component as before, then resolve the
target with `EvalSymlinks` and open the root on the resolved path. The returned
destination is the real folder, not the alias.

File: `backend/operations.go`, `destinationFor`.
Proof: `TestDestinationForOpensResolvedFolder` checks an alias to a real
subfolder and fails with the old check. `TestDestinationForStillRefusesSymlinkDestination`
keeps the final-symlink refusal. `go test -count=1 ./...` passes.
Commit: `cfbfc74bf`.

## OB-006 - Symlinked target ancestor caused deep self-copy

Source: `OPEN-BUGS.md` OB-006, FINAL-REPORT #6.

Symptom: copying a folder into a path that reached it again through a symlinked
ancestor recursed for hundreds of levels before failing with a generic error.

Cause: the overlap check compared the path string the UI sent. A symlink in an
earlier component resolved to a directory inside the source, but the lexical
comparison did not see the alias.

Fix: resolve source and target before the overlap check, keep the lexical
containment test on the resolved paths, and compare file identity so an alias
cannot pass. Both copy and move use the same helper. Writes still go through
`os.Root`.

File: `backend/operations.go`, `targetInsideSource`.
Proof: `TestSymlinkedAncestorCannotCopyIntoSource` builds the exact alias
layout, passes after the fix, and fails with the old check in place. `go test
-count=1 ./...` passes.
Commit: `36231b8bd`.

## OB-025 - No per-item permanent delete in Trash

Source: user request while working on the Trash context menu.

Symptom: a file inside Trash could only be moved to Trash again, or the whole
Trash could be emptied. There was no way to permanently delete one selected
item from the right-click menu.

Cause: the backend only had `emptyTrash`. The menu used the same trash action
for every folder, so an item already in Trash had no useful destructive action.

Fix: add a `deleteTrashItem` backend command confined to the Trash root with
`os.Root`, so a path outside Trash or through a symlinked parent is refused.
Rows inside Trash now show Delete permanently and ask for confirmation before
deleting one item or a group. The backend also reports the Trash directory, so
the path is not derived independently in QML.

Files: `backend/trash_item.go`, `backend/model.go`, `backend/handler.go`,
`quickshell/FileContextMenu.qml`, `quickshell/MainWindow.qml`,
`quickshell/Singletons/Backend.qml`, `quickshell/lib/protocol.js`.
Proof: Go tests remove a file and a folder from a temp Trash, refuse an outside
path, refuse a symlink to an outside directory, and check the reported Trash
path. Protocol tests cover the new reply. A harness checked the Trash row menu
and the confirmation text.
Commit: `e02f3f7c4`.

## RF-001 - Copy and move did not refresh the folder

Symptom: after copy or move, the file list stayed stale until the user went to
another folder and back.

Cause: `parseLine` rejected successful replies whose `result` was a string.
Copy and move reply with a destination path string, so the reply was dropped
before dispatch and the operation callback never ran.

Fix: validate only the reply envelope in `parseLine` and preserve any result
value. Typed reply kinds still have their own validators.

File: `quickshell/lib/protocol.js`, `parseLine`.
Commit: `8bb63d7f5`.
Proof: `node quickshell/lib/protocol.test.mjs` covers a string result; the live
trace showed the operation reply dispatched and the folder refreshed.

## RF-002 - Move to Trash sent no request

Symptom: confirming Move to Trash did nothing.

Cause: a cleanup removed the `name` variable, but the trash success text still
used it. The resulting `ReferenceError` stopped `submitOperation` before it
sent anything to the backend.

Fix: derive the display name inside the trash branch from the selected path.

File: `quickshell/MainWindow.qml`, `operationResult`.
Commit: `126077823`.
Proof: the live trace before the fix showed `ReferenceError: name is not
defined`. After the fix it showed an operation reply and the file in Trash.

## RF-003 - Confirmation dialogs hid their warning text

Symptom: destructive confirmations showed only a title and buttons, with no
explanation of what would be deleted.

Cause: the label was visible only when `needsText` was true. Confirmations do
not need a text field, so their warning label was always hidden.

Fix: show the label whenever the label text is non-empty.

File: `quickshell/OperationDialog.qml`, the message Label.
Commit: `126077823`.
Proof: the live trace showed the dialog label was set while `needsText` was
false. After the fix the warning text is part of the confirmation.

## RF-004 - Bulk copy and trash hit the request limit

Symptom: moving or copying more than 1,000 items showed "too many requests",
moved only some files, and often showed the error only after changing folder.

Cause: multi-select sent one backend request per file. The backend queue holds
256 requests, so most were refused. The status line also showed the selection
count before the notice, hiding the error until the selection cleared.

Fix: send bulk operations four at a time through `operations.js`, show the
first error immediately, and let error notices override the selection count in
red ink.

Files: `quickshell/MainWindow.qml`, `runOperations` and `statusText`;
`quickshell/lib/operations.js`, `runBatched`.
Commit: `1808c761d`.
Proof: 1,000 trash requests before the fix produced 740 busy replies and 259
successes. The same case through the bounded helper finished with all
operations okay and zero errors. `operations.test.mjs` pins the limit.

## OB-001 - Cancelled thumbnail request wedged a cache key

Source: `OPEN-BUGS.md` OB-001, FINAL-REPORT #1.

Symptom: after a cancelled thumbnail request, that image could never be
rendered again and repeated requests could stall the queue.

Cause: the single-flight entry was registered before the cancelled-context
check, but deleted and closed only on the normal path. An already-cancelled
leader returned early and left the waiter channel unclosed.

Fix: register cleanup in a defer immediately after registration, and store the
cancellation error on the flight before returning.

File: `backend/thumbnails.go`, `thumbnailForContext`.
Proof: `TestCancelledLeaderDoesNotWedgeThumbnailKey` fails before the fix and
passes after it. The audit observer test now reports `second call returned
code=Could not read that file` instead of blocking. `go test -count=1 ./...`,
`go vet ./...` and `go test -race -count=1 ./...` pass.
Proof note: the first wiring used the UI action name `trashDelete` while the
backend command was `deleteTrashItem`, which returned unknown_command. The menu
now sends the backend command name directly.
Commit: `ff12481d0`.

## OB-024 - Trash blank space offered Move to Trash

Source: user observation while right-clicking empty space in the Trash folder.

Symptom: the context menu used one fixed list for every click. Blank space
showed Move to Trash and other actions that could never work there. Multiple
selection still showed Open and Rename, which cannot act on a group. Unusable
rows were greyed out instead of hidden.

Cause: the menu did not know whether the click was on an item, on blank space,
or on a group. `itemEnabled()` dimmed rows instead of removing them.

Fix: build the rows from the click context. Empty space shows Paste only when
the clipboard has files, plus Empty Trash in Trash. One file keeps the full
menu, with Paste hidden when there is nothing to paste. A group keeps Copy,
Cut, Move to Trash and Properties. No unusable rows remain, so `itemEnabled()`
is gone and every visible row is clickable.

File: `quickshell/FileContextMenu.qml`, `buildItems` and the row delegate.
Proof: a harness checked all four menus and clicked a row. Empty space in a
normal folder showed no rows with an empty clipboard. With clipboard content
it showed Paste. Trash added Empty Trash. A file kept Open through Move to
Trash, and a group kept only the four actions that work on a group. Clicking
Copy still emitted the copy action.
Commit: `e02f3f7c4`.

## OB-023 - Selected row vanished when its group was folded

Source: user observation while collapsing the Places group with Documents open.

Symptom: folding a group left the travelling highlight stuck at the selected
row's old position. It only jumped to the right place after another tree was
folded or expanded.

Cause: two problems. Child visibility was bound only to the group's expanded
state, so the selected row was hidden. The mark was recalculated with
`Qt.callLater`, which ran before QML applied the visibility change and
recalculated row positions, so it read the old coordinates. A later tree change
triggered a fresh sync and corrected the mark by accident.

Fix: keep a child visible when it is selected, even if its group is folded, and
resync the mark on a 1 ms timer so the layout settles first. Selecting a row
elsewhere makes the old child unselected, so it hides with the rest of the
group.

Files: `quickshell/Sidebar.qml`, the place child `TreeRow` delegate and the
`markSync` timer.
Proof: a harness measured the Documents row at y=68 before folding and y=36
after folding. With `Qt.callLater` the mark stayed at 68 until another tree
changed. With the timer it read 36 immediately and followed the row. Changing
the selected path to `/mnt` hid the Documents row and moved the mark with the
new visible row.
Commit: `ffc456c96`.

## OB-022 - Work row hover blinked during progress updates

Source: user observation while hovering a running copy job.

Symptom: keeping the pointer still over a running row made its hover wash blink.

Cause: every progress reply replaced the task array and every task object. The
`Repeater` model was that array, so all row delegates were destroyed and rebuilt
on each update. Rebuilding reset `containsMouse` and the hover wash snapped off
and on again.

Fix: give the `Repeater` an integer count model and read the current task from
`root.listRows[index]`. The model count only changes when a row is added or
removed, so progress updates update bindings in place and the hover state
survives.

File: `quickshell/OperationProgress.qml`, the work row `Repeater`.
Proof: a harness advanced one task eight times in 300 ms intervals. Before the
fix it logged two delegates created and destroyed on every update. After the fix
it logged only the initial two creations and no destructions.
Commit: `d21db2db6`.

## OB-021 - Expanded work list could not scroll

Source: local observation while testing v0.11.0 with many queued jobs.

Symptom: expanding the sidebar work panel showed every job at once. The panel
pushed the navigation tree down and there was no way to reach the jobs below
the first few rows. The mouse wheel also did nothing on the tree.

Cause: the expanded model was rendered by a plain `Column` inside a `Repeater`,
with no `Flickable`, so every row took layout height. The sidebar tree had a
`ScrollRail` but no `WheelScroll`, and this stack does not answer the wheel on
a bare `Flickable`.

Fix: cap the work list viewport at six rows and put all jobs into a `Flickable`
so the rest are reachable by scrolling. Add `WheelScroll` to both the work list
and the navigation tree. Show a `+N` count for jobs past the viewport, in jasper
when any of them failed.

Files: `quickshell/OperationProgress.qml`, `quickshell/Sidebar.qml`,
`quickshell/lib/progress.js`.
Proof: `node quickshell/lib/progress.test.mjs` pins that expanded keeps all
nine jobs, the viewport limit is six, and the hidden set is the last three.
Commit: `d21db2db6`.

## OB-012 - Decoder seccomp allowlist was recorded as missing

Source: `OPEN-BUGS.md` OB-012, FINAL-REPORT #21.

Symptom: the open-bug record said no syscall allowlist existed for thumbnail
decoders.

Cause: the record was seeded from an old still-open list and was not checked
against the later security commits.

Fix: the allowlist already exists in `backend/seccomp.go` with architecture
lists and is passed to bwrap on three fds. This record closes the stale open
entry. The narrower sleep-syscall gap became OB-020 and is now fixed.

File: `backend/seccomp.go`, `backend/seccomp_amd64.go`,
`backend/seccomp_arm64.go`, `backend/sandbox.go`.
Proof: `backend/seccomp_test.go` passes, and the isolation probe observes
`NET_BLOCKED:159` for a network attempt.
Commit: `c787ea530`, hardened in `27dcedf39`.
