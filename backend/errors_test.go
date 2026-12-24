// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import "testing"

// The codes and messages are the wire contract with the frontend. Pin every
// value so an accidental edit is caught here rather than in a running client.
func TestErrorCodeContract(t *testing.T) {
	codes := map[string]string{
		errBadJSON:        "bad_json",
		errBadRequest:     "bad_request",
		errBadName:        "bad_name",
		errBadTarget:      "bad_target",
		errBadSource:      "bad_source",
		errBadDecoder:     "bad_decoder",
		errBadPath:        "bad_path",
		errReadFailed:     "read_failed",
		errExists:         "exists",
		errOperation:      "operation_failed",
		errUnknownCommand: "unknown_command",
		errRequestLarge:   "request_too_large",
		errCancelled:      "cancelled",
		errBusy:           "busy",
		errNoHome:         "no_home",
		errNoCache:        "no_cache",
		errDevices:        "devices_failed",
		errDeviceEject:    "device_eject_failed",
		errChanged:        "changed",
		errUnsupported:    "unsupported",
		errTrashInfo:      "trash_info_invalid",
		errUnsafeFile:     "unsafe_file",
		errSandbox:        "sandbox_unavailable",
		errSeccomp:        "seccomp_unavailable",
		errThumbnail:      "thumbnail_failed",
		errCache:          "cache_failed",
		errPassword:       "password",
	}
	for got, want := range codes {
		if got != want {
			t.Errorf("error code = %q, want %q", got, want)
		}
	}
}

func TestErrorMessageContract(t *testing.T) {
	messages := map[string]string{
		msgInvalidRequest:       "invalid request",
		msgMissingCmd:           "missing cmd",
		msgTooLarge:             "request too large",
		msgNoHome:               "cannot find the home directory",
		msgNoCache:              "cannot find the cache directory",
		msgBadPath:              "invalid path",
		msgBadName:              "That name cannot be used",
		msgEnterName:            "Enter a name",
		msgExists:               "Something with that name is already there",
		msgRenamedPartly:        "Something changed while the names did. Look at the folder before you go on",
		msgBadConflict:          "Choose how to handle the existing item",
		msgNoFreeName:           "Could not find a free name",
		msgReplaceHoldsSource:   "That folder holds the item you are moving. Choose another name",
		msgUnreadableName:       "This name has characters Ryofiles cannot read yet. Rename it in a terminal first",
		msgSameItem:             "The source and destination are the same item",
		msgBadFolder:            "Choose a folder",
		msgShortcutFolder:       "Choose a real folder, not a shortcut",
		msgLinkType:             "Only files and folders can be linked",
		msgLinkUnsupported:      "This destination does not support symbolic links",
		msgOutsideSource:        "Choose a folder outside the source",
		msgUnusableFolder:       "Cannot use that folder",
		msgBadSource:            "cannot read that file",
		msgNotPDF:               "not a PDF file",
		msgBadFormat:            "file does not match its type",
		msgCacheSource:          "cannot thumbnail a cache file",
		msgOperation:            "Operation failed",
		msgWriteDenied:          "You do not have permission to write there",
		msgDocumentType:         "Choose a .docx or .xlsx filename",
		msgDocumentUnsupported:  "This destination does not support creating blank Office documents",
		msgReadOnly:             "The destination is read-only",
		msgReadHereOnly:         "This file can only be read here",
		msgTooLargeToSave:       "This text is too large to save here",
		msgChanged:              "This file changed on disk",
		msgNoSpace:              "Not enough space on the destination",
		msgSourceGone:           "That item no longer exists",
		msgMoveCopyLeftOriginal: "Copied, but the original could not be removed",
		msgDevices:              "cannot read devices",
		msgDeviceNotFound:       "That device is no longer connected",
		msgDeviceNotMountable:   "That device has no filesystem to mount",
		msgDeviceSystem:         "System and boot devices are not shown here",
		msgDeviceSystemMount:    "System partitions cannot be unmounted",
		msgDeviceNotMounted:     "That device is not mounted",
		msgDeviceNotRemovable:   "Only removable devices can be ejected",
		msgDeviceMountFailed:    "Could not mount that device",
		msgDeviceUnmountFailed:  "Could not unmount that device",
		msgDeviceEjectFailed:    "Could not eject that device",
		msgSandbox:              "thumbnail sandbox is not installed",
		msgSeccomp:              "no seccomp table for this architecture",
		msgNoPreview:            "No preview available",
		msgNoRender:             "No preview was produced",
		msgInvalidPreview:       "Invalid preview",
		msgCouldNotRead:         "Could not read that file",
		msgCouldNotOpenFolder:   "This folder cannot be opened",
		msgNoSuchFolder:         "There is no folder at that path",
		msgUnsupported:          "no preview for this file",
		msgBadDecoder:           "unknown decoder",
		msgResolvePath:          "cannot resolve path",
		msgNoPaths:              "no paths",
		msgTooManyPaths:         "too many paths",
		msgUnsafeDesktop:        "Open desktop entries as text",
		msgCancelled:            "request cancelled",
		msgBusy:                 "too many requests",
		msgUnknownCommand:       "unknown command",
		msgNotInTrash:           "That item is not in the Trash",
		msgTrashInfo:            "Could not read where this item came from",
		msgRestoreFolder:        "The original folder is not available",
		msgCrossDeviceMove:      "That move crosses filesystems",
		msgClipboardInvalid:     "Clipboard does not contain valid local files",
		msgClipboardTooLarge:    "Clipboard file list is too large",
		msgClipboardPathLong:    "A clipboard file path is too long",
		msgClipboardReadFail:    "Could not read files from clipboard",
		msgInvalidPerm:          "Choose valid access permissions",
		msgPermSymlink:          "Permissions cannot be edited on a shortcut",
		msgPermUnsupported:      "Permissions can only be changed on files and folders",
		msgPassword:             "This archive is locked with a password",
		msgWrongPassword:        "That password does not open this archive",
		msgArchiveLocked:        "This archive is locked in a way Ryofiles cannot open",
		msgArchiveUnknown:       "This is not an archive Ryofiles can open",
		msgArchiveBroken:        "This archive is damaged or not complete",
		msgArchiveEmpty:         "There is nothing in this archive",
		msgArchiveName:          "Choose a name that ends in .zip or .tar.gz",
		msgGit:                  "Git could not answer for this folder",
		msgGitWords:             "Say what changed first",
		msgGitMoved:             "Something else was committed since",
		msgGitSent:              "This commit is on a server already, so it stays",
		msgPackUnreadable:       "One of the files cannot be read, so nothing was packed",
		msgShrinkOptions:        "Choose a size from 16 to 8192 pixels and a quality from 40 to 95",
		msgShrinkLarge:          "This picture is too large to make smaller here",
		msgShrinkKind:           "Only JPEG, PNG, GIF, BMP and WebP pictures can be made smaller",
	}
	for got, want := range messages {
		if got != want {
			t.Errorf("error message = %q, want %q", got, want)
		}
	}
}
