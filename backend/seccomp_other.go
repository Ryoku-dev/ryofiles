// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

//go:build linux && !amd64 && !arm64

package main

// seccompSyscalls is empty on unsupported architectures so thumbnail
// generation fails closed instead of running without a syscall filter.
func seccompSyscalls() []int { return nil }

const seccompArch = 0

func unpackLegacySyscalls() []int { return nil }

func gitLegacySyscalls() []int { return nil }
