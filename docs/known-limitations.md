# Ryofiles known limitations

This file lists what Ryofiles does not do yet and where a feature has a
deliberate limit. The 0.x pre-alpha series is for testing and review.
Development takes place on `unstable`. There is no stable build yet.

It is not the bug list (that is [`OPEN-BUGS.md`](../OPEN-BUGS.md)) and not the
plan (that is [`ROADMAP.md`](../ROADMAP.md) and [`BACKLOG.md`](../BACKLOG.md)).
Some items below are deliberately deferred until after beta; others are rough
edges planned for beta. If something here surprises you, causes trouble or
looks like data loss, report it. Findings are triaged into `BACKLOG.md` rather
than fixed ad hoc.

## Refreshing and outside changes

- Ryofiles watches the open folder for changes made by other apps through
  Linux inotify. New, renamed, deleted and edited items refresh the listing,
  selection details and preview automatically, and an open search re-runs when
  the searched folder changes. Subfolders are watched only while open, Trash
  is not watched, and changes that a filesystem does not report through
  inotify still need Refresh (F5 / Ctrl+R).
- An edited image in the open folder gets a fresh preview on the next change
  event. A file edited outside the watched folder, or in Trash, refreshes
  after you leave and return or press Refresh.
- Thumbnails and metadata are cached. A very large folder can be slow to
  revisit if its previews were pruned from the 512 MB cache.

## Navigation and search

- Search is in the bar at the foot, also with Ctrl+F, Ctrl+Shift+F or Search
  files in the three-dot menu. Here searches
  the open folder and its subfolders; Everywhere searches from the filesystem
  root and skips top-level virtual folders (/proc, /sys, /dev and /run), and
  the chosen scope is remembered. Search filters by name, type, size, modified
  date and text content. It returns at most 500 results and stops after
  200,000 visited entries, saying the results are incomplete; content search
  reads regular files up to 8 MiB and skips binary files and larger files,
  counting the large ones in the status line. Hidden files and folders follow
  the Ctrl+H toggle. Search is unavailable in Trash, and each tab keeps its
  own search; a restored tab brings back its query, filters and open bar and
  reruns the search.
- There is no split view. The three-dot menu has no Split View entry.
- Tabs are saved in `~/.config/ryofiles/session.json` and restored at launch:
  each tab's folder, back and forward history, search bar state and
  selection, plus the tab order and the active tab. Search results
  themselves are not saved — a restored search reruns — and a missing,
  unreadable or malformed session falls back to opening Home.
- There are no frequent folders,
  typing jumps to a name but does not search, and there is no drag reordering of pinned Places entries. Adding and
  removing pins works.
- Network shares such as SMB and NFS are not supported. Only local filesystems
  and mounted devices appear.

## Files, folders and Trash

- Copy and move conflicts offer Skip, Keep Both (with a chosen or automatic
  numbered name) and Replace, which moves the existing item to Trash first. Files
  up to 256 MB are read to say whether both are the same.
  Link conflicts still refuse with the existing-name message.
- Copy and move have no detailed progress dialog with pause and resume. The
  bar at the foot shows running work and can stop it.
- There is no bulk rename, duplicate, open-with chooser or
  session operation history.
- Undo and Redo live in memory for the current session and are lost when the
  app closes. They cover renames, same-filesystem moves, Trash and Restore,
  Create New, Copy, Link and permission edits. Permanent delete, Empty Trash
  and cross-filesystem moves are never undoable.
- Permissions editing covers only the basic Owner, Group and Others
  Read, Write and Execute bits. Ownership and special bits (setuid, setgid,
  sticky) are preserved but cannot be changed here. Symlinks, Trash entries,
  `/`, special files and mixed-mode selections stay read-only.
- Create New offers text, empty, Markdown and CSV files, folders, and blank
  Word and Excel documents. Word and Excel creation needs a filesystem that
  supports unnamed temporary files.
- The merged Trash view covers the home trash and the trash on every mounted
  filesystem. A trash on unmounted media appears once that media is mounted.
  Two items with the same name from different trashes show as separate rows.
- Restore puts an item back under its original name without overwriting. It
  refuses when the original folder is gone or the Trash record is missing or
  corrupt. Permanent delete and Empty Trash cannot be undone.
- Archives: a zip can be opened with its password, a locked 7z or rar cannot.
  Compress makes no locked archives. A Japanese name in an old zip is shown with
  the letters old Windows had, and the file keeps its name. The look inside lists 5000 entries.
  A file in there opens to read up to 256 MB; an archive inside an archive has to
  be extracted first.
- The shelf holds 500 items, one shelf for all windows. A folder on it takes
  what lies in it along. Files from another app cannot be dropped on it.
- Two folders: comparing reads names, sizes and times. Only a file the other side
  has under another name is read. It does not go into folders. The second one shows tiles or a list, follows
  the order of the first, and has no search and no Trash. Holding a file at its
  edge does not move it along yet.
- Git: no push, fetch, merge, deleting a branch or throwing changes away. Whole
  files are committed, not parts of one. A repository of another user is left
  alone. Files kept with git-lfs or another filter can show as changed when
  they are not, because the filter does not run for a look. What another program
  writes deeper in the repository shows when the window gets the keyboard, or
  with F5. The list holds
  2000 files, and a repository git needs more than 8 seconds for is not asked
  again.
- What fills a folder: other disks mounted in there are left out, and said so. It adds up everything before it shows a number. A file with
  several names counts once, and files that share their data on btrfs count each
  in full.
- Copies: only files of 1 MiB and more, and none in hidden folders or those that
  programs fill, such as `node_modules`.
- There are no tags, ratings or colour labels, no checksum tool, no manifest export
  and no image upscaling.
- Drops from other apps always ask for confirmation. There is no setting to
  skip that confirmation yet. Drags out of Ryofiles are copy-only.
- Copy, cut and paste between Ryofiles and other apps need Wayland
  data-control (`ext_data_control_v1` or `zwlr_data_control_v1`). When it is
  unavailable, the clipboard falls back to working inside Ryofiles only.

## Viewing, sorting and previews

- There are seven fixed view sizes. There are no finer zoom levels.
- List and Grid sort by name, A to Z or Z to A. Details can also sort by its
  columns. Natural numeric ordering is not implemented, so `item10` can sort
  before `item2`. There is no grouping.
- The Details Size column shows file sizes and immediate folder item counts,
  not recursive folder totals. Recursive totals appear in Properties, the
  selection footer and the preview pane.
- The preview pane shows only what the backend can verify. Unknown fields stay
  empty and are never guessed. Camera and capture date come from JPEG EXIF
  only. Image dimensions come from Go's in-process decoders for PNG, JPEG,
  GIF, BMP and static WebP, and from sandboxed `ffprobe` otherwise. Video and
  audio duration come from sandboxed `ffprobe`. The pane hides in compact
  windows.
- In-process still decoding is capped at 64 MiB and 2 megapixels (1 megapixel
  for JPEG). Larger files and other formats (AVIF, video, PDF, animated WebP)
  go through the sandboxed decoder. Each of those starts a sandbox process, so
  large-image previews are slower than Dolphin's. A persistent decoder worker
  is deferred.
- On NixOS, PDF previews use `pdftoppm` without a fontconfig configuration in
  the sandbox, so non-embedded PDF fonts may render incorrectly.

## Devices, desktop and updates

- Mount, unmount and eject use `udisksctl`. System partitions cannot be
  unmounted or ejected, eject refuses internal drives, and boot, swap,
  encrypted and kernel volume members are hidden. Unmounted partitions on the
  disk holding the running system are hidden.
- There is no default-handler integration through `mimeapps.list`, no
  Terminal Here action and no drag to the dock.
- The date in many new names is the day a file was changed, not the day a photo
  was taken. A pattern that takes very long to match holds the window up.
- Live folder icons need a per-user launcher, `jq` and the optional
  `./install.sh --adaptive-icon` systemd user watch. System packages use
  the static icon. An in-app upgrade alone leaves an older launcher unchanged.
- The updater follows the highest published numeric version, including
  GitHub pre-releases. There is no stable-only channel yet. It works only for a
  release tarball install under your own home or data directory. Source
  checkouts, NixOS and distro
  packages under `/usr` do not update themselves; the checkout, the flake and
  the package manager own those. A system copy, a tree owned by another
  account and a folder your account cannot write are refused rather than
  guessed at.
- The updater trusts GitHub releases through the repository's account. The
  published `.sha256` catches a damaged or partial download, not a
  compromised release, and signed releases are not available yet.
- Only Linux x86_64 is built. The seccomp allowlist does not compile for arm64
  yet, and the Nix flake builds only `x86_64-linux`.

## Security and privacy

- Ryofiles is pre-alpha and has not had an independent human security review.
  The review packet in
  [`docs/security-review-v0.15.0.md`](security-review-v0.15.0.md) remains
  open. Try it on a machine you can afford to reinstall, and keep backups of
  anything important.
- The Go backend contains no network code. The only network component is the
  release updater, which is active only in a tarball install; a source
  checkout, NixOS and a distro package refuse it. The Nix package still ships
  the helper so it can name the reason.
- There is no locked folder or app-level encryption and no protected vault.
  Files stay readable by any app running as your user. Both ideas are in the
  backlog only.
- Untrusted C decoders run in a bwrap sandbox behind a syscall allowlist.
  Small stills use Go's memory-safe decoders under fixed caps. There is no
  unsandboxed C decoder fallback.
- A few trusted-session helper lookups are not pinned: the launcher chain
  calls `ryoku` through `PATH` to raise an open window, and the icon index runs
  `ryoku-shell icons` through `PATH` from QML. The process-wide
  `QML_XHR_ALLOW_FILE_READ` flag is kept for Lithic startup and guarded
  against untrusted QML paths.
- Emptying a removable volume's trash when it contains a symlink has not been
  verified against GLib's behaviour. How `gio trash --empty` treats such a
  link is UNVERIFIED.
