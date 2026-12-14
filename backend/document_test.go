// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"archive/zip"
	"encoding/xml"
	"os"
	"path/filepath"
	"testing"
)

func TestCreateBlankDocuments(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct {
		name  string
		parts map[string]string
	}{
		{"Blank & new.docx", map[string]string{
			"[Content_Types].xml": "Types", "_rels/.rels": "Relationships",
			"word/document.xml": "document",
		}},
		{"Sheet.XLSX", map[string]string{
			"[Content_Types].xml": "Types", "_rels/.rels": "Relationships",
			"xl/workbook.xml": "workbook", "xl/_rels/workbook.xml.rels": "Relationships",
			"xl/worksheets/sheet1.xml": "worksheet",
		}},
	} {
		req := Request{Cmd: "createDocument", Path: dir, Name: tc.name}
		result, apiErr := Handle(req)
		path := filepath.Join(dir, tc.name)
		if apiErr != nil || result != path {
			t.Fatalf("document = %v, %v", result, apiErr)
		}
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm()&0077 != 0 {
			t.Fatalf("document permissions: %v, %v", info, err)
		}
		r, err := zip.OpenReader(path)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()
		for _, part := range r.File {
			in, err := part.Open()
			if err != nil {
				t.Fatal(err)
			}
			var root struct{ XMLName xml.Name }
			err = xml.NewDecoder(in).Decode(&root)
			in.Close()
			if err != nil || root.XMLName.Local != tc.parts[part.Name] {
				t.Fatalf("unexpected part %q, root %v: %v", part.Name, root.XMLName, err)
			}
			delete(tc.parts, part.Name)
		}
		if len(tc.parts) != 0 {
			t.Fatalf("missing parts: %v", tc.parts)
		}
	}
}

func TestDocumentRefusesUnsafeTargets(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "existing.docx")
	writeTestFile(t, file, "keep")
	if err := os.Symlink(file, filepath.Join(dir, "alias.xlsx")); err != nil {
		t.Fatal(err)
	}
	for name, code := range map[string]string{
		"existing.docx": errExists, "alias.xlsx": errExists,
		"../escape.docx": errBadName, "entry.desktop": errBadName,
	} {
		if _, e := Handle(Request{Cmd: "createDocument", Path: dir, Name: name}); e == nil || e.Code != code {
			t.Errorf("%q: %v", name, e)
		}
	}
	if data, err := os.ReadFile(file); err != nil || string(data) != "keep" {
		t.Fatalf("existing file changed: %q, %v", data, err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 2 {
		t.Fatalf("unexpected artifacts: %v, %v", entries, err)
	}
}
