# Ryofiles security contract

This file is the working security record for Ryofiles. It is written for the
maintainer and for a future reviewer. Every change made in the name of security
is logged at the bottom with the exact command or test that verified it.

The reason this file exists: a file manager reads and writes every file on the
machine. A flaw here is not a cosmetic bug. A decoder bug reached through a
crafted image or PDF can become code execution, and a mistake in an operation
can destroy data. The one thing the desktop must never do is break here.

## Reporting a vulnerability

Use the latest published `0.x` pre-alpha for testing. Fixes land on
`unstable`. The frozen `main` branch holds a historical pre-alpha.

Report problems privately to the maintainer. Include what you saw, what you
expected, the version and
the exact steps or command that showed it. Confirmed problems are fixed before
the app is proposed upstream. There is no published response time yet.

## Security design in plain language

The app has four gates. Each one has one job:

1. The Go backend is the only validator. QML holds user intent, such as which
   paths were picked, but never decides whether a path is safe.
2. Paths never become shell text. Commands use fixed argument arrays, with
   `--` before user data where the tool supports it.
3. Thumbnail decoders run as hostile code: bwrap sandbox, no network, cleared
   environment, read-only system view, one input file, one output directory,
   seccomp filters, resource caps and a hard timeout.
4. The thumbnail cache is private. It lives under `~/.cache`, uses 0700
   directories and 0600 files, and checks type, ownership and permissions.

Known gaps live in `OPEN-BUGS.md`. Fixed problems with their proof live in
`FIXES.md`. The dated change log below keeps the history.

## Threat model

What we defend against:

- A hostile file downloaded from the internet or received from someone else.
  Its bytes are untrusted input to ffmpeg, pdftoppm and Qt's image decoders.
- A hostile filename or path. Names and paths cross from QML into the Go
  backend and must never turn into shell text or escape a directory.
- Cache as an attack surface. Symlinks, wrong permissions, stale entries and
  half-written files can leak data or make us decode the same hostile file
  again and again.
- Crashes and hangs. A broken decoder must not take down the shell or freeze
  the UI.
- Data loss. An operation must not silently overwrite, must not follow a
  symlink into the wrong tree, and must be undoable where the platform allows.
- Privacy leaks. No telemetry, no network calls, no file contents in logs.

What we assume:

- The user's own session is trusted. We do not defend against a malicious
  process already running as the user, nor against root.
- The Linux kernel and the installed decoders are not malicious, only buggy.
- bwrap is present on a packaged Ryoku system. If it is absent, thumbnails are
  disabled rather than decoded unsafely.

## Hard rules

1. No network code in the backend. Ever.
2. Never build a shell command from a path or name. Arguments go as an argv
   array, with `--` before user data where the tool supports it.
3. Every path from QML is expanded and cleaned in one place before any disk
   access. Names are validated before use.
4. Untrusted C decoders never run in the backend process. Image, video and PDF
   decoders that parse hostile bytes in C run in a sandbox with no network, a
   read-only view of the system, one input file, one output directory, a
   cleared environment, a memory cap, a CPU cap, a file-size cap and a
   wall-clock timeout. The one exception is a still image that fits the fixed
   caps (64 MiB, 2 MP, 1 MP for JPEG), decoded in process with Go's
   memory-safe `image` packages. AVIF, video, PDF, animated WebP and oversized
   stills still use the sandbox.
5. If the sandbox cannot start, return an error and show the generic icon. Do
   not retry unsandboxed.
6. Cache files live under `~/.cache`, never beside user files. Directories are
   0700, files 0600. Writes are temporary-file plus atomic rename in the same
   directory. Cache entries are checked for type, ownership and permissions.
7. Failures are cached per application so a broken file is not decoded on
   every visit.
8. Destructive operations go through trash by default. Refuse overwrite by
   default. Confirm in the UI. Report errors honestly.
9. Bound all concurrency. A folder with 1000 files must not start 1000
   decoders.
10. Every security change lands with a test. Protocol, paths and names also
    get fuzz tests.
11. Nothing ships before the maintainer has used it by hand and approved.

## Research: how the mature managers do it

### Thumbnails are treated as running hostile code

GNOME's glycin (used by Loupe and GTK4) spawns one sandboxed process per image
with `bwrap` or `flatpak-spawn --sandbox`. It uses `--unshare-all`,
`--die-with-parent`, a read-only `/usr`, no network, a cleared environment, a
seccomp syscall allowlist, `setrlimit(RLIMIT_AS)` for memory, and closes all
fds above 2. File bytes arrive over a Unix socket and pixels come back in a
sealed memfd. Decoders are in Rust for memory safety, and a decoder crash does
not kill the app.
Sources: https://github.com/GNOME/glycin/blob/main/README.md ,
https://blogs.gnome.org/sophieh/2023/08/30/viewing-images-in-gnome-loupe-and-glycin/ ,
https://blogs.gnome.org/sophieh/2025/06/13/making-gnomes-gdkpixbuf-image-loading-safer/ ,
https://glycin-823c56.pages.gitlab.gnome.org/rust/src/glycin/sandbox.rs.html

GNOME's desktop thumbnailer scripts have three sandbox types, none, bwrap and
Flatpak. The bwrap form read-only-binds `/usr`, exposes one input file and an
output directory, and has no network.
Source: https://github.com/GNOME/gnome-desktop/blob/master/libgnome-desktop/gnome-desktop-thumbnail-script.c

KDE's KIO only sandboxed its `.thumbnailer` scripts in October 2026, in MR
!2495. Before that a thumbnailer "could read every file of the user and use the
network". The fix read-only-binds `/usr` and the libraries, exposes the input
file plus an empty output folder, and removes network access. They note glycin
sandboxes itself so seccomp can be used broadly, that the `thumbnail://` plugin
is a separate problem, and that the performance cost is "pretty negligible".
They also admit that without bwrap or namespaces, the thumbnailer still runs
unsandboxed.
Source: https://invent.kde.org/frameworks/kio/-/merge_requests/2495/commits

XFCE had the same discussion in Tumbler bug 14626, which calls out ghostscript
and other parser CVEs and asks for seccomp, AppArmor, SELinux or bubblewrap.
Source: https://bugzilla.xfce.org/show_bug.cgi?id=14626

The parser risk is not theoretical. Talos disclosed multiple RCE bugs in
gdk-pixbuf, and a 2023 WebP issue allowed remote code execution. Recent
entries include CVE-2026-18090 (crafted icns, heap out-of-bounds read) and
CVE-2026-81893 (JPEG ICC parser invalid write). libtiff's thumbnail tool has
CVE-2026-52491.
Sources: https://blog.talosintelligence.com/vuln-spotlight-multiple-gdk/ ,
https://www.ox.security/ox-radar/cve/CVE-2026-18090/ ,
https://access.redhat.com/security/cve/cve-2026-81893 ,
https://www.sentinelone.com/vulnerability-database/cve-2026-52491/

### The cache itself is a security boundary

The freedesktop Thumbnail Managing Standard puts thumbnails in
`$XDG_CACHE_HOME/thumbnails/{normal,large,x-large,xx-large,fail}`, requires
0700 directories and 0600 files, names each PNG by the MD5 of the canonical
`file://` URI, stores `Thumb::URI` and `Thumb::MTime` in PNG text chunks so a
stale thumbnail is regenerated, writes via a temporary file in the same
directory followed by rename, and keeps per-application failure markers under
`fail/`. It also says not to consult or write the cache when the original is
not readable, otherwise the cache becomes a way to see files you cannot open.
Source: https://specifications.freedesktop.org/thumbnail/latest/

KDE's KIO workers are separate processes per connection, so a broken backend
does not kill Dolphin. Nautilus routes all I/O through GFile and runs it
asynchronously with cancellables, trash-or-delete as one flag, undo records
and a suspend inhibit. Privileged work goes through a small polkit/pkexec
helper, never the whole app as root. GIO's own docs tell helpers to clear the
environment, especially `PATH`, `GIO_EXTRA_MODULES` and the DBus addresses.
Sources: https://api.kde.org/legacy/4.14-api/kdelibs-apidocs/kioslave/html/index.html ,
https://github.com/GNOME/nautilus/blob/main/src/nautilus-file-operations.c ,
https://docs.gtk.org/gio/overview.html ,
https://blogs.gnome.org/alexl/2007/11/23/file-operations-in-nautilus-gio-and-adventures-in-the-land-of-policykit/

## Research: the mistakes we are avoiding

A second research pass looked specifically at CVEs and design mistakes in the
mature managers. These are the findings that shaped the rules above.

### Sandbox escapes and missing filters

- CVE-2019-11460 (gnome-desktop) and CVE-2019-11461 (Nautilus): a compromised
  thumbnailer escaped bubblewrap by using the TIOCSTI ioctl to push characters
  into the controlling terminal's input buffer. The 64-bit seccomp filter did
  not block the ioctl. Lesson: a sandbox is only as good as its filter, and a
  decoder must not have a controlling terminal. Our command uses bwrap's
  `--new-session`.
  Sources: https://security-tracker.debian.org/tracker/CVE-2019-11460 ,
  https://nvd.nist.gov/vuln/detail/CVE-2019-11461
- bwrap itself needs unprivileged user namespaces. On hardened kernels
  thumbnail generation fails completely; glycin prints "running without
  sandbox" and both glycin and KIO fall back to running the decoder
  unsandboxed. We do the opposite and fail closed. Nested proot environments
  also break bwrap.
  Sources: https://wiki.archlinux.org/title/GNOME/Files ,
  https://invent.kde.org/frameworks/kio/-/merge_requests/2495
- Glycin's SVG loader deliberately mounts the source file's directory into the
  sandbox so external references resolve. That is an explicit exception to
  "only one input file". We do not preview SVG at all.

### Thumbnailers reaching the network

- CVE-2018-19120: KDE's HTML thumbnailer made outbound TCP connections to
  addresses found in thumbnailed HTML, leaking the user's IP. The same bug
  class returned in KDE advisory 2024-04-23 for a Qt5 webarchive thumbnailer,
  four years later. Lesson: no network access for decoders, as a rule, not a
  per-format patch.
  Sources: https://security-tracker.debian.org/tracker/CVE-2018-19120 ,
  https://kde.org/info/security/advisory-20240423-1.txt
- CVE-2023-43641: a crafted `.cue` file in Downloads was auto-scanned by GNOME
  tracker-miners, which called libcue and gave one-click code execution. The
  danger is the automatic scanning pipeline, not just the file manager.
  Source: https://github.blog/security/vulnerability-research/coordinated-disclosure-1-click-rce-on-gnome-cve-2023-43641
- An April 2026 lcms2 overflow crashed evince-thumbnailer, poppler tools and
  D-Bus activated tumblerd with a 992-byte PDF. Lesson: crashes and hangs are
  normal thumbnailer outcomes, not rare exceptions.
  Source: https://www.openwall.com/lists/oss-security/2026/04/17/16

### Parser CVEs keep arriving

gdk-pixbuf has had CVE-2022-48622 (ANI heap overflow), CVE-2021-20240 and
CVE-2021-46829 (GIF), CVE-2025-7345 (JPEG ICC), CVE-2026-5201 (JPEG colour
components) and CVE-2026-81893 (JPEG ICC error recovery). GNOME is moving to
glycin with Rust loaders because of this. We cannot change ffmpeg or poppler,
so we isolate them and bound what they can see.
Sources: https://nvd.nist.gov/vuln/detail/CVE-2022-48622 ,
https://access.redhat.com/security/cve/cve-2025-7345 ,
https://ubuntu.com/security/notices/USN-8156-1

### Hangs are a real bug class

KDE bug 504067 had `thumbnail.so` stuck at 100 percent CPU; KF 6.24 added a
timeout in February 2026. Bug 522742 still shows hangs and worker crashes on
video and SVG folders. KF 6.28 added prompt cancellation for recursive
deletion and directory listing, and KF 6.30 moved all cache reads and writes
into one place and made cache reads bounded and asynchronous. Our timeout and
two-decoder limit follow the same shape.
Sources: https://bugs.kde.org/show_bug.cgi?id=504067 ,
https://bugs.kde.org/show_bug.cgi?id=522742 ,
https://kde.org/announcements/frameworks/6/6.30.0

### File operations, trash and trust

- CVE-2026-111802: Nautilus could recursively delete the target of a symlink
  in a removable volume's `.Trash-uid/files` when the user emptied that trash.
  It shipped since 2.21. Lesson: never trust paths on removable media, and
  show what a destructive action will affect.
  Source: https://bugzilla.redhat.com/show_bug.cgi?id=CVE-2026-111802
- CVE-2017-14604: a `.desktop` file named to look like a PDF ran its Exec line
  when opened. CVE-2026-41525: Dolphin's `ShowFolders` D-Bus call could
  activate an executable file under the wrong setting. Lesson: never
  auto-execute a desktop entry. We refuse to open `.desktop` files at all.
  Sources: https://nvd.nist.gov/vuln/detail/CVE-2017-14604 ,
  https://kde.org/info/security/advisory-20260427-2.txt
- CVE-2024-57966 (Ark) extracted archive paths starting with `/` outside the
  target directory. CVE-2026-88924 (gvfsd-admin) followed a symlink during a
  privileged `chown`. A 2025 kio-admin study raced a `stat()` with a
  `dlopen()` to run a malicious plugin in a privileged helper. The common
  cause is resolving a path, then using the path again. We check names at the
  boundary and use `O_NOFOLLOW` and `O_EXCL` at the point of use.
  Sources: https://kde.org/info/security/advisory-20250207-1.txt ,
  https://access.redhat.com/security/cve/cve-2026-88924 ,
  https://harpi.cc/blog/cves/kde-kio-admin/
- CVE-2021-32563 (Thunar) executed a file passed on the command line based on
  its type. Tumbler 4.16.1 fixed a GStreamer thumbnailer bug by checking the
  real MIME type first. We allowlist extensions in the backend and check the
  `%PDF-` header before running pdftoppm.
  Sources: https://gitlab.xfce.org/xfce/thunar/-/tags/thunar-4.16.7 ,
  https://mail.xfce.org/pipermail/xfce-announce/2022-August/001133.html
- The "Unsafe at Any Copy" paper documents how `cp` follows a symlink at the
  target and overwrites the link's destination. We never overwrite an existing
  destination and copy symlinks as symlinks.
  Source: https://arxiv.org/html/2211.16735v1

## Our layers

1. QML sends a small JSON request. No filesystem work happens in a delegate.
2. The Go backend validates and expands the request in one place.
3. Thumbnails are decoded in one of two bounded pools: small stills in process
   with Go's `image` packages, and C decoders in a bwrap sandbox with a cleared
   environment and hard resource limits. Both have six slots, a separate
   visible-first queue and an 8 second deadline.
4. Results go into a private 0700/0600 cache with metadata checks and failure
   markers.
5. Operations refuse overwrite, use argv arrays, and prefer trash.
6. Tests cover the protocol, paths, names, cache and sandbox command.

We keep our cache under `~/.cache/ryofiles/thumbnails` rather than the shared
desktop directory. That keeps our entries separate from files other apps
write, so we never display a PNG we did not generate and never prune someone
else's cache. We still use the spec's filename, metadata and permissions so
the format stays familiar and auditable.

## Change log

### 2026-12-28, a copied shortcut keeps what it says

OB-005 refused to copy a shortcut that leads out of the copied folder. A Python venv, a Wine
folder and most of `~/.config` hold such ones, so none of them could be copied or moved to
another disk. Now it is laid as it reads, as `cp -a` does, and never followed: the copy writes
only through descriptors opened with `RESOLVE_NO_SYMLINKS`. A shortcut from a plain place into a
hidden folder still takes no files (`leadsIntoHidden`), so a planted one brings nothing into
autostart. Pipes and sockets are made anew, devices are refused. Proof: `ob005_test.go`,
`hardening_test.go`.

### 2026-12-28, a restore makes the folder that went away

`restoreTrashItem` builds the recorded folders that are missing, one under the
other below the deepest one still there, at 0755 less umask, through pinned
descriptors with no link on the way, and takes back what it made when the restore
then fails, empty folders only. Nothing is made where the deepest folder left is
not ours to write, where the record shows the trash stands on another disk than
the folder under it, or where the recorded path lies below a folder /etc/fstab
names and the kernel does not report that mount, so a drive that is out keeps its
place empty until it is plugged in again and the old message stays. A home trash
kept on another disk than the file cannot regain a folder by this rule, which is
the safe direction. A name that is taken is never written over;
with `conflict` set to `keep-both` the file gets a free name beside it.
`backend/trash_restore.go`, proof `trash_restore_test.go`.

### 2026-12-28, deleting a folder that may not be written

A delete for good opens a folder of the Trash item that answers `EACCES`. Go's
module cache and other tools leave folders the owner may not write, so the thing
inside stayed in the Trash forever and emptying stopped there too.
`backend/remove.go` gives the owner rwx through the folder's own descriptor, and
for one that cannot even be opened through an `O_PATH` descriptor read at
`/proc/self/fd`, as `permissions.go` does. Only a delete for good asks, only for a
folder below the item, never the Trash root or anything above it, and never
through a link. A move leaves every original's rights as they are, because the
copy is what has to hold first. `emptyTrash` still runs `gio trash --empty`; when
that fails without being cancelled it takes what is left, item by item, so one
holdout does not stop the rest. It takes only what lay there when the person
pressed: each item is known by its name and the date of its record, and anything
thrown away meanwhile stays. Proof: `remove_test.go`,
`trash_test.go`.

### 2026-12-28, a copy keeps the user attributes

`backend/notes.go` carries the `user.` attributes of files and folders through the open
descriptors, and no other namespace; access lists stay with `rights.go`. A browser's record of
where a download came from (`user.xdg.origin.url`, `user.xdg.referrer.url`) now travels with the
copy too, as with `cp --preserve=xattr`. A move answers `notesLost` when the new drive could not
keep something else. Proof: `notes_test.go`.

### 2026-12-28, one remover for moved originals and the Trash

`backend/remove.go` takes away the originals of a move and deletes a Trash item, with several
workers where the disk allows. Folders are opened below their parent's descriptor without
following links, and each one is closed once, after the last thing below it, so no worker can
hold a number that names another folder by then. A move still checks every copy first, then
each original's stamp and its copy once more right before it goes. A delete from the Trash now
also refuses a link on the way that stays inside the Trash. Emptying the Trash
stayed `gio trash --empty` alone until the entry above.

Proof: `remove_test.go`, which holds a worker inside a folder, changes things under the walk
and kills a move 60 times.

### 2026-12-28, a copy never opens wider than its original

With an access list on a file, the group bits of its mode are the list's mask and not
what the group may do: after `setfacl -m u:root:rw,g::---` the file shows `rw` there.
A copy took those bits and lost the list, so its group could read what the original
denies it.

`backend/rights.go` reads the mode and both lists through the open source and gives them
to the open copy once its bytes lie there. Files are made with 0600 and folders with 0700,
so while a copy is written only its owner can open it, also below a folder with a default
list, whose names then have the mask 0. A copy gets its list shut first and open second,
because btrfs changes the bits a moment before the list. Where a drive refuses the list, group and others
get at most what every named person and group had. FAT, exFAT and NTFS keep no rights
at all, a copy there shows the bits of the drive as before. A list that is there but cannot be read
leaves the copy to its owner. This holds for copy, keep both, replace, duplicate, a move to
another drive, the Trash across drives, reflinks, files with holes and FAT drives. A
picture, film, sound or PDF made smaller is a copy in this sense too.

As with `cp -a`: a list that a copy inherits from the folder it is put into stays, and the
people it names get at most the group bits of the original; setuid, setgid and sticky are
dropped; the copy belongs to whoever copies, and to that person's group.

Proof: `rights_copy_test.go` goes each of these ways and is red on the code before;
`rights_test.go` compares 1,000 random lists and people before and after the narrowing.

### 2026-12-28, a search in contents reads only what it needs

The searched folder is held open and every folder in it is opened below that with
`openat2`, `RESOLVE_BENEATH` and `RESOLVE_NO_SYMLINKS`. A folder on the way that is
swapped for a link meanwhile leads nowhere, for words as before with `os.Root`, and now
for names too. Files open through their folder's descriptor with `O_NOFOLLOW`, and
nothing that is not a regular file is read, as before. A look through a text counts
what it compares, so no needle holds a worker. The size cap, the zero-byte
probe and the `contentSkipped` counts are unchanged; a buffer over a megabyte is
limited to four at a time, so all workers together stay under sixty megabytes. The
shared lists of a folder's files hold its descriptor by their count and the last
one closes it. Proof: `go test -count=1 ./backend`, with `TestSearchAnswersAsBefore`,
`TestSearchStaysInsideWhenAFolderBecomesALink`, `TestTextSearchIsNotHeldByANearlyFullNeedle`,
`TestTextReaderCrossesItsBuffers` and the `FuzzTextSearch` seeds, and `-race` on Search and Walk.

### 2026-12-28, a drive is known by more than its /dev name

`mountDevice`, `unmountDevice` and `ejectDevice` went by the `/dev` name alone. The
kernel gives that name to the next stick, so a request made about one drive could
unmount or switch off another.

- `Device` carries `id`: the filesystem UUID and the serial of the drive, from the
  `lsblk` reading that is made anyway. It is empty when neither is known.
- The three commands take that id as `deviceId`. They compare it in the same reading
  the action is decided on and answer `device_not_found` when it is another one.
- An eject looks again after each unmount, which can take seconds, and before the
  drive is switched off.
- What stays open: `udisksctl` itself goes by the `/dev` name, so a drive swapped in
  the moment between the last look and that call is not noticed. A drive with neither
  a UUID nor a serial, and a window that sends no `deviceId`, are treated as before.

Proof: `go test -run 'Device' ./backend` (`TestDeviceIDHoldsFilesystemAndDrive`,
`TestDeviceActionsRefuseAnotherDrive`, `TestEjectDeviceStopsWhenTheDriveIsSwapped`) and
`tests/device-mount.sh`, where another stick comes while the question is open.

### 2026-12-28, a copy writes what the file really holds

`copytree.go` copies a folder through held descriptors on both sides, several files at
once: a shared stack of folder nodes, each keeping its own source and destination
descriptor, opened below its parent with `openat2(RESOLVE_NO_SYMLINKS)` on the source
and `Mkdirat` then `RESOLVE_BENEATH|RESOLVE_NO_SYMLINKS` on the destination below the
`os.Root` in the chosen folder, so a swapped link or a name reaching out is never
followed. A node is opened only while a worker holds it and closed by its last user, and
a slow-close drive finishes files on a bounded few helpers, so a folder of thousands
cannot exhaust descriptors. The size read by `fstat` is a hint, never the stop: the copy
runs until a read says the end, so a file with no size or one that grew arrives whole.
A reflink goes first, so a hollow image stays one clone; where it cannot clone, every
data region is laid one at a time, not only the first, so no file is written hollow
where it holds words. A move compares each copy's length to the copy on the disk and
keeps every original when one is short, as it keeps one that changed. Workers ask the
pause and cancel gate before every entry and piece; the first error ends the job, and
the half tree is removed only after every writer has stopped.

Proof: `go test -run 'Copy|Move|Tree|Hole|Seat' ./backend` (new `TestHolesKeepEveryRegion`,
`TestCopyTreeFoldersUnderLowFdCap`, `TestCopyTreeFatFilesUnderLowFdCap`,
`TestMoveKeepsAnOriginalWhoseCopyIsShort`), each red before its fix.

### 2026-12-28, the find walk reads folders at once

`searchFiles` walks through `walkFolders` (`walk.go`): up to sixteen folders at a time,
and one at a time on each disk that turns or that nobody can tell (a network share, a
drive behind FUSE), wherever it lies below the start (`spindles.oneReader`), each worker parsing `getdents` records from its own buffer with every length checked
before use, and `DT_UNKNOWN` falling back to `fstatat` with `AT_SYMLINK_NOFOLLOW`.
Folders still open by path from an `O_NOFOLLOW` descriptor, links are still neither
followed nor gone into, and a target is asked for only once the link stands in the
answer. The answer is the same names in the same order, kept in a heap of five hundred.
The cap of 200,000 looked-at names left Find, which hid the rest of a home with a
million files; `files_look` keeps its own copy. A new unsolicited event `found`
(`found.go`, id 0, `request` the search's id) tells the list so far as it is kept, never
after the answer. Tests: `walk_test.go`, `found_test.go`, `TestSearchAnswersAsBefore`.

### 2026-12-27, a tile read says that it only decorates

The review of the slow-disk change found that the backend guessed which work
decorates a tile from the command's name. `readText` is also how the preview pane
and the reading drawer ask for the words of a file the owner opened, so that read
was queued behind tiles, and the bulk cancel of tile reading stopped it: the pane
could stay empty. A request now says so itself.

- `peekFolder`, `shapes`, `readText` and `overview` take one optional field, `tile`
  (true or absent). `protocol.go` refuses any other value, and `protocol.js` mirrors
  it for the frontend. Nothing else about the request changes: no new path, no new
  reach, no argument that reaches a program. A request from an older frontend keeps
  the behaviour before it, since those four commands only ever decorated tiles.
- The lane, the bulk `cancel` of kind `decor` and the one head of a slow device all
  go by that same answer, not by the command's name. A read the owner waits for is
  never in that lane, so it is never dropped by it.
- Work stopped for a read the owner waits for is not an answer. `peekFolder` and
  `firstLines` keep it as nothing known, so the tile asks again once the disk is
  free, and a picture header batch a press stopped is asked again as a whole. A
  failure of another kind is still kept as a plain tile, so a folder that cannot be
  read is not woken on every frame.
- A press does not take the head and then wait for it. It counts itself in, asks
  what holds the head to stop at its next movement, and reads. It never waits for
  a token, so it cannot be held back by another read, and no token can be made
  twice.
- Two decorating reads at most go to such a device at once (it was one). One
  doubled the time of 66 previews on a disk that is only called slow.
- A preview reads nothing of its file before it has a token, its first bytes
  included; the answer from the cache needs none. A preview that was stopped for a
  read the owner waits for is asked again by the window, 20 times at most, and is
  not shown as a file without a preview.
- The count of a folder being listed or a `gitStatus` walk no longer stops the next
  folder on a slow disk: those reads answer at once and let their own steps be
  stopped, since only whole reads are worth waiting for.
- A device number is believed until the mount table changes. The table is read at
  most every two seconds, and a drive that is gone cannot leave its one-head answer
  for the drive that takes its number.
- `peekFolder` is cancelable now, so a cancel of it says it was stopped instead of
  "not stopped".

- `stat` takes the same `tile` field, for the sizes and dates a folder's order or
  columns need. Such a batch waits in the decoration lane, is dropped when the
  folder is left and stops between two files. A `stat` for something the reader
  pressed has no field and is as before.

Verified: `go test -race ./...` in `backend/` (`decor_ask_test.go`: a read that says
it decorates is the only kind the lane and the bulk cancel take, a stopped tile read
is asked again, `peekFolder` answers a cancel, and a device number is forgotten when
the table changes; `spindle_test.go`: two holders at most, and a press does not wait for the
head), and `tests/tile-drop.sh`, which opens a folder on the made disk of one head,
presses through it, and fails a build where a tile that stayed on screen keeps no
picture, or where the words the owner opened wait behind tile reading (1732 to 2287
ms before, 544 ms after, one movement of that disk being 150 ms).

### 2026-12-27, a slow disk cannot hold the folder the owner pressed

The backend keeps its own count of what each device can read at once. A drive
that says it has one head (`/sys/dev/block/MAJ:MIN/queue/rotational`, and for a
partition the parent's) is served by one reader, so a listing is not slowed by
eight thumbnails pulling the same head. A device whose number is not a block
device, and a disk that says it is not slow, keep the behaviour before.

- Only work that decorates tiles waits behind that: the folder peeks, picture
  headers, first lines, media rows, folder counts and the overview. A folder read,
  a `stat` and an operation are never queued behind decoration, and decoration runs
  on its own bounded pool, so a full decoration queue cannot hold a folder read.
- Leaving a folder drops what was asked for its tiles. Queued work is answered
  `cancelled` and its bytes are never sent; running work stops at its next step.
  A tile still on screen asks again. No dropped reply reaches the window's maps,
  so an old folder cannot paint over the new one.
- `peekFolder` can be cancelled now, by folder: a peek of a folder that is gone
  stops. Cancel is allowed for it, for `shapes` as before, and for the thumbnail
  kinds.
- The read of `/sys` is of one small file by absolute path, once per device, and
  nothing else. `RYOFILES_SLOW_MOUNT` is for tests only: a prefix list that calls
  mount points slow, so a FUSE rig can be measured. It changes no other rule.
- A dropped decoration gives its place on the head back even when its reply is
  already spent, so a folder left in a hurry cannot lock the drive's one reader.

Verified: `go test ./...` in `backend/` (`decor_test.go`: a full decoration queue
does not hold a folder read, a dropped one answers cancelled and the disk sees
nothing of it; `spindle_test.go`: the slow reading and the pins), and
`tests/slow-drive.sh`, which mounts the FUSE disk of one head (`tests/slowdisk.c`,
150 ms a movement), floods it with sixty folder tiles and presses five folders a
second apart: a press waits 0.18 to 0.43 s now and waited 17.7 to 20.2 s before, and
the script fails a build over 1.5 s.

### 2026-12-26, asking from the window

The window can ask Oni Helper about what it shows (`jobAsk`, `ask context`) and
hears of the plans that come of it. No change is made without the same yes as
before; Redo in the window (`jobAgain`) is that yes, and only for the very files
the job was planned with.

- The snapshot of folder and choice lies only in `$XDG_RUNTIME_DIR/ryofiles`
  (0700), written beside and renamed, 0600, and is removed when the
  window closes. One a killed window left goes at a later start, after a day.
- The window's token is no secret and gives no right. The token a window reports
  to `ask context` must look like one before it names a file.
- `jobView`, `jobUndo` and `jobAgain` answer only for plans with this window's
  token. No event and no view comes from a file that does not read as a plan. A
  view names nothing outside the plan's folder.
- `oni-helper`, `ryoku-shell` and `qs` get fixed argument lists and time limits.
  The context goes on stdin and stays under 64 KB.

- Error answers of the tools name places as `~/x`, without the account's name
  (`nameless`), like every other answer.

Verified: `go test ./...` in `backend/` (`job_window_test.go`, with a fake
`oni-helper`, `ryoku-shell` and `qs`), `tests/jobs.py`, `tests/jobs-killed.py`.

### 2026-12-01, small stills decode in process under fixed caps

PNG, JPEG, GIF, BMP and static WebP that fit the caps now decode in the
backend process with Go's memory-safe `image` packages instead of starting a
sandboxed ffmpeg for every file. This is a deliberate, bounded exception to
hard rule 4, not a fallback: AVIF, video, PDF, animated WebP and any file over
the caps still go to the sandbox, and no C decoder ever runs unsandboxed.

The caps are 64 MiB per file, 2 MP decoded for PNG/GIF/BMP/WebP and 1 MP for
JPEG, where Go's decoder loses to ffmpeg. `DecodeConfig` runs before a pixel is
allocated, `safeDecode` turns a decoder panic into a normal failure, and a
context-aware reader stops a cancelled decode at its next read. The result is
re-encoded to a PNG no larger than 4 MiB before it is cached. The route needs
the extension and the leading bytes to agree, so a renamed file is refused.

Why: process startup dominated small files. On the 12 core dev box a 128 px
PNG took 1.1 to 1.5 ms in Go against 52 to 60 ms through the sandbox, and a
0.7 MP JPEG took 63 ms against 181 ms. Above the caps ffmpeg wins, so large
JPEGs get `-lowres 1` above 1 MP and `-lowres 2` above 4 MP, before `-i`.

Thumbnails now have their own queue and workers, so a burst of previews can
never occupy the pool that serves listings and operations. The queue is
visible-first and bounded at 1024 jobs, with one render per key, 8 thumbnail
workers, 6 in-process slots and 6 sandbox slots. A bulk
`cancelKind: "thumbnail"` stops queued and running work; a cancelled Go decode
stops at its next read instead of finishing the file.

A cache hit no longer reads the whole PNG. The entry is opened with
`O_NOFOLLOW`, checked by fstat on the handle, and only chunk headers and tEXt
payloads are read, with the tEXt CRC verified and IDAT skipped. Eviction uses
an in-memory index of size and last use, loaded once, so a cold folder does
not rescan the directory every 64 writes. The index is an optimization only: a
missing entry is added on the next hit or write, and a file that is already
gone frees its entry when eviction reaches it.

A source is opened with `O_NONBLOCK` and checked by fstat, so a path swapped
for a FIFO between the directory listing and the open cannot stall a worker.

Tests: `decode_test.go` covers the format table, magic mismatches, the pixel
and file caps, animated WebP, CMYK and 16 bit, animated GIF, EXIF orientation
1 to 8, cancel, panic recovery and fuzzing. `exif_test.go` covers both byte
orders, malformed TIFF and fuzzing. `cacheindex_test.go` covers LRU, the byte
cap, drift and the first load. `pngmeta_test.go` proves the streaming reader
agrees with the in-memory reader, skips IDAT, and rejects a bad tEXt CRC or a
truncated file. `thumbnailqueue_test.go` covers the two lanes, bounds, close
and drain. Serve tests cover starvation, bulk cancel and EOF. The full suite
and `-race` pass.

Measured cold at 128 px on the 12 core dev box: 1456 wallpapers in 44 to 52 s
at 6 sandbox slots (about 33 ms per file), 1833 small pins in 18 to 21 s at 6
Go slots (about 10 ms per file), the first 60 wallpapers in 1.3 to 1.8 s, and
the first 60 pins in 0.45 to 0.66 s. Warm protocol hits average 0.06 ms. Peak
tree RSS was about 650 MB for the wallpaper folder and 270 MB for the pins.
Dolphin's Qt decoder path measured 3.1 ms per wallpaper at 8 threads on the
same 100 copied files. The remaining gap is the sandboxed process per large
image, which the deferred persistent decoder worker would remove.

### 2026-11-29, decoder output is read without following links (OB-028)

Pentest finding, a single layer rather than an exploitable bug. The backend
followed symlinks when reading the decoder's output file. A proof of concept
used coreutils `ln -s` as the "decoder" to link `/out/thumb.png` to a private
PNG outside the sandbox; strace showed the seccomp allowlist killing
`symlinkat` with SIGSYS, so nothing was read. The read is now safe on its own:
`O_NOFOLLOW` and `O_NONBLOCK` on open, fstat of the open handle for a regular
file within `maxCachedPNG`, and a bounded read. Plain Linux syscalls, the same
on Arch and NixOS.
### 2026-11-29, Open asks GIO before handing a file over (OB-027)

Pentest finding, rated low. `gio info` on the host returned
`application/x-desktop` for a `.kdelnk` file whose `[KDE Desktop Entry]`
header the old byte check missed, so the Open guard let it through. The
static extension and header lists now match the shared-mime-info rules we
observed, and the backend asks GIO for the content type of the resolved file
before `gio open`, refusing `application/x-desktop` and refusing when the
query fails. GIO reads the same MIME database through the inherited
`XDG_DATA_DIRS` that `gio open` uses, so the check and the action agree on
Arch and NixOS. Observed with `gio info` on this host; the precise glob and
magic list of shared-mime-info was not read from its source, which is why the
GIO query, not the static list, is the deciding check.
### 2026-11-29, actions act only on visible selected files (OB-026)

Pentest finding, rated low to medium. A search filter could hide selected
rows, and Delete, Trash, copy and move still acted on them. In Trash that made
a permanent delete reach files the user could not see. `operationPaths` now
keeps only selected paths in the visible listing, and the selection is pruned
whenever the shown rows change. Pure JS with a Node test; no backend change,
since the backend already confines each command and cannot know what the user
sees.
### 2026-11-29, NixOS build: link-time tool pins and a closure-only sandbox

On NixOS every pinned `/usr/bin` path was missing. The backend failed closed,
as designed: `sandboxReady` refused, so no thumbnail rendered, and gio and
lsblk failed. The sandbox tests skipped instead of running, so the suite
looked green while proving nothing about isolation on that host.

Tool pins. `backend/tools.go` now owns every trusted binary (bwrap, prlimit,
ffmpeg, pdftoppm, gio, lsblk). The defaults are still the `/usr/bin` paths.
`nix/package.nix` replaces them at link time with `-ldflags -X`. Nothing reads
them from the environment or a file at run time, so a planted PATH or
variable still cannot pick a binary. `decoderPath` replaces the
`"/usr/bin/"+tool` concatenation, and any name other than the two decoders
gets an empty path.

Sandbox layout. When the build sets `sandboxClosure`, the sandbox binds only
the store paths listed in the decoders' `closureInfo`, read-only. It binds
neither `/usr`, the `/lib` and `/bin` symlinks, nor the host's
`/etc/ld.so.cache` and `/etc/fonts`. This is narrower than binding all of
`/nix/store`, which would expose every package on the machine.
`readClosure` accepts the list only from inside the store, and each entry
only as a clean top-level store path. A bad list stops the sandbox from
starting; it never falls back to an unsandboxed decoder or a wider bind.
`sandbox_closure_test.go` covers traversal, nested and relative entries.
FHS behavior is unchanged.

Seccomp. The Nix ffmpeg links libnuma through x265. libnuma's init calls
`get_mempolicy`, and the allowlist killed it, so every image render died
with SIGSYS (seen with strace). The allowlist filter now answers
`get_mempolicy` with `SECCOMP_RET_ERRNO | ENOSYS`. It is still not allowed,
and `set_mempolicy`, `mbind` and `socket` still kill
(`TestSeccompRefusesMempolicyWithoutKilling`). The errno has to come from the
allowlist filter itself. seccomp(2) says stacked filters return the action
of highest precedence, and KILL outranks ERRNO, so a separate errno filter
would lose. `SECCOMP_RET_ERRNO` is `0x00050000U` in `linux/seccomp.h`. Both
facts were checked against the man page and the header. PENDING
verification: that libnuma treats ENOSYS as "NUMA unavailable" was not
checked in its source. We only observed that ffmpeg renders correctly after
the change.

Tests. The probes now use `testBash`, `testEnv`, `testDf` and `testSleep`,
which the Nix check pins the same way. The bash probes start through
`env SHELL=/bin/sh`. With SHELL unset, bash asks NSS for the user's shell,
and NixOS glibc then opens an AF_UNIX socket to nscd, which the allowlist
kills on purpose. We saw this with strace; the nscd cause is inferred from
the trace. Without the fix, the orphan test's inner bash would die at startup
on NixOS and the test would pass without proving anything. The real decoder
environment is unchanged. `TestThumbnailGeneratesFromPdfInSandbox` now
checks the pinned `pdftoppmBin` instead of PATH. `go test` links package main
under its module path, so the test pins use `-X ryofiles-backend.name`, not
`-X main.name`. We observed this locally, so it is recorded as pending
verification.

`nix build` runs the whole suite inside the Nix build sandbox, including the
isolation, teardown, tmpfs and seccomp probes, and it fails if bwrap cannot
start. The only tests skipped by name are the two live lsblk tests, which
need the host's `/sys/block`. Their hermetic versions still run, and the live
ones pass on the host under `nix develop`.

Residuals. In Nix mode pdftoppm gets no fontconfig configuration, so a PDF
whose fonts are not embedded may render with fallback glyphs. The fix would
be a store `fonts.conf` in the closure, which is left for later. The icon
helper `ryoku-shell` still resolves through PATH, as before. aarch64 is not
built: the shared allowlist names x86_64-only syscalls such as `access`, so
the backend has never compiled for arm64. This is pre-existing and was left
unchanged.

### 2026-11-29, decoder routing checks verified signatures (F10)

`decoderFor` still chooses ffmpeg or pdftoppm from the filename extension, but
`thumbnailForContext` now checks a short leading signature for the families
with documented magic bytes before a decoder is selected. A mismatch is
refused with `bad_source` and a safe message. Every render still runs inside
the bwrap sandbox; this is defense in depth, not a replacement for isolation.

Checked against primary sources: W3C PNG 3rd edition section 5.2 for the eight
byte PNG signature, Google's WebP container specification for `RIFF` plus
`WEBP` at offset 8, the GIF89a specification for `GIF87a`/`GIF89a`, Microsoft's
BITMAPFILEHEADER documentation for `BM` (`0x4d42`), and the existing `%PDF-`
check. The five families are PNG, WebP, GIF, BMP and PDF.

JPEG joined the checked families on 2026-12-01: a JPEG starts with the SOI
marker `ff d8`, followed by another marker that starts with `ff`, so
`ff d8 ff` is the documented prefix. AVIF and the video containers
(MP4/MOV, MKV/WebM, AVI) are still pending. Their signatures need deeper
parsing, such as ISO-BMFF brands or EBML DocType, that was not verified from
primary sources here. Those extensions keep the old extension-only behavior.
`TestSourceMatchesDecoder` pins verified families and the pending
passthrough; `TestThumbnailRefusesMismatchedContent` proves a fake `.png` is
refused early. Against the previous code that file reached the decoder.
`go test -count=1 ./...` passes.

### 2026-11-29, process-count cap is pending (F8)

The decoder allowlist includes `SYS_CLONE` and `SYS_CLONE3`. The chain caps
address space, file size and CPU time, and each render has an 8 second
deadline, but there is no process or thread count cap. A compromised decoder
could fork until host PID allocation is stressed. The audit rates this MINOR
and gates it on a prior decoder compromise; the host-wide outcome is
UNVERIFIED.

A stronger fix was attempted and rejected. A cBPF filter that allowed `clone`
only with `CLONE_VM`, with `clone3` removed from the allowlist, killed the real
sandbox probe and both ffmpeg thumbnail renders. Removing `clone3` alone also
broke ffmpeg, so glibc on this host uses `clone3` for threads. Shipping either
change would break thumbnails, which violates the "no new risk" rule, so both
were reverted and the full suite passes again.

`prlimit --nproc` is also rejected: `getrlimit(2)` defines `RLIMIT_NPROC` as a
limit on threads for the real user ID system-wide, so it would throttle the
whole desktop session rather than the sandbox. The bubblewrap man page has no
pids-limit option.

Status: PENDING, retry later. The interim state is a documented residual. A
cgroup-v2 pids limit needs a writable delegated cgroup, which was not proven
available here. This is not a closed finding.

### 2026-11-29, the sandbox chain starts with an explicit empty environment

Audit finding F7: `sandboxProcess` set `cmd.Env = nil`. Go's `os/exec.Cmd`
documentation says a nil `Env` makes the new process use the current process's
environment, so `prlimit` and `bwrap` inherited the backend environment. The
decoder itself was still cleaned by bwrap's `--clearenv`, so no host variable
reached it. This was defense-in-depth fragility, not a demonstrated leak.

Under the stronger-fix rule, `Cmd.Env` is now an explicit empty slice rather
than nil. That keeps the whole chain empty until bwrap applies its three
`--setenv` values. Two tests that previously asserted `cmd.Env == nil`, which
passed only because of the bug, now require a non-nil empty slice. A canary
variable is set in the backend environment and checked both at command
construction and through the real sandbox isolation probe.

Fact-check: Go's `os/exec` docs state the nil-inherits rule; the bubblewrap
man page documents `--clearenv` as unsetting all variables except PWD and any
later `--setenv` values; the `prlimit` man page confirms it runs the given
command. The PWD exception is not used as a security control here. No
user-visible change, so the changelog is untouched.

### 2026-11-29, oversized lines use a reserved reply id

Audit finding F3: `tooLongLine` took the first `"id"` match in a truncated
prefix with a regex. A fake early id could steer the rejection to an unrelated
pending callback, and id 0 was dropped by QML before pending state was cleared.
The backend now answers every oversized line with reserved id 0 and
`request_too_large`; no id is guessed. QML accepts id 0 only for that code and
shows it as a generic notice before any pending lookup.

A client-side cap closes the remaining gap. Every request goes through
`Protocol.requestFits`, which allows at most 16,000 UTF-16 code units. MDN
documents `String.length` as UTF-16 code units, and RFC 3629 bounds each unit
at three UTF-8 bytes, so 16,000 units guarantee at most 48,000 bytes, below
the backend's 64 KiB byte limit. When a line is too large, QML removes its own
pending entry and reports the failure locally, so no callback is stranded.
`TextEncoder` is not used because Qt's list of QML JavaScript objects does not
include that Web API.

Tests: `TestTooLongLineIgnoresFakeEarlyID` and
`TestOversizedReplyUsesReservedID` on the Go side; Node checks for the client
cap and for the id-0 code allowlist. `go test -count=1 ./...` and the Node
suite pass.

### Drafted, pending verification: Quickshell stdin write encoding

Quickshell's official `Process.write` documentation says it writes a string to
the process stdin but does not state the encoding. A local probe wrote
`Aé漢😄\n` through `Process.write` and captured
`41 c3 a9 e6 bc a2 f0 9f 98 84 0a`, which is UTF-8. That is evidence from a
probe, not a documented guarantee. The client size cap above is deliberately
conservative and assumes UTF-8. Status: drafted, pending verification against
official Quickshell documentation or a maintained source reference. Re-run the
probe and revise this note if Quickshell changes how `write` encodes strings.

### 2026-11-29, duplicate request ids no longer steal cancellation

Audit finding F2: `serve` keyed its active map only by the client-supplied id.
A second request with the same id overwrote the first cancel function, and the
first worker then deleted the newer entry when it finished. A cancel could
therefore report `stopped:false` while work ran, or stop the wrong request.

Active entries are now stored by pointer. Each job removes only the exact entry
it registered using `CompareAndDelete`, and a second request with an id that is
still active is refused with `bad_request` instead of overwriting the first.
Normal QML ids stay monotonic, so this is protocol hardening rather than a UI
reachability fix.

`TestServeRefusesDuplicateActiveID` sends a cancellable request with id 5, a
duplicate id 5, then a cancel. The duplicate is refused and the cancel reaches
the original request and reports `stopped:true`. Against the previous code the
test times out waiting for a refusal. `go test -count=1 ./...` passes.

### 2026-11-29, permanent delete refuses a redirected Trash root

Audit finding F12: `deleteTrashItem` checked that the requested path was
lexically under `~/.local/share/Trash/files`, then called `os.OpenRoot` on that
string. `os.OpenRoot` follows symlinks in the directory name, so a symlinked
`files` root made `RemoveAll` delete inside the link target while returning
success. A scratch probe confirmed the behavior. The existing test planted a
symlink inside a real root, so it did not cover the root itself.

The root is now `Lstat`ed and refused if it is a symlink, missing or not a
directory, before `os.OpenRoot` is called. The code never resolves the root and
deletes through the target. This borrows the "do not use a symbolic-linked
trash directory" safety rule from the freedesktop Trash specification; that
rule is written for a top-level `.Trash` directory, so it is applied here as a
principle rather than as a direct requirement for the home Trash folder.
Ordinary deletes in a real Trash directory are unchanged.

`TestDeleteTrashItemRefusesSymlinkedRoot` and
`TestDeleteTrashItemRefusesNonDirectoryRoot` fail against the previous code:
the symlinked root returned success and the victim file was gone. `go test
-count=1 ./...` passes.

### 2026-11-29, open guard fails closed

Audit findings F4 and F5: `unsafeToOpen` returned "safe" whenever the checked
open or read failed, and that step had no deadline. A final-component swap
could make the guard return a path that GIO then resolved to a different file,
and a FIFO with no writer could block in open(2) before any request deadline
was created.

`unsafeToOpen` now takes the request context and returns a verdict or a safe
refusal. Extension checks still identify desktop entries; every other failure
to verify is refused with `bad_target`. The resolved target must be a regular
file, the guard opens with `O_NOFOLLOW|O_NONBLOCK` and checks cancellation
before and after its bounded read. `openEntry` creates the GIO deadline before
the guard, so one deadline covers the check and the activation.

`TestOpenRefusesFIFOWithoutBlocking`, `TestOpenRefusesFailedCheck`,
`TestOpenGuardRunsUnderDeadline` and `TestOpenRefusesCancelledContext` cover the
new behavior; the four existing OB-008 cases were updated to the verdict
signature. Against the previous code, a FIFO with a one second deadline stayed
blocked for at least 1.5 seconds. `go test -count=1 ./...` passes.

Follow-up: refusing every non-regular file also refused folders, so Open on a
directory returned "Cannot check that destination". Directories are now handed
to GIO directly, under the same deadline, with no content guard because a
folder cannot be a desktop-entry payload. `TestOpenAcceptsDirectory` covers it.

### 2026-11-29, fallback rows cannot become destructive targets

Audit finding F1: the static fallback rows had no `path`, and `expandPath`
mapped a missing or empty path to the user's home directory. A Ctrl+A then
Delete on the fallback listing could therefore send a trash request aimed at
home. The UI route was supported statically; runtime was not reproduced.

`expandTargetPath` now rejects an empty or whitespace-only path at the
operation boundary for rename, copy, move, trash, permanent Trash delete and
open. `~` still means home when a client asks for it explicitly. Every fallback
row now carries a NUL sentinel path, which the backend already rejects, so a
display-only row cannot become a usable target even if a future UI path skips
the guard.

`TestDestructiveCommandsRejectMissingPath` checks all six commands through
`HandleLine`, `TestTrashStillAcceptsHomeAlias` keeps `~` working, and
`TestFallbackRowsCarrySentinelPath` guards the QML rows. All three fail against
the previous code. `go test -count=1 ./...` passes.

### 2026-11-29, backend correctness and containment

The seed audit set in `OPEN-BUGS.md` is clear. Every fix has one stable OB ID,
a short why comment in the code, a deterministic test and a record in
`FIXES.md`. User-visible changes are in `ryoku/apps/CHANGELOG.md`.

Path and operation safety: copy and move resolve symlinks before validation and
pin directories with file descriptors, so a swapped parent cannot redirect
bytes (OB-002 to OB-006). Only a not-found lookup means a destination name is
free (OB-007). The Open guard uses the resolved path and refuses a renamed
desktop payload by content (OB-008).

Protocol and cancellation: no raw Go error text or paths reach QML (OB-009).
Trash, empty trash, copy and open run under a shared 15 second deadline and
honour cancel. Cancel replies state whether work actually stopped (OB-010,
OB-011, OB-017).

Launcher and cache: the lock lives in the per-user runtime directory and
refuses symlinked paths (OB-014). The Lithic XHR capability is documented and
guarded against untrusted code paths (OB-015, a constraint rather than a
removal). The failure cache is pruned amortized (OB-013). `run.sh` resolves
symlinks and builds the backend (OB-016).

Sandbox: gio, flock and qs are pinned by absolute path, with a documented
`ryoku-summon` residual (OB-018). Both sandbox tmpfs mounts get the 64 MiB cap
(OB-019). The seccomp allowlist permits `nanosleep` and `clock_nanosleep` while
network syscalls and terminal ioctls stay blocked (OB-020).

Each change passed QML lint, all Node tests, Go build, vet and tests, and a
fresh launch with no QML errors. Nothing was pushed.

### 2026-11-23, contract and research

- Read the vault map and checked the machine: bwrap 0.13.1 and prlimit are
  installed, unprivileged user namespaces are enabled (`/proc/sys/kernel/
  unprivileged_userns_clone` is 1), kernel 7.3.5-2-cachyos.
- Proved a real sandbox command works: a 64x64 mp4 and a one-page PDF were
  both decoded under bwrap with `prlimit --as=1073741824 --fsize=8388608
  --cpu=10`, producing valid PNGs.
- Found that a 512 MiB address-space cap breaks ffmpeg's thread creation
  (`pthread_create() failed: Resource temporarily unavailable`). A 1 GiB cap
  with `-threads 1 -filter_threads 1` works. This is why the cap is 1 GiB.
- Wrote this contract, added v0.7.0 to the roadmap and a pointer in the README.
- No application code changed in this step.

### 2026-11-23, thumbnail sandbox and private cache

Code changed:

- Added `backend/sandbox.go`. Every decoder now runs through
  `prlimit --as=1073741824 --fsize=8388608 --cpu=10 -- bwrap ...`. The bwrap
  flags are `--unshare-all`, `--die-with-parent`, `--new-session`,
  `--clearenv`, `--chdir /`, `/usr` and the loader cache read-only, minimal
  `/dev`, a tmpfs `/tmp`, one input bind at `/in`, one writable output bind at
  `/out`, and a `PATH` of `/usr/bin`. The child gets no inherited environment
  and no shell. If bwrap, prlimit or the decoder is missing, the backend
  returns `sandbox_unavailable` and never decodes the file.
- Rewrote `backend/thumbnails.go`. The cache is now
  `~/.cache/ryofiles/thumbnails/normal` with failures under
  `fail/ryofiles-1.0`, directories 0700 and files 0600. Keys are the MD5 of
  the canonical `file://` URI. A cache hit is accepted only when the entry is
  a regular, private, owned file whose `Thumb::URI`, `Thumb::MTime` and
  `Thumb::Size` chunks still match the source. Writes go to a temp file in the
  same directory and then `rename()`. Failures get a one-pixel PNG marker
  that expires after seven days. A render runs in a private 0700 temp
  directory, at most two at a time, with in-flight requests for the same file
  sharing one render. Old flat cache files from the previous layout are
  removed on startup.
- Added `backend/fileuri.go` for stable GLib-style `file://` URIs.
- Added `backend/pngmeta.go` to read and write PNG tEXt chunks without
  decoding pixels. It checks every chunk's CRC and bounds every length.
- Added `backend/fuzz_test.go`, `backend/hardening_test.go` and rewrote
  `backend/thumbnails_test.go` to cover the sandbox command, cache metadata,
  permissions, symlinks, fail records, pruning, legacy cleanup and real
  sandboxed renders.
- Changed `quickshell/FileGridItem.qml` so even plain images load only the
  PNG produced by the sandbox. Qt no longer decodes bytes from an original
  file. SVG is now a plain file in `backend/model.go` because Qt's SVG reader
  can follow external references.
- Added v0.7.0 to `ROADMAP.md` and a pointer to this file in `README.md`.

Why the limits are what they are:

- A 512 MiB address-space cap made ffmpeg fail with
  `pthread_create() failed: Resource temporarily unavailable`. With
  `-threads 1 -filter_threads 1` and a 1 GiB cap it works. The limit is 1 GiB.
- `--new-session` was added after the TIOCSTI sandbox escapes in
  CVE-2019-11460 and CVE-2019-11461.
- Failures are never retried unsandboxed. A crafted file gets one attempt,
  a failure marker and a neutral icon.

Exact verification:

- A manual bwrap and prlimit command decoded a 64x64 mp4 and a one-page PDF
  into valid PNGs. The first attempt with a 512 MiB cap failed as described.
- `go test ./...` passes, including `TestThumbnailGeneratesFromPdfInSandbox`,
  `TestThumbnailGeneratesFromVideoAndCaches`,
  `TestBrokenVideoIsRecordedAsFailure` and
  `TestSandboxCommandHasNoShellAndIsLockedDown`.
- Fuzzers ran for 10 seconds each: FuzzParseRequest did 976182 executions,
  FuzzExpandPath 1154981, FuzzValidNewName 1270360 and FuzzPNGMetadata
  1100451. No crashes or failures.
- A temporary IPC probe in the live Quickshell app asked the backend to render
  a JPEG. It returned
  `/home/clem/.cache/ryofiles/thumbnails/normal/5e6fe6e04ea9b7b835ee14d8cf9fe70f.png`.
  Cache files are mode 600. The probe was removed afterwards.
- `bin/ryoku-dev-lint-qml ryoku/apps/ryofiles/quickshell` passes. The relaunched
  app has zero QML errors.

### 2026-11-23, protocol and file operation hardening

Code changed:

- `backend/protocol.go` and `backend/main.go`: requests are limited to 64 KiB
  per line, with the scanner buffer set to match. Oversized requests are
  rejected instead of buffered without limit.
- `backend/paths.go` and `backend/stat.go`: NUL bytes are rejected, stat goes
  through the same path expander as everything else, and a batch is capped at
  2048 paths. One bad entry still fails only its own row.
- `backend/operations.go`: names are capped at 255 bytes, copying a folder
  into itself is rejected before any copy starts, regular files are opened
  with `O_NOFOLLOW` and destinations with `O_EXCL|O_NOFOLLOW` so a symlink
  swapped in after the first check cannot redirect the read or write,
  special files such as FIFOs are refused, and `.desktop` files are never
  handed to `gio open`.
- `backend/pngmeta.go`: chunk CRCs are verified when reading metadata.

Verification: `go test ./...` passes after every change. New tests include
`TestProtocolRejectsOversizedRequest`, `TestStatBatchIsBounded`,
`TestNulPathsAreRejected`, `TestDesktopFilesAreNotOpened`,
`TestCopyIntoItselfIsRejected`, `TestSpecialFilesAreNotCopied` and
`TestSymlinksAreCopiedAsLinks`.

### 2026-11-23, protocol resilience found during test review

While writing down how to verify the tests, an oversized request was sent to
the backend binary. It produced no reply at all. The cause was
`bufio.Scanner`: a line over its buffer made the scanner stop and the process
exit, so one bad request ended the session instead of being rejected.

Added `backend/lines.go` with a bounded `readLine` that consumes an oversized
line, returns `{"cmd":""}` so `parseRequest` rejects it as `bad_request`, and
keeps the reader usable for the next line. `backend/main.go` now uses it.
Added `lines_test.go` covering short lines, lines larger than the reader
buffer, an oversized line followed by a good one, and a last line without a
newline.

Verified: sending a 70 KiB line followed by a ping now returns
`{"id":0,"ok":false,"error":"missing cmd","code":"bad_request"}` and then
`{"id":2,"ok":true,"result":{"pong":true}}`. `go test -count=1 ./...` passes.

Also ran a direct sandbox boundary check with a canary file. Inside bwrap,
`/in` read `SECRET_CANARY`, reading the canary's host path failed with "No such
file or directory", and a curl to example.com returned nothing. This proves
the mount namespace hides host paths and the network namespace has no route.

### 2026-11-23, automated isolation check

The maintainer said they cannot personally catch deep isolation bugs. Rather
than ask them to, the boundary check is now an automated test.

Split `sandbox.go` so `sandboxProcess` builds the bwrap command and
`sandboxCommand` only allows the two installed decoders by absolute path.
Added `backend/isolation_test.go`. It runs a probe through the exact same bwrap
command a real decoder uses and asserts that the probe can read `/in`, cannot
read a host path, cannot write a host path, has no DBus variable, and has no
network route. If a bwrap flag is removed later, this test fails. It passed
with all checks reported.

Both this and the line-reader fix are newer than commit `f82f98cf3` and are
still uncommitted.

### 2026-11-23, independent adversarial review and its fixes

A fresh AI reviewer with no context read the backend and actively tried to
break it. It found concrete issues, not generic advice. The important ones and
what changed:

- **Symlinked destination folder.** `destinationFor` used `os.Stat`, which
  follows a symlink. A symlink inside a browsed folder pointing at
  `~/.config/autostart` could redirect a copy there, and a `.desktop` file
  could then run at next login. A target that is a symlink into a hidden
  folder is refused. One that leads to a plain folder, such as Downloads on a
  second disk, is resolved first and takes files. Writes go through
  `os.OpenRoot`, which confines every path used by copy to that folder.
  `go.mod` moved to Go 1.25 for `os.Root`.
- **Overwrite race.** `renameEntry` and `moveEntry` checked with `Lstat` and
  then called `os.Rename`, which overwrites whatever appears in between. Both
  now use `renameat2(RENAME_NOREPLACE)` through `golang.org/x/sys/unix`, which
  is one atomic operation. EEXIST maps to the existing `exists` code.
- **Single-threaded backend.** One slow thumbnail blocked every reply for up
  to 8 seconds. `serve.go` now reads on one goroutine and handles requests on
  a bounded pool of four workers with a 256 request queue. Replies are matched
  by id, so ordering does not matter. Output writes are mutex protected.
- **Reply desync.** The oversized-line rejection carried id 0, so QML waited
  forever on the real id. `readLine` now extracts `"id"` from the prefix it
  read and returns a rejection with that id; `parseRequest` maps the sentinel
  command to `request_too_large`.
- **Large writable /dev/shm.** bwrap's default `/dev/shm` was about 7.8 GiB.
  It is now capped at 64 MiB with `--size 67108864 --tmpfs /dev/shm`.
- **Same-second edits.** Cache metadata now carries
  `X-Ryofiles::MTimeNano` in addition to the spec's second-granularity
  `Thumb::MTime`, so two same-size edits in one second are not served stale.
- **Failure markers.** A fail record now stores URI, mtime and size instead
  of being an unlabelled one-pixel PNG, so a stale or swapped marker cannot
  suppress previews for a different file.
- **Cache directory mode.** `MkdirAll(0700)` does not fix an existing loose
  directory, so `thumbnailDirs` now calls `Chmod(0700)` every time.
- **`.desktop` symlinks.** `unsafeToOpen` resolves symlinks before checking
  the extension, so a `note.pdf` symlink to a `.desktop` file is refused.

Tests added or strengthened: real PNG decode through the sandbox, symlink
destination refusal, `.desktop` symlink refusal, cache mode enforcement,
reply-id preservation, concurrent slow/fast requests, and an isolation probe
that now checks read-only `/in`, the 64 MiB shm cap, both rlimits, and a real
network attempt using bash's `/dev/tcp` rather than an optional curl binary.
Two new fuzz targets feed arbitrary bytes to `readPNGMetadata` and `readLine`.

Verification: `go test -count=1 ./...` passes, `go test -race ./...` passes,
and all six fuzzers ran 8 seconds each with no failures.

Later phases added the seccomp allowlist and the orphan teardown test, so
neither is open now. The remaining gaps have their own entries in
`OPEN-BUGS.md` and in the still-open list at the end of this file.

### 2026-11-23, v0.8.0 phase 1: decoder teardown

Added `backend/orphan_test.go`. It checks two things:

- `TestOrphanDetectorWorks` deliberately creates an orphan outside the
  sandbox and proves that the process detector can see it. Without this
  control, the sandbox test could pass simply because the detector was
  broken. The first version of the probe used `sleep 20 <marker>`, which is
  invalid and created no child; the control test caught that mistake.
- `TestSandboxTeardownKillsDescendants` runs a forking bash process through
  the exact sandbox a decoder uses, cancels the context and checks that no
  child survives. This is the behaviour `--die-with-parent` and the PID
  namespace are supposed to give us.

Both pass, along with `go test -count=1 ./...` and `go test -race ./...`. No
orphaned probe processes were left behind. No application behaviour changed.

### 2026-11-23, v0.8.0 phase 2: seccomp allowlist

Added `backend/seccomp.go` with architecture files `seccomp_amd64.go`,
`seccomp_arm64.go` and `seccomp_other.go`. The backend now compiles a classic
BPF program in Go and passes it to bwrap with `--add-seccomp-fd 3`. A second
program on fd 4 is ANDed with the first: it allows ordinary ioctl but kills
TIOCSTI (0x5412) and TIOCSCTTY (0x540e), the terminal ioctls behind the GNOME
sandbox escape. A third program on fd 5 pins the ABI. `--seccomp` cannot be
combined with `--add-seccomp-fd`, so all filters use the repeatable option.

The allowlist contains only syscalls the decoders and their utilities need.
Network creation syscalls (socket, connect, bind, sendto, recvfrom and friends)
are not on it. Information calls `getpeername` and `getsockname` were added
after tracing because ffmpeg needs them. Privileged setup syscalls are not on
it either. If there is no syscall table for the architecture, thumbnail
generation fails closed.

How the list was found:
- traced a real video and a real PDF render with `strace -f -c`
- added the observed userspace syscalls, then removed network and setup ones
- ran the renders under the filter and traced the SIGSYS when they failed
- the first missing syscall was `ioctl(TCGETS2)`, which ffmpeg uses to check
  whether stderr is a terminal; that is why ioctl is allowed in one filter
  and restricted in the other
- later misses from the probe shell were `getresuid`, `getpgrp` and
  `getpeername`; all are harmless information calls

Added `backend/seccomp_test.go`. It decodes the compiled filter and runs a
small cBPF evaluator over it, so the test asserts that read and ordinary ioctl
are allowed, that socket, connect, bind, sendto and recvfrom are killed, and
that TIOCSTI and TIOCSCTTY are killed even though other ioctls pass. This is a
machine-checkable policy, not a comment.

The isolation test now treats the network attempt as proof that seccomp is
active: the child exits 159, which is 128 plus SIGSYS. A network namespace
alone would produce exit 1 instead. It also checks the shell probe cannot see
host paths or the environment, and that both rlimits are the expected values.

Runtime check found a QML warning at `FileGridItem.qml` line 31: a destroyed
delegate could still receive a thumbnail callback with a null `modelData`.
Added guards for both the request and the callback. Relaunched with zero
errors and no thumbnail failures.

Verification: `go test -count=1 ./...`, `go test -race ./...`, QML lint and a
clean relaunch. Fuzz tests are unchanged but still pass.

### 2026-11-23, v0.8.0 phase 3: cancellation

Added a `cancel` command to the protocol with a `cancelId` that names the
request to stop. `serve.go` registers a context cancel function for every
active request id and handles `cancel` on the reader goroutine, so a cancel
does not have to wait for a free worker. `HandleContext` passes that context
to `thumbnailForContext`, and the sandbox command derives its timeout from it.
Leaving a folder now kills decoders that are still working on it instead of
letting them finish.

`Backend.cancelThumbnails()` drops pending thumbnail entries and sends a
cancel for each. `MainWindow` calls it when navigating, going back or forward,
and when the window is destroyed. Error replies for requests whose pending
entry was dropped are now ignored instead of raising a notice, so cancellation
is quiet.

Added `TestCancelStopsRunningRequest`, which starts a blocked request, sends a
cancel for its id and checks that both replies arrive promptly, and
`TestCancelledContextStopsRender`, which checks that an already cancelled
context stops a real render. `go test -count=1 ./...` and `go test -race ./...`
pass. A live probe requested a video thumbnail, cancelled it and showed zero
pending requests, an empty notice and zero QML errors. Probe removed.

The user then reported that going back from a large, still loading folder was
still slow. The cause: cancel was registered only when a worker picked up a
request, so the rest of the queue kept rendering after navigation. Cancel is
now registered when the request is queued, and a worker checks the context
before starting work. `TestCancelStopsQueuedRequest` starts 20 blocked
requests, cancels number 20 while it is still queued and asserts it is never
handled. All tests pass and the app relaunched cleanly.

### 2026-11-27, OB-001 thumbnail flight cleanup

A cancelled request could become the single-flight leader, return before the
cleanup code, and leave that cache key wedged forever. Later requests for the
same file waited on a channel that nobody closed.

Cleanup now runs in a defer immediately after the flight is registered, so it
runs on every exit path. The cancellation error is stored on the flight before
returning so any waiter that arrived in that short window receives the same
error instead of an empty result.

`TestCancelledLeaderDoesNotWedgeThumbnailKey` fails before the fix and passes
after it. The audit's own observer test now reports `second call returned
code=Could not read that file` instead of blocking. `go test -count=1 ./...`,
`go vet ./...` and `go test -race -count=1 ./...` pass.

### 2026-12-03, cross-device move and fd-pinned removal

Cut and paste between two filesystems used to fail: a bare `renameat2`
returns EXDEV across devices, and the move reported the generic "Operation
failed". Moves now fall back to copy-then-remove, reusing the guarded copy
walk (`copyPathAt` under the open destination root, with the OB-029
partial-tree cleanup), and the source is deleted by a new `removeTreeAt`
helper that works only through pinned directory descriptors and `unlinkat`.
A symlink inside a moved tree is unlinked as a link, never followed, so the
removal cannot reach a target outside the tree;
`TestMoveAcrossDevicesCopiesThenRemoves` proves the target survives.

Cancellation is honest about the one-way door: a cancel during the copy
phase removes the partial tree and leaves the source intact, but once the
copy has fully landed the removal proceeds even if a cancel arrives at that
instant, because a move abandoned there would silently leave a duplicate.
A removal that fails reports "Copied, but the original could not be
removed" instead of claiming a clean move. `move` joined
`cancelableCommand`, so a cancel now tells the truth about a running move.

Operation errors are mapped by `classifyOpError` to pinned path-free
messages (EACCES/EPERM, ENOSPC/EDQUOT, ENOENT classes) instead of one
generic "Operation failed", which hid write-protected destinations from
users; `TestErrorMessageContract` pins every new string.
`go test -count=1 ./...` and `go test -race -count=1 ./...` pass, and
`TestMoveAcrossRealDevices` covers the true EXDEV path between the temp
filesystem and `/dev/shm` when they differ.

### 2026-12-03, merged Trash view and per-mount trash roots

The Trash view listed only `~/.local/share/Trash/files`, while `gio trash`
follows the freedesktop trash spec and uses a mounted filesystem's top-level
`$mount/.Trash-$uid` directory for items deleted from it. A folder trashed
from a data disk therefore never appeared in any Trash the app showed, even
though it was still on disk.

`backend/trash_roots.go` enumerates the home trash plus per-mount trashes
from `/proc/self/mountinfo` (injectable path for tests, mount points
octal-unescaped). A planted trash directory on any writable mount is why
every mount root passes the spec's safety gates before it is listed or
deleted from: the top directory must be a real directory, not a symlink,
owned by the running uid, mode 0700, with a `files` subdirectory. That
extends the redirected-home-trash-root refusal (8bf56d5) to every root.
`deleteTrashItem` confines each item to the one enumerated root that
contains it, still through `os.Root` and the symlinked-root refusal, and
the merged `listTrash` reply carries real absolute paths, so stat,
thumbnails, open and permanent delete run through the existing path checks
unchanged.

`emptyTrash` remains `gio trash --empty`. Its all-mounts reach is verified
only against gio's own help text, whose `--list` documents one merged trash
with original locations; how GLib treats a planted symlink inside a mount
trash while emptying stays UNVERIFIED (existing residual below). The
shared `$mount/.Trash/$uid` form of the spec is not enumerated (it is since 2026-12-26); PENDING
VERIFICATION that gio, the only writer this app relies on, writes only
`.Trash-$uid`.

### 2026-12-03, start folder command and mtime-bound preview entries

Issue #10 (OB-031) removed the last path where the UI presented invented
rows as real data: a failed directory read no longer renders the static
mockup, and the new `startPath` command picks a start folder that exists.
`startPath` parses `$XDG_CONFIG_HOME/user-dirs.dirs` for the single
`XDG_DOCUMENTS_DIR` key with no shell: quotes are stripped, only the literal
`$HOME` prefix is substituted, NUL is rejected, relative and malformed
values are ignored, and every candidate must stat as a directory before it
is answered. A `startPath` failure falls back silently in QML, so an older
installed binary cannot wedge the window (POLICIES.md P3).

Issue #9 (OB-032) changed the thumbnail cache key: entry names now fold in
the source mtime nanoseconds, so an edited file can never be served under
the entry name its old content wrote, and a frontend that caches images by
URL cannot pin stale pixels. The metadata gates on hits (`Thumb::URI`,
`Thumb::MTime`, `Thumb::Size`, `X-Ryofiles::MTimeNano`) are unchanged and
still run on every hit; entries orphaned by the key change age out under
the existing LRU and byte caps. `TestEditedSourceGetsNewCacheEntry` was
demonstrated red against a key with the mtime neutered before it passed.

### 2026-12-15, session restore reads an untrusted file

The app now writes its open tabs (folders, history, search bar state,
selection, order and active tab) to `~/.config/ryofiles/session.json` and
restores them at launch. That file is user-writable config and therefore
untrusted input. `quickshell/lib/session.js` parses it defensively: a
256 KB size cap, at most 64 tabs and 100 history entries each, only
absolute paths, `~` forms and the `trash:` sentinel, NUL and non-strings
rejected, text fields capped, filter values normalized against a fixed
allowlist, selected paths deduplicated, tab ids reassigned when missing or
duplicated, and any structural failure nulls the whole document so QML
falls back to the home folder. Restored paths are navigation hints only:
every listing and operation goes through the backend's existing path
validation, so a hand-edited session cannot make the app act on anything
the backend would not already allow. Writes are atomic
temp-file-and-rename through Quickshell's FileView. Alongside this, the
`startPath` command stopped parsing `$XDG_CONFIG_HOME/user-dirs.dirs`
entirely — it answers the home directory — removing that parser's attack
surface; the 2026-12-03 entry above stays as the record of what it was.

### 2026-12-04, the auto-update channel

The app now updates itself from its own GitHub origin. This is the first
component that combines network access with code execution, so the trust
model is stated outright: whoever can push to the origin's main branch can
run code as the user on every auto-updating machine. The channel accepts
the same trust a manual `git pull` and rebuild always had, and bounds it.

Hard rule 1 is preserved: the backend gained no network. The updater is
its own module (`updater/`, its own main), started by the frontend as a
separate process, with git and go pinned by absolute path and overridable
at link time like the backend's tools.

An apply is one transaction: https-only remote, clean working tree,
fast-forward-only history, NixOS refused (the flake owns updates there),
one apply at a time behind a lock in the per-user runtime directory. The
fetched commit is built in a scratch `git worktree`, never in the live
checkout, and both binaries are swapped by rename in their own directory
with rollback copies kept until the fast-forward has landed. A failed
build or merge restores the previous binaries and leaves the tree
untouched; unit tests pin both promises and an end-to-end probe against a
local bare origin ran the real path, including a swapped backend
answering a protocol request.

Apply runs detached from the shell, because the fast-forward live-reloads
the QML that started it (documented Quickshell behavior: configs reload on
file changes by default, and a tracked Process child is killed on reload
unless launched with `startDetached`). The detached run reports through a
0600 state file in `$XDG_RUNTIME_DIR`; whichever frontend instance
survives the reload reads it and acknowledges it. The missing-helper case
is a local probe, not documentation: Quickshell 0.3.2 logs a warning and
fires neither `started` nor `exited` for an absent binary, so a watchdog
counts unanswered polls and the frontend disables the channel after
three.

Commit signature verification (`git verify-commit` for every incoming
commit, `RYOFILES_UPDATER_REQUIRE_SIGNATURES=1`) is implemented and ships
off while the project's own commits are unsigned. Residuals: trust in the
origin's TLS and the GitHub account, no reproducible-build or artifact
pinning, and the signature gate has no GPG fixture test.

### 2026-12-13, packaged install and version source

`package.sh` stages a DESTDIR tree with the launcher, the singleton lock
helper, the QML, the built backend, a desktop entry and a hicolor icon, so a
target machine needs no Go or Node. The desktop entry and the terminal
launcher run through the lock helper with a pinned `/usr/bin/qs`, keep the
per-user lock check from OB-014, and set `RYOFILES_AUTOUPDATE=0`: a packaged
install updates through the package manager, so the git-based updater, the
only network component, never runs. The Nix package installs the same icon and takes its
version from the new root `VERSION` file; `quickshell/lib/version.test.mjs`
fails when `Config.qml` reports a different version.

Verified: `./package.sh` staged 0.13.0, and the staged launcher started under
offscreen Qt with a scratch HOME, XDG_CONFIG_HOME, XDG_CACHE_HOME and a 0700
XDG_RUNTIME_DIR. The log showed "Configuration Loaded", the auto-update
opt-out, and the backend process starting from
`share/ryofiles/backend/ryofiles-backend`.

Residuals: the desktop entry pins `/usr/bin/qs` and the lock helper pins
`/usr/bin/flock`; a system that installs Quickshell elsewhere must use the
terminal launcher with `RYOKU_QS` or edit the entry. The lock helper is
resolved on `PATH` from the desktop entry, and the package installs it beside
`qs`. Signed packages and a package-manager update lane remain backlog, so a
packaged build carries no provenance beyond the tree that was staged.

### 2026-12-13, symlink metadata without following

`listDir` reports a symlink as `link` from the directory entry, and `stat`
now uses `Lstat`, so Properties shows the link's own size, mode and owner
instead of the target's. A stat of a link also returns `target` (the stored
target made absolute lexically) and `targetKind` (`dir` or `file`, empty for
a broken link). The listing adds a display-only `linkKind` from one `os.Stat`
per link, so the tile can draw the target's folder or file icon under the
link badge; the row's own kind stays `link`, and the hint never affects an
operation. Opening still goes through `unsafeToOpen`, which resolves the
chain and keeps the desktop-entry, regular-file and content-type guards; QML
never resolves a path itself.

Verified: `go test -count=1 ./...`; a scratch-HOME probe listed a directory
link, a file link and a broken link as `link` with absolute targets, and a
double-click on the directory link navigated into its target's listing. An
offscreen render showed the folder, file and broken links with the badge in
Grid and List, and the plain entries without it.

### 2026-12-13, file drag and drop

Box selection previews the paths under the rectangle and commits only
entries still in the filtered listing on release. A change to the listing
or selection cancels the gesture. The gesture test changes a filter while
the box is active and checks which paths a file action would receive.

Only a live in-window drag can offer Move Here or Link Here. The drop checks
the source object. An explicit menu choice confirms the action and checks the
paths against the current filtered selection. Ctrl at drop requests a copy.
All three use Paste's bounded operation queue. On a partial move, successful
sources leave the clipboard and the directory refresh preserves the error.
A request rejected locally for size releases its operation slot.

Link Here creates a symbolic link to the selected absolute path, which can
point outside the destination. The source must resolve to a file or folder.
The backend validates the name, rejects a folder inside itself and uses
[`os.Root.Symlink`](https://pkg.go.dev/os#Root.Symlink) in the pinned
destination. An existing entry wins even if it appears during creation.
Copy's separate restrictions on links inside source trees still apply.

The drag uses the rendered tile artwork or its existing icon or validated
thumbnail URL. It never asks Qt to decode the original file. The desktop drag
keeps the [grab result](https://doc.qt.io/qt-6/qml-qtquick-itemgrabresult.html)
alive until the drag finishes.

Crossing the window boundary offers the selected file URLs to the desktop as
a copy. A drag returning to Ryofiles can reopen the menu only if the live
source object matches. It uses the selection kept in memory. Incoming drops
from other apps must offer copy and a local file list. The app shows
the sources and destination as plain text before copying. A rejected entry
rejects the whole list. The parser caps input at 1,048,576 code units, 1,024
unique paths and 4,096 code units per path. Qt receives the MIME data before
these limits apply. No external move or removal is requested. Trash is
excluded. See [Qt Drag](https://doc.qt.io/qt-6/qml-qtquick-drag.html),
[Qt DragEvent](https://doc.qt.io/qt-6/qml-qtquick-dragevent.html) and
[the file URI scheme](https://www.rfc-editor.org/rfc/rfc8089).

Checks include `node --test quickshell/lib/*.test.mjs`, `tests/file-gestures.sh`
and `cd backend && go test -count=1 ./...`. Local probes showed the drag icon
over a second Qt app under X11 and nested niri on Wayland. Nested Weston
received the file URLs but did not display the icon. Other desktop apps and
compositors still need hand-testing.

### 2026-12-14, new files and folders

`createFile` and `createFolder` accept an absolute or home-relative parent
and one name. The backend rejects virtual locations and applies the same
name checks as Rename. It opens the parent with
[`openat2` and `RESOLVE_NO_SYMLINKS`](https://man7.org/linux/man-pages/man2/openat2.2.html).
This also rules out a shortcut in an ancestor. The open directory descriptor
anchors [`mkdirat`](https://man7.org/linux/man-pages/man2/mkdir.2.html) or
[`openat`](https://man7.org/linux/man-pages/man2/open.2.html) with
`O_CREAT | O_EXCL | O_NOFOLLOW` for the file. Requested modes are 0700 for
folders and 0600 for empty files. An existing name wins, even a dangling link.

`createDocument` uses the same name and parent checks. It writes only
fixed [Word](https://learn.microsoft.com/en-us/office/open-xml/word/structure-of-a-wordprocessingml-document)
or [Excel](https://learn.microsoft.com/en-us/office/open-xml/spreadsheet/structure-of-a-spreadsheetml-document)
parts, with no user-supplied XML, template paths or external relationships.
The backend creates an unnamed 0600 file in the pinned folder with
[`O_TMPFILE`](https://man7.org/linux/man-pages/man2/open.2.html), finishes
and syncs the ZIP, then uses [`linkat`](https://man7.org/linux/man-pages/man2/link.2.html)
on its own open descriptor through `/proc/self/fd`. A collision or failed
write leaves no partial name. Unsupported filesystems report a failure.
An older backend that rejects this command never receives a fallback
request to create an empty Office file.

`cd backend && go test -count=1 ./...` covers invalid names, concurrent
claims, permission failures, document parts and links. `tests/file-creation.sh`
exercises both menus, scrolling, the shortcut, cancellation and retries in
a disposable home. Local probes opened the blank files with python-docx
and openpyxl. Testing in desktop editors remains pending.
With a backend built from `262b5a2`, a local probe showed the update hint
and navigation still worked after dismissal.

### 2026-12-14, About and local license text

`LicenseView.qml` reads the fixed `../LICENSE` beside the trusted QML
directory using [FileView](https://quickshell.org/docs/v0.2.1/types/Quickshell.Io/FileView/).
Packaged builds provide a relative link to their installed license. The
reader displays plain text and reports an unreadable file locally. It
never uses the selected path, renders markup or fetches a replacement.

Only the Source code button asks the desktop to open the fixed Ryofiles
HTTPS repository via [Qt.openUrlExternally](https://doc.qt.io/qt-6/qml-qtqml-qt.html#openUrlExternally-method).
No filename, search term or clipboard data enters the URL. A rejected
request leaves the address visible. The backend remains offline.

`tests/licensing.sh` compares the packaged notices and checks the link
destination, keyboard navigation, selection and missing-license handling
in a disposable installation without launching a browser.

### 2026-12-15, desktop file clipboard

`backend/clipboard_wayland.go` connects only to the local Wayland display
socket (`AF_UNIX`, verifying `XDG_RUNTIME_DIR` ownership and `S_ISSOCK`, with
zero `net` imports and no external subprocesses) using
[`ext_data_control_v1`](https://wayland.app/protocols/ext-data-control-v1) or
`zwlr_data_control_v1`. Outgoing `setClipboard` validates every path through
`expandTargetPath`, caps lists at 1,024 paths, rejects `trash:`, and offers
`text/uri-list`, `x-special/gnome-copied-files`,
`application/x-kde-cutselection`, and `text/plain`.

Incoming `getClipboard` caps MIME offers (64 types, 256 bytes per name),
receives payloads over an `O_CLOEXEC` pipe with a 1.5 s deadline and 1 MiB cap,
and validates every URI with the same rules as `drop.js` (local `file:` only,
empty or `localhost` host, no query/fragment/NUL/`%2F`/`..`, max 4,096 bytes per
path, max 1,024 unique paths). A single invalid entry rejects the whole offer
with a pinned message in `backend/errors.go`. Plain-text clipboards are never
treated as file transfers. External copy and cut offers require confirmation in
`TransferDialog.qml` with every path sanitized through `Drop.displayPath`, and an
external cut clears the selection after moving.

Verified: `cd backend && go test -count=1 ./...` (including
`TestWaylandClipboardSocketpair` and `TestParseDesktopOfferRejectsHostilePayloads`),
`go test -race -count=1 -run "Test.*Clipboard|TestParseDesktopOffer" ./...`,
`FuzzParseClipboardPayloads` (10 s), `node` protocol tests,
`tests/desktop-clipboard.sh`, and a live `wayland-0` probe against `wl-paste`
and `wl-copy`. Cross-app tests against Dolphin and Nautilus remain pending.

### 2026-12-15, drop menu for other apps and window-level file shortcuts

Incoming desktop drops still accept only `Qt.CopyAction` on the drag protocol,
so another app never receives a move or link acceptance that could remove its
originals. After the drop, `drop.js` still parses and validates the local URI
list with the existing caps and rejects the whole list on any bad entry. The
validated paths now open `FileDropMenu.qml` at the drop point with Copy Here,
Move Here, Link Here and Cancel. Choosing an action opens `TransferDialog.qml`
with origin `drop`, which shows every sanitized source path and the destination
before the backend runs `copy`, `move` or `link`. An external drop move does
not clear the desktop clipboard because it did not come from a clipboard cut.
Outgoing desktop drags remain copy-only. `Ctrl+C`, `Ctrl+X`, `Ctrl+V`, `Ctrl+A`
and `Ctrl+H` moved from the file pane's `Keys.onPressed` handler to guarded
window-level `Shortcut` items so focus loss after a menu or dialog no longer
disables them; text fields, dialogs, menus, drags and selection tracking keep
the shortcuts disabled.

Verified: `tests/desktop-clipboard.sh` covers shortcuts with root and sidebar
focus plus external Copy Here, Move Here and Link Here through the drop menu
and confirmation dialog. `tests/file-gestures.sh`, `cd backend && go test
-count=1 ./...` and the QML tests pass.

### 2026-12-15, device mount and safe eject

`backend/devices.go` lists unmounted filesystems with a non-empty `FSTYPE` on
removable drives and secondary disks, keeps mounted system partitions visible
(such as the Ryoku root partition, which opens at `/`), and reports `mounted`
and `removable` flags. It hides boot mounts and EFI/BIOS boot and swap
partition types (`PARTTYPE` GUIDs and MBR codes), kernel volume filesystems
(`swap`, `crypto_LUKS`, `linux_raid_member`, `LVM2_member`) and unmounted
partitions on the disk that hosts the operating system. `MOUNTPOINTS` is used
when available so a btrfs partition carrying `/` opens at `/` instead of at a
package-cache or log mount. Mount and eject reject nodes that are not in the
listed device set, so hidden boot and system-disk leftover partitions cannot
be acted on through the protocol.
`backend/device_actions.go` adds `mountDevice`, `unmountDevice` and
`ejectDevice`, all over the pinned `/usr/bin/udisksctl` binary (`udisksctlBin`
in `backend/tools.go`, also pinned in `nix/package.nix`). The helper is
invoked with fixed argv arrays and no shell, is checked as a regular
non-group/world writable file, and has a 15 s deadline. Request device paths
must be a direct `/dev/<validDeviceName>` node that appears in the current
`lsblk` tree. Mount refuses non-mountable filesystems. Unmount refuses
unmounted targets, hidden nodes and system partitions (the root, boot, home
and package subvolumes), so the installed system cannot be detached through
this command. Eject refuses non-removable drives (checked against the parent
drive's `RM`/`HOTPLUG`), unmounts every mounted filesystem on the drive
including hidden boot partitions, then powers off the drive node.
`mountDevice`, `unmountDevice` and `ejectDevice` return the refreshed device
list; `Sidebar.qml` keeps the running-system partition first, shows each
device's size, and draws mount, unmount and eject icons with hover tooltips
(`nav/RowTooltip.qml`). The mount icon mounts directly while clicking an
unmounted row opens a confirmation prompt; the device menu offers Mount,
Unmount or Eject based on the `mounted`, `unmountable` and `removable` flags.
Eject asks for confirmation in `MainWindow.qml`, and both Unmount and Eject are
blocked while Ryofiles has running tasks. `protocol.js` keeps P3 fallback for
older backends by inferring
`mounted` from `path` and defaulting `removable` and `unmountable` to false, so
no device actions are offered against an old binary. Device state refreshes on
window focus and every two seconds while active.

Primary documentation checked: udisksctl(1) for udisks 2.12.0 (Debian manpage)
documents `mount --block-device`, `unmount --block-device`,
`power-off --block-device`, `--no-user-interaction`, mount printing the mount
point, and power-off ensuring no process is using the drive; lsblk(8) documents
`MOUNTPOINT`, `FSTYPE`, and JSON `children[]`, and the local `lsblk --list-columns`
and JSON probe confirm `MOUNTPOINTS`, `PARTTYPE`, `RM` and `HOTPLUG`.

Verified: `cd backend && go test -count=1 ./...` (including
`TestDevicesHideBootPartitionsOnRemovableDrives`,
`TestDevicesShowSystemPartitionAndKeepSecondaryStorage`,
`TestMountDeviceSuccess`, `TestMountDeviceRejectsBadTargets`,
`TestMountAndEjectRejectHiddenSystemDevices`,
`TestMountedSystemPartitionOpensAtRoot`,
`TestUnmountDeviceSuccess`, `TestUnmountDeviceRefusesSystemAndHiddenTargets`,
`TestUnmountDeviceRejectsBadTargets`, `TestUnmountDeviceHelperFailure`,
`TestEjectDeviceUnmountsAllThenPowersOffDrive`,
`TestEjectDeviceUnmountsHiddenBootPartitionToo`,
`TestEjectDeviceRefusesNonRemovableDrive` and
`TestEjectDeviceStopsWhenUnmountFails`), `node --test
quickshell/lib/*.test.mjs`, and `tests/device-mount.sh` with fake pinned
`lsblk`/`udisksctl` helpers. The maintainer hand-tested mounting, unmounting
and ejecting a real USB drive on 2026-12-15.

### 2026-12-15, editable basic permissions in Properties

`backend/permissions.go` adds `setPermissionsEntry` for regular files and
folders, accepting only `0..0o777` mode bits without changing ownership or
elevating privileges. It resolves the parent with `EvalSymlinks`, opens the
parent with `openat2(..., RESOLVE_NO_SYMLINKS)` and opens the target with
`openat(..., O_PATH | O_NOFOLLOW | O_CLOEXEC)` so read-protected (`0o000`)
owned items remain editable while symlinks (`S_IFLNK`) and special files
(FIFOs, sockets, devices) are refused via `Fstat` without following links.
`Chmod` runs against `/proc/self/fd/<fd>` while preserving any existing special
mode bits (`0o7000`), then re-stats the pinned descriptor so the reply carries
the real mode from disk. `backend/stat.go` reports numeric `Mode` (`-1` on error
rows), and `quickshell/lib/protocol.js` defaults missing `mode` to `-1` for P3
compatibility with older backends.

`PropertiesDialog.qml` and `quickshell/lib/properties.js` offer Owner, Group
and Others Read/Write/Execute toggles on single regular files, folders and
uniform-mode groups outside Trash, keeping symlinks, Trash items and mixed-mode
groups read-only with an explanatory hint, and naming errors inline from pinned
constants (`msgInvalidPerm`, `msgPermSymlink`, `msgPermUnsupported`,
`msgWriteDenied`, `msgReadOnly`, `msgSourceGone`).

Verified: `cd backend && go test -count=1 ./...` (including
`TestSetPermissionsFileAndZeroRestore`,
`TestSetPermissionsDirectoryPreservesSpecialBits`,
`TestSetPermissionsRejectsSymlinksAndSpecialFiles`,
`TestSetPermissionsRejectsBadInputs` and `TestSetPermissionsHandleLineZeroMode`),
`go test -race -count=1 -run "TestSetPermissions|TestStatPaths" ./...`,
`node` protocol and properties tests, and `tests/permissions-edit.sh`.

### 2026-12-15, Trash restore and Trash undo

`backend/trash_info.go` adds a bounded, symlink-safe reader for freedesktop
`.trashinfo` records. The info directory must be a real directory and is
opened through `openat2(RESOLVE_NO_SYMLINKS)` after `EvalSymlinks`; each record
is opened with `O_NOFOLLOW | O_NONBLOCK`, checked with `Fstat` to be a regular
file, and read with a 64 KiB cap. Parsing requires `[Trash Info]` as the first
line, uses the first `Path=` key, decodes strict percent escapes, rejects NUL,
`..` components, the root directory and invalid relative values, resolves
relative paths from the parent of the Trash directory as the spec defines, and
rejects original paths inside any enumerated Trash directory. `listTrash`
reports `originalPath` only when the record is valid; a symlinked or corrupt
record leaves Restore disabled. `backend/trash_restore.go` adds
`restoreTrashItem`, which validates the requested path is a direct child of a
matched Trash root, pins the info directory, Trash files root and destination
parent as real directories, requires the original folder to exist as a real
directory (not a symlink), refuses an occupied original name with `msgExists`,
and moves the item with `renameat2(RENAME_NOREPLACE)` or the existing bounded
copy-then-remove fallback on `EXDEV`. It never overwrites and removes the
matching `.trashinfo` record through the pinned info descriptor after the move.
`trashEntry` now snapshots Trash entries before calling `gio trash` and returns
the new item path whose record names the original path; `deleteTrashItem`
removes the matching top-level `.trashinfo` record with `unlinkat` on the
pinned info directory. New pinned failures are `errTrashInfo` / `msgTrashInfo`
and `msgRestoreFolder`. `history.js`, `MainWindow.qml`, `FileContextMenu.qml`,
`protocol.js`, `files.js`, `properties.js` and `progress.js` add Restore, the
original-location row, Undo/Redo Trash and Undo/Redo Restore, while permanent
delete and Empty Trash remain not undoable.

Primary documentation checked: the freedesktop Desktop Trash Can
Specification (`https://specifications.freedesktop.org/trash/latest/`)
documents the `[Trash Info]` first line, `Path` as an absolute path or a path
relative to the directory holding the Trash directory without `..`,
URL-style escaping, and first-key-wins parsing. A local `gio trash` probe in a
scratch `HOME` wrote an absolute percent-encoded `Path` and a
`DeletionDate`. The spec says implementations SHOULD support absolute paths
only in the home trash; restore accepts absolute `Path` values on enumerated
mount roots as well, because those roots already pass the owner and mode 0700
gates and the destination still has the real-folder and no-overwrite checks.

Verified: `cd backend && go test -count=1 ./...` (including
`TestParseTrashInfoReadsEscapedPath`,
`TestParseTrashInfoResolvesRelativePath`,
`TestParseTrashInfoRejectsBadRecords`, `TestListTrashReportsOriginalPath`,
`TestListTrashRefusesSymlinkedInfoRecord`,
`TestRestoreTrashItemMovesBackAndRemovesRecord`,
`TestRestoreTrashItemUsesRecordedNameNotTrashName`,
`TestRestoreTrashItemRestoresFolder`,
`TestRestoreTrashItemRefusesExistingDestination`,
`TestRestoreTrashItemRefusesMissingFolder`,
`TestRestoreTrashItemRefusesShortcutIntoHidden`,
`TestRestoreTrashItemRefusesInvalidOrMissingRecord`,
`TestRestoreTrashItemRefusesSymlinkedRecord`,
`TestRestoreTrashItemRefusesSymlinkedInfoDir`,
`TestRestoreTrashItemRefusesOutsideAndNestedPaths`,
`TestRestoreTrashItemInMountRoot`,
`TestRestoreTrashItemHonoursCancellation`,
`TestRestoreTrashItemFallsBackAcrossDevices`,
`TestTrashEntryReturnsNewTrashPath` and
`TestHandleContextDispatchesRestoreTrashItem`), `go vet ./...`, all
`node quickshell/lib/*.test.mjs` tests, and `tests/undo-redo.sh`. The
maintainer hand-tested Restore, Trash undo/redo and Restore undo/redo on
2026-12-15.

### 2026-12-15, Undo and Redo Phase 2

This change adds no backend commands and no new path or file handling. The
frontend history in `quickshell/lib/history.js` adds create, copy, link and
permissions entries, validated per kind when pushed and when results move
between stacks. Undo of Create New, Copy or Link calls the existing `trash`
command on the created path, so undo moves the item to Trash and never
deletes permanently; redo re-runs the original validated `createFile`,
`createFolder`, `createDocument`, `copy` or `link` command, which still
refuses overwrites and checks its destination. Undo and redo of a permission
edit call the existing `setPermissions` command with the previous or new
`0o777` mode; the backend still validates the range, pins the parent and leaf
without following symlinks, refuses links and special files, preserves
`0o7000` bits and never changes ownership. History stays in memory for the
session and is not written to disk. Clipboard pruning on undo removes only the
trashed created path, so a copy source remains available for paste. Permanent
delete and Empty Trash are not recorded in history and stay not undoable.
Older backends keep their existing `unknown_command` messages for create,
copy, link and permissions.

Verified: all `node quickshell/lib/*.test.mjs` tests (including the new
create, copy, link and permissions cases in `history.test.mjs`),
`tests/undo-redo.sh`, `tests/file-creation.sh`,
`tests/permissions-edit.sh` and `cd backend && go test -count=1 ./...`. The
maintainer hand-tested Undo/Redo Create, Copy, Link and permission edits on
2026-12-15.

### 2026-12-15, Delete key in Trash

The Delete shortcut now follows the Trash context instead of sending a Trash
path back to `trash`. In Trash, Delete with selected items calls the existing
`deleteTrashItem` confirmation and permanently deletes only the visible
selection; Delete with nothing selected opens the existing Empty Trash
confirmation. Outside Trash it still calls the existing confirmed `trash`
action. The shortcut uses `fileShortcutsEnabled` so text fields, menus and
dialogs keep their own Delete handling and cannot trigger Empty Trash or a
permanent delete while focused. No backend command or path handling changed;
both destructive actions still require confirmation and are never recorded in
Undo/Redo history. Verified with `tests/undo-redo.sh`, including selected
permanent delete and Empty Trash from the Delete shortcut. The maintainer
hand-tested the Delete shortcut in Trash on 2026-12-15.

### 2026-12-15, copy and move conflict choices

`Request` adds `conflict` with `skip`, `keep-both` and `replace`; the empty
default keeps the existing no-overwrite refusal. `name` is reused as the
requested keep-both name: it is only accepted with `keep-both` (other choices
return `msgBadConflict`), validated with `validNewName` (no separators, dot
names, NUL or names over `NAME_MAX` bytes), and checked free inside the pinned
`os.Root`; an occupied name is refused with `msgExists` and never auto-renamed
or overwritten. An empty name keeps the automatic numbering. `backend/operations.go`
resolves the occupied name inside the pinned destination `os.Root`, never by a
reopened path string. Skip returns an empty path without touching either side.
Keep Both chooses the first free `name (n).ext` through `root.Lstat`, trims the
base on a UTF-8 boundary to stay within `NAME_MAX`, and still creates through
`O_EXCL` / `Mkdir` / `Symlink` or `renameat2(RENAME_NOREPLACE)`, retrying the
next free name if a racing writer takes an auto-numbered choice (an explicit
name reports `msgExists` instead). Replace is only
reachable with an explicit `replace` value from the conflict dialog: it first
moves the existing destination to Trash through the existing `trashEntry`
(`gio trash` with fixed argv and no shell), verifies the name is gone, then
places the new item with the same no-replace guards. If Trash fails, the
destination and source are untouched. Replacing an item onto itself is refused
before Trash (`msgSameItem`), so a source can never be trashed by its own
copy or move. Link conflicts keep the existing refusal. New pinned messages:
`msgBadConflict`, `msgNoFreeName` and `msgSameItem`. `ConflictDialog.qml`
offers Skip, Keep Both and Replace (danger), shows an editable New name field
for Keep Both prefilled with the free numbered suggestion (or left empty for
automatic naming), and closing it skips. An occupied or invalid name keeps the
same dialog open with the pinned cause. The frontend
queues multiple clashes one at a time, keeps skipped cut items in the
clipboard, and records keep-both and replace outcomes in Undo/Redo; undo of a
replace removes the new item while the replaced original stays recoverable in
Trash.

Verified: `cd backend && go test -count=1 ./...` (including the new
`TestConflictChoiceValidation`, `TestCopyConflictDefaultStillRefuses`,
`TestCopyConflictSkip`, `TestCopyConflictKeepBoth`,
`TestMoveConflictSkipAndKeepBoth`, `TestReplaceTrashesExistingDestination`,
`TestReplaceRefusesSameItem`, `TestReplaceKeepsDestinationWhenTrashFails`,
`TestHandlerConflictSkipResult`, `TestKeepBothCustomNameCopy`,
`TestKeepBothCustomNameFolder`, `TestKeepBothCustomNameMove`,
`TestHandlerConflictChosenName` and `TestKeepBothName`), `go test -race
-count=1 ./...`, `go vet ./...`, all `node quickshell/lib/*.test.mjs` tests,
and `tests/conflict.sh`, `tests/file-gestures.sh`,
`tests/desktop-clipboard.sh`, `tests/undo-redo.sh`, `tests/file-creation.sh`,
`tests/permissions-edit.sh`, `tests/settings-and-menu.sh`,
`tests/device-mount.sh` and `tests/licensing.sh`. The maintainer hand-tested
conflict choices, including chosen and automatic keep-both names, on
2026-12-15.

### 2026-12-15, preview pane and media metadata

`mediaInfo` reads metadata for one path through the existing `expandPath` and
`os.Stat` checks and `openSource` (O_NONBLOCK regular-file check); a missing or
invalid path returns pinned `msgBadSource`, and cancellation returns
`cancelled`. Directories and non-media files succeed with zero fields, and
decoder failures leave unknown fields at zero rather than failing the request,
so the UI never invents metadata. Still image dimensions use the existing
in-process Go decoders (`probeStill`) under the existing caps. JPEG EXIF
extends `backend/exif.go` with bounded IFD reads: offset and count are checked
against the segment, ASCII strings are capped at `exifMaxString = 160` bytes,
offsets must be `>= 8` and fit inside the buffer, NUL terminates the value,
and control and line-separator runes are replaced; Make, Model, DateTime,
DateTimeOriginal and DateTimeDigitized are parsed, with malformed fields
leaving empty values and orientation 1 without failing. Video and audio
duration, and image dimensions Go cannot probe, use `ffprobe` through
`sandboxCommand` in the same bwrap sandbox as other decoders, with fixed argv
(`-v error -print_format json -show_entries ... -o /out/meta.json /in`), no
shell, a 15 s `thumbnailTimeout` context, a sandbox slot, and output read
through `readRendered` under the existing bounds; there is no unsandboxed
fallback. `ffprobeBin` is pinned in `backend/tools.go` and `decoderPath` allows
`ffprobe`; `nix/package.nix` pins it from `ffmpeg-headless` without changing
the sandbox closure. Dimensions and durations are clamped to
`mediaMaxDimension = 1 << 20` and one leap year, and durations are rounded to
milliseconds. The `mediaInfo` request runs in the general worker pool, not the
thumbnail queue, and is listed in `cancelableCommand` so changing selection or
closing the pane cancels it. No new error codes or messages were added.

Verified: `cd backend && go test -count=1 ./...` (including
`TestMediaInfoStillImage`, `TestMediaInfoJPEGExif`,
`TestMediaInfoPlainAndDirectoryAndMissing`,
`TestMediaInfoCorruptMediaHasNoInventedFields`,
`TestMediaInfoProbesVideoAndAudio`, `TestMediaInfoHandler`,
`TestSanitizeDuration`, `TestExifInfoParsesFields`,
`TestExifInfoRefusesBadStringOffsets` and `TestCleanExifText`), `go vet ./...`,
all `node quickshell/lib/*.test.mjs` tests including `preview.test.mjs` and
the `mediaInfo` protocol cases, `tests/preview-pane.sh` (repeated runs),
`tests/settings-and-menu.sh`, `tests/licensing.sh`, `tests/conflict.sh`,
`tests/file-gestures.sh`, `tests/undo-redo.sh`, `tests/file-creation.sh`,
`tests/permissions-edit.sh`, `tests/desktop-clipboard.sh`,
`tests/device-mount.sh`. The View menu now has more rows
than fit in its visible cap and scrolls; `tests/About.qml` scrolls to the
last row before clicking it. The maintainer hand-tested the preview pane on
2026-12-15.

### 2026-12-15, recursive search and live folder refresh

`search` walks the cleaned folder with `filepath.WalkDir`, which does not
follow symlinks; a symlinked root is resolved with `filepath.EvalSymlinks` for
the walk while reported paths keep the caller's root, and a root that is not a
real directory returns the existing `msgCouldNotOpenFolder`. Dot-named entries
and subtrees are skipped unless `showHidden` is set. Filters are validated
before the walk: type must be a known search type, sizes and times must be
non-negative with min <= max and after <= before, and empty criteria return
the new pinned `msgSearchEmpty`; invalid filters return `msgBadSearch`.
Results are capped at 500 with a 200,000 visited-entry cap and a `truncated`
flag so a broad query cannot produce an unbounded reply, and the walk checks
`ctx.Err()` for cancellation (`errCancelled`). Content search reads only
regular files through `os.Root.OpenFile` with `O_NOFOLLOW | O_NONBLOCK |
O_CLOEXEC`, checks `Stat` for a regular file, limits reads to 8 MiB plus one
byte, rejects binary content by probing the first 8192 bytes for NUL, skips
larger files and counts them in `contentSkipped`, and never returns or logs
file contents. `trash:` returns `errBadPath`. `search` is listed in
`cancelableCommand`. When the cleaned search root is `/` (the Everywhere
scope), the walk skips the top-level virtual folders `/proc`, `/sys`, `/dev`
and `/run` so a broad search does not traverse kernel pseudo-files.

`watchDir` and `unwatchDir` use one inotify descriptor per backend with
`IN_NONBLOCK | IN_CLOEXEC` and a single watch on the cleaned folder, replacing
the previous watch and closing the descriptor when stopped or on shutdown.
Events are parsed from the fixed 16-byte headers without unsafe pointers,
touched names are bounded to 128 per event, and unsolicited `dirChanged`
lines carry only the watched path, bounded names and two booleans; they are
written under the existing output mutex so lines cannot interleave with
replies. `watchDir` refuses `trash:`, non-directories and unreadable paths
with the new pinned `errWatch` / `msgWatchFailed`. The frontend ignores watch
failures in the notice, falls back to manual Refresh against an older backend
(`unknown_command`), and forgets only touched thumbnail entries on change
events. No file contents are read or sent by the watcher.

Verified: `cd backend && go test -count=1 ./...` (including
`TestSearchNameRecursive`, `TestSearchTypeFilter`,
`TestSearchSizeAndDateFilters`, `TestSearchContent`,
`TestSearchDoesNotFollowSymlinks`, `TestSearchRootSymlink`,
`TestSearchTruncatedAtLimit`, `TestSearchRejectsBadRequests`,
`TestSearchCancelled`, `TestSearchThroughHandler`,
`TestSearchSkipsVirtualDirsAtRoot` and
`TestDirWatcherReportsChanges`, `TestDirWatcherReplacesWatch`,
`TestDirWatcherUnwatchStops`, `TestDirWatcherRejectsBadPaths` and
`TestServeSendsDirChangedEvents`), `go test -race -count=1 ./...`,
`go vet ./...`, all `node quickshell/lib/*.test.mjs` tests (23 passing),
every `tests/*.sh` script passing, and `tests/tabs.sh`, `tests/search.sh`,
`tests/live-refresh.sh` and `tests/settings-and-menu.sh` passing with
`LITHIC_DESIGN=material`, `adwaita` and `fluent`. Hand-test is pending.

### 2026-12-16, FHS sandbox resolves packaged library alternatives

Ubuntu's FFmpeg and FFprobe depend on `libblas.so.3`, whose system link resolves
through `/etc/alternatives`. The FHS sandbox now bind-mounts that directory
read-only, so trusted system library links resolve while the decoder still
gets no writable host paths. The Nix sandbox continues to expose only its
declared store closure. `TestFHSAlternativesAreReadOnly` guards the mount mode.
Verified with `cd backend && go test -count=1 ./...`,
`go test -race -count=1 ./...`, `go vet ./...` and
`go test -count=1 -run '^TestSandboxIsolation$' -v ./...` on the local system.
The Ubuntu CI run on `7abffbc` confirmed the missing library link; the fix is
now hand-tested through `./run.sh`; the maintainer reports the video check
passed, and the app log showed no media errors. CI on `c473df0` resolves the
library but FFmpeg and FFprobe still exit with `SIGSYS` (159). The allowlist
has not been widened without knowing the exact syscall. The first strace rerun
could only report a kill because the production filter uses `KILL_PROCESS`.
The failure-only rerun sets `RYOFILES_SECCOMP_DIAGNOSTIC=1`, so the test helper
swaps that one filter's default action to `TRAP`. It still blocks the syscall
but exposes `si_syscall` to strace. Ordinary tests and the production filter
remain `KILL_PROCESS`; `TestSeccompDiagnosticFilterTrapsUnlistedCalls` guards
both actions. Verified locally with the full backend suite, race suite,
`go vet` and `TestSandboxIsolation`. CI also reported a surviving child in
`TestSandboxTeardownKillsDescendants`; the focused test passes locally. Both CI
findings need a rerun. The teardown assertion now prints matching process
command lines on failure to show what survived.

### 2026-12-16, refuse the media decoder memory-lock request

The failure-only trace on `a92a600` reports `mlock` for both FFmpeg and
FFprobe. The filter returns `ENOSYS` for `mlock`, as it already does for a
library's NUMA probe. The kernel still does not execute the call. The policy
test checks that `mlock` yields the specified error and that `mlock2` and
`mlockall` still terminate the decoder. Other unlisted calls still use the
default kill action. Local backend and race suites, `go vet`, isolation,
video metadata and thumbnails passed. The maintainer hand-tested the preview
with a fresh screen recording. CI confirmation on the affected runner is
pending.

### 2026-12-16, confirm the sandbox child started before testing teardown

The CI run on `a92a600` also reported surviving Bubblewrap and shell processes.
The startup check could match the launcher itself because it carried the
probe marker in its arguments. Both the real and the control probe now wait
for a file written by the forked child before cancellation. This checks
teardown of an initialized sandbox. Cancellation during Bubblewrap startup
remains open (OB-037). Local backend and race suites and the isolation probe
passed. The teardown and control checks passed 20 consecutive runs.

### 2026-12-16, release tarball install and checksum-verified updates

Release packaging builds `ryofiles-<VERSION>-x86_64.tar.gz` plus a `.sha256`.
`package.sh --tarball` stages the launcher, lock helper, QML, backend, updater,
`VERSION`, licenses and icon under one `ryofiles-<VERSION>/` directory, and
`packaging/install.sh` copies that to `~/.local/share/ryofiles` with two
renames, links `~/.local/bin/ryofiles` and writes the desktop entry. The
launcher exports `RYOFILES_INSTALL_ROOT` and no longer forces
`RYOFILES_AUTOUPDATE=0`. Pull requests run the Go and Node tests with a
read-only token. A push to `main` that changes `VERSION` runs the same tests,
then publishes a draft release only after both assets upload
(`.github/workflows/release.yml`); the release job alone receives write access
and skips when the tag already exists. Every 0.x release is marked as a GitHub
pre-release and titled
`Ryofiles <version> (pre-alpha)`; the intended first one is `v0.36.0`, and
`v1.0.0` would be the first normal release.

The updater was rewritten from git fast-forward to release download. It is
the only network code and stays out of the backend. Gates:

- `https` only, GitHub hosts only (`api.github.com`, `github.com`,
  `objects.githubusercontent.com`, `release-assets.githubusercontent.com`),
  port 443 with every redirect re-checked and at most five hops; API 20 s and
  1 MiB, checksum 8 KiB, archive 256 MiB and 5 min. The JSON answer is read
  with the standard decoder and never executes.
- the tag must be `vMAJOR.MINOR.PATCH`; a draft is refused, while a
  pre-release is accepted because every 0.x release is one. The updater reads
  the release list and picks the highest version, since GitHub's
  `/releases/latest` hides pre-releases. Non-version tags are skipped. The
  asset names must match `ryofiles-<version>-<arch>.tar.gz` and its
  `.sha256`; the checksum must be 64 hex digits, name the archive, and match
  both the downloaded byte count and SHA-256. A mismatch changes nothing.
- extraction accepts only regular files and empty directories: no links,
  devices, absolute names, `..` or NUL, one `ryofiles-<version>/` top
  directory, at most 12,000 entries, 512 MiB of file data and 528 MiB total
  decompressed input including metadata and padding, `O_EXCL` writes and fixed
  0644/0755 modes from the entry kind rather than the header's.
- the staged tree must carry `bin/ryofiles`, `VERSION`,
  `quickshell/shell.qml`, the backend and the updater, executable where
  needed, and its `VERSION` must equal the release. Only then are two renames
  performed; the old tree stays whole until the new one answers and is
  restored on any failure.
- `RYOFILES_INSTALL_ROOT` or the updater's own standard-layout position must
  name a real release tree; a source checkout reports `source_build`. The tree
  must also sit strictly inside the running user's home or data directory and
  be owned by that user, so a distro package's `/usr` reports
  `system_install` instead of being renamed away, even by a root process. NixOS
  (`/etc/NIXOS`) is refused, and a parent directory without write permission
  reports `not_writable` instead of attempting a swap.
- the apply lock and the 0600 state file stay in `$XDG_RUNTIME_DIR`; apply is
  detached and the surviving frontend acknowledges the handshake. The window
  polls every 30 minutes (GitHub's anonymous API allows 60 requests an hour),
  waits for running operations, and calls `Quickshell.reload(true)` after a
  successful swap so the new QML runs.

The old commit-signature gate and `RYOFILES_UPDATER_REQUIRE_SIGNATURES` are
gone with git mode. Trust is now the GitHub release account over TLS; the
checksum covers corruption, not a malicious release.

The archive cap also covers decompressed metadata and trailing data, and a
directory header with a payload is refused before extraction can discard it.
This closes paths around the regular-file byte counter through PAX records,
archive padding or a directory member. `TestDirectoryDataInArchiveIsRefused`
and `TestUnpackBoundsTotalDecompressedArchive` cover the malformed directory
and expanded-size cap.

Verified: `gofmt -w updater/unpack.go updater/updater_test.go`, `cd updater &&
go test -count=1 ./...` (local HTTP release fixture,
checksum mismatch, traversal archive, symlink and data-bearing directory
archives, missing asset, injected swap failure, lock, URL gate, per-user tree
guard, newest pre-release choice, draft skipping and version ordering),
`go vet ./...`, `gofmt`, `node quickshell/lib/update.test.mjs`,
`./package.sh --tarball`, unpacking that real archive with the updater's
extractor and `verifyTree`, and `install.sh` into a scratch `HOME` and
`XDG_DATA_HOME` (tree, launcher symlink and desktop entry). The maintainer
hand-tested the 0.13.0 archive checksum, install, launch and folder browsing,
then hand-tested the 0.36.0 archive checksum, scratch install, launch and
version display. The live release update still needs a published first tag.
The workflow permission change was checked with `git diff --check`; its
pull-request run is pending publication of this branch.

Residuals: the release account can still publish code that runs as the user;
the checksum is hosted beside the archive; the release build is neither
reproducible nor signed; and the download-plus-swap path is not exercised
against a real GitHub release until the first tag is published.

### 2026-12-16, optional desktop icon watch

The default per-user install copies four local SVGs and picks the current
design once. Only `./install.sh --adaptive-icon` enables a
[systemd user path unit](https://www.freedesktop.org/software/systemd/man/latest/systemd.path.html).
It starts a short-lived helper at login and on changes to
`ryoku/shell.json`. The installer checks the user manager's directories
before enabling it. The helper runs as the user with `NoNewPrivileges` and
uses the session's trusted tools. It reads just the design choice through
`jq`. Only four fixed names can reach the icon path and substitution.

The helper skips missing, symlinked or non-owned launchers, custom icons
and missing artwork. It replaces only the known
[`Icon` key](https://specifications.freedesktop.org/desktop-entry/latest/recognized-keys.html)
in the main group of the user's `ryofiles.desktop` by atomic rename.
For direct app ID lookups the helper also creates a relative
`ryofiles.svg` link in the user's icon directory. It only replaces a link
to one of the four known filenames. A regular file or unrelated link at
that location is preserved. No links are added to the release archive.
The [Quickshell AppId](https://quickshell.org/docs/v0.3.0/guide/advanced/#appid)
stays `ryofiles` across style changes. The user's launcher,
icons, helper and units live outside the in-app update tree. The watch does
not write Ryoku settings, start Ryofiles or contact the network.

`tests/app-icon.sh`, `tests/licensing.sh`, `./package.sh --tarball`,
`systemd-analyze --user verify ryofiles-icon.path ryofiles-icon.service`,
`go test -count=1 ./...` in both Go modules and
`node --test quickshell/lib/*.test.mjs` passed. A scratch install with a
missing SVG failed before swapping trees. The complete archive passed
`sha256sum -c` and launched under headless Weston. A local Quickshell
probe saw all four desktop entry changes through a disposable path watch.

### 2026-12-16 Testing releases from unstable

GitHub locks `main` at `bbc710e`. The default branch, `unstable`, requires a
pull request and a passing, up-to-date `test` check. A version change there
can publish a pre-release only after testing. Pull request jobs keep
read-only repository permissions. The publishing job refuses to reuse a tag
or draft for a different commit and keeps new releases in draft until both
assets are attached.

`actionlint .github/workflows/release.yml` and `tests/release.sh` passed.
The latter used a disposable local remote to verify branch selection, version
validation and that the helper never pushed to either protected branch.
The updater still accepts numeric pre-releases. A separate stable update
channel is needed before stable promotion.

### 2026-12-22, data loss in moves, replace, names and eject

A full scan of the backend found four ways to lose data without an attacker:

- a move across filesystems deleted the source tree by path after the copy,
  including files written there meanwhile. It now removes only entries whose
  size and time still match what it copied, after a `syncfs`.
- Replace could trash a folder that contained the source of the same move.
- a name with invalid bytes arrives from JSON as U+FFFD and could match
  another file. Paths holding U+FFFD are refused.
- eject checked the partition, not the drive, so it could power off the drive
  that holds `/`.

The request limit is now 4 MiB and 16384 clipboard paths, still bounded, so a
large selection is not refused. `backend/dataloss_test.go` covers each one and
was seen to fail without its fix. The updater also refuses an install root
whose folder name does not start with `ryofiles`, since the swap replaces the
whole folder.

### 2026-12-22, a folder from the command line

`ryoku-ryofiles-lock` takes one path after `--` and makes it absolute. The
first launch reads it from `RYOFILES_OPEN`, a later one receives it over
Quickshell's per-user socket. The app only accepts an absolute path and only
lists or selects it, through the same backend checks as a typed path. It never
opens a file. `tests/open-folder.sh` covers both ways in.

### 2026-12-23, the text reader and larger previews

`readText` returns the content of a file to QML for the first time, so it is
held to these rules:

- The path goes through the same checks as every command. The file is opened
  without blocking and must be a regular file, so a pipe or a device never
  hangs the backend. At most 1 MiB, 20,000 lines and 2,000 characters a line
  are read, and the request can be cancelled.
- Bytes that are not text are refused. Control and bidirectional marks become
  U+FFFD, so a file cannot reorder what its reader sees.
- Highlighting is a linear lexer in Go with no regular expressions and no
  subprocess. `FuzzHighlightKeepsTheText` proves the pieces always join back
  to the text (983,298 runs), and hostile input stays under the test's limit.
- QML escapes every piece before it becomes rich text (`lib/reader.js`), so a
  file cannot bring markup of its own. Only the palette and the desktop's own
  font reach the markup.
- A link opens only when clicked, and only `http` and `https`. Nothing is
  fetched. A picture in a page is a local file under the same path rules and
  goes through the thumbnail sandbox like any other.
- No content is logged or stored.

Previews may now be up to 1024 pixels (512 before). They come from the same
decoders under the same caps. Verified with `go test ./...`,
`node quickshell/lib/reader.test.mjs` and `tests/preview-pane.sh`.

### 2026-12-23, a look into a folder for its icon

New backend command `peekFolder`: one path in; the number of visible entries
and the paths of the first three pictures out. It reads names only, at most
513 of them, and opens no file in the folder.

- The folder is opened with `O_NOFOLLOW` and refused when it is a link, not a
  folder, or on another file system than its parent, so drawing an icon cannot
  mount an automount point or wake a network share.
- The pictures it names go through the existing thumbnail command and its
  sandbox. The reply is validated in `protocol.js`: absolute paths, three at
  most. A failure draws a plain folder and says nothing.
- Text tiles use the existing `readText`, 24 lines, asked only for tiles near
  the screen.

Verified with `go test -run TestPeekFolder ./...` (links, files, `/proc`, a
missing path, a folder past the limit) and `protocol.test.mjs`.

### 2026-12-23, shapes of pictures and what Home says

Two new backend commands, both read-only.

`shapes`: at most 256 paths in, their width and height out, so rows of pictures
can be laid out before any is decoded.

- Each path goes through the same checks as every command. Files open without
  blocking and must be regular, so a pipe with a picture's name cannot hold
  the reply up.
- Only Go's own header readers see the bytes, behind the signature check and
  `safeDecode`, and at most 1 MiB of a file. No C decoder runs and no pixel is
  decoded. A file nobody can read is 0 by 0 and keeps a plain shape.

`overview`: one folder in; the size and free space of its disk out, with the
count and size of what has not changed there for 30 days.

- It reads names, sizes and dates of at most 4096 entries, opens no file and
  enters no folder. Hidden names are left out. It also names the six entries
  that changed last and the eight largest old files, as path, kind and number.
- Home shows the paths through the existing thumbnail command and its sandbox.
  What fills the disk comes from the existing `folderSize`, one folder at a
  time and at most every ten minutes.
- Home keeps one new setting on this computer, the last folder and file that
  were open (`leftOff` in `view.json`), beside the session that already holds
  them. Nothing is sent anywhere.

What is typed in the find bar is read by plain rules in `lib/ask.js`. It is
never run, and only becomes the fields the search command already checks.

Replies are validated in `protocol.js`. A failure of either command, or of
`peekFolder`, draws something plain and puts nothing in the notice. Verified
with `go test -run 'Shapes|Overview' ./...`, `protocol.test.mjs` and
`tests/home.sh`.

### 2026-12-23, pictures for the whole window, folder cards and the protocol's age

An opened picture was a preview of 1024 pixels at the most. `thumbnail` now
takes sizes up to 4096 for a picture that fills the window. The path of the
bytes has not changed: Go decodes a still that fits its caps, everything else
runs in the bwrap sandbox, and Qt only loads a PNG that Go has checked.

- Nothing is made larger than the source, so a small file cannot ask for a
  large result.
- Results over 1024 pixels lie in a cache area of their own, `view`, private
  like the others, with 64 entries and 256 MiB. One PNG there may be 48 MiB
  (4 MiB for tiles). The sandbox's file limit is twice the cap that applies.
  Memory, time and process limits are as before.
- Clearing the cache and changing a file clear that area too.

`peekFolder` returns up to three entries of any kind, as a path and a kind from
the fixed list, where it returned pictures only. It still reads names alone, at
most 513, behind the same `O_NOFOLLOW` and file system checks. The window reads
the first lines of a text file through `readText`, and only once the pointer is
on its folder. `protocol.js` checks each card. After the first 512 entries it
counts the names of up to 9,488 more, so a card says 900 and not "512+"; those
names are not kept and no file is asked about.

A search that asks only for a date leaves out folders that tools fill: known
names such as `node_modules`, and any that holds a `CACHEDIR.TAG`. The mark is
looked up with `lstat` and never opened.

`ping` answers with the number of the protocol. The window asks it before
anything else, so new window files never talk to a process that is older than
they are: it is started anew once, and if it stays old the window says so.

Verified with `go test -run 'View|Reduced|PeekFolder' ./...`,
`protocol.test.mjs`, `tests/old-backend.sh` and `tests/layout.sh`.

### 2026-12-23, a drag through a change of the list

Any new list of the open folder ended a drag, so a folder that something was
writing to could not be dragged from. A watched change now waits until the drag,
the drop menu or the selection box is done. A list that still arrives ends the
drag only if a dragged path is gone from it. The rest is as it was: the paths
come from this window's own selection, the choice in the drop menu compares them
with the selection once more, moves need Move Here, and drags out offer copies.

Verified with `tests/file-gestures.sh`, which changes the folder in mid-drag.

### 2026-12-23, drops without a question, and covered secrets

A drop inside the window on the same disk now moves at once. The rule that made
it ask was there because a move could lose files; since then a move never
replaces anything without the conflict question, and Undo puts it back. Before
it runs, the backend tells the disk of every dragged path and of the folder
(`stat` replies carry `disk`). Anything else asks as before: another disk, an
error in one of the stats, Alt held, and every drop that comes from another app.

A preview can be seen by whoever looks at the screen, or by a shared one.
`readText` now answers the form `secret`, without a single word of the file, for
key files, `.env` files, VPN profiles, credential stores and settings that hold
a password or a token (`backend/secret.go`). Only a request with the mode
`reveal`, which the button in the large view sends, gets the words. This hides
words from a glance. It is not a protection against a program of the same user.

Verified with `TestSecretsStayCovered`, `lib/drop.test.mjs` and
`tests/file-gestures.sh`.

### 2026-12-23, saving a text

The backend can now write into a file of the reader: `saveText`, sent only by
the save key and button of the drawer. `editText` gives the words together with
a stamp (inode, size, time of the last change). `saveText` writes only
if the file still has that stamp. Otherwise it answers `changed`, and only the
reader's own choice sends the mode `force`.

- Regular files only, opened without following a link swap, at most 480 KiB.
  A text with a NUL byte, broken UTF-8, mixed line ends or a very long line is
  refused, because it would not come back byte for byte.
- The new text goes to a private temporary file beside the old one, is flushed,
  gets the old mode and takes its place by a rename. A file with several names,
  extended attributes or another owner, or in a folder that cannot be written,
  is written in place, since a rename would lose those.
- A covered file (above) needs `reveal` for `editText` as well. `inkText` colours
  the words it is sent and touches no file.
- Nothing of the text goes into a log, a message or the session file.

Verified with `edit_test.go` and `tests/text-editor.sh`, which compares the files
on disk byte for byte.

### 2026-12-23, archives

`listArchive` and `extract` read archives with libarchive's `bsdtar` and `bsdcat`,
C code on hostile bytes, so both run only in the decoder sandbox (hard rules 4
and 5): pinned binaries, no network, a cleared environment and the archive as
the one input. The listing has no place to write at all.

- `extract` can write into one place: a new folder `.ryofiles-<random>`, mode
  0700, beside where the result goes. Only a whole result is renamed out of it,
  without replacing anything, and the folder is removed in every other case.
  Owners, setuid bits, ACLs, extended attributes and file flags of the archive
  are not taken over. Names with `..` and paths through links are refused by
  `bsdtar`, and there is nothing else in the sandbox they could reach.
- The unpacker gets its own limits (`sandboxLimits`) and a few more system calls,
  all of them about names and modes of files (`unpackSyscalls`). The thumbnail
  decoders keep the list they had.
- An archive that unpacks to far more than it is stops before it fills the disk:
  256 MiB, or a fiftieth of a small disk, always stay free.
- A password goes to the tool's standard input, never into an argument, a log, a
  message, the session or the undo history. A redo asks for it again.
- `compress` is Go's own zip and tar on the reader's files. Links stay links, and
  a tar holds no user or group names.

Verified with `archive_test.go` (round trip, `..` and links that lead out,
folders nobody may write in, locked and broken archives, a stop halfway, names
that are taken) and `tests/archive.sh`.

### 2026-12-23, git

A repository can name programs in its own files: hooks, filters, a diff or a
file watcher, a signing tool. Looking into a downloaded folder must start none of
them, and the backend must stay without a network.

- What the window asks by itself (`gitStatus`, `gitDiff`) runs the pinned `git`
  in the sandbox: no network, a cleared environment, the repository and its git
  folder read-only, a limit on time and memory. The settings of the system and
  of the reader are left out, but for the ones about line ends and the list of
  ignored files. If the sandbox is missing there is no git, never one without.
- A repository of another user is not opened, as git itself has it, and neither
  is `/`. Every name from the window must lie inside the repository, and git
  takes it as a name, never as a pattern (`GIT_LITERAL_PATHSPECS`).
- `gitAdd`, `gitDrop`, `gitCommit` and `gitUncommit` write, as the reader, and only
  after a click. Before, the backend looks for all the programs the repository
  would start and answers with their names and nothing done. The window asks, for
  each repository once, and only then sends the mode `trust`. Transport is off
  there too (`GIT_ALLOW_PROTOCOL=none`), and git never asks for a password.
- Names and words go to git's standard input, not into arguments. The words of a
  check that refused are bounded, plain text, and no error message of ours.
- Lines of a difference go through the same cleaning as the text reader, so
  marks that turn the order of the words around are visible signs.
- `gitUncommit` moves only the branch, and only if the named commit is still the
  last one and no remote branch holds it. Files are never touched.
- One more folder is watched: the one git keeps its state in.

Verified with `git_test.go` (`TestGitRunsNothingUnasked` plants a hook, a filter,
a file watcher and a diff tool, and none of them runs; names that lead out;
linked work trees) and `tests/git.sh`.

### 2026-12-23, the shelf

- The shelf is a list of paths in the settings file, at most 500, each checked
  like a pinned place when it is read. It opens and copies nothing by itself.
- A move may now act on files that are not chosen in the open folder: only on
  those that lie on the shelf. A drag of anything else still has to match the
  selection. The backend checks every path again and never overwrites.
- `stat` says of a plain file what the listing would (`type`), by its name alone.

Verified with `shelf.test.mjs` and `tests/shelf.sh`.

### 2026-12-23, a second folder

- `watchBeside` keeps one more inotify watch, with the same checks as
  `watchDir`; an empty path ends it. No other command is new.
- A move may act on what is chosen in the second folder. The dropped paths must
  be exactly that choice, or the one of the open folder.

Verified with `TestServeWatchesTwoFolders` and `tests/beside.sh`.

### 2026-12-23, many new names

- `renameAll` takes up to 16384 paths and as many names. Every name passes the
  check a single rename has, so it cannot lead out of its folder. The folders
  are opened first, without following a link, and each step is a rename on that
  handle that never replaces a file.
- A name one item gives up may go to another. In a ring one item waits under a
  hidden random name. When a step fails the ones before it are undone; if that
  fails too, the message says that the folder has to be looked at.
- The pattern to find is a regular expression of the reader's own, run in the
  window over names only.

Verified with `TestRenameAll`, `TestRenameAllIsAllOrNothing`, `names.test.mjs`
and `tests/names.sh`.

### 2026-12-23, what fills a folder

- `space` and `copies` only read. Both walk down from one folder, follow no link
  and stay off other mounts. `space` asks for sizes and opens no file. `copies`
  opens files of 1 MiB and more that have the same length, without following a
  link, only if they are plain files, and hashes them with SHA-256 in memory. No
  hash is kept or shown.
- Both can be cancelled, and are when the drawer closes. They tell at most 200
  parts, 60 large files and 200 groups of copies.
- Taking a file away from there is the ordinary move to the Trash.

Verified with `TestSpace*`, `TestCopies*`, `protocol.test.mjs` and
`tests/space.sh`.

### 2026-12-23, branches, a file inside an archive, files under another name

- `gitBranches` reads the names of the branches in the sandbox, like `gitStatus`.
- `gitSwitch` and `gitBranch` run `git switch` as the reader, after a click. They
  look for the programs of the repository first, as a commit does; the hook
  `post-checkout` and the `smudge` side of a filter are among them now. A name may
  not begin with `-`, is at most 200 bytes and has to pass `git check-ref-format`.
  Submodules are left alone, no option that throws changes away is ever passed,
  and a branch that is only known from a server is made from what is already
  here: nothing is fetched.
- `lookInto` takes one file out of an archive through the same sandbox and limits
  as `extract`, into `ryofiles/looks/<random>/` in the cache, mode 0700. Only a
  plain file is handed on, never a link, and it gets the mode 0400. The folder is
  locked (`flock`) while its backend runs. It is removed when the window closes,
  and one that a killed window left is removed by the next start.
- A password for that takes the way it has for `extract`.
- `alike` takes the paths of files the window compares and reads only plain files
  of the same length, without following a link. It tells which are the same and
  shows no hash.
- `space` counts a part of the same disk mounted elsewhere (a btrfs home) in, but
  no snapshots and nothing twice. It still stays
  off other disks and off what is no real disk.

Verified with `TestGitBranches`, `TestLookInto`, `TestAlikeAmong`, `TestOtherDisks`,
`tests/git.sh`, `tests/archive.sh` and `tests/beside.sh`.

### 2026-12-24, kept searches and workspaces

- `kept.json` beside the settings holds what the reader keeps under a name: at
  most 1 MiB, at most 60 of a kind. It is read as far as it goes: a broken file,
  a wrong shape or a name that is not text is nothing, never an error and never
  a command. Kept words are shown as text only. A file that says more than was
  understood, damaged or from a newer window, is copied to `kept.json.old` before
  the first change is written over it.
- A kept search is read back through one tolerant function: the line, the names
  and the filters are cut to fixed lengths, a folder has to be an absolute path,
  and a scope that is not known is "here". Its folder is asked with `stat` before
  it is used, and when it is gone the window says so and does nothing else.
- A kept workspace is read back through the same path checks as the session file
  and the shelf (absolute, no NUL, at most 500 paths). Folders that are gone are
  left out and counted, never made, and the open window is not touched when none
  is left. Opening one runs no search and no command; no backend command is new.

Verified with `kept.test.mjs`, `search.test.mjs`, `session.test.mjs` and
`tests/kept.sh`.

### 2026-12-24, pausing running work

- `pause` and `resume` name a running or waiting job by the `cancelId` it was
  sent with, like `cancel`. Only copy, move, extract and compress say yes; any
  other job answers no and is left alone. A paused job gives up its place in the
  long pool and waits for one again when it goes on, so paused work never holds
  up other work.
- Extract runs `bsdtar` in the sandbox. To stop it, SIGSTOP and SIGCONT go to
  the process groups led by descendants of the sandbox launcher we started,
  found by reading `/proc`. The group of the backend itself is never signalled,
  and nothing is signalled once the launcher has been reaped, so a reused pid
  cannot be hit. No command or path is built from a name.
- Stop of a paused job always gets through, ends the stopped tool and removes
  what was half written. A paused move across disks removes nothing at the
  source before every copy is done. When the window is gone (stdin ends), paused
  jobs end as if stopped. A job paused before its first step has not moved the file
  it replaces to the Trash yet. Known limit: a backend that is killed (SIGKILL, power
  cut) while it unpacks leaves its hidden `.ryofiles-*` folder behind. It is not
  swept later, since a name is no proof of whose folder it is.
- A window beside an older backend gets `unknown_command` for its first `pause`
  and hides the button; no error is shown.

Verified with `TestPauseHoldsACopy`, `TestPausedCopyCancelsClean`,
`TestPausedMoveAcrossDrivesKeepsTheOriginal`, `TestPauseFreezesTheSandboxedTool`,
`TestPausedJobEndsWhenTheWindowIsGone`, `protocol.test.mjs`, `tests/pause.sh`
and `tests/old-backend.sh`.

### 2026-12-24, recipes and pictures made smaller

- A recipe is a few steps kept in `kept.json`, a file anybody may write. It is
  read back by `recipe.js`, which drops a step that is not understood, a path
  without a leading `/` or with `..`, a name with a slash or a control sign and
  a number outside its limits. There is no step that runs a program. Every step
  is an operation the window had already: rename, copy, move, compress, extract,
  trash and a new one, `shrink`. A recipe asks for `keep-both` when a name is
  taken, never `replace`, moves only on one disk and ends at the first step that
  fails. What it did is one entry in the history, and one Undo runs it backwards.
- `shrink` (apiVersion 5) takes `path`, `longest` (16 to 8192) and `quality`
  (40 to 95) and makes a smaller copy beside the picture, never over anything. The
  picture is opened without following a link and has to be a plain file of at most
  64 MiB and 64 megapixels, of a type its magic bytes agree with. A still that fits
  the preview caps (2 megapixels, 1 for JPEG) is decoded in process by Go's own
  decoders; any other goes to the same ffmpeg sandbox the previews use, asked for
  the size it is to get and never more than 4096, and what comes back is a PNG that
  Go checks and decodes in full. If the sandbox cannot start the picture is refused,
  never decoded without it. The copy holds only pixels, no EXIF, place or colour
  profile. It is written under a hidden random name in the same folder, synced, and
  put in place with a rename that cannot replace; a stop or a failure removes it.
  It has the access and the date of the first picture, as a copy has. The folder may
  be reached through a link; it is resolved once and then opened without following
  any. A JPEG without its end mark is refused, since the decoder would fill in the
  lost part with grey and call it done.
- `copy` and `move` without a conflict choice take `name` as well, checked like the
  name of a rename: the item lands under it or is refused. Undo uses it to give a
  file the name back that it lost where its own was taken.
- New words on the wire, all fixed: a size or a quality out of range, a picture that
  is too large, and a type that cannot be made smaller.

Verified with `TestShrink*`, `recipe.test.mjs`, `history.test.mjs`,
`protocol.test.mjs` and `tests/recipe.sh`.

### 2026-12-24, after the test users

- The name that `copy` and `move` take for an undo may be one a rename would refuse,
  such as a blank or `a\b.txt`, since the file had it before. It still has to stay in
  the folder: not empty, not `.` or `..`, no slash, no NUL, at most 255 bytes, and only
  where nothing is replaced.
- `no_folder` is a new error code of `listDir` for a folder that does not exist. It says
  nothing that `not found` did not say. The window then lists the nearest folder above.
- The settings of the window moved from `view.ini` to `view.json` in the same folder,
  written whole through a file beside it. The old file is read once and stays.

Verified with `conflict_test.go`, `ob009_test.go`, `tests/live-refresh.sh` and
`tests/disk.sh`.

### 2026-12-26, file jobs

A model may now ask for changes through `ryofiles --ask mcp`. It gets read-only
tools only: a tool looks or keeps a plan (0600, `$XDG_STATE_HOME/ryofiles/jobs`),
and `ask apply` is run by the person's yes, once, within 15 minutes, after every
file is checked again. Plans stay below the home folder and the person's drives,
out of the Trash and hidden files, never rename, move or trash a standard folder
or a folder that holds a mounted drive, never write over a name and never delete.
The large selection is read only from a file of the person's own below
`$XDG_RUNTIME_DIR/ryofiles/`. File names reach the model as data; a tool never
reads out what a file says. Proof: `go test -count=1 -run 'Job|Rename|Ask' ./...`.
A job is locked while it runs, also by the `gio` it started, so an undo right after a
crash waits for the Trash to settle. Still trusted: any process of the same user can
run `ask apply` itself.

### 2026-12-26, smaller copies

`files_smaller` makes copies small enough to send. The decoders and encoders
are the sandbox's as before: no network, one input file, one folder to write
in, the same seccomp lists. Two limits are longer for this job alone: 4 GiB of
address space, since libx264 does not start in 1 GiB, and 8 hours of CPU,
since a long film takes that. The output file cap is the size asked for plus
1 GiB for the notes of a first pass. A run stops when its job is cancelled.

Ghostscript (`/usr/bin/gs`) is a new pinned tool, used only here, for PDFs.
It reads untrusted files with a large parser that has had escapes before, so
it runs only in that sandbox, with `-dSAFER`. It is not a dependency: without
it, and in the Nix build, PDFs are not made smaller. The FHS sandbox also
binds `/etc/ghostscript` read only.

### 2026-12-26, files_find reads documents

`files_find` (`backend/job_find.go`) looks into documents for words a person
describes. PDFs are parsed by the pinned `pdftotextBin` inside the decoder
sandbox, with no output directory and at most 1 MiB of its output kept. Office
files are read in the backend with Go's `archive/zip` and `encoding/xml`, both
memory safe, with limits on file size, entries, parts and unpacked bytes, so a
zip bomb costs 4 MiB. Files are opened through `os.Root` with `O_NOFOLLOW`,
links are skipped. No answer quotes a file, but it does say which of the words
asked for a document holds, 20 at a time and without a yes from the person. An
independent review showed that this could spell out a text, because the start of a
word counted too. Now only whole words count, and what hangs together with a digit
in it counts only in full (`standsAlone`). Left: whole words can still be guessed,
so a four-digit number takes at most 500 calls.

Files that sound like a secret are never opened (`soundsSecret`: password, PIN, key,
login, wallet and the like, in the name or a folder above, in about 25 languages).
Others are read here and dropped when they show one (`keepsSecret`, `showsSecret`).
This is a net with holes: a password in a text that does not call it one is not
recognised. The window's own cover (`keepsSecret`) is unchanged. Tests:
`job_find_test.go`, `job_private_test.go`.

### 2026-12-26, the Trash of sticks and shared drives

An independent review found that a Trash job on a FAT or exFAT stick could not be
undone. `trashRoots` asked for mode 0700, which such a drive cannot keep, and it did
not look into the shared `$mount/.Trash/$uid` that was pending since 2026-12-03. Now:

- On FAT and exFAT (`statfs`), a `.Trash-$uid` of this user counts when group and
  others may not write. Everywhere else it still has to be 0700.
- `$mount/.Trash/$uid` counts when `.Trash` is a real directory with the sticky bit.
- The Trash view, restore and delete use the same list, so they see these items too.
- `files_trash` is refused, in the plan and again before it is done, where gio would
  use a Trash that is not in that list (`trashInSight`). When gio took a file and it
  is not found afterwards, no undo is offered.
- One Trash reached by two names, through a link at `~/.local/share`, is listed once.
- Undo no longer trusts inode numbers on FAT and exFAT, where they are given anew at
  each mount: name, size and date decide (`isIt`).

Tests: `job_proof_test.go`, and by hand in a virtual machine with real vfat, exFAT and
ext4 drives, unmounted and mounted again between job and undo.

### 2026-12-26, second review of the file jobs

- **A record on a stick could lead home.** Whoever had the stick before can write a
  file `holiday.jpg` into its Trash whose record says it came from
  `~/.config/autostart/evil.desktop`; Restore put it there. A record in the Trash of a
  drive now counts only when it leads back to that drive (`readTrashInfoAt`), for the
  view, Restore, Undo and file jobs alike, on every file system. Restore checks the
  real folder and its device once more, against links on the stick.
- **Names in a ring on FAT and exFAT.** Files with the same size and date that took
  each other's names could not be told apart after a cut, and undo called wrong names
  put back. Such a plan is refused (`swapsAlike`). Files that differ, and rows of
  names, are told apart; every stop of a job and of its undo was tried on both.
- **Documents are opened only after the person's yes** (`job_documents.go`), asked for
  by the backend and not by what a model is told.
- **The account's name left in `structuredContent`.** Every place a tool answers with
  now goes through `placeName`, in one spot for all tools (`runTool`).
- `listTrash` no longer reads the records: 5,000 on a slow stick took 24 seconds.
  `stat` answers `originalPath` for up to 100 paths at a time.
- Known: FAT keeps no owners, so another person's `.Trash-$uid` with the same number
  shows as one's own.

Tests: `job_proof_test.go`, `job_documents_test.go`, `job_private_test.go`,
`tests/slow-trash.sh`.

### 2026-12-27, thumbnails made from larger ones

`backend/rescale.go` makes a smaller thumbnail from a larger one of the same
file, in process, where a decoder process would start otherwise. What it
decodes is our own PNG from the private cache, after the checks of a cache hit:
opened without following a link, ours, 0600, and with the address, time and
size of the source in it. It is read through one handle, is at most the cap of
one cache entry and 1024 pixels a side, and goes through `safeDecode`. Whatever
fails is a miss, and the source goes to the sandbox as before. An entry made
this way is marked and is never the start of another. Small stills never come
here: the Go decoders read them again under their caps.

Verified with `go test -count=1 ./...` and `go test -race -count=1 ./...` in
`backend/`. `rescale_test.go` covers an entry of another version of the file,
one readable by others, one cut short, both caps, and a cancelled request.

## Still open after the 2026-11-29 pass

- inotify watches only the folder currently open (not Trash or subfolders);
  an edit elsewhere invalidates its thumbnail on the next visit or search
  refresh.
- a persistent sandboxed decoder worker instead of one process per file,
  which would address the speed concern without weakening isolation.
- a real independent security review before the app is proposed upstream. The
  packet in `docs/security-review-v0.15.0.md` lists the scope, commands and
  findings format.
- `ryoku-summon` still resolves through `PATH` in the launcher chain. Its
  install path is not stable enough for a portable desktop file, and its own
  `ryoku` lookup is shared desktop code outside this app (OB-018 residual).
- `QML_XHR_ALLOW_FILE_READ` remains process-wide for Lithic startup and is
  guarded against untrusted QML paths rather than removed (OB-015).
- the icon index runs `ryoku-shell icons` through `PATH` from QML
  (`quickshell/Singletons/Icons.qml`). Like `ryoku-summon`, it is outside the
  threat model because the session is trusted, but it is not pinned.
- `gio trash --empty` was not exercised against a removable volume's
  `.Trash-uid` holding a symlink, the CVE-2026-111802 class, because the test
  would empty the real Trash. How GLib treats such a link is UNVERIFIED.
- the auto-updater trusts the GitHub release account over TLS; the published
  `.sha256` catches corruption or a partial download but not a malicious
  release, and releases are not signed or reproducible.
- the seccomp allowlist does not compile for arm64, because its shared list
  names x86_64-only syscalls. The flake builds only `x86_64-linux` until the
  arch split is fixed.
- in the Nix sandbox pdftoppm has no fontconfig configuration. A store
  `fonts.conf` in the closure would fix non-embedded PDF fonts.
