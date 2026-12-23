// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"errors"
	"io"
	"os"

	"golang.org/x/sys/unix"
)

// readRendered reads the decoder's output file. The output directory is
// writable by the decoder, which we treat as hostile, so its contents are
// untrusted the same way the source file is:
//   - O_NOFOLLOW: a planted symlink fails to open instead of making this
//     unsandboxed process read a file the decoder could never see.
//   - O_NONBLOCK: a planted FIFO cannot block a worker on open.
//   - fstat on the open handle: only a regular file of sane size is read,
//     and the check and the read are the same file.
//   - a bounded read: a file that grows after fstat still cannot exceed the
//     cache cap.
//
// Today seccomp already kills symlink(2); this keeps that from being the
// only layer.
func readRendered(path string, largest int64) ([]byte, error) {
	file, err := os.OpenFile(path, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() == 0 || info.Size() > largest {
		return nil, errors.New("rendered output is not a usable file")
	}
	data, err := io.ReadAll(io.LimitReader(file, largest+1))
	if err != nil {
		return nil, err
	}
	if len(data) == 0 || int64(len(data)) > largest {
		return nil, errors.New("rendered output has the wrong size")
	}
	return data, nil
}
