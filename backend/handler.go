// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"sync/atomic"
	"time"
)

// Handle runs one request with a background context. Tests use this directly.
func Handle(req Request) (any, *APIError) {
	return HandleContext(context.Background(), req)
}

// HandleContext runs one request. A cancel command can stop a decoder through
// the context passed here.
func HandleContext(ctx context.Context, req Request) (any, *APIError) {
	switch req.Cmd {
	case "ping":
		return PingResult{Pong: true, API: apiVersion, Window: windowToken}, nil
	case "listDir":
		return listDir(req.Path, req.Dates)
	case "search":
		return searchFiles(ctx, req)
	case "stat":
		return statPaths(ctx, req.Paths)
	case "folderSize":
		return folderSizes(ctx, req.Paths)
	case "devices":
		return listDevices(ctx)
	case "mountDevice":
		return mountDevice(ctx, req.Device, req.DeviceID)
	case "unmountDevice":
		return unmountDevice(ctx, req.Device, req.DeviceID)
	case "ejectDevice":
		return ejectDevice(ctx, req.Device, req.DeviceID)
	case "listTrash":
		return listTrash()
	case "startPath":
		path, apiErr := startPath()
		return StartPathResult{Path: path, Folders: startFolders(path), Wallpaper: canSetWallpaper()}, apiErr
	case "rename":
		return renameEntry(req.Path, req.Name)
	case "renameAll":
		return renameAll(req.Paths, req.Names)
	case "createFile", "createFolder", "createDocument":
		return createEntry(req)
	case "copy":
		return copyEntryWithConflict(ctx, req.Path, req.Target, req.Conflict, req.Name)
	case "listArchive":
		return listArchive(ctx, req.Path)
	case "extract":
		return extractArchive(ctx, req.Path, req.Target, req.Name, req.Text)
	case "lookInto":
		return lookInto(ctx, req.Path, req.Name, req.Text)
	case "compress":
		return compressEntries(ctx, req.Paths, req.Target, req.Name)
	case "gitStatus":
		return gitStatus(ctx, req.Path)
	case "gitDiff":
		return gitDiff(ctx, req.Path, req.Paths, req.Mode == "new")
	case "gitAdd", "gitDrop":
		return gitPick(ctx, req.Path, req.Paths, req.Cmd == "gitAdd", req.Mode)
	case "gitCommit":
		return gitCommit(ctx, req.Path, req.Text, req.Mode)
	case "gitUncommit":
		return gitUncommit(ctx, req.Path, req.Name, req.Mode)
	case "gitBranches":
		return gitBranches(ctx, req.Path)
	case "gitSwitch", "gitBranch":
		return gitSwitch(ctx, req.Path, req.Name, req.Cmd == "gitBranch", req.Mode)
	case "shrink":
		return shrinkPicture(ctx, req.Path, req.Longest, req.Quality)
	case "link":
		return linkEntry(req.Path, req.Target)
	case "move":
		lost := new(atomic.Bool)
		full, source, crossDevice, apiErr := moveEntryChecked(context.WithValue(ctx, lostNotesKey{}, lost), req.Path, req.Target, req.NoCrossDevice, req.Conflict, req.Name)
		if apiErr != nil {
			return nil, apiErr
		}
		return moveResult{path: full, source: source, crossDevice: crossDevice, notesLost: lost.Load()}, nil
	case "trash":
		path, apiErr := trashEntry(ctx, req.Path)
		return path, apiErr
	case "emptyTrash":
		return struct{}{}, emptyTrash(ctx)
	case "deleteTrashItem":
		return struct{}{}, deleteTrashItem(ctx, req.Path)
	case "documents":
		return documentsSetting(req.Mode)
	case "restoreTrashItem":
		return restoreTrashItem(ctx, req.Path, req.Conflict)
	case "jobAsk":
		return jobAsk(ctx, req)
	case "jobView":
		return jobView(req.Name)
	case "jobUndo":
		return jobUndo(ctx, req.Name)
	case "jobAgain":
		return jobAgain(ctx, req.Name)
	case "open":
		apiErr := openEntry(ctx, req.Path)
		return struct{}{}, apiErr
	case "appsFor":
		apps, apiErr := openWithApps(ctx, req.Path)
		return openWithAnswer{Apps: apps}, apiErr
	case "openWith":
		apiErr := openWithFile(ctx, req.Path, req.Name)
		return struct{}{}, apiErr
	case "setWallpaper":
		apiErr := setWallpaper(ctx, req.Path)
		return struct{}{}, apiErr
	case commandThumbnail:
		return thumbnailForContext(ctx, req.Path, req.Size)
	case "mediaInfo":
		return mediaInfoForContext(ctx, req.Path)
	case "peekFolder":
		return peekFolder(ctx, req.Path)
	case "copies":
		return copiesIn(ctx, req.Path)
	case "alike":
		return alikeAmong(ctx, req.Paths)
	case "space":
		return spaceOf(ctx, req.Path)
	case "shapes":
		return pictureShapes(ctx, req.Paths)
	case "overview":
		return overview(ctx, req.Path, time.Now())
	case "editText":
		return editText(req.Path, req.Mode == modeReveal)
	case "saveText":
		return saveText(req.Path, req.Text, req.Stamp, req.Mode == modeForce)
	case "inkText":
		return inkText(req.Path, req.Text, req.From, req.Size)
	case "readText":
		return readTextFor(ctx, req.Path, req.Size, req.Mode == modeReveal)
	case "refreshThumbnail":
		return struct{}{}, refreshThumbnail(req.Path)
	case "clearThumbnailCache":
		return struct{}{}, clearThumbnailCache()
	case "setClipboard":
		return setClipboardCmd(req.Mode, req.Paths)
	case "getClipboard":
		return getClipboardCmd()
	case "clearClipboard":
		return clearClipboardCmd()
	case "setPermissions":
		return setPermissionsEntry(req.Path, req.Perm)
	default:
		return nil, apiError(errUnknownCommand, msgUnknownCommand)
	}
}

// HandleLine is the full stdin-to-stdout step, kept separate so it is testable
// without starting a process.
func HandleLine(line string) ([]byte, error) {
	req, parseErr := parseRequest(line)
	if parseErr != nil {
		return replyLine(req.ID, nil, parseErr)
	}

	result, apiErr := Handle(req)
	return replyLine(req.ID, result, apiErr)
}
