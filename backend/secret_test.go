// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The owner's own VPN file showed part of its private key on its card.
func TestSecretsStayCovered(t *testing.T) {
	const word = "hunter2hunter2"
	cases := []struct {
		name, text string
		covered    bool
	}{
		{"home.conf", "[Interface]\nPrivateKey = " + word + "\n", true},
		{"id_ed25519", "-----BEGIN OPENSSH PRIVATE KEY-----\n" + word + "\n", true},
		{"notes.txt", "wifi\npassword: " + word + "\n", true},
		{"server.pem", "-----BEGIN CERTIFICATE-----\nabc\n", false},
		{"both.pem", "-----BEGIN CERTIFICATE-----\nabc\n-----BEGIN RSA PRIVATE KEY-----\n" + word, true},
		{".env", "MODE=" + word + "\n", true},
		{".env.example", "MODE=fast\n", false},
		{"app.yaml", "db:\n  password: " + word + "\n", true},
		{"app.toml", "password = \"${DB_PASSWORD}\"\n", false},
		{"openapi.yaml", "password:\n  type: string\n", false},
		{"login.go", "package login\n\nvar password = readPassword()\n", false},
		{"id_ed25519.pub", "ssh-ed25519 AAAAC3Nza me@home\n", false},
		{"README.md", "Set your token first.\n", false},
	}
	for _, c := range cases {
		path := filepath.Join(t.TempDir(), c.name)
		if err := os.WriteFile(path, []byte(c.text), 0o600); err != nil {
			t.Fatal(err)
		}
		for _, limit := range []int{24, 0} {
			got, apiErr := readTextFor(context.Background(), path, limit, false)
			if apiErr != nil {
				t.Fatalf("%s: %v", c.name, apiErr)
			}
			if (got.Form == formSecret) != c.covered {
				t.Errorf("%s: form %q, want covered %v", c.name, got.Form, c.covered)
			}
			if raw, _ := json.Marshal(got); c.covered && strings.Contains(string(raw), word) {
				t.Errorf("%s: the reply carries the secret", c.name)
			}
		}
		shown, _ := readTextFor(context.Background(), path, 0, true)
		if c.covered && !strings.Contains(plainOf(shown.Lines), word) {
			t.Errorf("%s: not shown when asked", c.name)
		}
	}
}
