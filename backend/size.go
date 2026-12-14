// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
)

// folderSizes sums the contents of directories in one batched request. A
// directory's own stat size is only its inode, so it cannot answer "how much
// data is in here". The walk does not follow symlinks and is cancellable, so a
// large folder never blocks the request queue.
func folderSizes(ctx context.Context, paths []string) (FolderSizeResult, *APIError) {
	if err := checkBatch(paths); err != nil {
		return FolderSizeResult{}, err
	}

	result := FolderSizeResult{Sizes: make([]FolderSize, 0, len(paths))}
	for _, path := range paths {
		clean, info, rowErr := resolveBatchPath(path)
		if rowErr != "" {
			result.Sizes = append(result.Sizes, FolderSize{Path: clean, Error: rowErr})
			continue
		}
		if !info.IsDir() {
			result.Sizes = append(result.Sizes, FolderSize{Path: clean, Size: info.Size()})
			continue
		}

		size, files, folders := int64(0), 0, 0
		err := filepath.WalkDir(clean, func(path string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			if entry.IsDir() {
				if path != clean {
					folders++
				}
				return nil
			}
			info, err := entry.Info()
			if err != nil {
				return err
			}
			size += info.Size()
			files++
			return nil
		})
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return FolderSizeResult{}, apiError(errCancelled, msgCancelled)
			}
			result.Sizes = append(result.Sizes, FolderSize{Path: clean, Error: msgCouldNotRead})
			continue
		}

		result.Sizes = append(result.Sizes, FolderSize{
			Path: clean, Size: size, Files: files, Folders: folders,
		})
	}
	return result, nil
}
