// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"context"
	"errors"
	"sort"
	"strings"
	"unicode/utf8"

	"golang.org/x/sys/unix"
)

// textSearch looks for one needle in the words of a file. It is made once for a
// search and every worker reads through it. The answer is always what
// bytes.Contains(bytes.ToLower(data), bytes.ToLower(needle)) says, but for letters
// a Mac wrote in two signs, because that is what the search did before: today's whole lowering stays as the fallback.
type textSearch struct {
	needle []byte
	// exact means the needle is not ASCII, so there is no cheap way to look.
	exact bool
	// bytes.ToLower also turns U+212A into a k and U+0130 into an i, which an
	// ASCII needle cannot see. Those are the only letters that lower into
	// ASCII ones, so a needle holding a k or an i takes today's way when the
	// text holds the sign that would answer for it.
	needK, needI bool
	// probe holds the needle's distinct bytes, rarest first.
	probe []probeByte
}

// probeByte is one byte of the needle to look for, in both cases, and the places
// it stands in inside the needle.
type probeByte struct {
	lo, hi byte
	at     []int
}

// kelvinSign and dottedCapitalI are the two signs bytes.ToLower changes into
// plain ASCII letters, as their bytes.
var (
	kelvinSign     = []byte{0xe2, 0x84, 0xaa} // U+212A, lowers to "k"
	dottedCapitalI = []byte{0xc4, 0xb0}       // U+0130, lowers to "i"
)

// rareFirst is the letters from the rarest in English text to the commonest. A
// digit or a sign is rarer still, so rank sets it before this line.
const rareFirst = "zqxjvkbpwygfumcdlhrnsioate"

// rank says how soon to try a byte when the needle holds more than one.
func rank(c byte) int {
	at := strings.IndexByte(rareFirst, c)
	if c < 'a' || c > 'z' || at < 0 {
		return 0
	}
	return at + 1
}

// newTextSearch readies the search for one needle, lowered as before.
func newTextSearch(content string) *textSearch {
	t := &textSearch{needle: joinLetters([]byte(strings.ToLower(content)))}
	for _, c := range t.needle {
		if c >= utf8.RuneSelf {
			t.exact = true
			return t
		}
	}
	for i, c := range t.needle {
		at := -1
		for j := range t.probe {
			if t.probe[j].lo == c {
				at = j
				break
			}
		}
		if at < 0 {
			hi := c
			if c >= 'a' && c <= 'z' {
				hi = c - ('a' - 'A')
			}
			t.probe = append(t.probe, probeByte{lo: c, hi: hi})
			at = len(t.probe) - 1
		}
		t.probe[at].at = append(t.probe[at].at, i)
	}
	sort.SliceStable(t.probe, func(a, b int) bool { return rank(t.probe[a].lo) < rank(t.probe[b].lo) })
	t.needK = bytes.IndexByte(t.needle, 'k') >= 0
	t.needI = bytes.IndexByte(t.needle, 'i') >= 0
	return t
}

// holds says whether the text carries the needle, without lowering the whole of
// it first unless it must.
func (t *textSearch) holds(data []byte) bool {
	if t.exact {
		return t.whole(data)
	}
	if (t.needK && bytes.Index(data, kelvinSign) >= 0) ||
		(t.needI && bytes.Index(data, dottedCapitalI) >= 0) {
		return t.whole(data)
	}
	read := 0
	for _, p := range t.probe {
		found, end := t.scan(data, p)
		if found || end == len(data) {
			return found
		}
		if read += end; read > 2*len(data) {
			break
		}
	}
	// every byte of the needle stands too often for this to pay: lower the
	// whole text and look, as it was done before
	return t.whole(data)
}

// whole is today's way: the text lowered as a whole, then looked in. Text that
// is ASCII the length over is lowered into the worker's own bytes instead of
// into new ones, which answers the same and costs nothing.
func (t *textSearch) whole(data []byte) bool {
	plain := true
	for _, c := range data {
		if c >= utf8.RuneSelf {
			plain = false
			break
		}
	}
	if !plain {
		low := bytes.ToLower(data)
		if bytes.Contains(low, t.needle) {
			return true
		}
		whole := joinLetters(low)
		return len(whole) != len(low) && bytes.Contains(whole, t.needle)
	}
	for i, c := range data {
		if c >= 'A' && c <= 'Z' {
			data[i] = c + ('a' - 'A')
		}
	}
	return bytes.Contains(data, t.needle)
}

// scan looks for the needle around every place its byte p stands, in either
// case, and says how far it came. Each case keeps its own next place, so a case
// the text never uses is looked for once and not again after every find. Every
// find and every byte compared counts as spent. More of that than ground covered
// means p is the wrong byte to hang on, and the scan ends before the text does.
func (t *textSearch) scan(data []byte, p probeByte) (found bool, end int) {
	low := nextByte(data, p.lo, 0)
	high := len(data)
	if p.hi != p.lo {
		high = nextByte(data, p.hi, 0)
	}
	for spent := 0; ; {
		i := min(low, high)
		if i == len(data) {
			return false, i
		}
		spent += 32 // what going on from one find to the next costs
		for _, off := range p.at {
			if spent > i+256 {
				return false, i
			}
			if i < off {
				break // the places rise, so the rest lie before the text too
			}
			same := foldSame(data[i-off:], t.needle)
			if same == len(t.needle) {
				return true, i
			}
			spent += same + 1
		}
		if i == low {
			low = nextByte(data, p.lo, i+1)
		} else {
			high = nextByte(data, p.hi, i+1)
		}
	}
}

// nextByte is where c stands next at or after from, the length when it does not.
func nextByte(data []byte, c byte, from int) int {
	if i := bytes.IndexByte(data[from:], c); i >= 0 {
		return from + i
	}
	return len(data)
}

// foldSame is how many bytes the text ahead shares with the needle's start,
// ASCII case aside. A text too short for the needle shares none.
func foldSame(data, needle []byte) int {
	if len(data) < len(needle) {
		return 0
	}
	for j, n := range needle {
		c := data[j]
		if c != n && !(n >= 'a' && n <= 'z' && c == n-('a'-'A')) {
			return j
		}
	}
	return len(needle)
}

const (
	// readStart is the first size of a worker's own buffer.
	readStart = 256 << 10
	// readHold is how big a buffer a worker may keep between files without one
	// of the shared places: with searchContentReaders of them at the cap, all
	// the workers together stay under sixty MB.
	readHold = 1 << 20
)

// textReader is one worker's way into a file: a buffer of its own that starts at
// readStart, grows no further than the cap, and is let go again past readHold so
// a big one is only held while it is in use.
type textReader struct {
	buf []byte
	big chan struct{} // one of searchContentReaders places
	// held says this worker stands on one of those places now
	held bool
}

// letGo gives a grown buffer and its shared place back after a file.
func (r *textReader) letGo() {
	if r.held {
		r.buf, r.held = nil, false
		<-r.big
	}
}

// hold opens name through the folder's descriptor and says whether its words
// carry the needle. A file bigger than the cap says it was skipped, and nothing
// that is not a plain file is read. Only a bad read says wrong.
func (r *textReader) hold(ctx context.Context, fd int, name string, t *textSearch) (matched, skipped, wrong bool) {
	if ctx.Err() != nil {
		return false, false, true
	}
	inner, err := openToRead(fd, name)
	if err != nil {
		return false, false, false
	}
	defer unix.Close(inner)
	var st unix.Stat_t
	if askOpened(inner, &st) != nil || st.Mode&unix.S_IFMT != unix.S_IFREG {
		return false, false, false
	}
	// a big buffer keeps its shared place until the words in it are looked at
	defer r.letGo()
	data, grown, bad := r.slurp(ctx, inner)
	if bad {
		return false, false, true
	}
	if grown {
		return false, true, false
	}
	if data == nil {
		return false, false, false
	}
	return t.holds(data), false, false
}

// slurp reads the whole file into the worker's buffer. A zero byte in the first
// searchBinaryProbe says it is no one's text and ends the read there; a file past
// the cap says grown. A buffer past readHold needs one of the shared places first.
func (r *textReader) slurp(ctx context.Context, inner int) (data []byte, grown, bad bool) {
	if r.buf == nil {
		r.buf = make([]byte, readStart)
	}
	got := 0
	for {
		if got == len(r.buf) {
			if got > searchContentMaxBytes {
				return nil, true, false
			}
			next := min(2*len(r.buf), searchContentMaxBytes+1)
			if next > readHold && !r.held {
				select {
				case r.big <- struct{}{}:
					r.held = true
				case <-ctx.Done():
					return nil, false, true
				}
			}
			grew := make([]byte, next)
			copy(grew, r.buf)
			r.buf = grew
		}
		end := len(r.buf)
		if got < searchBinaryProbe {
			// the first bytes decide whether this is a text at all, and no
			// file read starts before the worker is sure of that
			end = max(searchBinaryProbe, got)
		}
		n, eof, err := pull(ctx, inner, r.buf[got:end])
		got += n
		if err != nil {
			return nil, false, true
		}
		if got <= searchBinaryProbe && bytes.IndexByte(r.buf[:got], 0) >= 0 {
			return nil, false, false
		}
		if eof {
			return r.buf[:got], false, false
		}
	}
}

// pull fills dst from the file. It says whether the file ended there and names
// the error of a read that went wrong; a stop asked in the middle is one.
func pull(ctx context.Context, inner int, dst []byte) (n int, eof bool, err error) {
	for n < len(dst) {
		if ctx.Err() != nil {
			return n, false, ctx.Err()
		}
		got, rerr := unix.Read(inner, dst[n:])
		n += max(got, 0) // -1 beside an error
		if rerr != nil {
			if errors.Is(rerr, unix.EINTR) {
				continue
			}
			return n, false, rerr
		}
		if got == 0 {
			return n, true, nil
		}
	}
	return n, false, nil
}
