# Ryofiles v0.15.0 security review packet

Prepared 2026-12-13. The review itself is a human task and remains open. This
packet gives the reviewer the scope, the commands, the gates and a findings
format. Passing tests is not a review, and this file does not claim one.

## Why this exists

A file manager reads and writes every file on the machine. A decoder bug
reached through a crafted image or PDF can become code execution, and a
mistake in an operation can destroy data. `SECURITY.md` is the contract;
this packet is the route through it for a reviewer who did not write the code.

## Scope

In scope:

- `backend/`: protocol, path checks, operations, trash roots, sandbox launch,
  thumbnail cache, devices and the start folder.
- `updater/`: the only network code. It is gated off in packaged installs.
- `quickshell/`: QML and JS. The UI holds intent only and must never decide a
  path is safe.
- `package.sh`, `ryoku-ryofiles-lock`, `install.sh`, `nix/`: launch paths,
  the singleton lock, file modes and what the package installs.

Out of scope: the user's session, the kernel, the decoders themselves, the
Ryoku QML modules, and network shares (backlog).

## Read first

1. `SECURITY.md`: the four gates, the threat model and the residual list.
2. `POLICIES.md`: error messages, honest UI, protocol skew, destructive
   phases.
3. `OPEN-BUGS.md` and `FIXES.md`: what is known and what was fixed.
4. `AGENTS.md`: the hard rules, especially no network in the backend and no
   unsandboxed C decoder.

## Commands

```sh
cd backend && go test -count=1 ./...
cd updater && go test -count=1 ./...
for f in quickshell/lib/*.test.mjs; do node "$f"; done
./package.sh
```

The backend suite includes the sandbox and isolation probes. They need
unprivileged user namespaces. On NixOS run the tests inside `nix develop` with
`-ldflags "$RYOFILES_TEST_LDFLAGS"`; a plain `go test` there fails on the
`/usr/bin` defaults.

## Gate checklist

For each gate, ask the question and record the evidence.

1. Backend-only validation
   - Can any QML-supplied path reach `stat`, `open`, `rename`, `remove` or a
     trash call without the backend's path checks?
   - Are symlinks in earlier path parts checked at the point of use?
2. No shell text
   - Is every command a fixed argument array? Any `sh -c`, backticks or
     string-built argv?
   - Is `--` used before user data where the tool supports it?
3. Decoder isolation
   - Are C decoders always inside bwrap, with no fallback?
   - Are the seccomp filters applied, the environment cleared and the mounts
     capped?
   - Do the in-process Go stills respect 64 MiB, 2 MP and 1 MP for JPEG?
4. Cache privacy
   - 0700 directories, 0600 files, ownership and type checks, `O_NOFOLLOW`
     reads, and a key that includes the source mtime.
5. Protocol bounds
   - The request-id regex, the 64 KiB boundary, oversized lines, malformed
     JSON and unknown commands.
6. Operations
   - No overwrite by default, Trash before permanent delete, confirmation on
     destructive actions, EXDEV copy-then-remove, fd-pinned removal, and
     cancel that reports what actually happened.
7. Updater
   - https-only origin, clean tree, fast-forward only, NixOS refusal, runtime
     lock, rollback copies, and the 0600 state file. The signature gate is
     implemented and ships off.
8. Packaging
   - The launcher pins `/usr/bin/qs` and keeps the lock helper.
   - `RYOFILES_AUTOUPDATE=0` is exported, so the network component is off.
   - Installed files are not world-writable; the desktop entry and icon match
     the installed paths.
9. Trusted QML
   - No XHR, no web view, no `loadHtml`, no runtime QML creation. The
     `trusted-qml.test.mjs` guard covers this.

## Specific things to try

- A crafted PNG or JPEG at the caps, a truncated file, and a header that
  claims huge dimensions.
- A symlink in a listing, in a cache entry and in a trash root.
- Filenames with a newline, quotes, a leading dash, and invalid UTF-8.
- Paths with `..`, a double slash, a trailing slash and an embedded NUL.
- A folder with 100k entries, then cancel a copy mid-flight.
- A planted `.Trash-$uid` on a writable mount.
- The updater against a non-git tree and against a wrong origin.
- A package tree installed under a prefix with spaces in the path.

## Findings format

| ID | Severity | Area | What happened | Evidence | Expected | Fix and test |
|---|---|---|---|---|---|---|
| R-01 | blocker / high / medium / low | backend, updater, QML, package | one sentence | command and output | safe behavior | commit and test name |

File confirmed problems in `OPEN-BUGS.md`; when fixed, record the proof in
`FIXES.md` and add a dated entry to `SECURITY.md`.

## Sign-off

- Reviewer:
- Date:
- Version reviewed: `cat VERSION`
- Verdict: ship / fix first / stop
- Accepted residuals, with the reason:
