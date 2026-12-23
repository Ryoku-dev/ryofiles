// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"path/filepath"
	"regexp"
	"strings"
)

// formSecret is the reply for a file with a key or a password in it: what it is,
// and none of its words. Only a request that asks to reveal it gets those.
const (
	formSecret = "secret"
	modeReveal = "reveal"
)

var (
	secretNames = map[string]bool{
		"id_rsa": true, "id_dsa": true, "id_ecdsa": true, "id_ed25519": true, "id_ecdsa_sk": true, "id_ed25519_sk": true,
		".netrc": true, "_netrc": true, ".pgpass": true, ".my.cnf": true, ".git-credentials": true, ".htpasswd": true,
		"credentials": true, "credentials.json": true, "secrets.json": true, "secrets.yaml": true, "secrets.yml": true,
		"secrets.toml": true, "shadow": true, "gshadow": true, ".vault-token": true, "wp-config.php": true,
	}
	secretEndings = map[string]bool{".pem": true, ".key": true, ".ovpn": true, ".ppk": true, ".p8": true, ".jks": true, ".keytab": true, ".age": true}
	// a certificate is for everybody, a public key too
	openWords = regexp.MustCompile(`-----BEGIN (CERTIFICATE|PUBLIC KEY|SSH2 PUBLIC KEY|CERTIFICATE REQUEST)`)

	secretWords = regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY|(?mi:^\s*(PrivateKey|PresharedKey)\s*=\s*\S)|AGE-SECRET-KEY-1|\bgh[pousr]_[A-Za-z0-9]{30}|\bsk-[A-Za-z0-9_-]{24}|\bAKIA[A-Z0-9]{16}\b`)
	// In code a line like this names a variable, so only settings and notes are asked.
	secretSetting = regexp.MustCompile(`(?mi)["']?[a-z0-9_.-]*(password|passwd|passphrase|secret|api[_-]?key|private[_-]?key|access[_-]?key|token)["']?\s*[:=]\s*["']?[^\s"'${}<>*,;()]{8,}`)
	settingForms  = map[string]bool{"JSON": true, "YAML": true, "TOML": true, "Settings": true}
)

// keepsSecret says whether text shows a key or a password. A tile, a card or a
// panel can be seen by whoever looks at the screen, so a doubt counts as one.
func keepsSecret(path, text string, spec *language) bool {
	name := strings.ToLower(filepath.Base(path))
	if secretWords.MatchString(text) || secretNames[name] {
		return true
	}
	if secretEndings[filepath.Ext(name)] {
		return !openWords.MatchString(text)
	}
	if name == ".env" || strings.HasPrefix(name, ".env.") || filepath.Ext(name) == ".env" {
		return !strings.HasSuffix(name, ".example") && !strings.HasSuffix(name, ".sample")
	}
	return (spec == nil || settingForms[spec.name]) && secretSetting.MatchString(text)
}
