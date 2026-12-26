// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"path/filepath"
	"regexp"
	"slices"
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

// ── What files_find leaves shut ──
//
// Its answers go to a model, so it is stricter than a tile that is covered.

// secretStems are words for a password in the languages people name files in,
// and other things that open an account. Folded, as fold leaves them.
var secretStems = foldedAll("password", "passwd", "passwort", "passwoert", "kennwort", "kennwoert", "passphrase", "passcode",
	"mot de passe", "mots de passe", "motdepasse", "contraseña", "contrasenya", "palavra passe", "wachtwoord", "lösenord",
	"adgangskode", "passord", "salasana", "jelszó", "hasło", "hasła", "heslo", "hesla", "şifre", "parolă", "пароль", "пароли", "κωδικ",
	"密码", "密碼", "口令", "パスワード", "暗証番号", "비밀번호", "كلمة السر", "كلمة المرور", "סיסמ", "mật khẩu", "รหัสผ่าน",
	"hasel", "парол", "पासवर्ड", "recovery code", "recovery key", "recovery phrase", "backup code", "seed phrase", "seed words",
	"credential", "zugang", "anmeldedaten", "logindaten", "geheim", "wallet", "keystore", "keychain", "keyring", "privatekey", "private key",
	"apikey", "api key", "mnemonic",
	"tan list", "tanlist", "bitwarden", "lastpass", "keepass", "dashlane", "nordpass", "enpass", "authenticator", "cookies txt", "cookies json")

// secretWhole count only as a word of their own: a monkey is no key.
var secretWhole = foldedAll("pass", "pin", "pins", "puk", "otp", "totp", "2fa", "mfa", "token", "tokens", "key", "keys", "secret", "secrets",
	"pw", "pwd", "codes", "accounts", "login", "logins", "clave", "claves", "senha", "senhas", "parola", "parole d ordine", "secreto", "secretos", "segreto")

func foldedAll(words ...string) []string {
	for i, word := range words {
		words[i] = fold(word)
	}
	return words
}

// soundsSecret says whether a file's name, or a folder it lies in, tells of
// passwords or keys. files_find never opens such a file.
func soundsSecret(path string) bool {
	name := strings.Map(func(r rune) rune {
		if inWord(r) {
			return r
		}
		return ' '
	}, fold(plainPlace(path)))
	return slices.ContainsFunc(secretStems, func(word string) bool { return strings.Contains(name, word) }) ||
		slices.ContainsFunc(secretWhole, func(word string) bool { return standsAlone(name, word) || numbered(name, word) })
}

// numbered tells of a word with a number right behind it, like pin2024.
func numbered(name, word string) bool {
	return slices.ContainsFunc(strings.Fields(name), func(part string) bool {
		rest, ok := strings.CutPrefix(part, word)
		return ok && rest != "" && strings.Trim(rest, "0123456789") == ""
	})
}

// A password is shown as "password: x", "Kennwort fürs WLAN = x", "the password
// is x", in the line below, or as anything with a digit in the same line. A PIN
// only right after its name. Many are written in other ways and pass for text.
var secretShown = regexp.MustCompile(`(?:` + strings.Join(secretStems[:slices.Index(secretStems, "credential")], "|") + `)[^\n:=]{0,32}(?:[:=]|\b(?:is|ist|lautet|est|es)\b|\n)\s*\S` +
	`|(?:` + strings.Join(secretStems[:slices.Index(secretStems, "credential")], "|") + `)[^\n]{0,80}\d` +
	`|\bpin\b\D{0,12}\d{4}` +
	`|\b(?:pin|puk|cvv|cvc|otp|pw|pwd|pass|login|login code|senha|clave|parola)\b[^\n:=]{0,12}[:=]\s*\S`)

// showsSecret says whether the folded words of a document show a password. In a
// table the heading is enough: what is in the column cannot be told apart.
func showsSecret(name, folded string) bool {
	if ending := strings.ToLower(filepath.Ext(name)); ending == ".csv" || ending == ".xlsx" {
		return slices.ContainsFunc(secretStems, func(word string) bool { return strings.Contains(folded, word) })
	}
	return secretShown.MatchString(folded)
}
