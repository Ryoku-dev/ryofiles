// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"encoding/binary"
	"os"

	"golang.org/x/sys/unix"
)

// Classic BPF opcodes and seccomp actions. Bubblewrap reads the raw filter
// array from the fd and installs it with PR_SET_SECCOMP.
const (
	bpfLoadAbs = 0x20
	bpfJumpEq  = 0x15
	bpfReturn  = 0x06

	seccompAllow = 0x7fff0000
	seccompKill  = unix.SECCOMP_RET_KILL_PROCESS
	seccompTrap  = unix.SECCOMP_RET_TRAP
	seccompErrno = unix.SECCOMP_RET_ERRNO
)

// seccompFilter builds an allowlist: load the syscall number, then for each
// allowed number jump over a KILL return to an ALLOW return. Anything not on
// the list reaches the final KILL. No network, terminal ioctl or filesystem
// escape syscalls are included. A short refuse list fails with ENOSYS
// instead: it must live in this filter, because when stacked filters
// disagree the kernel applies the strictest action, so a KILL here would
// win over an errno from any other filter.
func seccompFilter() []unix.SockFilter {
	return seccompFilterWithDefault(seccompKill)
}

// seccompFilterWithDefault builds the same allowlist with an alternate action
// for unlisted syscalls. Production always calls seccompFilter, which kills.
// Tests use TRAP under strace to read SIGSYS syscall metadata; the syscall is
// still blocked in that diagnostic run.
func seccompFilterWithDefault(defaultAction uint32, more ...int) []unix.SockFilter {
	calls := append(seccompSyscalls(), more...)
	refused := seccompRefusedSyscalls()
	program := make([]unix.SockFilter, 0, 2*len(calls)+2*len(refused)+2)
	program = append(program, unix.SockFilter{Code: bpfLoadAbs, K: 0})
	for _, number := range calls {
		program = append(program,
			unix.SockFilter{Code: bpfJumpEq, Jf: 1, K: uint32(number)},
			unix.SockFilter{Code: bpfReturn, K: seccompAllow},
		)
	}
	for _, number := range refused {
		program = append(program,
			unix.SockFilter{Code: bpfJumpEq, Jf: 1, K: uint32(number)},
			unix.SockFilter{Code: bpfReturn, K: seccompErrno | uint32(unix.ENOSYS)},
		)
	}
	program = append(program, unix.SockFilter{Code: bpfReturn, K: defaultAction})
	return program
}

func seccompFilterBytes() []byte {
	return seccompFilterBytesFor(seccompFilter())
}

func seccompFilterBytesWithDefault(defaultAction uint32, more ...int) []byte {
	return seccompFilterBytesFor(seccompFilterWithDefault(defaultAction, more...))
}

func seccompFilterBytesFor(program []unix.SockFilter) []byte {
	out := make([]byte, 8*len(program))
	for i, instruction := range program {
		offset := i * 8
		binary.LittleEndian.PutUint16(out[offset:], instruction.Code)
		out[offset+2] = instruction.Jt
		out[offset+3] = instruction.Jf
		binary.LittleEndian.PutUint32(out[offset+4:], instruction.K)
	}
	return out
}

// seccompFilterFile returns the read end of a pipe holding the compiled
// filter. exec.Cmd passes it to bwrap as fd 3. more names what one tool needs
// besides the shared list.
func seccompFilterFile(more ...int) (*os.File, error) {
	return seccompFilterFileWithDefault(seccompKill, more...)
}

func seccompFilterFileWithDefault(defaultAction uint32, more ...int) (*os.File, error) {
	reader, writer, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	if _, err := writer.Write(seccompFilterBytesWithDefault(defaultAction, more...)); err != nil {
		reader.Close()
		writer.Close()
		return nil, err
	}
	if err := writer.Close(); err != nil {
		reader.Close()
		return nil, err
	}
	return reader, nil
}

// commonSeccompSyscalls is the shared allowlist. Network and privileged
// setup syscalls are absent. Plain ioctl stays for terminal checks; the
// second filter kills TIOCSTI and TIOCSCTTY.
func commonSeccompSyscalls() []int {
	return []int{
		unix.SYS_ACCESS, unix.SYS_BRK, unix.SYS_CAPGET, unix.SYS_CHDIR,
		unix.SYS_CLOCK_GETRES, unix.SYS_CLOCK_GETTIME, unix.SYS_CLONE, unix.SYS_CLONE3,
		unix.SYS_CLOSE, unix.SYS_CREAT, unix.SYS_DUP, unix.SYS_DUP2, unix.SYS_DUP3,
		unix.SYS_EPOLL_CREATE1, unix.SYS_EPOLL_CTL, unix.SYS_EPOLL_PWAIT, unix.SYS_EPOLL_WAIT,
		unix.SYS_EVENTFD2, unix.SYS_EXECVE, unix.SYS_EXIT, unix.SYS_EXIT_GROUP,
		unix.SYS_FACCESSAT, unix.SYS_FADVISE64, unix.SYS_FCHDIR, unix.SYS_FCHMODAT,
		unix.SYS_FCNTL, unix.SYS_FSTAT, unix.SYS_FSTATFS, unix.SYS_FTRUNCATE, unix.SYS_FUTEX,
		unix.SYS_GETCWD, unix.SYS_GETDENTS64, unix.SYS_GETEGID, unix.SYS_GETEUID,
		unix.SYS_GETGID, unix.SYS_GETPID, unix.SYS_GETPPID, unix.SYS_GETPRIORITY,
		unix.SYS_GETPEERNAME, unix.SYS_GETPGRP, unix.SYS_GETPGID, unix.SYS_GETRANDOM,
		unix.SYS_GETRESGID, unix.SYS_GETRESUID, unix.SYS_GETSOCKNAME,
		unix.SYS_GETRUSAGE, unix.SYS_GETSID, unix.SYS_GETTID, unix.SYS_GETTIMEOFDAY,
		unix.SYS_GETUID, unix.SYS_IOCTL, unix.SYS_KILL, unix.SYS_LSEEK,
		// OB-020: ordinary pauses must not kill a decoder that needs them.
		unix.SYS_NANOSLEEP, unix.SYS_CLOCK_NANOSLEEP,
		unix.SYS_MADVISE, unix.SYS_MEMBARRIER,
		unix.SYS_MEMFD_CREATE, unix.SYS_MMAP, unix.SYS_MPROTECT, unix.SYS_MREMAP,
		unix.SYS_MUNMAP, unix.SYS_NEWFSTATAT, unix.SYS_OPEN, unix.SYS_OPENAT,
		unix.SYS_OPENAT2, unix.SYS_PIPE, unix.SYS_PIPE2, unix.SYS_POLL, unix.SYS_PPOLL,
		unix.SYS_PRCTL, unix.SYS_PREAD64, unix.SYS_PRLIMIT64, unix.SYS_READ,
		unix.SYS_READLINK, unix.SYS_READLINKAT, unix.SYS_RENAMEAT, unix.SYS_RENAMEAT2,
		unix.SYS_RESTART_SYSCALL, unix.SYS_RSEQ, unix.SYS_RT_SIGACTION,
		unix.SYS_RT_SIGPROCMASK, unix.SYS_RT_SIGRETURN, unix.SYS_SCHED_GETAFFINITY,
		unix.SYS_SCHED_YIELD, unix.SYS_SET_ROBUST_LIST, unix.SYS_SET_TID_ADDRESS,
		unix.SYS_SETPGID, unix.SYS_SETSID, unix.SYS_SETPRIORITY, unix.SYS_SIGALTSTACK,
		unix.SYS_STAT, unix.SYS_STATFS,
		unix.SYS_STATX, unix.SYS_SYSINFO, unix.SYS_TGKILL, unix.SYS_TIMERFD_CREATE,
		unix.SYS_TIMERFD_SETTIME, unix.SYS_UMASK, unix.SYS_UNAME, unix.SYS_UNLINKAT,
		unix.SYS_WAIT4, unix.SYS_WRITE, unix.SYS_WRITEV,
	}
}

// unpackSyscalls lets bsdtar make folders, links and dates in its one folder.
// The thumbnail decoders have no use for them and do not get them.
func unpackSyscalls() []int {
	return append(unpackLegacySyscalls(), unix.SYS_MKDIRAT, unix.SYS_SYMLINKAT, unix.SYS_LINKAT,
		unix.SYS_MKNODAT, unix.SYS_FCHMOD, unix.SYS_FCHMODAT2, unix.SYS_UTIMENSAT)
}

// gitSyscalls lets git look at files. It gets nothing that changes one.
func gitSyscalls() []int { return gitLegacySyscalls() }

// seccompRefusedSyscalls are probed by libraries a decoder links, where a
// kill would stop a harmless startup check. They are not allowed: the call
// fails with ENOSYS, as on a kernel built without the feature.
//   - get_mempolicy: libnuma's init reads the NUMA policy. Nix's ffmpeg links
//     libnuma through x265, and on ENOSYS libnuma reports NUMA unavailable.
//   - mlock: the packaged FFmpeg and FFprobe on Ubuntu 24.04 request locked
//     memory during startup. Return ENOSYS without locking any memory.
func seccompRefusedSyscalls() []int {
	return []int{unix.SYS_GET_MEMPOLICY, unix.SYS_MLOCK}
}

// seccompTerminalFilter is a second, independent filter. Both filters must
// allow a syscall, so this one can keep ioctl for ordinary terminal checks
// while killing the two ioctls that can push input into a terminal or steal
// one. GNOME's TIOCSTI escape is exactly this class of bug.
func seccompTerminalFilter() []byte {
	const (
		argsRequestOffset = 24 // seccomp_data.args[1] on 64-bit Linux
		tiocsti           = 0x5412
		tiocsctty         = 0x540e
	)
	program := []unix.SockFilter{
		{Code: bpfLoadAbs, K: 0},
		{Code: bpfJumpEq, Jf: 7, K: uint32(unix.SYS_IOCTL)},
		{Code: bpfLoadAbs, K: argsRequestOffset},
		{Code: bpfJumpEq, Jf: 1, K: tiocsti},
		{Code: bpfReturn, K: seccompKill},
		{Code: bpfLoadAbs, K: argsRequestOffset},
		{Code: bpfJumpEq, Jf: 1, K: tiocsctty},
		{Code: bpfReturn, K: seccompKill},
		{Code: bpfReturn, K: seccompAllow},
		{Code: bpfReturn, K: seccompAllow},
	}
	out := make([]byte, 8*len(program))
	for i, instruction := range program {
		offset := i * 8
		binary.LittleEndian.PutUint16(out[offset:], instruction.Code)
		out[offset+2] = instruction.Jt
		out[offset+3] = instruction.Jf
		binary.LittleEndian.PutUint32(out[offset+4:], instruction.K)
	}
	return out
}

func seccompTerminalFilterFile() (*os.File, error) {
	reader, writer, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	if _, err := writer.Write(seccompTerminalFilter()); err != nil {
		reader.Close()
		writer.Close()
		return nil, err
	}
	if err := writer.Close(); err != nil {
		reader.Close()
		return nil, err
	}
	return reader, nil
}

// seccompSupported reports whether we have a syscall table for this machine.
func seccompSupported() *APIError {
	if seccompArch == 0 || len(seccompSyscalls()) == 0 {
		return apiError(errSeccomp, msgSeccomp)
	}
	return nil
}

// seccompArchFilter pins the ABI before syscall numbers are checked. A compat
// ABI can reuse a number for a different syscall, so the allowlist is only
// valid for the architecture it was built for.
func seccompArchFilter() []unix.SockFilter {
	return []unix.SockFilter{
		{Code: bpfLoadAbs, K: 4}, // seccomp_data.arch
		{Code: bpfJumpEq, Jt: 1, K: seccompArch},
		{Code: bpfReturn, K: seccompKill},
		{Code: bpfReturn, K: seccompAllow},
	}
}

func seccompArchFilterFile() (*os.File, error) {
	program := seccompArchFilter()
	out := make([]byte, 8*len(program))
	for i, instruction := range program {
		offset := i * 8
		binary.LittleEndian.PutUint16(out[offset:], instruction.Code)
		out[offset+2] = instruction.Jt
		out[offset+3] = instruction.Jf
		binary.LittleEndian.PutUint32(out[offset+4:], instruction.K)
	}
	reader, writer, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	if _, err := writer.Write(out); err != nil {
		reader.Close()
		writer.Close()
		return nil, err
	}
	if err := writer.Close(); err != nil {
		reader.Close()
		return nil, err
	}
	return reader, nil
}
