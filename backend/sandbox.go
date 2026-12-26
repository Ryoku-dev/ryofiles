// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
)

// Resource ceilings for one thumbnail render. The address-space cap is 1 GiB:
// ffmpeg reserves a stack per thread, and a smaller cap makes pthread_create
// fail with EAGAIN even with -threads 1. Everything else is deliberately tight.
const (
	sandboxMemory = "1073741824"
	sandboxCPU    = "10"
	// An archive may be large and packed tightly: bsdtar needs the whole
	// dictionary in memory. It is stopped by the reader, not by the clock.
	archiveMemory = "4294967296"
	archiveCPU    = "86400"
	// git maps whole packs of a history into memory without reading them.
	gitMemory = "68719476736"
	gitCPU    = "20"
	// Each tmpfs mount is capped separately; bwrap's default /dev/shm is
	// several GiB.
	sandboxTmpfsBytes = "67108864"
)

// sandboxReady reports whether a decoder can run inside a sandbox. We never
// fall back to an unsandboxed decoder: a parser bug in a crafted file would
// then have the full rights of the user.
func sandboxReady(tool string) *APIError {
	program := decoderPath(tool)
	if program == "" {
		return apiError(errBadDecoder, msgBadDecoder)
	}
	for _, path := range []string{bwrapBin, prlimitBin, program} {
		if _, err := os.Stat(path); err != nil {
			return apiError(errSandbox, msgSandbox)
		}
	}
	if _, err := sandboxStoreBinds(); err != nil {
		return apiError(errSandbox, msgSandbox)
	}
	return nil
}

// sandboxProcess builds the process chain as argv arrays. No path or name
// from a request is ever handed to a shell. The program sees:
//   - no network and no other namespaces (--unshare-all)
//   - an empty environment, so PATH and DBus variables cannot be planted
//   - /usr read-only, or on Nix only the decoders' store closure
//   - one input file and one writable output directory
//   - no home directory, no session bus, no user config
//   - capped address space, CPU time and output file size
//
// It is separate from sandboxCommand so the isolation test can run a probe
// program through the exact same sandbox a real decoder uses.
func sandboxProcess(ctx context.Context, program string, args []string, source, outputDir string, largest int64) (*exec.Cmd, error) {
	// twice what is accepted, so a file over the cap is seen as one
	return sandboxWith(ctx, program, args, source, outputDir, sandboxLimits{memory: sandboxMemory, cpu: sandboxCPU, fileSize: 2 * largest})
}

type sandboxLimits struct {
	memory, cpu string
	fileSize    int64
	calls       []int    // system calls besides the shared list
	more        []string // what else the sandbox shows, as options of bwrap
}

// sandboxWith is the sandbox with other ceilings. Without an output directory
// the program can write nowhere but its own small /tmp.
func sandboxWith(ctx context.Context, program string, args []string, source, outputDir string, limits sandboxLimits) (*exec.Cmd, error) {
	if err := seccompSupported(); err != nil {
		return nil, fmt.Errorf("%s", err.Message)
	}
	filter, err := seccompFilterFile(limits.calls...)
	if err != nil {
		return nil, fmt.Errorf("seccomp filter: %w", err)
	}
	terminalFilter, err := seccompTerminalFilterFile()
	if err != nil {
		filter.Close()
		return nil, fmt.Errorf("seccomp terminal filter: %w", err)
	}
	archFilter, err := seccompArchFilterFile()
	if err != nil {
		filter.Close()
		terminalFilter.Close()
		return nil, fmt.Errorf("seccomp arch filter: %w", err)
	}

	storeBinds, err := sandboxStoreBinds()
	if err != nil {
		filter.Close()
		terminalFilter.Close()
		archFilter.Close()
		return nil, fmt.Errorf("sandbox closure: %w", err)
	}

	argv := []string{
		prlimitBin,
		"--as=" + limits.memory,
		"--fsize=" + strconv.FormatInt(limits.fileSize, 10),
		"--cpu=" + limits.cpu,
		"--",
		bwrapBin,
		"--unshare-all",
		"--die-with-parent",
		// No controlling terminal. GNOME learned in CVE-2019-11460/11461
		// that TIOCSTI can push characters into a terminal's input buffer
		// and escape a thumbnail sandbox with one missing ioctl filter.
		"--new-session",
		"--clearenv",
		"--chdir", "/",
	}
	if storeBinds == nil {
		argv = append(argv, fhsBinds...)
	} else {
		// A Nix decoder links against its store closure only, so the
		// sandbox gets neither /usr nor the host's /etc.
		argv = append(argv, storeBinds...)
	}
	argv = append(argv,
		// A minimal /dev from bwrap. Its default /dev/shm is several GiB,
		// so cap it at 64 MiB with a size-limited tmpfs on top.
		// OB-019: --size is consumed by one --tmpfs, so /tmp needs its own.
		"--dev", "/dev",
		"--size", sandboxTmpfsBytes,
		"--tmpfs", "/dev/shm",
		"--size", sandboxTmpfsBytes,
		"--tmpfs", "/tmp",
		"--setenv", "PATH", sandboxPATH,
		// names in an archive are UTF-8, and bsdtar asks the locale
		"--setenv", "LC_ALL", "C.UTF-8",
		"--setenv", "HOME", "/out",
		"--setenv", "XDG_CACHE_HOME", "/out",
		// fd 3 is the allowlist, fd 4 blocks terminal ioctls and fd 5 pins
		// the ABI. bwrap ANDs the filters, so a syscall must pass all three.
		// --add-seccomp-fd is repeatable; --seccomp cannot be combined with it.
		"--add-seccomp-fd", "3",
		"--add-seccomp-fd", "4",
		"--add-seccomp-fd", "5",
	)
	if source != "" {
		argv = append(argv, "--ro-bind", source, "/in")
	}
	if outputDir != "" {
		argv = append(argv, "--bind", outputDir, "/out")
	}
	argv = append(argv, limits.more...)
	argv = append(argv, "--", program)
	argv = append(argv, args...)

	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	// F7: nil would inherit the backend environment into prlimit and bwrap.
	// An explicit empty slice keeps the chain empty until bwrap re-adds its
	// three values for the decoder.
	cmd.Env = []string{}
	cmd.ExtraFiles = []*os.File{filter, terminalFilter, archFilter}
	return cmd, nil
}

// fhsBinds is the read-only system a decoder sees on an FHS distribution.
var fhsBinds = []string{
	"--ro-bind", "/usr", "/usr",
	// Debian-family library alternatives resolve through this read-only
	// directory (for example, libblas.so.3 used by packaged FFmpeg).
	"--ro-bind-try", "/etc/alternatives", "/etc/alternatives",
	"--symlink", "usr/lib", "/lib",
	"--symlink", "usr/bin", "/bin",
	"--symlink", "usr/lib64", "/lib64",
	"--symlink", "usr/sbin", "/sbin",
	"--ro-bind-try", "/etc/ld.so.cache", "/etc/ld.so.cache",
	"--ro-bind-try", "/etc/fonts", "/etc/fonts",
	// where Debian-family Ghostscript keeps its settings
	"--ro-bind-try", "/etc/ghostscript", "/etc/ghostscript",
}

func closeSandboxExtras(cmd *exec.Cmd) {
	for _, file := range cmd.ExtraFiles {
		file.Close()
	}
	cmd.ExtraFiles = nil
}

func runSandbox(cmd *exec.Cmd) error {
	defer closeSandboxExtras(cmd)
	return cmd.Run()
}

// sandboxCommand only allows the pinned decoders and runs them by
// absolute path, so the sandbox never depends on the inherited PATH.
func sandboxCommand(ctx context.Context, tool string, args []string, source, outputDir string, largest int64) (*exec.Cmd, error) {
	if err := sandboxReady(tool); err != nil {
		return nil, fmt.Errorf("%s", err.Message)
	}
	return sandboxProcess(ctx, decoderPath(tool), args, source, outputDir, largest)
}
