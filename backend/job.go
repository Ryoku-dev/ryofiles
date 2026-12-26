// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

// What a change of a job does. A rename stays in its folder, a move leaves it
// and may bring a new name, make puts a new file beside an old one that stays
// as it is, and folder is a folder that has to be made first.
const (
	jobFolder = "folder"
	jobRename = "rename"
	jobMove   = "move"
	jobMake   = "make"
	jobTrash  = "trash"
)

const (
	jobPlanned = "planned"
	jobRunning = "running" // also one whose backend was killed halfway
	jobDone    = "done"
	jobBack    = "back" // put back
)

// jobStamp tells whether a file is still the one that was planned with.
type jobStamp struct {
	Dev  uint64 `json:"dev,omitempty"`
	Ino  uint64 `json:"ino,omitempty"`
	Size int64  `json:"size,omitempty"`
	Time int64  `json:"time,omitempty"` // changed, in nanoseconds
}

// JobChange is one thing a job does, and after it what is needed to undo it.
type JobChange struct {
	Do   string `json:"do"`
	Path string `json:"path,omitempty"` // the file as it is now, whole path; empty for a folder
	To   string `json:"to,omitempty"`   // where it will be, whole path; empty for the Trash
	Kind Kind   `json:"kind,omitempty"`
	Size int64  `json:"size,omitempty"` // as it is now
	Most int64  `json:"most,omitempty"` // make: the new file is never larger
	Why  string `json:"why,omitempty"`  // in a few plain words, when it is not obvious
	Like string `json:"like,omitempty"` // trash: the same file that stays

	How     *JobMaking `json:"how,omitempty"`
	Was     jobStamp   `json:"was,omitzero"`
	LikeWas jobStamp   `json:"likeWas,omitzero"`

	Done   bool     `json:"done,omitempty"`
	Now    string   `json:"now,omitempty"`    // where it went in the Trash
	Made   jobStamp `json:"made,omitzero"`    // the file that was made
	Failed string   `json:"failed,omitempty"` // why it could not be done or put back
}

// JobMaking says how a smaller file is made. It is worked out with the plan, so
// that the work does what was shown.
type JobMaking struct {
	What    string  `json:"what"` // picture, video, sound, pdf
	Wide    int     `json:"wide,omitempty"`
	High    int     `json:"high,omitempty"`
	Seconds float64 `json:"seconds,omitempty"`
	Video   int     `json:"video,omitempty"` // kilobits a second
	Sound   int     `json:"sound,omitempty"`
}

// JobLeft is a file the job leaves alone, and why.
type JobLeft struct {
	Path string `json:"path"`
	Why  string `json:"why"`
}

// JobPlan is what a tool worked out, and later the record of what was done.
type JobPlan struct {
	ID      string      `json:"id"`
	Tool    string      `json:"tool"`
	State   string      `json:"state"`
	Folder  string      `json:"folder"`          // the folder it works in
	Away    bool        `json:"away,omitempty"`  // that is not the one the person has open
	Says    string      `json:"says"`            // one line: "48 files get new names"
	Notes   []string    `json:"notes,omitempty"` // what the person should know before a yes
	Frees   int64       `json:"frees,omitempty"` // bytes, once the Trash is empty
	Planned int64       `json:"planned"`         // Unix seconds
	Applied int64       `json:"applied,omitempty"`
	Changes []JobChange `json:"changes"`
	Left    []JobLeft   `json:"left,omitempty"`
}

// jobHere is where the person is: the open folder and what is chosen in it.
type jobHere struct {
	Folder string   `json:"folder"`
	Chosen []string `json:"chosen"`
}
