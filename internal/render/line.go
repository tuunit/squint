package render

import (
	"strings"
	"unicode"

	"github.com/mattn/go-runewidth"

	"github.com/tuunit/squint/internal/theme"
)

// span is a run of text in one style, optionally a link.
type span struct {
	text  string
	style theme.Style
	link  string
	// source is the number of the source line the text comes from; 0 when it
	// comes from none, like a table's frame.
	source int
}

// line is one row of output.
type line []span

func (l line) width() int {
	total := 0
	for _, s := range l {
		total += runewidth.StringWidth(s.text)
	}
	return total
}

// source is the number of the source line the row starts in, or 0.
func (l line) source() int {
	for _, s := range l {
		if s.source > 0 {
			return s.source
		}
	}
	return 0
}

func (l line) blank() bool {
	for _, s := range l {
		if !isSpace(s.text) {
			return false
		}
	}
	return true
}

// wrap breaks spans into lines of at most width columns. Breaks fall between
// words; a word longer than a line is split. A span holding "\n" forces a break.
func wrap(spans []span, width int) []line {
	var (
		lines   []line
		current line
		used    int
		pending []span // whitespace seen since the last word
	)
	flush := func() {
		lines = append(lines, current)
		current, used, pending = nil, 0, nil
	}
	add := func(s span) {
		// Merge with the previous span when nothing but the text differs.
		if n := len(current); n > 0 && current[n-1].style == s.style && current[n-1].link == s.link {
			current[n-1].text += s.text
		} else {
			current = append(current, s)
		}
		used += runewidth.StringWidth(s.text)
	}

	for _, s := range spans {
		if s.text == "\n" {
			flush()
			continue
		}
		for _, piece := range pieces(s.text) {
			part := s
			part.text = piece
			if isSpace(piece) {
				if used > 0 {
					pending = append(pending, part)
				}
				continue
			}
			need := runewidth.StringWidth(piece) + line(pending).width()
			if used > 0 && used+need > width {
				flush()
			}
			for _, p := range pending {
				add(p)
			}
			pending = nil
			// A word that does not fit on a line of its own is cut to fit.
			for runewidth.StringWidth(part.text) > width-used {
				head, tail := cut(part.text, width-used)
				if head == "" {
					if used == 0 {
						break // not even one character fits; let it overflow
					}
					flush()
					continue
				}
				rest := part
				part.text, rest.text = head, tail
				add(part)
				flush()
				part = rest
			}
			if part.text != "" {
				add(part)
			}
		}
	}
	if len(current) > 0 || len(lines) == 0 {
		lines = append(lines, current)
	}
	return lines
}

// pieces splits text into alternating runs of whitespace and non-whitespace.
func pieces(text string) []string {
	var out []string
	start, space := 0, false
	for i, r := range text {
		if s := unicode.IsSpace(r); i == 0 {
			space = s
		} else if s != space {
			out = append(out, text[start:i])
			start, space = i, s
		}
	}
	if start < len(text) {
		out = append(out, text[start:])
	}
	return out
}

func isSpace(text string) bool {
	return strings.TrimSpace(text) == ""
}

// cut splits text so that the head is at most width columns wide.
func cut(text string, width int) (string, string) {
	used := 0
	for i, r := range text {
		w := runewidth.RuneWidth(r)
		if used+w > width {
			return text[:i], text[i:]
		}
		used += w
	}
	return text, ""
}

// tabStop is the distance between tab stops in folded rows.
const tabStop = 8

// fold cuts a row into rows of at most width columns. Tabs become spaces and
// control characters are dropped, so that every row is as wide as it measures.
func fold(l line, width int) []line {
	out := []line{nil}
	used := 0
	for _, s := range l {
		var text strings.Builder
		column := used
		for _, r := range s.text {
			switch {
			case r == '\t':
				gap := tabStop - column%tabStop
				text.WriteString(strings.Repeat(" ", gap))
				column += gap
			case !unicode.IsControl(r):
				text.WriteRune(r)
				column += runewidth.RuneWidth(r)
			}
		}
		s.text = text.String()
		for {
			head, tail := cut(s.text, width-used)
			part := s
			part.text = head
			out[len(out)-1] = append(out[len(out)-1], part)
			used += runewidth.StringWidth(head)
			if tail == "" {
				break
			}
			out = append(out, nil)
			s.text, used = tail, 0
		}
	}
	return out
}

// row draws one line behind its gutter, styled when color is on.
func (r *renderer) row(gutter, l line) Row {
	// Trailing blanks carry nothing unless they are styled (an underlined gap).
	for len(l) > 0 && isSpace(l[len(l)-1].text) && l[len(l)-1].style == (theme.Style{}) {
		l = l[:len(l)-1]
	}
	background := ""
	if r.opts.Color && r.opts.Background {
		background = r.theme.Background
		// The page color runs to the right edge, not just behind the text.
		if gap := r.opts.Width - gutter.width() - l.width(); gap > 0 {
			l = append(l[:len(l):len(l)], span{text: strings.Repeat(" ", gap)})
		}
	}
	return Row{Gutter: r.draw(gutter, background), Text: r.draw(l, background)}
}

func (r *renderer) draw(l line, background string) string {
	var out strings.Builder
	for _, s := range l {
		if !r.opts.Color {
			out.WriteString(s.text)
			continue
		}
		linked := r.opts.Hyperlinks && s.link != ""
		if linked {
			out.WriteString("\x1b]8;;" + s.link + "\x1b\\")
		}
		sgr := s.style.SGR()
		if background != "" {
			if sgr != "" {
				sgr += ";"
			}
			sgr += background
		}
		if sgr != "" {
			out.WriteString("\x1b[" + sgr + "m" + s.text + "\x1b[0m")
		} else {
			out.WriteString(s.text)
		}
		if linked {
			out.WriteString("\x1b]8;;\x1b\\")
		}
	}
	return out.String()
}
