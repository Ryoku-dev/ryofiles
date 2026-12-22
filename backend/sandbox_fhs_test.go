// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import "testing"

func TestFHSAlternativesAreReadOnly(t *testing.T) {
	for i := 0; i+2 < len(fhsBinds); i++ {
		if fhsBinds[i] == "--ro-bind-try" &&
			fhsBinds[i+1] == "/etc/alternatives" &&
			fhsBinds[i+2] == "/etc/alternatives" {
			return
		}
	}
	t.Fatal("FHS sandbox does not expose /etc/alternatives read-only")
}
