// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

// Trusted helper binaries, pinned by absolute path so a planted PATH entry can
// never supply one. The defaults match an FHS distribution such as Arch.
//
// A Nix build has no /usr/bin, so it replaces these at link time with
// `go build -ldflags "-X main.ffmpegBin=/nix/store/..."`. They are link-time
// constants in practice: nothing reads them from the environment or a config
// file at run time, so the running backend still never consults PATH.
var (
	bwrapBin    = "/usr/bin/bwrap"
	prlimitBin  = "/usr/bin/prlimit"
	ffmpegBin   = "/usr/bin/ffmpeg"
	ffprobeBin  = "/usr/bin/ffprobe"
	pdftoppmBin = "/usr/bin/pdftoppm"
	bsdtarBin   = "/usr/bin/bsdtar"
	// files_find reads PDFs with it; poppler brings it, as pdftoppm.
	pdftotextBin = "/usr/bin/pdftotext"
	bsdcatBin    = "/usr/bin/bsdcat"
	gitBin       = "/usr/bin/git"
	// OB-018: gio is pinned like lsblk and the decoders.
	gioBin = "/usr/bin/gio"
	// Ghostscript makes PDFs smaller. It is not a dependency of the package, so
	// the Nix build leaves this path, which does not exist there.
	gsBin = "/usr/bin/gs"
	// lsblkBin is pinned like the sandbox binaries. Tests replace it to
	// exercise failure paths.
	lsblkBin = "/usr/bin/lsblk"
	// udisksctl talks to the local udisks daemon over the system bus. It is
	// pinned like lsblk so no PATH entry can supply it; tests replace it.
	udisksctlBin = "/usr/bin/udisksctl"
)

// Sandbox layout knobs for systems whose decoders live outside /usr.
var (
	// sandboxClosure names a file that lists, one per line, the Nix store
	// paths a decoder needs at run time. Each is bound read-only into the
	// sandbox. Empty on FHS systems, where /usr already holds everything.
	sandboxClosure = ""
	// sandboxPATH is the PATH a decoder sees. Decoders are started by
	// absolute path and do not need it; it exists for the isolation tests.
	sandboxPATH = "/usr/bin"
)

// decoderPath maps a decoder name to its pinned binary. Any other name is
// refused, so a request can never pick the program the sandbox runs.
func decoderPath(tool string) string {
	switch tool {
	case "ffmpeg":
		return ffmpegBin
	case "ffprobe":
		return ffprobeBin
	case "pdftoppm":
		return pdftoppmBin
	case "pdftotext":
		return pdftotextBin
	case "bsdtar":
		return bsdtarBin
	case "bsdcat":
		return bsdcatBin
	case "git":
		return gitBin
	case "gs":
		return gsBin
	}
	return ""
}
