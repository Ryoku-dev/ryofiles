// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

// One place for the codes and human messages the frontend can see. Reusing
// these keeps errors consistent across commands and avoids drift.
const (
	errBadJSON        = "bad_json"
	errBadRequest     = "bad_request"
	errBadName        = "bad_name"
	errBadTarget      = "bad_target"
	errBadSource      = "bad_source"
	errBadDecoder     = "bad_decoder"
	errBadPath        = "bad_path"
	errReadFailed     = "read_failed"
	errExists         = "exists"
	errOperation      = "operation_failed"
	errUnknownCommand = "unknown_command"
	errRequestLarge   = "request_too_large"
	errCancelled      = "cancelled"
	errBusy           = "busy"
	errNoHome         = "no_home"
	errNoCache        = "no_cache"
	errDevices        = "devices_failed"
	errUnsupported    = "unsupported"
	errUnsafeFile     = "unsafe_file"
	errSandbox        = "sandbox_unavailable"
	errSeccomp        = "seccomp_unavailable"
	errThumbnail      = "thumbnail_failed"
	errCache          = "cache_failed"
)

const (
	// OB-009: these are the only messages allowed on the wire.
	msgInvalidRequest = "invalid request"
	msgMissingCmd     = "missing cmd"
	msgTooLarge       = "request too large"
	msgNoHome         = "cannot find the home directory"
	msgNoCache        = "cannot find the cache directory"
	msgBadPath        = "invalid path"
	msgBadName        = "That name cannot be used"
	msgEnterName      = "Enter a name"
	msgExists         = "Something with that name is already there"
	msgBadFolder      = "Choose a folder"
	msgShortcutFolder = "Choose a real folder, not a shortcut"
	msgOutsideSource  = "Choose a folder outside the source"
	msgUnusableFolder = "Cannot use that folder"
	msgBadSource      = "cannot read that file"
	msgNotPDF         = "not a PDF file"
	msgBadFormat      = "file does not match its type"
	msgCacheSource    = "cannot thumbnail a cache file"
	msgOperation      = "Operation failed"
	// Distinct failure classes for copies and moves, so a notice explains
	// the cause instead of one vague line for everything. Like every wire
	// message, these carry no paths (OB-009).
	msgWriteDenied         = "You do not have permission to write there"
	msgDocumentType        = "Choose a .docx or .xlsx filename"
	msgDocumentUnsupported = "This destination does not support creating blank Office documents"
	msgReadOnly            = "The destination is read-only"
	msgNoSpace             = "Not enough space on the destination"
	msgSourceGone          = "That item no longer exists"
	// A cross-device move whose copy landed but whose source removal did
	// not. The duplicate is real, so the message must not claim a move.
	msgMoveCopyLeftOriginal = "Copied, but the original could not be removed"
	msgDevices              = "cannot read devices"
	msgSandbox              = "thumbnail sandbox is not installed"
	msgSeccomp              = "no seccomp table for this architecture"
	msgNoPreview            = "No preview available"
	msgNoRender             = "No preview was produced"
	msgInvalidPreview       = "Invalid preview"
	msgCouldNotRead         = "Could not read that file"
	// A directory read failure says folder, not file, so the notice at the
	// bottom of an empty pane cannot be mistaken for a file problem.
	msgCouldNotOpenFolder = "This folder cannot be opened"
	msgUnsupported        = "no preview for this file"
	msgBadDecoder         = "unknown decoder"
	msgResolvePath        = "cannot resolve path"
	msgNoPaths            = "no paths"
	msgTooManyPaths       = "too many paths"
	msgUnsafeDesktop      = "Open desktop entries as text"
	msgCancelled          = "request cancelled"
	msgBusy               = "too many requests"
	msgUnknownCommand     = "unknown command"
	msgNotInTrash         = "That item is not in the Trash"
	msgLinkType           = "Only files and folders can be linked"
	msgLinkUnsupported    = "This destination does not support symbolic links"
	msgUnsafeLink         = "That shortcut cannot be copied safely"
	msgCannotCheck        = "Cannot check that destination"
	msgCacheFailed        = "Cannot use the thumbnail cache"
	msgCrossDeviceMove    = "That move crosses filesystems"
	msgClipboardInvalid   = "Clipboard does not contain valid local files"
	msgClipboardTooLarge  = "Clipboard file list is too large"
	msgClipboardPathLong  = "A clipboard file path is too long"
	msgClipboardReadFail  = "Could not read files from clipboard"
)
