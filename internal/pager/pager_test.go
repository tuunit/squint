package pager

import (
	"bufio"
	"fmt"
	"strings"
	"testing"

	"github.com/tuunit/squint/internal/render"
)

// open returns a pager over n numbered rows on a terminal 11 rows high, which
// leaves 10 for the text.
func open(n int) *pager {
	rows := make([]render.Row, n)
	for i := range rows {
		rows[i] = render.Row{Gutter: "gutter ", Text: fmt.Sprintf("\x1b[1mrow\x1b[0m %d", i)}
	}
	p := &pager{height: 11}
	p.load(rows)
	return p
}

func (p *pager) keys(keys ...string) {
	for _, key := range keys {
		p.press(key)
	}
}

func TestMove(t *testing.T) {
	const down, up = "\x1b[B", "\x1bOA"
	for _, tt := range []struct {
		keys []string
		want int
	}{
		{[]string{"j", down, "j"}, 3},
		{[]string{"j", "j", "k"}, 1},
		{[]string{"k", up}, 0},
		{[]string{" ", "\x1b[6~", "b"}, 10},
		{[]string{"d", "d", "u"}, 5},
		{[]string{"G"}, 90},
		{[]string{"G", "j"}, 90},
		{[]string{"G", "g"}, 0},
	} {
		p := open(100)
		p.keys(tt.keys...)
		if p.top != tt.want {
			t.Errorf("%q: top is %d, want %d", tt.keys, p.top, tt.want)
		}
	}
	for _, key := range []string{"q", "\x03"} {
		if !open(100).press(key) {
			t.Errorf("%q does not quit", key)
		}
	}
}

func TestSearch(t *testing.T) {
	current := func(p *pager) int { return p.hits[p.hit] }
	p := open(100)
	p.keys("/", "R", "\x7f", "r", "o", "w", " ", ".", "7", "$", "\r")
	if got := current(p); got != 17 || p.top != 17 {
		t.Fatalf("first match: row %d, top %d", got, p.top)
	}
	for _, step := range []struct {
		key  string
		want int
	}{{"n", 27}, {"N", 17}, {"p", 97}, {"n", 17}, {"G", 17}, {"N", 87}, {"n", 97}} {
		p.keys(step.key)
		if got := current(p); got != step.want {
			t.Fatalf("%s: row %d, want %d", step.key, got, step.want)
		}
		if step.key != "G" && p.top != step.want {
			t.Fatalf("%s: top is %d, want the match at %d", step.key, p.top, step.want)
		}
	}

	// Matches on the last screen come to the top too, and scrolling goes on
	// from there without a jump.
	p = open(100)
	p.keys("G", "/", "9", "\r", "n", "n")
	if got := current(p); got != 92 || p.top != 92 {
		t.Errorf("last screen: row %d, top %d", got, p.top)
	}
	for _, step := range []struct {
		key  string
		want int
	}{{"j", 92}, {"k", 91}, {"G", 90}} {
		p.keys(step.key)
		if p.top != step.want {
			t.Errorf("%s after a match on the last screen: top is %d, want %d", step.key, p.top, step.want)
		}
	}

	for pattern, want := range map[string]int{"ROW": 0, "row": 100, "gutter": 0, "(": 0} {
		p := open(100)
		p.search(pattern)
		if len(p.hits) != want {
			t.Errorf("%q matches %d rows, want %d", pattern, len(p.hits), want)
		}
		if want == 0 && !strings.Contains(p.view(), "Pattern not found") {
			t.Errorf("%q: no message", pattern)
		}
	}

	p = open(100)
	p.keys("/", "q", "\x1b")
	if p.prompting || p.pattern != nil {
		t.Error("escape does not cancel the prompt")
	}
}

func TestResize(t *testing.T) {
	p := open(100)
	p.keys("G")
	p.load(open(5).rows)
	if p.top != 0 {
		t.Errorf("top is %d although everything fits", p.top)
	}
	p.height = 1
	if view := p.view(); !strings.Contains(view, "row") {
		t.Errorf("tiny terminal shows nothing: %q", view)
	}
}

func TestHighlight(t *testing.T) {
	text := "a\x1b[1mbc\x1b[0md \x1b]8;;http://x\x1b\\e\x1b]8;;\x1b\\"
	want := "a\x1b[1mb\x1b[7mc\x1b[0m\x1b[7md\x1b[27m \x1b]8;;http://x\x1b\\\x1b[7me\x1b[27m\x1b]8;;\x1b\\"
	if got := highlight(text, [][]int{{2, 4}, {5, 6}}); got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestReadKey(t *testing.T) {
	in := bufio.NewReader(strings.NewReader("j\x1b[A\x1bOB\x1b[6~é\x1b"))
	for _, want := range []string{"j", "\x1b[A", "\x1bOB", "\x1b[6~", "é", "\x1b"} {
		if got, err := readKey(in); err != nil || got != want {
			t.Errorf("got %q, %v, want %q", got, err, want)
		}
	}
	if _, err := readKey(in); err == nil {
		t.Error("no error at the end of input")
	}
}
