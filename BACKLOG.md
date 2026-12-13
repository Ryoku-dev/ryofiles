# ryofiles backlog

Ideas that are wanted but not yet scheduled. Nothing here is a promise and
nothing here has a version. When an idea becomes a commitment, move it into
`ROADMAP.md` as a version with a goal, a checklist and a "done means" line.

The rule still applies: a feature lands with a test or a measurement, not a wish.

## Information and viewing

- recursive file and subfolder counts for a selected folder, as an opt-in
  property so a huge folder does not block the UI
- preview pane with metadata such as EXIF, dimensions and duration
- zoom levels beyond the seven view-size steps in v0.13.0
- archive browsing as virtual folders for zip and tar
- system icon theme support through `image://icon`
- natural numeric sort so item2 comes before item10, stored with the other
  private view choices
- checksum tool: SHA-256 for selected files using Go's standard library,
  bounded reads with cancellation, copy to clipboard and verify a pasted hash
- manifest export: JSON or CSV listing of a folder with names, sizes and dates,
  hashes opt-in, chosen output path, never overwriting an existing file
- copy path and copy as URI: context menu actions that put the absolute path
  or the file URI on the system clipboard
- hidden files toggle on Ctrl+H, with the dot-prefix rule stated in the UI
- remember the size step, sort direction and hidden-files choice alongside
  the saved layout, List column count and Details column preferences
- tags, ratings and colour labels stored in sidecar metadata

## Archives and media

- Archive support: browse zip and tar as virtual folders, extract into a chosen
  folder without overwriting, and create archives, all in one feature. Parsing
  and extraction stay inside the bwrap sandbox with size bounds. Refuse absolute
  paths, `..` and symlinks that escape the destination. Add hostile-archive
  tests before the first release; the security log records the Ark
  path-traversal CVE. Format details need a primary-source check first.
- Image upscaling: call the shipped `waifu2x-ncnn-vulkan` binary with a fixed
  argv array, never with a shell string built from a path. Write a new file
  beside the source and never overwrite it. Report progress through the work
  panel and honour cancel. Video upscaling is a separate, frame-by-frame item.
  Check the exact command behaviour against primary docs before coding.

## Integrations

- LocalSend: send selected files to nearby devices and receive shared files
  into the current folder. Handoff goes through the LocalSend app or a small
  helper, because the Go backend must never contain network code. Needs a test
  proving the handoff and that no decoder runs unsandboxed.

## Navigation

- tabs, with several folders open at once
- split view
- add a folder to Places by dropping it on the Places heading
- reorder custom Places entries by dragging them (adding and removing from the
  file pane menu is v0.16.0)
- breadcrumb editing and a bookmarks view beyond the Places list (basic custom
  Places entries are v0.16.0)
- type-to-search and standard location shortcuts
- recent files and frequently used folders
- a Trash place beside Places
- devices that follow mount and unmount events live
- mount an available unmounted device from the Devices section
- safe eject for a removable device from the sidebar, after confirming that no
  work is using it

## File operations

- a real progress dialog for copy and move, with pause and resume (the sidebar
  work bar is v0.11.0; this entry is for the detailed dialog)
- conflict handling: skip, replace, rename or keep both
- trash with original-path metadata and restore. Since the merged Trash view,
  two items with the same name in different trashes show as two rows without
  a location detail; reading the `.trashinfo` records would show where each
  item came from and enable a restore action
- the merged Trash view sees mounted filesystems only; a trash on unmounted
  media appears once the media is mounted again
- bulk rename, create file or folder, duplicate and open-with chooser. New File
  and New Folder belong in the empty-space right-click menu; when a folder is
  right-clicked, creation can target that folder
- undo and redo for file operations. Offer them from the three-dot menu and
  both empty-space and item context menus, disabled when unavailable. Keep the
  current-session history in memory. Never claim permanent delete or Empty
  Trash can be undone; Trash undo depends on original-path restore support
- operation history for the current session only, with timestamps and repeat
  or retry actions; kept in memory so no paths are persisted to disk
- clipboard that survives across folders and tabs, plus file Copy and Cut
  interoperability with other desktop apps
- drag to move or copy selected files onto folders in the file pane, Places,
  tabs or split panes; accept drops from the desktop and other apps, and allow
  dragging files out of Ryofiles. Show the drop target and copy or move action;
  never overwrite silently. Dropping a folder on the Places heading pins it,
  while dragging a custom Place reorders it
- middle-click to open, rubber-band selection

## Search and organisation

- recursive search with filters for name, type, size, date and content
- saved searches
- duplicate finder: filter by size first, hash in bounded batches, honour
  cancel, group matches and never delete automatically
- filter and sort by more fields, with grouping by type
- disk usage and free space per place

## Desktop integration

- default-handler integration through `mimeapps.list`
- terminal here and drag to the dock
- reduced motion, contrast and tint like every Ryoku surface
- a Ryoku icon pack contributed as its own theme

## Private storage

- Locked folder: encrypt files with a vetted library such as age, derive the
  key from a password with a slow KDF, and keep the key only while unlocked.
  Store opaque filenames with encrypted metadata so other file managers cannot
  read names or contents. Decrypt into a private 0700 path and clean up on
  close. The Go backend stays network-free. Honest limit: another file manager
  running as the same user can still delete or rename the encrypted files, so
  this is read protection only.
- Protected vault: real delete protection through a root-owned store and a
  privileged helper installed by a system package. The helper owns the key,
  checks the password and mediates every read and write over a narrow IPC.
  Ryofiles gets no direct filesystem access. Deletion requires sudo or an
  explicit helper password check. Decoders remain inside bwrap and plaintext
  goes through a private fd or temporary mount. Needs a service unit,
  privilege-boundary tests and a review before it ships. Unscheduled until the
  standalone package and review gates exist.

## Settings

- add New Tab, Split View, Sort, Show Hidden Files, Refresh, Undo, Redo,
  Settings, Keyboard Shortcuts and About to the three-dot menu
- one app settings window opened from Settings in that menu, owned by Ryofiles
  rather than a page in the desktop Settings app
- view mode, List column count, Details columns and widths, size step, sort
  direction and hidden-files toggle in that window
- thumbnail controls in that window: refresh one preview and clear the cache,
  both with confirmation
- updates section in that window: a button that checks for and applies an
  update now, and the auto-update on/off switch, replacing the temporary
  per-launch update prompt. Until the window exists, a prompt offers each
  update with Update now or Later, and `RYOFILES_AUTOUPDATE=0` is the only
  full opt-out (maintainer decision, 2026-12-04)
- shortcut sheet in that window, listing the keyboard actions
- no Ryoku Settings page entry; settings live only in this app

## Correctness and safety

- editable basic file and folder permissions in Properties; do not elevate the
  whole app or change ownership as part of this feature
- filesystem change events through inotify, with cache invalidation on edit
- a persistent sandboxed decoder worker for speed
- chunked reads and lazy models for very large folders
- accessible names, keyboard focus and screen-reader labels
- design-preview parity checks

## Thumbnail performance

Measured 2026-12-01 on the 12 core dev box, cold cache unless stated. Warm is
always about 2 ms. Dolphin feels instant mostly because it reads the shared
freedesktop cache, which already had 3179 entries and covered 20 of 20 sample
wallpapers. Ryofiles keeps its own cache on purpose, so it does that work
again.

- 8 webp wallpapers: 70 ms/file with 2 decoders, 33 ms/file with 4
- 8 large jpg photos: 149 ms/file with 2 decoders, 111 ms/file with 4
- 8 tiny 16 px icons: 31 ms/file, so the floor is process startup, not pixels
- one 1080p HEVC video: 126 to 321 ms per file
- cache is capped at 1024 entries and prunes the oldest on every render. The
  wallpaper folder alone has 1447 files, so a revisit is cold again
- grid modes can show 288 px previews but `Backend.qml` always requests 128,
  and the cache key ignores size

Order of work, each its own change with a measurement:

1. raise the cache cap and prune by total bytes (about 512 MB) instead of entry
   count
2. raise concurrent decoders from 2 to 4
3. let a cache hit answer without taking a decoder slot
4. request previews for visible tiles plus a small margin instead of the whole
   `cacheBuffer`
5. persistent sandboxed decoder worker, which removes the startup floor. A
   security sensitive redesign, so it needs its own review
6. put the requested size in the cache key and request the real grid size

Done 2026-12-01: the cache is capped by bytes (512 MB) with an 8192 entry
backstop and prunes on a write budget instead of every render, a cache hit
answers without a decoder slot, tiles ask for the visible area plus one row,
and the request size is the real grid size with the size in the cache key.
Small stills now decode in process under fixed caps, thumbnails have their own
visible-first queue with six Go and six sandbox slots, and a cache hit streams
the PNG metadata instead of reading the whole file. Measured cold at 128 px:
the first 60 wallpapers in 1.3 to 1.8 s, 1456 wallpapers in 44 to 52 s, 1833
small pins in 18 to 21 s, and warm hits at 0.06 ms. At 288 px the first 60 take
1.1 to 1.4 s for wallpapers and 0.55 to 0.6 s for pins. Dolphin's Qt path is
still faster per large image at 3.1 ms per file.

Still open:

- persistent sandboxed decoder worker (item 5), the remaining gap for large
  images

Reading the shared KDE cache is not on this list. It would look instant, but it
means trusting pixels decoded by another process, which contradicts the rule
that Qt only loads PNGs Ryofiles generated. Revisit only with an explicit
decision and a full decode and re-encode in Go.

## Packaging

- signed releases and an update lane matching Ryotunes and Ryoport; the
  package layout and `VERSION` source are v0.15.0, but a packaged install
  still updates through the package manager
- network shares such as SMB and NFS
- an optional branding or identity pass after stable release
