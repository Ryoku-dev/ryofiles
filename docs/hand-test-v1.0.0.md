# Ryofiles v1.0.0 alpha hand test

Run this before the v1.0.0 alpha goes to testers. Date: 2026-12-15. Tick each
line, note what failed, and keep the notes with the release. Use a scratch
folder with files you can lose, plus at least one image (a JPEG with EXIF if
possible), one video, one audio file and one PDF. Devices need a removable
drive or a secondary disk. Check `docs/known-limitations.md` before marking a
line failed: a documented limit is not a bug.

## Install from the package

- [ ] `./package.sh` stages a tree under `dist/ryofiles-$(cat VERSION)/usr`
- [ ] `cmp LICENSE "dist/ryofiles-$(cat VERSION)/usr/share/licenses/ryofiles/LICENSE"` finds no differences
- [ ] In **⋮ → About Ryofiles**, the version matches `VERSION`. **View license** works offline, **Back** returns to About and **Source code** opens the Ryofiles repository
- [ ] `sudo cp -a dist/ryofiles-$(cat VERSION)/usr/. /usr/` installs it
- [ ] `update-desktop-database` and `gtk-update-icon-cache` run if present
- [ ] Ryofiles appears in the app menu with its icon
- [ ] Launching from the menu with no saved session opens the home folder
- [ ] Reopening the app restores the tabs from the last closure
- [ ] The same build starts from a terminal with `ryofiles`
- [ ] Auto-update stays quiet and names the system copy in Settings → Updates: a `/usr` install updates through the package manager
- [ ] On NixOS, `./install.sh` builds the flake and the app menu entry launches it
- [ ] Install with `./install.sh --adaptive-icon` in a Ryoku user session, pin Ryofiles and close it. Switch through Lithic, Material, Adwaita and Fluent in Settings → Appearance → Style. The pin and app menu show the matching transparent folder
- [ ] Open the pin and check that the window uses the same dock slot. Close it, run `systemctl --user disable --now ryofiles-icon.path` and check that the folder now stays fixed when switching styles

### Release tarball and in-app update

- [ ] `./package.sh --tarball` writes `dist/ryofiles-$(cat VERSION)-x86_64.tar.gz` and its `.sha256`
- [ ] `sha256sum -c` passes beside the archive
- [ ] Unpack it in a scratch home and run `./install.sh`; it installs under `~/.local/share/ryofiles`, links `~/.local/bin/ryofiles` and writes the app-menu entry
- [ ] Launching the installed copy opens Ryofiles, and About reports the tarball version
- [ ] On the next release, Settings → Updates shows the new version and **Update now** replaces the tree and reloads the window
- [ ] After an update, About reports the new version and the backend restarts
- [ ] With the network off, the update check fails with a sentence and leaves the running copy alone
- [ ] On v0.36.1 or later with an update available, go offline before clicking **Update now**. Settings reports the failure and offers **Retry update**. About still shows the original version. Reconnect and retry, then check that About shows the new version and the saved tabs reopen.

## Browse

- [ ] Double-click a folder to enter it, then use Back and Forward
- [ ] Ctrl+L, type a path, press Enter
- [ ] Ctrl+F opens the search bar above the file list pane and focuses the field; Escape clears the text then closes the bar
- [ ] A click in the bar at the foot starts a search, and typing `~/` goes to a path instead
- [ ] Opening another folder or place clears search and closes the bar
- [ ] Ctrl+H shows hidden files dimmed, and hides them again
- [ ] Places opens home, Documents, Pictures and Downloads
- [ ] F9 and the icon above "+" expand and close the side bar; a restart keeps it and its folded groups as they were
- [ ] In a window under 980 wide the side bar lies over the files, and a pick, Escape or a press beside it puts it away
- [ ] Devices shows mounted disks and opens one
- [ ] Right-click blank space pins the open folder; right-click a folder pins that folder
- [ ] A folder already in Places shows the pin action disabled; right-clicking a pinned row removes it
- [ ] Pinned rows open the same way as the built-in places

## Search

- [ ] Ctrl+Shift+F, the bar at the foot and **⋮ → Search files** start a search with the field focused and Here selected
- [ ] The bar is one slim line at rest, grows upwards for scope and filters, and never covers the last row for good
- [ ] Typing waits briefly, then searches the current folder recursively and shows relative names
- [ ] Enter commits immediately and moves focus to the file list; Down does the same
- [ ] Clearing the text and pressing Enter restores the folder listing while the bar stays open
- [ ] The Filter button opens the filter popup; type, minimum and maximum size, modified date and text content narrow the results and show chips
- [ ] Invalid size input shows a reason and keeps the previous filter; Clear filters removes them
- [ ] Content search finds matching text in regular files, skips binary and large files, and the status line counts large skipped files
- [ ] Hidden files and folders appear in results only when Ctrl+H is on
- [ ] The status line shows the result count and any truncation warning
- [ ] Here searches the open folder and Everywhere searches from the root, skipping system virtual folders; the scope persists across restarts
- [ ] Each tab keeps its own search bar state and results across tab switches
- [ ] Activating a folder result leaves search and opens that folder
- [ ] The close button hides the bar and restores the folder listing
- [ ] Search is unavailable in Trash and says so

## Tabs

- [ ] With one tab open there is no tab in the line beside the sheet; New Tab in the three-dot menu opens a second tab in the current folder
- [ ] The line holds the folders above the open one, then every tab but the open one, which is the sheet
- [ ] A folder tile shows its first pictures and its count; hovering lifts them, and opening it deals the files out of it
- [ ] A right-click menu near the foot lies over the bar
- [ ] Dragging a tab to a new position reorders the strip and keeps the active tab's folder
- [ ] Right-clicking a folder in the file pane offers Open in New Tab and opens it in a new tab
- [ ] Right-clicking a sidebar place, pinned folder or mounted device offers Open in New Tab, opens the menu at the pointer and opens the folder in a new tab
- [ ] Right-clicking another sidebar item outside an open menu switches the menu in one click, and only one menu is open at a time
- [ ] On Ryoku, right-clicking one picture offers Set as Wallpaper: the wallpaper changes and stays after the stick the picture was on is gone; a damaged picture is refused, and an SVG or two pictures offer nothing
- [ ] Navigating in the second tab leaves the first tab's folder and listing alone
- [ ] Switching tabs restores each tab's folder, search bar state and selection
- [ ] Back and Forward follow the active tab's own history
- [ ] Ctrl+T opens a new tab in the current folder and Ctrl+W closes the active tab; closing the last tab does nothing
- [ ] Clicking a tab switches to it, clicking its close button closes it, and closing an inactive tab keeps the active tab
- [ ] Closing the app and reopening restores every tab: folders, order, active tab, back and forward history, search bar state and selection
- [ ] A restored tab with an active search reruns it and keeps the restored selection; a tab whose folder no longer opens shows the notice instead of inventing rows
- [ ] Closing the active tab switches to a neighbor and restores its folder

## Live refresh

- [ ] Creating a file in the open folder from another app makes it appear without pressing Refresh
- [ ] Renaming or deleting a file in the open folder from another app updates the listing
- [ ] Editing the selected file from another app updates its size and modified details, and an edited image shows fresh pixels
- [ ] Navigating to another folder moves the watch, and changes in the old folder no longer disturb the new one
- [ ] An open search refreshes its results when the searched folder changes
- [ ] Trash is not watched and its listing stays stable until refreshed
- [ ] Refresh (F5 / Ctrl+R) still reloads on demand

## Views and sizing

- [ ] The layout button cycles List, Grid and Details
- [ ] Layout offers Grid, List and Details; List offers one, two and three columns
- [ ] Narrowing the window drops columns without clipping names
- [ ] Details shows Name, Type, Size and Modified; clicking a heading sorts and clicking again reverses
- [ ] Dragging a Details divider resizes two columns; the last has none
- [ ] Dragging a heading moves it; Name stays first
- [ ] Right-click the Details header or use Layout → Choose columns to add Owner and Permissions
- [ ] The column chooser stays open across toggles, and Reset columns restores the defaults
- [ ] Details columns, order and widths persist across a restart
- [ ] The size button opens a slider, and minus and plus step it
- [ ] The three-dot menu's View size row opens the same slider
- [ ] Ctrl+scroll up and down changes item size one step in List, Grid and Details; ordinary scrolling still scrolls the folder
- [ ] Ctrl+scroll stops at the smallest and largest item sizes
- [ ] All seven sizes change List, Grid and Details in the same order
- [ ] Grid names wrap across up to three lines and keep their ending
- [ ] Grid gaps stay even at the pane edges as the window resizes
- [ ] Selection and loaded previews survive every size change
- [ ] Escape closes the size slider and leaves the selection alone
- [ ] The scrollbar appears when a folder overflows and disappears when everything fits
- [ ] Dragging the scrollbar or using the wheel over it keeps the selection
- [ ] Sort A to Z / Z to A persists across a restart
- [ ] Show hidden files persists across a restart

## Selection and drag

- [ ] Ctrl+click toggles individual items and Shift+click selects a range in List, Grid and Details
- [ ] Clicking blank space clears the selection
- [ ] Drag from blank space or a gap to draw a selection box; edges scroll while dragging
- [ ] Escape cancels a drag box and restores the original selection
- [ ] Starting a drag box with Ctrl toggles items and with Shift adds them
- [ ] Dragging a selected item carries the group and shows its icon or thumbnail under the pointer
- [ ] Dropping on a folder or a Place opens Copy Here, Move Here, Link Here and Cancel
- [ ] Escape cancels the drop menu
- [ ] Holding Ctrl while dropping copies without the menu
- [ ] Dropping one folder on the free space of the rail pins it
- [ ] Dragging out of Ryofiles to another app offers local files and stays copy-only
- [ ] Dropping local files from another app onto a folder, Place or the open pane opens the drop menu, then a confirmation listing paths and destination
- [ ] Cancelling the external-drop confirmation leaves both sides alone
- [ ] Trash takes no drops
- [ ] Linking creates a shortcut without replacing an existing entry; a link clash refuses with the existing-name message

## Create New

- [ ] Right-click blank space and choose Create New → Folder; the dialog selects the base name
- [ ] Right-click a single folder and choose Create New to create inside it without opening it
- [ ] Ctrl+Shift+N creates a folder in the open folder
- [ ] File offers Text File, Empty File, Word, Excel, Markdown and CSV
- [ ] Show More switches to the extra formats in the same list, and Show Less or reopening returns to the first list
- [ ] Text, Empty, Markdown, CSV and extra formats create a file with the expected name and extension
- [ ] Word and Excel create blank documents that open in an office app
- [ ] An existing name keeps the dialog open with the cause and the draft; edit it and retry
- [ ] Creation is unavailable in Trash

## Copy

- [ ] Copy one file and paste it into another folder
- [ ] Copy several files and paste them together
- [ ] Copy a folder with subfolders
- [ ] Copy between two disks
- [ ] Cancel a large copy; nothing half-written remains
- [ ] A read-only destination names the cause
- [ ] A full disk names the cause

## Move

- [ ] Cut and paste one file into another folder
- [ ] Cut and paste a group
- [ ] Move between two disks; the source is removed only after the copy lands
- [ ] Cut and paste into the same folder says the items are already there
- [ ] A failed move leaves the source in place and names the cause

### Interrupted moves between filesystems

Use a large test file on one filesystem and a disposable destination on
another. Record the source file's SHA-256 with `sha256sum` before each attempt.
Use a fresh destination name so it is clear which file this move created.

- [ ] Move to a test volume with some free space but too little for the file. The move reports that the destination ran out of space, the source stays at its original path with the same SHA-256, and no partial file remains at the destination.
- [ ] Disconnect a spare destination drive or test volume while the copy phase is still running. The move reports that it failed, and the source stays at its original path with the same SHA-256. Reconnect the destination and check that Ryofiles has left no incomplete file under the requested name. Record any leftovers, or mark destination cleanup unverified if the volume cannot be read.

## Conflicts

- [ ] Copying or moving onto an existing name opens the dialog with Skip, Keep Both and Replace
- [ ] Skip leaves both sides alone, skipped cut items stay in the clipboard, and the notice stays visible after the refresh
- [ ] Keep Both with the prefilled name creates a numbered copy such as `name (1).ext`
- [ ] A second clash suggests the next free number
- [ ] Editing the New name field uses the chosen name; clearing it lets Ryofiles number automatically
- [ ] An occupied or invalid New name keeps the dialog open with the cause; fixing it succeeds
- [ ] Closing the conflict dialog skips safely
- [ ] Multiple clashes are asked one at a time
- [ ] Replace moves the existing item to Trash first and then places the new item; the old item is recoverable from Trash
- [ ] Copying or moving an item onto itself is refused instead of trashing the source
- [ ] Closing the dialog on a cut clash keeps the cut items in the clipboard

## Trash

- [ ] Delete moves selected items to the Trash after confirmation
- [ ] The Trash view shows items from the home trash and another mounted disk
- [ ] Properties in Trash shows the original location
- [ ] Right-click Restore on one item or a group puts it back in its original folder and name without overwriting
- [ ] Restore explains itself when the original folder is gone or the Trash record is missing or corrupt
- [ ] Delete in Trash permanently deletes selected items after confirmation
- [ ] Delete in Trash with nothing selected opens Empty Trash
- [ ] Empty Trash asks first, then removes everything
- [ ] Permanent delete asks first and names the file
- [ ] A trashed item disappears from the clipboard, and pasting into Trash is refused

## Desktop clipboard

- [ ] Copy or Cut in Ryofiles, then Paste in another Wayland app, receives the files
- [ ] Copying or cutting files in another app and pasting in Ryofiles opens the confirmation dialog with paths and destination before copying or moving
- [ ] A plain-text or image clipboard is ignored when pasting into Ryofiles
- [ ] File shortcuts still work after a menu or dialog closes, or while the sidebar is focused
- [ ] Text fields keep their own editing shortcuts: Ctrl+C in the path field copies text, not files
- [ ] With Wayland data-control unavailable, the clipboard falls back to working inside Ryofiles

## Undo and Redo

- [ ] Ctrl+Z undoes and Ctrl+Shift+Z redoes; the menus show descriptive labels and disable unavailable actions
- [ ] Undo and Redo work for Rename and same-filesystem Move
- [ ] Undo Trash puts an item back in Trash; Redo Trash trashes it again
- [ ] Undo Restore and Redo Restore update the Trash path and listing
- [ ] Undo Create moves the created item to Trash; Redo Create recreates it with the same type and name
- [ ] Undo Copy and Undo Link move the created item to Trash; Redo recreates it from the original source
- [ ] Undo and Redo Permissions restore and reapply the previous and new mode, and Properties shows it
- [ ] Permanent delete and Empty Trash are never offered as undoable
- [ ] Undo of a move to another drive brings the files back over the drives, and Redo moves them there again
- [ ] Undo Create keeps copy sources in the clipboard and prunes only the trashed created path
- [ ] Closing and reopening the app clears the session history

## Properties and permissions

- [ ] Alt+Enter opens Properties for one file
- [ ] A folder shows its direct file and subfolder counts
- [ ] A group shows count, total size and shared parent
- [ ] Owner and permissions show for one file
- [ ] A mixed group says so where owner or permissions differ
- [ ] Recursive folder size appears only where the dialog promises it
- [ ] A symlink shows its Target row
- [ ] The Access card always appears, and toggles Owner, Group and Others Read, Write and Execute for a file, a folder and a uniform-mode group
- [ ] A toggle changes the mode on disk and preserves special bits; ownership is never changed
- [ ] A symlink, a Trash item and a mixed-mode group stay read-only and name the reason inline
- [ ] An error from the backend shows its cause inside Properties

## Devices

- [ ] An unmounted filesystem on a removable drive or secondary disk shows under Devices with its size and a mount icon
- [ ] Clicking the mount icon mounts it and opens it; clicking the unmounted row opens a mount prompt, and Confirm mounts and opens
- [ ] A mounted user filesystem shows an unmount icon; clicking it unmounts and navigates away when it is the open mount
- [ ] A removable drive shows an eject icon; clicking it asks for confirmation
- [ ] Confirm eject unmounts every filesystem on the drive and powers it off
- [ ] A system partition such as root cannot be unmounted or ejected, and says why
- [ ] Unmount and eject refuse while a Ryofiles task is running
- [ ] Hovering a mount, unmount or eject icon names the action
- [ ] Boot, swap, encrypted, kernel volume members and unmounted partitions on the operating-system disk stay hidden
- [ ] The device list refreshes when returning to the window and while the window is active

## Preview pane

- [ ] The three-dot menu's Preview pane entry and Ctrl+I toggle the pane; it starts on by default
- [ ] The pane choice persists across a restart
- [ ] Settings → View → Listing → Preview pane reflects the same toggle, and the shortcut is listed in Settings
- [ ] Selecting a PNG or JPEG shows its thumbnail, type, dimensions, size and modified time
- [ ] A JPEG with EXIF also shows camera and capture date
- [ ] Selecting a video or audio file shows duration
- [ ] Selecting a folder shows recursive size and item counts
- [ ] Selecting a text file invents no media rows; unknown metadata shows placeholders
- [ ] Selecting multiple items shows the selection count; an empty selection shows a placeholder
- [ ] Changing the selection or closing the pane cancels the old request and never shows stale metadata
- [ ] A compact window hides the pane; widening restores it
- [ ] Showing the pane narrows the listing without clipping names

## Settings and menu

- [ ] The three-dot menu has New Tab, Layout, View size, Sort, Search files, Show hidden files, Refresh, Preview pane, Keyboard shortcuts, Settings, Undo/Redo and About
- [ ] The long menu scrolls and every row is reachable
- [ ] Refresh (F5 or Ctrl+R) reloads changes made outside Ryofiles
- [ ] Ctrl+, opens Settings with a searchable sidebar and pages for View, Thumbnails, Updates and Shortcuts
- [ ] Ctrl+Tab and Ctrl+Shift+Tab switch folder tabs, and cycle Settings pages while Settings is open
- [ ] Ctrl+K or / focuses Settings search; Ctrl+F focuses it while Settings is open
- [ ] Searching in Settings filters the sidebar and pages; the Shortcuts page also filters
- [ ] Refreshing one thumbnail and clearing the thumbnail cache both ask for confirmation; Cancel changes nothing, Confirm works and previews reload
- [ ] Updates shows the auto-update toggle and Check now; the preference persists
- [ ] View settings for size, sort, hidden files and preview pane persist across a restart
- [ ] Keyboard shortcuts in Settings match the keys the app actually uses, including Ctrl+T, Ctrl+W and Ctrl+Shift+F

## Previews

- [ ] An image folder fills in previews without freezing the window
- [ ] Scrolling fast never leaves a tile without its preview
- [ ] A video and a PDF get a preview
- [ ] A corrupt image leaves the listing intact and shows no preview
- [ ] Leaving a folder stops its previews
- [ ] An edited image shows fresh pixels after leaving and returning, or right away when edited in the open folder

## Designs

- [ ] With `LITHIC_DESIGN=material`, `adwaita` and `fluent`, the window, sidebar, menus, dialogs and Settings follow the design
- [ ] Engraved ornaments appear only in Lithic
- [ ] Settings → View → Sidebar switches icon colours between the wallpaper accent and fixed category hues
- [ ] The sheet, its folder tab and the bay for the bar follow each style: one 45 degree cut in Lithic, curves elsewhere

## Report

- Version: `cat VERSION`
- Machine and session:
- Failed lines, with the exact steps:
- Anything the app said that was wrong or unclear:
- Known limitations that surprised you or blocked a task:
