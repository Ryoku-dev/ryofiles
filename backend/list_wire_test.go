// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// every field one at a time and all together, so one added later cannot be left out
func TestHandMadeEnvelopeIsTheEncoders(t *testing.T) {
	var all Response
	fields := reflect.TypeOf(all).NumField()
	for i := range fields {
		var one Response
		for _, r := range []reflect.Value{reflect.ValueOf(&one).Elem(), reflect.ValueOf(&all).Elem()} {
			switch f := r.Field(i); f.Interface().(type) {
			case int:
				f.SetInt(-7)
			case bool:
				f.SetBool(true)
			case string:
				f.SetString("a \"<&>\\ \x01\u2028 é \xff")
			case json.RawMessage:
				f.Set(reflect.ValueOf(json.RawMessage(`{"a":["\u003c",null]}`)))
			default:
				t.Fatalf("teach appendResponse and this test about %s", r.Type().Field(i).Name)
			}
		}
		sameAsEncoder(t, one)
	}
	sameAsEncoder(t, all)
	sameAsEncoder(t, Response{})
}

func sameAsEncoder(t *testing.T, r Response) {
	t.Helper()
	want, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	if got := appendResponse(nil, r); !bytes.Equal(got, want) {
		t.Errorf("by hand  %s\nencoder  %s", got, want)
	}
}

func TestReplyLinesAreTheEncoders(t *testing.T) {
	old := func(id int, result any, source string, crossDevice, notesLost bool) string {
		raw, err := json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		line, err := json.Marshal(Response{ID: id, OK: true, Source: source, CrossDevice: crossDevice, NotesLost: notesLost, Result: raw})
		if err != nil {
			t.Fatal(err)
		}
		return string(line)
	}
	odd := "/a <b>&\"c\\\u2029\xfe"
	for name, one := range map[string]struct {
		result any
		want   string
	}{
		"move":   {moveResult{path: odd, source: odd, crossDevice: true, notesLost: true}, old(3, odd, odd, true, true)},
		"rename": {moveResult{path: "/a", source: "/b"}, old(3, "/a", "/b", false, false)},
		"skip":   {moveResult{}, old(3, "", "", false, false)},
		"nil":    {nil, old(3, nil, "", false, false)},
		"text":   {odd, old(3, odd, "", false, false)},
		"struct": {struct{}{}, old(3, struct{}{}, "", false, false)},
	} {
		line, err := replyLine(3, one.result, nil)
		if err != nil || string(line) != one.want {
			t.Errorf("%s: %s, %v\nwant %s", name, line, err, one.want)
		}
	}
	line, _ := replyLine(4, nil, apiError(errBadPath, odd))
	want, _ := json.Marshal(Response{ID: 4, Code: errBadPath, Error: odd})
	if string(line) != string(want) {
		t.Errorf("error: %s, want %s", line, want)
	}
}

type writes [][]byte

func (w *writes) Write(p []byte) (int, error) {
	*w = append(*w, bytes.Clone(p))
	return len(p), nil
}

// a reader must never get a line without its end
func TestAReplyGoesOutInOneWrite(t *testing.T) {
	var out writes
	serve(strings.NewReader(`{"id":5,"cmd":"x"}`+"\n"), &out, func(context.Context, Request) (any, *APIError) { return "done", nil })
	if len(out) != 1 || string(out[0]) != `{"id":5,"ok":true,"result":"done"}`+"\n" {
		t.Fatalf("writes: %q", out)
	}
}

func BenchmarkList20000(b *testing.B) {
	dir := b.TempDir()
	for i := range 20000 {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("holiday picture %05d.jpg", i)), nil, 0o644); err != nil {
			b.Fatal(err)
		}
	}
	null, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		b.Fatal(err)
	}
	defer null.Close()
	for name, dates := range map[string]bool{"plain": false, "dated": true} {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for range b.N {
				result, apiErr := listDir(dir, dates)
				line, err := replyLine(1, result, apiErr)
				if err != nil {
					b.Fatal(err)
				}
				null.Write(append(line, '\n'))
			}
		})
	}
}
