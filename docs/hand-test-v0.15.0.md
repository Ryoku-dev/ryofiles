# Ryofiles v0.15.0 hand test

Run this before v0.15.0 ships. Date: 2026-12-13. Tick each line, note what
failed, and keep the notes with the release. Use a scratch folder with files
you can lose, plus at least one image, one video and one PDF.

## Install from the package

- [ ] `./package.sh` stages a tree under `dist/ryofiles-$(cat VERSION)/usr`
- [ ] `cmp LICENSE "dist/ryofiles-$(cat VERSION)/usr/share/licenses/ryofiles/LICENSE"` finds no differences
- [ ] In **⋮ → About Ryofiles**, the version matches `VERSION`. **View license** works offline, **Back** returns to About and **Source code** opens the Ryofiles repository
- [ ] `sudo cp -a dist/ryofiles-$(cat VERSION)/usr/. /usr/` installs it
- [ ] `update-desktop-database` and `gtk-update-icon-cache` run if present
- [ ] Ryofiles appears in the app menu with its icon
- [ ] Launching from the menu opens the start folder
- [ ] The same build starts from a terminal with `ryofiles`
- [ ] Auto-update stays quiet: a packaged install never prompts

## Browse

- [ ] Double-click a folder to enter it, then use Back and Forward
- [ ] Ctrl+L, type a path, press Enter
- [ ] Ctrl+F filters the current folder; Escape clears the filter
- [ ] Ctrl+H shows hidden files dimmed, and hides them again
- [ ] Places opens home, Documents, Pictures and Downloads
- [ ] Devices shows mounted disks and opens one

## Views and sizing

- [ ] The layout button cycles List, Grid and Details
- [ ] Layout → List offers one, two and three columns
- [ ] Narrowing the window drops columns without clipping names
- [ ] Details shows Name, Type, Size and Modified; headings sort
- [ ] Dragging a Details divider resizes two columns; the last has none
- [ ] Right-click the Details header to add Owner and Permissions
- [ ] The size button opens a slider, and minus and plus step it
- [ ] The three-dot menu's View size row opens the same slider
- [ ] All seven sizes change List, Grid and Details in the same order
- [ ] Grid names wrap across up to three lines and keep their ending
- [ ] Grid gaps stay even at the pane edges as the window resizes
- [ ] Selection and loaded previews survive every size change
- [ ] Escape closes the size slider and leaves the selection alone

## Copy

- [ ] Copy one file and paste it into another folder
- [ ] Copy several files and paste them together
- [ ] Copy a folder with subfolders
- [ ] Copy between two disks
- [ ] Cancel a large copy; nothing half-written remains
- [ ] Pasting into a folder that already has the name says so
- [ ] A read-only destination names the cause
- [ ] A full disk names the cause

## Move

- [ ] Cut and paste one file into another folder
- [ ] Cut and paste a group
- [ ] Move between two disks; the source is removed only after the copy lands
- [ ] Cut and paste into the same folder says the items are already there
- [ ] A failed move leaves the source in place and names the cause

## Trash

- [ ] Delete moves a file to the Trash after the usual confirmation
- [ ] The Trash view shows items from the home trash and another disk
- [ ] Restore is not offered (it is still backlog)
- [ ] Empty Trash asks first, then removes everything
- [ ] Permanent delete asks first and names the file
- [ ] A trashed item disappears from the clipboard

## Properties

- [ ] Alt+Enter opens Properties for one file
- [ ] A folder shows its direct file and subfolder counts
- [ ] A group shows count, total size and shared parent
- [ ] Owner and permissions show for one file
- [ ] A mixed group says so where owner or permissions differ
- [ ] Recursive folder size appears only where the dialog promises it

## Previews

- [ ] An image folder fills in previews without freezing the window
- [ ] Scrolling fast never leaves a tile without its preview
- [ ] A video and a PDF get a preview
- [ ] A corrupt image leaves the listing intact and shows no preview
- [ ] Leaving a folder stops its previews
- [ ] An edited image shows fresh pixels after leaving and returning

## Report

- Version: `cat VERSION`
- Machine and session:
- Failed lines, with the exact steps:
- Anything the app said that was wrong or unclear:
