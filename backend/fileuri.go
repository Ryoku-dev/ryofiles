// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"fmt"
	"strings"
)

// fileURI builds the canonical file:// URI used as the thumbnail cache key.
// It follows GLib's escaping: unreserved characters and !$&'()*+,=:@/ stay
// literal, while spaces, %, #, ?, ;, control bytes and non-ASCII are escaped.
// A stable URI matters because a different spelling would make a second cache
// entry for the same file.
func fileURI(path string) string {
	var b strings.Builder
	b.WriteString("file://")
	for i := 0; i < len(path); i++ {
		c := path[i]
		if uriByteAllowed(c) {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func uriByteAllowed(c byte) bool {
	switch {
	case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		return true
	}
	return strings.IndexByte("-._~!$&'()*+,=:@/", c) >= 0
}
