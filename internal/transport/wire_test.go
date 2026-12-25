package transport

import (
	"bytes"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestLineReaderEndings(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want []string
	}{
		{"lf", "a\nb\n", []string{"a", "b"}},
		{"crlf", "a\r\nb\r\n", []string{"a", "b"}},
		{"bare cr", "a\rb\r", []string{"a", "b"}},
		{"mixed", "a\nb\r\nc\r", []string{"a", "b", "c"}},
		{"cr then content", "p\rq\n", []string{"p", "q"}},
		{"double cr lf", "a\r\r\nb\n", []string{"a", "", "b"}},
		{"no terminator at eof", "solo", []string{"solo"}},
		{"empty input", "", nil},
		{"blank line", "\n", []string{""}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lr := newLineReader(strings.NewReader(tc.in))
			var got []string
			for {
				line, err := lr.ReadLine()
				if err != nil {
					break
				}
				got = append(got, line)
			}
			if len(got) == 0 && len(tc.want) == 0 {
				return
			}
			if strings.Join(got, "|") != strings.Join(tc.want, "|") {
				t.Errorf("got %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestLineReaderStripsControlCharsKeepsTab(t *testing.T) {
	lr := newLineReader(strings.NewReader("he\x00llo\x07\tx\x7f!\x1b[31mred\n"))
	line, err := lr.ReadLine()
	if err != nil {
		t.Fatalf("ReadLine: %v", err)
	}
	want := "hello\tx![31mred" // tab kept; NUL, BEL, DEL, ESC stripped
	if line != want {
		t.Errorf("got %q, want %q", line, want)
	}
}

func TestLineReaderTruncatesAt512RuneSafe(t *testing.T) {
	// ASCII over-long line.
	lr := newLineReader(strings.NewReader(strings.Repeat("a", 600) + "\n"))
	line, err := lr.ReadLine()
	if err != nil {
		t.Fatalf("ReadLine: %v", err)
	}
	if len(line) != 512 {
		t.Errorf("ascii length = %d, want 512", len(line))
	}

	// Multi-byte rune straddling byte 512: 'a' + 300×'é' = 601 bytes;
	// byte 512 is a continuation byte, so the cut backs up to 511.
	in := "a" + strings.Repeat("é", 300) + "\n"
	lr = newLineReader(strings.NewReader(in))
	line, err = lr.ReadLine()
	if err != nil {
		t.Fatalf("ReadLine: %v", err)
	}
	want := "a" + strings.Repeat("é", 255) // 511 bytes
	if line != want {
		t.Errorf("got %q (%d bytes), want %q (%d bytes)", line, len(line), want, len(want))
	}
	if !utf8.ValidString(line) {
		t.Error("truncated line is not valid UTF-8")
	}
	if len(line) > 512 {
		t.Errorf("length %d exceeds 512", len(line))
	}
}

func TestWriterLinesAndPrompt(t *testing.T) {
	var buf bytes.Buffer
	w := newWriter(&buf)
	if err := w.Line("hi"); err != nil {
		t.Fatal(err)
	}
	if err := w.Prompt("> "); err != nil {
		t.Fatal(err)
	}
	if err := w.Line("a\nb"); err != nil {
		t.Fatal(err)
	}
	if err := w.Line(""); err != nil { // blank line
		t.Fatal(err)
	}
	want := "hi\r\n> a\r\nb\r\n\r\n"
	if buf.String() != want {
		t.Errorf("got %q, want %q", buf.String(), want)
	}
}
