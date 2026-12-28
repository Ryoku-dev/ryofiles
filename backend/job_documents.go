// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Looking inside documents needs the person's yes, once. What a model says or
// is told has no part in it: the answer is kept here, and files_find asks here.

package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

// DocumentsResult tells whether files_find may look inside documents.
type DocumentsResult struct {
	Inside bool `json:"inside"`
}

func documentsFile() (string, error) {
	config := os.Getenv("XDG_CONFIG_HOME")
	if !filepath.IsAbs(config) {
		home, err := os.UserHomeDir()
		if err != nil || !filepath.IsAbs(home) {
			return "", errors.New("no home folder")
		}
		config = filepath.Join(home, ".config")
	}
	return filepath.Join(config, "ryofiles", "documents.json"), nil
}

// documentsInside answers no unless the file says yes in so many words. asked is
// false until the person has said either.
func documentsInside() (yes, asked bool) {
	path, err := documentsFile()
	if err != nil {
		return false, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return false, false
	}
	var kept struct {
		Inside *bool `json:"inside"`
	}
	if json.Unmarshal(data, &kept) != nil || kept.Inside == nil {
		return false, false
	}
	return *kept.Inside, true
}

func keepDocumentsInside(yes bool) error {
	path, err := documentsFile()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(DocumentsResult{Inside: yes})
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".documents-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name()) // nothing is left there after the rename
	_, err = file.Write(append(data, '\n'))
	if err = errors.Join(err, file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

// documentsSetting is the switch in the window's settings: mode on, off, or ""
// to only ask how it stands.
func documentsSetting(mode string) (DocumentsResult, *APIError) {
	if mode != "" {
		if mode != "on" && mode != "off" {
			return DocumentsResult{}, apiError(errBadRequest, msgInvalidRequest)
		}
		if keepDocumentsInside(mode == "on") != nil {
			return DocumentsResult{}, apiError(errOperation, msgOperation)
		}
	}
	yes, _ := documentsInside()
	return DocumentsResult{Inside: yes}, nil
}

// askDocuments is the question, in the shape of a plan, so that only the yes in
// the bubble can answer it. It names no file and changes none.
func askDocuments(here jobHere) (jobAnswer, error) {
	plan := &JobPlan{
		ID: rand.Text()[:12], Tool: "files_find", State: jobPlanned, Folder: here.open(), Asks: asksDocuments,
		Says: "Look inside your documents to find things?", Yes: "Allow", Planned: time.Now().Unix(), Changes: []JobChange{},
		// planView keeps 300 characters of it
		Notes: []string{"Your documents are read on this computer, and this search never sends their text. The model only learns the names of the documents that contain the words it searched for",
			"Your yes counts for every model you use with Ask, also for online ones",
			"You can change it in the settings of Ryofiles, under Ask"},
	}
	if savePlan(plan) != nil {
		return jobAnswer{}, errors.New("the question could not be kept")
	}
	if dir, err := jobsDir(); err == nil {
		prunePlans(dir)
	}
	return jobAnswer{Plan: plan, Text: "The person is asked now whether documents may be looked into. Nothing was searched. Stop here."}, nil
}

const asksDocuments = "documents"

// answerDocuments keeps the person's answer. A question counts once and for as
// long as a plan does; one that was left alone counts as neither.
func answerDocuments(id string, yes bool) *APIError {
	log, lockErr := lockJob(id)
	if lockErr != nil {
		return lockErr
	}
	defer log.Close()
	plan, err := loadPlan(id)
	if err != nil {
		return err
	}
	if plan.Asks != asksDocuments || plan.State != jobPlanned || time.Since(time.Unix(plan.Planned, 0)) > jobFresh {
		return apiError(errJobGone, msgJobGone)
	}
	if keepDocumentsInside(yes) != nil {
		return apiError(errOperation, msgOperation)
	}
	if dir, err := jobsDir(); err == nil {
		removeJob(dir, id)
	}
	return nil
}
