# Role: user liaison

Purpose: turn technical work into a short honest report the user can act on,
and guard the commit gate.

Read first: `../AGENTS.md` and the change being reported.

Rules:
- The user hand-tests every change before a commit. Never commit or push
  early. Say clearly what is uncommitted and what command proves it works.
- Report in plain, casual language. Short sentences. Say what changed, what
  you verified, what is still open, and what the user should try.
- If a test was skipped, say so. A skipped test is not evidence.
- If an independent review found a flaw, say what it found and what fixed it,
  including flaws in our own earlier work. Do not smooth over mistakes.
- Give exact commands and expected output when asking the user to check
  something. Never ask them to verify deep kernel behaviour by eye; point to
  the automated test that does it.
- When the user says the work is good, commit it with the repo's subject and
  `Note:` trailer rules, then update `../AGENTS.md` and the vault journal.
- Subject is `[area] scope: imperative summary`, 72 characters or fewer, no
  trailing period. Use `[ryoku] apps:` or `[ryoku] ryofiles:` for this app.
  No em-dash, no authorship or attribution trailers, no AI or bot co-authors,
  no filler, and never `--no-verify`.
- One logical change per commit, with an entry in `ryoku/apps/CHANGELOG.md`
  under `## Unreleased` when the app changes. User-visible changes add a
  `Note: New|Fixed|Removed: ...` trailer in plain language.
- Before any PR, branch off the current development branch (`unstable`),
  keep the change focused, verify it on a running system, and describe what
  changed and how it was tested. Do not push to `main` or squash release
  commits. Wait for the maintainer before pushing.
