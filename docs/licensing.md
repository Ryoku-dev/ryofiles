# Licensing Ryofiles

Ryofiles uses the [GNU General Public License, version 3 only](../LICENSE).
The project identifier is [`GPL-3.0-only`](https://spdx.org/licenses/GPL-3.0-only.html).
The example at the end of the GNU text mentions later versions. The
[Ryofiles notice](../NOTICE) specifies version 3 only. Keep the GNU text
unchanged.

## Adding a source file

Copy the header from [a Go file](../backend/main.go) for Go, QML and
JavaScript. Use the comment prefix from [the launcher](../run.sh) for
shell, Nix, desktop entries and `qmldir`. Include tests and generated
launcher templates. A shell script's first line must remain its shebang.
Leave a blank line between the header and any Go build constraint.

<!-- REUSE-IgnoreStart -->
```go
// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only
```
<!-- REUSE-IgnoreEnd -->

Use the appropriate year and rights holder. Preserve existing credits
when adapting a file. Check the original terms and permission to include
the work before adding third-party code or artwork.

[REUSE.toml](../REUSE.toml) records the terms for documentation, images
and files such as `VERSION`, `go.sum` and `flake.lock`. Keep those entries
specific to the files they describe. The screenshot entries cover the
project's captures. They grant no separate rights to artwork shown in a
preview. [LICENSES/GPL-3.0-only.txt](../LICENSES/GPL-3.0-only.txt) links
to the root license for [REUSE](https://reuse.software/spec-3.3/).

## Credits and dependencies

- The mark and the ruler in [HeadingTicks.qml](../quickshell/HeadingTicks.qml)
  come from [Ryoku](https://github.com/Ryoku-dev/ryoku). The ruler adapts
  the Hub's [Masthead.qml](https://github.com/Ryoku-dev/ryoku/blob/4eb387771505e752812f6aff6cf23460fd684043/ryoku/hub/quickshell/components/sheet/Masthead.qml).
- Go, `golang.org/x/image` and `golang.org/x/sys` share the
  [Go Authors' BSD 3-Clause notice](../third_party/go/LICENSE). Check the
  notices again when changing the toolchain or [dependencies](../backend/go.mod).
- Separately installed tools and UI libraries retain their own licenses.
  Review their terms before bundling them.

## Publishing a downloadable build

1. Verify permission to distribute contributions and imported material.
   Check that [NOTICE](../NOTICE) records the credits and that both
   packaging paths include the required third-party notices.
2. Run `reuse lint` at the repository root to catch missing or invalid
   metadata. Run `tests/licensing.sh` to compare the staged notices with
   their originals and exercise the license reader. For Nix, run
   `nix build` and check `result/share/licenses/ryofiles/` for `LICENSE`,
   `NOTICE` and `LICENSE-Go`.
3. Build from a clean, identified revision. Publish the complete
   corresponding source for that build alongside the binary at no extra
   charge, including local patches, build and installation scripts and
   any required dependency sources. Link the matching source directly
   from the download page and keep it available while offering the binary.
   The About link points to the project home and can move ahead of a release.
   See [GPLv3 sections 1 and 6](../LICENSE).
