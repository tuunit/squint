// Package render turns Markdown into styled terminal text.
package render

import (
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"

	"github.com/tuunit/squint/internal/theme"
)

// Options controls one rendering.
type Options struct {
	// Width is the number of columns text wraps at and tables and rules fill,
	// line numbers included.
	Width int
	Theme *theme.Theme
	// Color emits ANSI styling. Without it the layout is the same, in plain text.
	Color bool
	// Background paints the theme's background behind every row, out to Width.
	// Needs Color.
	Background bool
	// Hyperlinks makes link labels clickable (OSC 8). Needs Color.
	Hyperlinks bool
	// FillTables stretches tables to Width.
	FillTables bool
	// BaseDir resolves relative link targets; empty leaves them out.
	BaseDir string
	// LineNumbers puts the output in a frame, headed by Name, with the numbers
	// of the source lines in front.
	LineNumbers bool
	Name        string
	// Fold cuts rows that Width does not wrap, such as code, at this many
	// columns. 0 leaves them long.
	Fold int
}

const minWidth = 10

var markdown = goldmark.New(goldmark.WithExtensions(extension.GFM))

var frontMatter = regexp.MustCompile(`\A---[ \t]*\r?\n((?s:.*?)\r?\n)?---[ \t]*(\r?\n|\z)`)

// Row is one row of output, without its line break.
type Row struct {
	// Gutter is the frame and line number in front of the text, if any.
	Gutter string
	Text   string
}

// Render returns src drawn for a terminal.
func Render(src []byte, opts Options) []Row {
	r := &renderer{opts: opts, theme: opts.Theme}
	for i, c := range src {
		if c == '\n' {
			r.breaks = append(r.breaks, i)
		}
	}
	digits, gutter := 0, 0
	if opts.LineNumbers {
		digits = max(4, len(strconv.Itoa(len(r.breaks)+1)))
		gutter = digits + 3 // " │ "
	}
	r.opts.Width = max(opts.Width, gutter+minWidth)
	width := r.opts.Width - gutter
	source := strings.Split(string(src), "\n")

	var lines []line
	// YAML front matter is not Markdown: show it as the code it is.
	if loc := frontMatter.FindSubmatchIndex(src); loc != nil {
		if loc[2] >= 0 {
			lines = append(lines, r.code(string(src[loc[2]:loc[3]]), "yaml", 2)...)
		}
		r.offset = loc[1]
		src = src[loc[1]:]
	}
	r.src = src
	doc := markdown.Parser().Parse(text.NewReader(src))
	body := r.blocks(doc, width, r.theme.Text, false)
	if len(lines) > 0 && len(body) > 0 {
		lines = append(lines, nil)
	}
	lines = append(lines, body...)

	var numbers []int
	var rows []Row
	if opts.LineNumbers {
		numbers = number(lines, source)
		rows = append(rows, r.frame("┬", digits))
		name := line{span{text: "File: ", style: r.theme.Text}, span{text: opts.Name, style: r.theme.FileName}}
		for _, l := range r.fold(name, width) {
			rows = append(rows, r.row(r.gutter(0, digits), l))
		}
		rows = append(rows, r.frame("┼", digits))
	}
	for i, l := range lines {
		for j, part := range r.fold(l, width) {
			var margin line
			if opts.LineNumbers {
				n := 0
				if j == 0 {
					n = numbers[i]
				}
				margin = r.gutter(n, digits)
			}
			rows = append(rows, r.row(margin, part))
		}
	}
	if opts.LineNumbers {
		rows = append(rows, r.frame("┴", digits))
	}
	return rows
}

// Separator returns the blank row that goes between two renderings.
func Separator(opts Options) Row {
	opts.Width = max(opts.Width, minWidth)
	return (&renderer{opts: opts, theme: opts.Theme}).row(nil, nil)
}

type renderer struct {
	src    []byte
	offset int   // where src starts in the whole source
	breaks []int // offsets of the line breaks in the whole source
	opts   Options
	theme  *theme.Theme
}

// lineAt returns the number of the source line that holds position pos of src,
// or 0 for a negative position.
func (r *renderer) lineAt(pos int) int {
	if pos < 0 {
		return 0
	}
	return sort.SearchInts(r.breaks, pos+r.offset) + 1
}

// number picks the line number shown at each row: that of the source line the
// row starts in, once per source line, and 0 for none. Blank rows get the
// number of a blank source line at their place.
func number(lines []line, source []string) []int {
	out := make([]int, len(lines))
	last := 0
	for i, l := range lines {
		n := l.source()
		if n == 0 && l.blank() {
			next := 0
			for _, later := range lines[i+1:] {
				if next = later.source(); next > 0 {
					break
				}
			}
			for candidate := last + 1; candidate < next; candidate++ {
				if strings.TrimSpace(source[candidate-1]) == "" {
					n = candidate
					break
				}
			}
		}
		if n > last {
			out[i], last = n, n
		}
	}
	return out
}

// fold cuts a line to the terminal when that was asked for.
func (r *renderer) fold(l line, width int) []line {
	if r.opts.Fold <= 0 {
		return []line{l}
	}
	gutter := r.opts.Width - width
	return fold(l, max(r.opts.Fold-gutter, minWidth))
}

// gutter is the margin in front of a row; n is 0 for a row without a number.
func (r *renderer) gutter(n, digits int) line {
	label := ""
	if n > 0 {
		label = strconv.Itoa(n)
	}
	return line{
		span{text: fmt.Sprintf("%*s ", digits, label), style: r.theme.LineNumber},
		span{text: "│ ", style: r.theme.Border},
	}
}

// frame is a rule across the width that meets the gutter's bar in joint.
func (r *renderer) frame(joint string, digits int) Row {
	rule := strings.Repeat("─", digits+1) + joint + strings.Repeat("─", r.opts.Width-digits-2)
	return r.row(line{span{text: rule, style: r.theme.Border}}, nil)
}

// blocks renders the block children of parent, one blank line apart unless tight.
func (r *renderer) blocks(parent ast.Node, width int, base theme.Style, tight bool) []line {
	var out []line
	for n := parent.FirstChild(); n != nil; n = n.NextSibling() {
		lines := r.block(n, width, base)
		if len(lines) == 0 {
			continue
		}
		if len(out) > 0 && !tight {
			out = append(out, nil)
		}
		out = append(out, lines...)
	}
	return out
}

func (r *renderer) block(n ast.Node, width int, base theme.Style) []line {
	if width < minWidth {
		width = minWidth
	}
	switch n := n.(type) {
	case *ast.Heading:
		style := r.theme.Heading
		if n.Level == 1 {
			style = r.theme.Heading1
		}
		return wrap(r.inline(n, style), width)
	case *ast.Paragraph, *ast.TextBlock:
		return wrap(r.inline(n, base), width)
	case *ast.Blockquote:
		marker := span{text: "> ", style: r.theme.QuoteMarker}
		inner := r.blocks(n, width-2, r.theme.Quote.Over(base), false)
		for i, l := range inner {
			inner[i] = append(line{marker}, l...)
		}
		return inner
	case *ast.List:
		return r.list(n, width, base)
	case *ast.FencedCodeBlock:
		return r.code(r.lines(n), string(n.Language(r.src)), r.first(n))
	case *ast.CodeBlock:
		return r.code(r.lines(n), "", r.first(n))
	case *ast.ThematicBreak:
		return []line{{span{text: strings.Repeat("─", width), style: r.theme.Rule, source: r.lineAt(n.Pos())}}}
	case *east.Table:
		return r.table(n, width)
	case *ast.HTMLBlock:
		var out []line
		raw := r.lines(n)
		if n.HasClosure() {
			raw += string(n.ClosureLine.Value(r.src))
		}
		first := r.lineAt(n.Pos())
		for i, l := range strings.Split(strings.TrimRight(raw, "\n"), "\n") {
			out = append(out, line{span{text: l, style: base, source: first + i}})
		}
		return out
	}
	if n.HasChildren() {
		return r.blocks(n, width, base, false)
	}
	return nil
}

// lines returns the raw source lines of a block.
func (r *renderer) lines(n ast.Node) string {
	var b strings.Builder
	segments := n.Lines()
	for i := 0; i < segments.Len(); i++ {
		segment := segments.At(i)
		b.Write(segment.Value(r.src))
	}
	return b.String()
}

// first returns the number of the first source line of a block's content.
func (r *renderer) first(n ast.Node) int {
	if n.Lines().Len() == 0 {
		return r.lineAt(n.Pos())
	}
	return r.lineAt(n.Lines().At(0).Start)
}

// list renders list items with their marker; wrapped and nested content hangs
// under the start of the item's text.
func (r *renderer) list(list *ast.List, width int, base theme.Style) []line {
	var out []line
	number := list.Start
	for item := list.FirstChild(); item != nil; item = item.NextSibling() {
		marker := line{span{text: string(list.Marker) + " ", style: r.theme.ListMarker, source: r.lineAt(item.Pos())}}
		if list.IsOrdered() {
			marker[0].text = fmt.Sprintf("%d%c ", number, list.Marker)
			number++
		}
		if box := checkbox(item); box != nil {
			if box.IsChecked {
				marker = append(marker, span{text: "[x]", style: r.theme.Checked}, span{text: " "})
			} else {
				marker = append(marker, span{text: "[ ]", style: r.theme.Unchecked}, span{text: " "})
			}
		}
		indent := line{span{text: strings.Repeat(" ", marker.width())}}

		inner := r.blocks(item, width-marker.width(), base, list.IsTight)
		if len(inner) == 0 {
			inner = []line{nil}
		}
		if len(out) > 0 && !list.IsTight {
			out = append(out, nil)
		}
		for i, l := range inner {
			prefix := indent
			if i == 0 {
				prefix = marker
			}
			out = append(out, append(append(line{}, prefix...), l...))
		}
	}
	return out
}

// checkbox returns the task checkbox a list item starts with, if any.
func checkbox(item ast.Node) *east.TaskCheckBox {
	first := item.FirstChild()
	if first == nil {
		return nil
	}
	box, _ := first.FirstChild().(*east.TaskCheckBox)
	return box
}

// inline flattens the inline children of n into styled spans.
func (r *renderer) inline(n ast.Node, base theme.Style) []span {
	var out []span
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		source := r.lineAt(c.Pos())
		switch c := c.(type) {
		case *ast.Text:
			value := c.Segment.Value(r.src)
			if !c.IsRaw() {
				value = unescape(value)
			}
			out = append(out, span{text: string(value), style: base, source: source})
			if c.HardLineBreak() {
				out = append(out, span{text: "\n"})
			} else if c.SoftLineBreak() {
				out = append(out, span{text: " ", style: base})
			}
		case *ast.String:
			out = append(out, span{text: string(c.Value), style: base, source: source})
		case *ast.CodeSpan:
			out = append(out, span{text: r.plain(c), style: r.theme.Code.Over(base), source: source})
		case *ast.Emphasis:
			style := r.theme.Emphasis
			if c.Level >= 2 {
				style = r.theme.Strong
			}
			out = append(out, r.inline(c, style.Over(base))...)
		case *east.Strikethrough:
			out = append(out, r.inline(c, r.theme.Strike.Over(base))...)
		case *ast.Link:
			target := r.target(string(c.Destination))
			for _, s := range r.inline(c, r.theme.LinkText.Over(base)) {
				s.link = target
				out = append(out, s)
			}
		case *ast.Image:
			out = append(out, span{
				text:   r.plain(c),
				style:  r.theme.LinkText.Over(base),
				link:   r.target(string(c.Destination)),
				source: source,
			})
		case *ast.AutoLink:
			address := string(c.URL(r.src))
			out = append(out, span{
				text:   string(c.Label(r.src)),
				style:  r.theme.Link.Over(base),
				link:   address,
				source: source,
			})
		case *ast.RawHTML:
			var b strings.Builder
			for i := 0; i < c.Segments.Len(); i++ {
				segment := c.Segments.At(i)
				b.Write(segment.Value(r.src))
			}
			out = append(out, span{text: b.String(), style: base, source: source})
		case *east.TaskCheckBox:
			// Drawn as part of the list marker.
		default:
			out = append(out, r.inline(c, base)...)
		}
	}
	return out
}

// plain returns the text under n without any styling.
func (r *renderer) plain(n ast.Node) string {
	var b strings.Builder
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		switch c := c.(type) {
		case *ast.Text:
			b.Write(c.Segment.Value(r.src))
			if c.SoftLineBreak() || c.HardLineBreak() {
				b.WriteByte(' ')
			}
		case *ast.String:
			b.Write(c.Value)
		default:
			b.WriteString(r.plain(c))
		}
	}
	return b.String()
}

// unescape resolves backslash escapes and character references.
func unescape(value []byte) []byte {
	value = util.UnescapePunctuations(value)
	value = util.ResolveNumericReferences(value)
	return util.ResolveEntityNames(value)
}

var scheme = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)

// target is the address a terminal can open for a link destination: the
// destination itself when it has a scheme, a file URL for a path, and nothing
// for an anchor within the document.
func (r *renderer) target(dest string) string {
	if scheme.MatchString(dest) {
		return dest
	}
	path, _, _ := strings.Cut(dest, "#")
	if path == "" || r.opts.BaseDir == "" {
		return ""
	}
	if decoded, err := url.PathUnescape(path); err == nil {
		path = decoded
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(r.opts.BaseDir, path)
	}
	return (&url.URL{Scheme: "file", Path: filepath.ToSlash(path)}).String()
}
