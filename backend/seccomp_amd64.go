// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

//go:build linux && amd64

package main

import "golang.org/x/sys/unix"

const seccompArch = unix.AUDIT_ARCH_X86_64

// seccompSyscalls returns the allowlist for this architecture. The extras are
// the legacy names glibc uses for file operations and the x86_64 TLS setup.
func seccompSyscalls() []int {
	return append(commonSeccompSyscalls(),
		unix.SYS_ARCH_PRCTL,
		unix.SYS_CHMOD,
		unix.SYS_LINK,
		unix.SYS_RENAME,
		unix.SYS_UNLINK,
	)
}

// The calls that arm64 never had.
func unpackLegacySyscalls() []int {
	return []int{unix.SYS_MKDIR, unix.SYS_RMDIR, unix.SYS_SYMLINK, unix.SYS_MKNOD, unix.SYS_LSTAT}
}

func gitLegacySyscalls() []int { return []int{unix.SYS_LSTAT} }
