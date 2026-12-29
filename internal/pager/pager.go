// Package pager shows rendered rows one screen at a time, with keys like less
// and vim.
package pager

import (
	"bufio"
	"fmt"
	"os"
	"os/signal"
	"regexp"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/term"

	"github.com/tuunit/squint/internal/render"
)

// Keyboard returns the terminal to read keys from: stdin, or the controlling
// terminal when stdin is a pipe or a file.
func Keyboard(stdin *os.File) (*os.File, error) {
	if term.IsTerminal(int(stdin.Fd())) {
		return stdin, nil
	}
	name := "/dev/tty"
	if runtime.GOOS == "windows" {
		name = "CONIN$"
	}
	return os.OpenFile(name, os.O_RDWR, 0)
}

const (
	// Alternate screen; no automatic margins, so that a row the terminal draws
	// wider than expected cannot push the others down.
	enter = "\x1b[?1049h\x1b[?7l"
	leave = "\x1b[?7h\x1b[?25h\x1b[?1049l"
)

// resizePoll is how often the terminal size is checked. Polling, unlike
// SIGWINCH, works on every platform.
const resizePoll = 200 * time.Millisecond

// Run pages the rows that draw returns for a terminal width until the user
// quits. draw is called again when the width changes.
func Run(in, out *os.File, draw func(columns int) []render.Row) error {
	columns, height, err := term.GetSize(int(out.Fd()))
	if err != nil {
		return err
	}
	state, err := term.MakeRaw(int(in.Fd()))
	if err != nil {
		return err
	}
	defer func() { _ = term.Restore(int(in.Fd()), state) }()
	defer func() { _, _ = out.WriteString(leave) }()
	if _, err := out.WriteString(enter); err != nil {
		return err
	}

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(signals)

	keys := make(chan string)
	go func() {
		defer close(keys)
		reader := bufio.NewReader(in)
		for {
			key, err := readKey(reader)
			if err != nil {
				return
			}
			keys <- key
		}
	}()

	resize := time.NewTicker(resizePoll)
	defer resize.Stop()

	p := &pager{height: height}
	p.load(draw(columns))
	for changed := true; ; {
		if changed {
			if _, err := out.WriteString(p.view()); err != nil {
				return err
			}
		}
		changed = true
		select {
		case <-signals:
			return nil
		case key, ok := <-keys:
			if !ok || p.press(key) {
				return nil
			}
		case <-resize.C:
			w, h, err := term.GetSize(int(out.Fd()))
			if err != nil || w <= 0 || h <= 0 || (w == columns && h == p.height) {
				changed = false
				continue
			}
			p.height = h
			if w != columns {
				columns = w
				p.load(draw(columns))
			}
			p.scrollTo(p.top)
		}
	}
}

// readKey returns the next key press: a character, or a whole escape sequence.
func readKey(in *bufio.Reader) (string, error) {
	r, _, err := in.ReadRune()
	// The escape key sends a lone escape; a sequence arrives in one piece.
	if err != nil || r != '\x1b' || in.Buffered() == 0 {
		return string(r), err
	}
	key := string(r)
	for {
		r, _, err := in.ReadRune()
		if err != nil {
			return "", err
		}
		key += string(r)
		switch {
		case len(key) == 2 && (r == '[' || r == 'O'):
		case r >= 0x40 && r <= 0x7e, len(key) == 2:
			return key, nil
		}
	}
}

// pager is the state of the screen.
type pager struct {
	rows   []render.Row
	plain  []string // rows' text without escape sequences
	height int      // of the terminal, status row included
	top    int      // first visible row

	prompting bool
	input     []rune // what was typed after the "/"

	pattern *regexp.Regexp // the last search, nil for none
	typed   string         // the pattern as typed
	hits    []int          // rows that match
	hit     int            // index into hits of the current match
	message string         // shown until the next key
}

// load replaces the rows and keeps the position in proportion.
func (p *pager) load(rows []render.Row) {
	before := len(p.rows)
	p.rows = rows
	p.plain = make([]string, len(rows))
	for i, row := range rows {
		p.plain[i] = escape.ReplaceAllString(row.Text, "")
	}
	if before > 0 {
		top := p.top * len(rows) / before
		p.top = 0
		p.scrollTo(top)
	}
	if p.pattern != nil {
		p.find()
	}
}

// page is the number of rows that fit above the status row.
func (p *pager) page() int { return max(p.height-1, 1) }

// scrollTo moves the screen, down to where the last row is at the bottom. A
// match may have put it further down already; then it only does not go deeper.
func (p *pager) scrollTo(top int) {
	p.top = max(min(top, max(len(p.rows)-p.page(), p.top)), 0)
}

// press handles a key and reports whether to quit.
func (p *pager) press(key string) bool {
	p.message = ""
	if p.prompting {
		p.prompt(key)
		return false
	}
	switch key {
	case "q", "Q", "\x03": // ctrl-c
		return true
	case "j", "\r", "\n", "\x05", "\x0e", "\x1b[B", "\x1bOB": // ctrl-e, ctrl-n, down
		p.scrollTo(p.top + 1)
	case "k", "\x19", "\x10", "\x1b[A", "\x1bOA": // ctrl-y, ctrl-p, up
		p.scrollTo(p.top - 1)
	case " ", "f", "\x06", "\x1b[6~": // ctrl-f, page down
		p.scrollTo(p.top + p.page())
	case "b", "\x02", "\x1b[5~": // ctrl-b, page up
		p.scrollTo(p.top - p.page())
	case "d", "\x04": // ctrl-d
		p.scrollTo(p.top + max(p.page()/2, 1))
	case "u", "\x15": // ctrl-u
		p.scrollTo(p.top - max(p.page()/2, 1))
	case "g", "<", "\x1b[H", "\x1bOH", "\x1b[1~": // home
		p.scrollTo(0)
	case "G", ">", "\x1b[F", "\x1bOF", "\x1b[4~": // end
		p.top = 0
		p.scrollTo(len(p.rows))
	case "/":
		p.prompting, p.input = true, nil
	case "n":
		p.next(1)
	case "N", "p":
		p.next(-1)
	case "\x1b": // drop the search and its highlights
		p.pattern, p.hits = nil, nil
	}
	return false
}

// prompt handles a key while a pattern is being typed.
func (p *pager) prompt(key string) {
	switch key {
	case "\r", "\n":
		p.prompting = false
		p.search(string(p.input))
	case "\x1b", "\x03": // escape, ctrl-c
		p.prompting = false
	case "\x7f", "\b":
		if len(p.input) == 0 {
			p.prompting = false
			return
		}
		p.input = p.input[:len(p.input)-1]
	case "\x15": // ctrl-u
		p.input = nil
	default:
		if r, size := utf8.DecodeRuneInString(key); size == len(key) && unicode.IsPrint(r) {
			p.input = append(p.input, r)
		}
	}
}

// search looks for pattern from the top of the screen on. An empty pattern
// repeats the last search.
func (p *pager) search(pattern string) {
	if pattern == "" {
		p.next(1)
		return
	}
	// Case matters only when the pattern has capitals.
	flags := "(?i)"
	if strings.ToLower(pattern) != pattern {
		flags = ""
	}
	compiled, err := regexp.Compile(flags + pattern)
	if err != nil {
		// Not a regular expression: look for it as it is.
		compiled = regexp.MustCompile(flags + regexp.QuoteMeta(pattern))
	}
	p.pattern, p.typed = compiled, pattern
	p.find()
	p.show()
}

// find collects the matching rows and makes the first one from the top of the
// screen on the current match, or the very first when none follows.
func (p *pager) find() {
	p.hits, p.hit = nil, 0
	for i := range p.plain {
		if len(p.matches(i)) > 0 {
			p.hits = append(p.hits, i)
		}
	}
	for i, row := range p.hits {
		if row >= p.top {
			p.hit = i
			break
		}
	}
}

// matches returns where the pattern matches in a row, empty matches left out.
func (p *pager) matches(row int) [][]int {
	if p.pattern == nil {
		return nil
	}
	var out [][]int
	for _, m := range p.pattern.FindAllStringIndex(p.plain[row], -1) {
		if m[1] > m[0] {
			out = append(out, m)
		}
	}
	return out
}

func (p *pager) visible(row int) bool {
	return row >= p.top && row < p.top+p.page()
}

// next goes to the following match, or the previous one for step -1, around
// the ends. It starts at the current match, or at the screen when that has been
// scrolled away.
func (p *pager) next(step int) {
	if p.pattern == nil {
		p.message = "No previous search"
		return
	}
	if n := len(p.hits); n > 0 {
		if p.visible(p.hits[p.hit]) {
			p.hit += step
		} else {
			// The first match from the top on, or the last one above it.
			p.hit = 0
			for p.hit < n && p.hits[p.hit] < p.top {
				p.hit++
			}
			if step < 0 {
				p.hit--
			}
		}
		p.hit = (p.hit + n) % n
	}
	p.show()
}

// show puts the current match at the top of the screen, even when that leaves
// empty rows below the last one.
func (p *pager) show() {
	if len(p.hits) == 0 {
		p.message = "Pattern not found: " + p.typed
		return
	}
	p.top = p.hits[p.hit]
}

// view draws the whole screen.
func (p *pager) view() string {
	var out strings.Builder
	// A synchronized update, for terminals that know it, avoids flicker.
	out.WriteString("\x1b[?2026h\x1b[?25l")
	for i := 0; i < p.page(); i++ {
		// Erase first: after a full row the cursor still sits on its last cell.
		fmt.Fprintf(&out, "\x1b[%d;1H\x1b[2K", i+1)
		if row := p.top + i; row < len(p.rows) {
			out.WriteString(p.rows[row].Gutter)
			out.WriteString(highlight(p.rows[row].Text, p.matches(row)))
		}
	}
	fmt.Fprintf(&out, "\x1b[%d;1H\x1b[2K%s\x1b[?25h\x1b[?2026l", p.height, p.status())
	return out.String()
}

func (p *pager) status() string {
	switch {
	case p.prompting:
		return "/" + string(p.input)
	case p.message != "":
		return "\x1b[7m" + p.message + "\x1b[27m"
	}
	status := ":"
	if p.top+p.page() >= len(p.rows) {
		status = "\x1b[7m(END)\x1b[27m"
	}
	if len(p.hits) > 0 {
		status = fmt.Sprintf("/%s (line %d of %d) %s", p.typed, p.hit+1, len(p.hits), status)
	}
	return status
}

// escape matches the sequences the renderer emits: styles and hyperlinks.
var escape = regexp.MustCompile(`\x1b\[[0-9;]*m|\x1b\]8;;.*?\x1b\\`)

// highlight shows the matches, given as offsets into the text without its
// escape sequences, in reverse video.
func highlight(text string, matches [][]int) string {
	if len(matches) == 0 {
		return text
	}
	const on, off = "\x1b[7m", "\x1b[27m"
	var out strings.Builder
	escapes := escape.FindAllStringIndex(text, -1)
	inside := false
	at := 0 // offset without escape sequences
	for i := 0; i < len(text); {
		if inside && at == matches[0][1] {
			out.WriteString(off)
			inside, matches = false, matches[1:]
		}
		if len(escapes) > 0 && escapes[0][0] == i {
			end := escapes[0][1]
			out.WriteString(text[i:end])
			if inside {
				out.WriteString(on) // the sequence may have reset it
			}
			i, escapes = end, escapes[1:]
			continue
		}
		if !inside && len(matches) > 0 && at == matches[0][0] {
			out.WriteString(on)
			inside = true
		}
		out.WriteByte(text[i])
		i++
		at++
	}
	if inside {
		out.WriteString(off)
	}
	return out.String()
}
