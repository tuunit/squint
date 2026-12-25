package render

import (
	"bytes"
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
			part := span{text: piece, style: s.style, link: s.link}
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
				add(span{text: head, style: s.style, link: s.link})
				flush()
				part.text = tail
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

// write emits one line, styled when color is on.
func (r *renderer) write(out *bytes.Buffer, l line) {
	// Trailing blanks carry nothing unless they are styled (an underlined gap).
	for len(l) > 0 && isSpace(l[len(l)-1].text) && l[len(l)-1].style == (theme.Style{}) {
		l = l[:len(l)-1]
	}
	background := ""
	if r.opts.Color && r.opts.Background {
		background = r.theme.Background
		// The page color runs to the right edge, not just behind the text.
		if gap := r.opts.Width - l.width(); gap > 0 {
			l = append(l[:len(l):len(l)], span{text: strings.Repeat(" ", gap)})
		}
	}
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
	out.WriteByte('\n')
}
