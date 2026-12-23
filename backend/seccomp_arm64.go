// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

//go:build linux && arm64

package main

import "golang.org/x/sys/unix"

const seccompArch = unix.AUDIT_ARCH_AARCH64

// seccompSyscalls returns the allowlist for this architecture. arm64 has no
// arch_prctl and uses the *at file syscalls that are already in the common set.
func seccompSyscalls() []int {
	return append(commonSeccompSyscalls(),
		unix.SYS_FLOCK,
		unix.SYS_FSYNC,
	)
}

func unpackLegacySyscalls() []int { return nil }

func gitLegacySyscalls() []int { return nil }
