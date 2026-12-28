// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"unicode/utf8"
)

// A name on Linux is bytes, and one from an old disk need not be UTF-8. JSON
// would turn each such byte into the same sign, and the name back would be
// another file. So such a byte goes to the window as the letter it was in old
// Windows with oldMark behind it, which nothing draws, and comes back as the
// byte. A mark that is really in a name goes the same way, byte by byte, so
// every name has one form here and one there.
const oldMark = '\U000E0E00'

// oldLetters are the bytes 0x80 to 0x9f in Windows-1252. The others are the
// letters of the same number.
var oldLetters = []rune("€\u0081‚ƒ„…†‡ˆ‰Š‹Œ\u008dŽ\u008f\u0090‘’“”•–—˜™š›œ\u009džŸ")

// forWindow writes a name so that JSON can hold it.
func forWindow(name string) string {
	if utf8.ValidString(name) && !strings.ContainsRune(name, oldMark) {
		return name
	}
	var out strings.Builder
	for i := 0; i < len(name); {
		r, size := utf8.DecodeRuneInString(name[i:])
		if r != oldMark && (r != utf8.RuneError || size > 1) {
			out.WriteString(name[i : i+size])
			i += size
			continue
		}
		for _, b := range []byte(name[i : i+size]) {
			letter := rune(b)
			if b < 0xa0 {
				letter = oldLetters[b-0x80]
			}
			out.WriteRune(letter)
			out.WriteRune(oldMark)
		}
		i += size
	}
	return out.String()
}

// fromWindow is the name again.
func fromWindow(name string) string {
	if !strings.ContainsRune(name, oldMark) {
		return name
	}
	out := make([]byte, 0, len(name))
	before, at := rune(0), 0
	for _, r := range name {
		if r == oldMark {
			b := -1
			for i, letter := range oldLetters {
				if letter == before {
					b = 0x80 + i
				}
			}
			if before >= 0xa0 && before <= 0xff {
				b = int(before)
			}
			if b >= 0 {
				out, before = append(out[:at], byte(b)), 0
			}
			continue // a mark that lost its letter in a rename is nothing
		}
		before, at = r, len(out)
		out = utf8.AppendRune(out, r)
	}
	return string(out)
}

// toWindow is json.Marshal for everything that goes to the window. Only an
// answer that lost a byte, or holds the mark, is written a second time. What a
// lost byte leaves is written out or as an escape, by the version of Go.
func toWindow(v any) ([]byte, error) {
	raw, err := json.Marshal(v)
	if err != nil || !bytes.Contains(raw, []byte(`\ufffd`)) && !bytes.Contains(raw, []byte("\ufffd")) && !bytes.ContainsRune(raw, oldMark) {
		return raw, err
	}
	return json.Marshal(namesForWindow(reflect.ValueOf(v)).Interface())
}

var writesItself = reflect.TypeFor[json.Marshaler]()

// namesForWindow copies a value with every string in it made for the window.
func namesForWindow(v reflect.Value) reflect.Value {
	if !v.IsValid() || v.Type().Implements(writesItself) {
		return v
	}
	out := reflect.New(v.Type()).Elem()
	switch v.Kind() {
	case reflect.String:
		out.SetString(forWindow(v.String()))
	case reflect.Struct:
		out.Set(v)
		for i := range v.NumField() {
			if v.Type().Field(i).IsExported() {
				out.Field(i).Set(namesForWindow(v.Field(i)))
			}
		}
	case reflect.Pointer:
		if v.IsNil() {
			return v
		}
		out.Set(reflect.New(v.Type().Elem()))
		out.Elem().Set(namesForWindow(v.Elem()))
	case reflect.Interface:
		if v.IsNil() {
			return v
		}
		out.Set(namesForWindow(v.Elem()))
	case reflect.Slice:
		if v.IsNil() || v.Type().Elem().Kind() == reflect.Uint8 {
			return v
		}
		out.Set(reflect.MakeSlice(v.Type(), v.Len(), v.Len()))
		for i := range v.Len() {
			out.Index(i).Set(namesForWindow(v.Index(i)))
		}
	case reflect.Map:
		if v.IsNil() {
			return v
		}
		out.Set(reflect.MakeMapWithSize(v.Type(), v.Len()))
		for _, key := range v.MapKeys() {
			out.SetMapIndex(namesForWindow(key), namesForWindow(v.MapIndex(key)))
		}
	default:
		return v
	}
	return out
}

// fromWindow gives every name and word of a request its bytes back.
func (r *Request) fromWindow() {
	for _, name := range []*string{&r.Path, &r.Name, &r.Target, &r.Query, &r.Content, &r.Text} {
		*name = fromWindow(*name)
	}
	for _, names := range [][]string{r.Paths, r.Names} {
		for i := range names {
			names[i] = fromWindow(names[i])
		}
	}
}
