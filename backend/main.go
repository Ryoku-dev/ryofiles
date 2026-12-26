// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import "os"

// The process is only a transport: one request per line, one response per
// line. All behaviour lives in the handler and its workers. `ask` is the other
// way in: file jobs, one command at a time.
func main() {
	if len(os.Args) > 1 && os.Args[1] == "ask" {
		os.Exit(ask(os.Args[2:], os.Stdin, os.Stdout, os.Stderr))
	}
	serve(os.Stdin, os.Stdout, HandleContext)
}
