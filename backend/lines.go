// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
)

// An oversized line is answered with the reserved id 0. The real id may be
// past the cutoff, so guessing one from a truncated prefix would let an early
// fake "id" retire an unrelated pending callback in QML.
const tooLongCommand = "__too_long__"
const protocolNoticeID = 0

func tooLongLine() string {
	return fmt.Sprintf(`{"id":%d,"cmd":"%s"}`, protocolNoticeID, tooLongCommand)
}

// readLine reads one request with a hard size bound. A line that is too long
// is consumed in full and replaced with a rejection, so a single oversized
// request cannot end the session or leave the next request glued to its tail.
func readLine(reader *bufio.Reader) (string, error) {
	var out bytes.Buffer
	tooLong := false
	for {
		part, err := reader.ReadSlice('\n')
		if !tooLong && out.Len()+len(part) <= maxRequestBytes {
			out.Write(part)
		} else {
			tooLong = true
			out.Reset()
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if err != nil {
			if errors.Is(err, io.EOF) && out.Len() > 0 && !tooLong {
				return strings.TrimRight(out.String(), "\r\n"), nil
			}
			if tooLong {
				return tooLongLine(), nil
			}
			return "", err
		}
		if tooLong {
			return tooLongLine(), nil
		}
		return strings.TrimRight(out.String(), "\r\n"), nil
	}
}
