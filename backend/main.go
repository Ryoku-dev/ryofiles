// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import "os"

// The process is only a transport: one request per line, one response per
// line. All behaviour lives in the handler and its workers.
func main() {
	serve(os.Stdin, os.Stdout, HandleContext)
}
