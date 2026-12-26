<!--
SPDX-FileCopyrightText: 2026 Ryofiles contributors
SPDX-License-Identifier: GPL-3.0-only
-->

# File jobs

A file job is work somebody asks for in words: "rename these by date", "sort this
folder". A helper turns the words into one call of one tool here. The tool changes
nothing. It works out a plan, keeps it, and answers with its number. The window
draws the plan in the file view, the person says yes, and only then the backend
does it. One press puts everything back.

## Rules

1. **A tool never changes a file.** Tools look or plan. Doing a plan is a command of
   its own (`ask apply`), for the button a person presses. No tool can call it.
2. **The plan is exact.** It names every file, its new place and its new name. What
   cannot be known before, the size of a smaller film, is a limit that is kept.
3. **What was planned is what happens, or nothing does.** Each file is looked at again
   before the first change: another size, date or file under that name stops the job.
4. **All or nothing** for new names, moves and the Trash. If one fails, or the person
   stops it, those already done are put back. Smaller copies stand alone: one that
   fails is named and the others stay, since nothing old was touched.
5. **Nothing is written over and nothing is deleted.** Away means the Trash.
6. **Every job can be put back**, also after the window was closed or the backend was
   killed halfway. What the person changed since then is left alone and named, also a
   file an editor saved anew: it cannot be told from another file under that name.
7. **A job stays where the person is**: the open folder and what is chosen in it. A
   folder elsewhere has to be named, and the plan then says that it is elsewhere. A
   row names the way to a file that is not directly in the plan's folder.
8. **Never in the way of programs**: no system folders, no hidden files unless that
   folder is the open one, never a project taken apart, never a download that runs.
9. Plain words, no paths of others, and no words out of files: a tool tells names,
   sizes and dates, and whether a document holds a word that was asked for. It never
   tells what is written in a file.

## The parts

| File | What it holds |
|---|---|
| `backend/job.go` | what a plan is, where plans are kept, what a job may touch |
| `backend/job_run.go` | doing a plan and putting it back |
| `backend/job_tools.go` | the list of tools, their arguments and answers |
| `backend/job_ask.go` | the command line |
| `backend/job_mcp.go` | the same tools over the Model Context Protocol |
| `job_rename.go`, `job_sort.go`, `job_smaller_tool.go`, `job_find.go`, `job_space.go` | the tools; files_trash is in `job_space.go` |

`files_look` and `files_find` (`backend/job_find.go`) only read. `files_find`
matches words against names, folder names and what documents say, without
regard to capitals or accents. It reads PDFs (first 20 pages, `pdftotext` in the
sandbox), office files and plain text for 6 seconds, newest first, and says how
many it could not look into. Hidden folders, folders programs fill, links and
other disks mounted below are left out. A file that holds a key or a password
counts by its name only.

Plans lie in `$XDG_STATE_HOME/ryofiles/jobs`, one JSON file each and beside it a list
of what is done, one line for each change.

## By hand

`tests/jobs.py BACKEND FOLDER` walks every tool in a home of its own and compares the
files before and after. `tests/jobs-killed.py` kills jobs, and their undo, halfway.


A package takes `ryofiles --ask VERB`. In a checkout it is
`backend/ryofiles-backend ask VERB`.

```
ask mcp                  the tool server, JSON-RPC lines on stdin and stdout
ask call NAME JSON       one tool call, for tests: [--folder DIR] [--chosen PATH] [--json]
ask show ID              the whole plan as JSON
ask apply ID             does it, once, within 15 minutes of the plan
ask drop ID              forgets a plan nobody applied
ask undo ID              puts it back
ask open PATH            shows a found file in its folder
```

`apply` and `undo` print lines of progress and then one line with `ok`, `said`
and `undo`, the receipt. Where the person is comes from `RYOKU_ASK_CONTEXT`:
`{"where": "...", "data": {"folder": "/home/me/Downloads", "selected": ["a.jpg"]}}`.
For a large selection `data.here` names a file under
`$XDG_RUNTIME_DIR/ryofiles/` that holds `{"folder": ..., "chosen": [...]}`. It is
read again for each call.
