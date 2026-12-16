// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const (
	unpackedMaxBytes         = 512 << 20
	unpackedMaxOverheadBytes = 16 << 20
	unpackedStreamMaxBytes   = unpackedMaxBytes + unpackedMaxOverheadBytes
	unpackMaxEntries         = 12000
)

// unpackRelease extracts a release archive into dest and returns its single
// top-level directory. A downloaded archive is untrusted input even when its
// checksum matches, so only regular files and directories are accepted: no
// links, no devices, no absolute or parent-relative names, and a fixed mode
// from the entry's kind rather than the header's.
func unpackRelease(archive, dest string) (string, error) {
	return unpackReleaseWithLimit(archive, dest, unpackedStreamMaxBytes)
}

func unpackReleaseWithLimit(archive, dest string, streamMax int64) (string, error) {
	file, err := os.Open(archive)
	if err != nil {
		return "", err
	}
	defer file.Close()
	compressed, err := gzip.NewReader(file)
	if err != nil {
		return "", fmt.Errorf("release is not gzip: %w", err)
	}
	defer compressed.Close()
	// Bound all decompressed input too. tar.Reader hides PAX metadata and
	// discards bytes from the previous entry in Next, so counting only files
	// written below would leave metadata and padding outside the extraction cap.
	limited := &io.LimitedReader{R: compressed, N: streamMax + 1}
	reader := tar.NewReader(limited)

	var top string
	var total int64
	entries := 0
	for {
		header, err := reader.Next()
		if err == io.EOF {
			// Drain tar padding and any bytes after its end marker under the
			// same cap. This also makes gzip validate its checksum before success.
			if _, err := io.Copy(io.Discard, limited); err != nil {
				return "", err
			}
			if limited.N == 0 {
				return "", errors.New("archive unpacks too large")
			}
			break
		}
		if err != nil {
			return "", err
		}
		entries++
		if entries > unpackMaxEntries {
			return "", errors.New("archive has too many entries")
		}
		if strings.ContainsRune(header.Name, 0) {
			return "", errors.New("archive holds a name with a NUL")
		}
		name := path.Clean(strings.TrimPrefix(header.Name, "./"))
		if name == "." || name == "" {
			continue
		}
		if path.IsAbs(name) || name == ".." || strings.HasPrefix(name, "../") {
			return "", fmt.Errorf("archive path %q escapes the tree", header.Name)
		}
		parts := strings.Split(name, "/")
		if top == "" {
			if !strings.HasPrefix(parts[0], "ryofiles-") {
				return "", errors.New("archive does not start with a release directory")
			}
			top = parts[0]
		} else if parts[0] != top {
			return "", errors.New("archive holds more than one top directory")
		}
		target := filepath.Join(dest, filepath.FromSlash(name))
		switch header.Typeflag {
		case tar.TypeDir:
			if header.Size != 0 {
				return "", errors.New("directory entry contains data")
			}
			if err := os.MkdirAll(target, 0o755); err != nil {
				return "", err
			}
		case tar.TypeReg:
			if header.Size < 0 || header.Size > unpackedMaxBytes {
				return "", errors.New("archive unpacks too large")
			}
			total += header.Size
			if total > unpackedMaxBytes {
				return "", errors.New("archive unpacks too large")
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return "", err
			}
			executable := header.FileInfo().Mode().Perm()&0o111 != 0
			if err := writeReleaseFile(target, reader, header.Size, executable); err != nil {
				return "", err
			}
		default:
			return "", fmt.Errorf("archive entry %q is not a file or directory", header.Name)
		}
	}
	if top == "" {
		return "", errors.New("archive is empty")
	}
	return top, nil
}

func writeReleaseFile(target string, reader io.Reader, size int64, executable bool) error {
	mode := os.FileMode(0o644)
	if executable {
		mode = 0o755
	}
	file, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	if _, err := io.CopyN(file, reader, size); err != nil {
		file.Close()
		os.Remove(target)
		return err
	}
	if err := file.Close(); err != nil {
		os.Remove(target)
		return err
	}
	return nil
}
