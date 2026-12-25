// Package transport is the plain-text TCP session layer (design
// master-design.md §5): a bare UTF-8 line stream with no telnet option
// negotiation, running the §5.3 session flow over the shared renderer
// and verb registry. It is a peer of the browser WebSocket transport —
// nothing here is browser-specific.
//
// Dependencies the design leaves open (persistence, account/store
// shape, session push-vs-pull — AUDITOR §4) arrive as interfaces; no
// store format is invented here.
package transport

import (
	"bufio"
	"io"
	"strings"
	"sync"
	"unicode/utf8"
)

const (
	// maxLineBytes is the §5.1 input-line cap; longer lines are
	// truncated at a rune boundary.
	maxLineBytes = 512
	// readCap bounds how much of an over-long line is buffered before
	// the remainder is discarded up to the terminator (the line is
	// truncated to maxLineBytes anyway).
	readCap = 4096
)

// lineReader reads §5.1 input lines: terminated by \n, \r\n or bare
// \r; control characters other than tab are stripped; lines longer
// than maxLineBytes are truncated at a rune boundary. Input bytes are
// taken as UTF-8 text — no IAC, no negotiation, ever.
type lineReader struct {
	r      *bufio.Reader
	skipLF bool // swallow the LF of a CRLF split across reads
}

func newLineReader(rd io.Reader) *lineReader {
	return &lineReader{r: bufio.NewReader(rd)}
}

// ReadLine returns the next input line without its terminator. A bare
// \r terminator sets a one-byte lookahead so a following \n (possibly
// in the next read) does not produce an extra empty line; a \n that
// does not follow is treated as ordinary content.
func (lr *lineReader) ReadLine() (string, error) {
	var buf []byte
	for {
		b, err := lr.r.ReadByte()
		if err != nil {
			if len(buf) > 0 && err == io.EOF {
				break // final line without terminator
			}
			return "", err
		}
		if lr.skipLF {
			lr.skipLF = false
			if b == '\n' {
				continue
			}
		}
		switch b {
		case '\n':
			return sanitize(buf), nil
		case '\r':
			lr.skipLF = true
			return sanitize(buf), nil
		default:
			if len(buf) < readCap {
				buf = append(buf, b)
			}
		}
	}
	return sanitize(buf), nil
}

// sanitize truncates raw to maxLineBytes at a rune boundary, then
// strips control characters other than tab (§5.1).
func sanitize(raw []byte) string {
	raw = truncateRune(raw, maxLineBytes)
	out := make([]byte, 0, len(raw))
	for _, b := range raw {
		if b < 0x20 && b != '\t' {
			continue
		}
		if b == 0x7f {
			continue
		}
		out = append(out, b)
	}
	return string(out)
}

// truncateRune cuts raw to at most n bytes without splitting a rune.
func truncateRune(raw []byte, n int) []byte {
	if len(raw) <= n {
		return raw
	}
	cut := n
	for cut > 0 && !utf8.RuneStart(raw[cut]) {
		cut--
	}
	return raw[:cut]
}

// writer serialises server output (§5.1–§5.2): prose lines end with
// \r\n, prompts carry no newline. It is safe for concurrent use — the
// takeover path writes to another session's connection.
type writer struct {
	mu sync.Mutex
	c  io.Writer
}

func newWriter(c io.Writer) *writer { return &writer{c: c} }

// Line writes s as \r\n-terminated line(s). Embedded \n (or \r)
// splits s into several output lines; an empty s is a blank line.
func (w *writer) Line(s string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	for _, part := range strings.Split(s, "\n") {
		if _, err := io.WriteString(w.c, part+"\r\n"); err != nil {
			return err
		}
	}
	return nil
}

// Lines writes each rendered line in order.
func (w *writer) Lines(lines []string) error {
	for _, l := range lines {
		if err := w.Line(l); err != nil {
			return err
		}
	}
	return nil
}

// Prompt writes s with no newline (§5.2): prompts are re-issued
// before each read.
func (w *writer) Prompt(s string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	_, err := io.WriteString(w.c, s)
	return err
}
