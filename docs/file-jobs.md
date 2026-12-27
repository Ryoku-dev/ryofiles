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
   What lies in a locked folder is left out of a plan, with a word on it, and so is
   a locked folder that would go to the Trash. A plan that could only fail is refused
   before the person is asked.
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
9. Plain words, and as little as the question needs. What a tool tells a model is
   listed below. It never quotes a file, and a place is told as `~/Pictures`, without
   the name of the account.
10. **No job without a way back.** gio puts what it takes from a drive into that
   drive's own Trash. When Ryofiles could not find it there again, the plan is
   refused. On FAT and exFAT, where files get new numbers each time the drive is
   plugged in, a file is known by its name, size and date. Files there that look the
   same may not swap names in a ring: after a cut nobody could say which one is
   which, so such a plan is refused.
11. **One plan is shown in one place.** The window draws it on the files, or the
   bubble lists it, never both and never neither. The backend decides that when it
   plans, and says it in `drawn`.
12. **Documents are opened only after the person's yes.** The backend asks once and
   keeps the answer; without a yes the answer is no.

## The parts

| File | What it holds |
|---|---|
| `backend/job.go` | what a plan is, where plans are kept, what a job may touch |
| `backend/job_run.go` | doing a plan and putting it back |
| `backend/job_tools.go` | the list of tools, their arguments and answers |
| `backend/job_ask.go` | the command line |
| `backend/job_mcp.go` | the same tools over the Model Context Protocol |
| `backend/job_window.go` | asking from the window: the button, `ask context` |
| `backend/job_view.go` | the window hearing of its plans, drawing, undo and redo |
| `job_rename.go`, `job_sort.go`, `job_smaller_tool.go`, `job_find.go`, `job_space.go` | the tools; files_trash is in `job_space.go` |

`files_look` and `files_find` (`backend/job_find.go`) only read. `files_find`
matches words against names and folder names, without regard to capitals or
accents, and by kind, date and size. With `"inside": true` it also looks for the
words in documents, if the person has allowed that: it reads PDFs (first 20 pages, `pdftotext` in the
sandbox), office files and plain text for 6 seconds, newest first, and says how
many it could not look into. With that yes the documents of the open folder are looked
into for a second and a half also when it was not asked for: a scan says nothing by its
name. What is not in the folder is then looked for in all of Home by name, and once more
without the days when nothing is from then, which the answer says. A size in MB counts
1024 x 1024, as the list does. Hidden folders, folders programs fill, links and
other disks mounted below are left out.

### The yes for documents

The first `"inside": true` searches nothing and answers with a question in the shape
of a plan (`asks` in `job.go`, `backend/job_documents.go`): a title, a note, "Allow",
and no rows. `ask apply` on it is the yes, `ask drop` the no, both kept in
`$XDG_CONFIG_HOME/ryofiles/documents.json`. A question counts once and for 15
minutes; one that was left alone counts as neither. After a no nothing is asked
again and only names are searched. The switch is in Settings, Ask. No tool can set
it, and a file that is missing or damaged is no yes.

## What a model can learn

- At the start: the open folder, how many files are chosen and up to 12 of their
  names, or up to 12 names from the folder when none is chosen.
- Names of files and folders, sizes, dates, how many there are, and how full the disk is.
- When it measures: how many hidden files there are and their room, how much is in
  the Trash, and which files are spare copies.
- In a plan: the day a JPEG photo was taken, which is read inside the file, which
  files are the same byte for byte, and that a file is locked or damaged.
- Only after the person's yes, whether a document holds a **whole word** it asked for, up to 20 words a question.
  Something with a digit in it, like `ab12-x9`, counts only when it was asked for in
  full. So a text cannot be read out piece by piece, but a word can be guessed: a
  model could try all four-digit numbers one after the other, or the groups of a card
  number, without learning their order.
- Not opened to look for words: a file whose name, or a folder above it, speaks of passwords,
  PINs, keys, logins, wallets or recovery codes, in about 25 languages (`secret.go`).
- Opened on this computer but told nothing of: a document that shows a password or a
  key in a usual form, such as "password: x", "Kennwort ist x" or a table with a
  column for it. **A password that stands in a text without such a word is not
  recognised**, and neither are many that are called one in an unusual way.
- Never the name of the account: the bubble, the window and a model get the same
  answer, and `~` stands for the account in every place (`placeName`).

**A name a model is told means one place, and leads back to it.** Every file and folder
is told with its whole place (`jobHere.place`): `~/Pictures/a.jpg`,
`/run/media/~/STICK/a.jpg` or `/mnt/data/a.jpg`. It means the same whatever folder
comes with it in the next call.

**A file named with a folder is in that folder and nowhere else** (`filesCalled`). If it
is not there the answer says so and nothing is planned, however many files of that name
are elsewhere. It may name the one in the open folder, so a model can ask for that one
knowingly. Without a folder in the call `Photos/a.jpg` can also start on the drive
Photos, but not while the open folder has a Photos of its own (`cutShort`). A name that
nobody told and that fits two places, such as `STICK/a.jpg`, is refused with both named
(`onePlace`).

`.`, `./` and an empty name are the folder itself and no file (`jobFile`): taken as one
they would put all of it in the Trash. `..` in a name is never followed.

Only `*` makes a pattern (`namePattern`). `Report [1].pdf` and `Who?.mp4` are names of
files: when one is gone, `Report 1.pdf` is not taken in its place.

**Ryofiles alone says what a cleaned place means.** Ryoni takes the account's name out
of the person's words before a model reads them: a folder called like the account, in
any capitals, or like it at a computer (`NAME@pc`), right after `home`, `media`, `mnt`,
`users` or `mail`, becomes `~` (`~@pc`). So does the start of a longer name when no
letter, digit or ending goes on with it: `Mail/NAME CV.pdf` is `Mail/~ CV.pdf`, and
`Mail/NAME2.pdf` stays. `placeName` hands out the same form, and
`toldPlaces` takes it back: a `~` further on in a place is a folder really called `~`
or any that stands for the account, looked up in the folder it is in. One fits: that
is the place. More fit: the answer names them and nothing is planned. So nobody else
has to turn it back, and `initialize` says so with
`capabilities.experimental["ryoku/places"]`. A Ryoni that knows it passes places on as
written, `/./` too; one that does not puts the account's name in, which is read like `~`.

| Folder | It is told as |
| --- | --- |
| `/mnt/NAME/x` | `/mnt/~/x` |
| `/mnt/NAME/x`, beside a folder called `~` | `/mnt/~/./x` |
| `/mnt/~/x`, a folder really called `~` | `/mnt/./~/x` |
| `/mnt/disk/home/NAME@pc/x` | `/mnt/disk/home/~@pc/x` |
| `/mnt/data/Mail/NAME CV.pdf` | `/mnt/data/Mail/~ CV.pdf` |
| the same, beside a file called `~ CV.pdf` | `/mnt/data/Mail/~ CV.pdf/.` |
| `/run/media/NAME/NAME/x`, a stick with that label | `/run/media/~/NAME/x` |
| `x` in the home folder, while the tool works in or beside a folder with its own `~/x` | `~/./x` |

`~/` at the start is always the home folder. A model may still mean the end of a place
by it: `~/a.txt` beside `/run/media/~/home`, where `/run/media/~/home/~/a.txt` is. If
both are there the answer names both, the home folder's as `~/./a.txt` (`alsoHome`).
Two folders that differ only in capitals have no name of their own, so neither is taken
until the person has opened it. `NAME@pc` beside `NAME` is told apart: `~@pc` and `~/.`.

Plans lie in `$XDG_STATE_HOME/ryofiles/jobs`, one JSON file each and beside it a list
of what is done, one line for each change.

## By hand

`tests/jobs.py BACKEND FOLDER` walks every tool in a home of its own and compares the
files before and after. `tests/jobs-killed.py` kills jobs, and their undo, halfway.


A package takes `ryofiles --ask VERB`. In a checkout it is
`backend/ryofiles-backend ask VERB`.

```
ask context              what the running window shows, for Oni Helper's key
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

## From the window

The window's backend has one random token of 12 letters. A context made for
that window carries it in `data.window` beside `data.here` (the snapshot
`$XDG_RUNTIME_DIR/ryofiles/here-<token>.json`, mode 0600, removed when the
window closes; one a killed window left goes a day later) and `data.draws`. A plan keeps the token. The token gives no
right: it only says which window hears of the plan.

Closing the window while a job is taken back or done again lets that end first,
for up to 5 seconds. A start in that time waits for it and then opens a new window
(`files open` answers "leaving"). An ordinary move of many files is not waited for: the window
sends its files a few at a time, so what was not sent stays where it was, and
nothing is lost. A backend that had to be started again looks what became of the
plan that is drawn. It also tells of the window's plans that are there, with `"old":true`,
and the window takes those it never heard of. A Redo that had not begun is dropped.

`ask context` asks the running window with `qs ipc ... call files context`. The
window answers one JSON line `{path, paths, name, mode, box, window}`; `window`
is the token, which the reply to `ping` gave it. `RYOKU_QS` names another qs.

Requests, one line each like all others:

```
jobAsk   {path: <folder or "trash:">, paths, text, name, mode: "draws" | "", box: [x,y,w,h]}
         -> {status: "open" | "off" | "missing" | "failed", said}
jobView  {name: <plan id>} -> {id, state, tool, says, yes, folder, total, frees,
         marks: [{path, do, name, into, isNew, note, like}], stays, left}
jobUndo  {name} -> {ok, code, said, undone}   undone: how many files are back
jobAgain {name} -> {ok, code, said, id}       a new plan, applied at once
event    {"id":0,"event":"job","job":<id>,"state":"planned|running|done|back|gone"}
```

`missing` with nothing in `said`: Ryoku Settings opened at Oni Helper. Where Ryoni has
no package (Fedora, Void Linux) and is not there, `said` says so and nothing opens.

`do` is rename, move, trash or make; at most 5000 marks, none outside `folder`.
`jobAgain` works on a plan that was put back and only for the same files (inode,
size and time; inode for folders), else it answers `stale`. Events come only for
plans with the window's token, once for each state.

A plan is `drawn` when the context said `draws`, every file of it lies in the plan's
folder and there are at most 5000. The window then goes to that folder; the home
folder is drawn only when it is the open one, since it can also be the Home page. If
the window went to the details table meanwhile, it changes to the list to draw it.
Any other plan is listed in the bubble (`drawnHere`). A plan stays drawn while another
one is done or taken back. When the person opens another folder meanwhile, it waits in its own. A question without files, like
the one about documents, is always sent as `drawn`, so that nobody looks for rows.

While a job runs the window asks for its view every two seconds. `state` is then
`running`, or `halted` when nobody works on it any more: it was killed, or could not
put everything back. The window stops drawing it and offers Undo.

What was done is asked again with `jobView`: a job of copies may have made one of
two, and then one is told and one can be put back. After a yes, an undo or a redo the
files the window had sent as chosen are followed to their new names in `data.here`
(`followChosen`), so the next question in the same bubble is about the same files.
What the bubble finishes while the window takes something else back is put into the
undo list after it.

What goes to the Helper is kept within its
limits: title 80 characters, button 24, note 300 in whole sentences, names 200
with the middle cut, and a found file whose path is over 1024 is not listed.
