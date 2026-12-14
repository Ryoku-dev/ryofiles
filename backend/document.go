// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

// Only fixed, local document parts go into the package. The requested name
// is used for the final directory entry, never as XML or a ZIP member.
func createDocument(dir int, name string) error {
	var parts []documentPart
	switch strings.ToLower(filepath.Ext(name)) {
	case ".docx":
		parts = blankWord
	case ".xlsx":
		parts = blankWorkbook
	default:
		return apiError(errBadName, msgDocumentType)
	}

	// An unnamed inode disappears on failure. Publish only a complete ZIP,
	// without ever replacing a leaf, including a dangling shortcut.
	fd, err := unix.Openat(dir, ".", unix.O_TMPFILE|unix.O_WRONLY|unix.O_CLOEXEC, 0600)
	if err != nil {
		if errors.Is(err, unix.EOPNOTSUPP) || errors.Is(err, unix.EISDIR) || errors.Is(err, unix.EINVAL) {
			return apiError(errUnsupported, msgDocumentUnsupported)
		}
		return err
	}
	f := os.NewFile(uintptr(fd), "blank document")
	defer f.Close()
	if err := writeDocument(f, parts); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	// The unprivileged linkat form from open(2) uses our own still-open fd.
	return unix.Linkat(unix.AT_FDCWD, fmt.Sprintf("/proc/self/fd/%d", fd), dir, name, unix.AT_SYMLINK_FOLLOW)
}

type documentPart struct {
	path, content string
}

func writeDocument(w io.Writer, parts []documentPart) error {
	z := zip.NewWriter(w)
	for _, part := range parts {
		entry, err := z.CreateHeader(&zip.FileHeader{Name: part.path, Method: zip.Store})
		if err != nil {
			return err
		}
		if _, err := io.WriteString(entry, part.content); err != nil {
			return err
		}
	}
	return z.Close()
}

const (
	contentTypes = `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>`
	relationships = `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/`
)

var blankWord = []documentPart{
	{"[Content_Types].xml", contentTypes + `
<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>
</Types>`},
	{"_rels/.rels", relationships + `officeDocument" Target="word/document.xml"/></Relationships>`},
	{"word/document.xml", `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
<w:body><w:p/></w:body></w:document>`},
}

var blankWorkbook = []documentPart{
	{"[Content_Types].xml", contentTypes + `
<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>
<Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>
</Types>`},
	{"_rels/.rels", relationships + `officeDocument" Target="xl/workbook.xml"/></Relationships>`},
	{"xl/workbook.xml", `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"
xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
<sheets><sheet name="Sheet1" sheetId="1" r:id="rId1"/></sheets></workbook>`},
	{"xl/_rels/workbook.xml.rels", relationships + `worksheet" Target="worksheets/sheet1.xml"/></Relationships>`},
	{"xl/worksheets/sheet1.xml", `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
<sheetData/></worksheet>`},
}
