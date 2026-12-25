// Package render turns Markdown into styled terminal text.
package render

import (
	"bytes"
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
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
	// Width is the number of columns text wraps at and tables and rules fill.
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
}

const minWidth = 10

var markdown = goldmark.New(goldmark.WithExtensions(extension.GFM))

var frontMatter = regexp.MustCompile(`\A---[ \t]*\r?\n((?s:.*?)\r?\n)?---[ \t]*(\r?\n|\z)`)

// Render returns src drawn for a terminal.
func Render(src []byte, opts Options) []byte {
	if opts.Width < minWidth {
		opts.Width = minWidth
	}
	r := &renderer{opts: opts, theme: opts.Theme}
	var lines []line

	// YAML front matter is not Markdown: show it as the code it is.
	if loc := frontMatter.FindSubmatchIndex(src); loc != nil {
		if loc[2] >= 0 {
			lines = append(lines, r.code(string(src[loc[2]:loc[3]]), "yaml")...)
		}
		src = src[loc[1]:]
	}
	r.src = src
	doc := markdown.Parser().Parse(text.NewReader(src))
	body := r.blocks(doc, opts.Width, r.theme.Text, false)
	if len(lines) > 0 && len(body) > 0 {
		lines = append(lines, nil)
	}
	lines = append(lines, body...)

	var out bytes.Buffer
	for _, l := range lines {
		r.write(&out, l)
	}
	return out.Bytes()
}

// Separator returns the blank row that goes between two renderings.
func Separator(opts Options) []byte {
	if opts.Width < minWidth {
		opts.Width = minWidth
	}
	var out bytes.Buffer
	(&renderer{opts: opts, theme: opts.Theme}).write(&out, nil)
	return out.Bytes()
}

type renderer struct {
	src   []byte
	opts  Options
	theme *theme.Theme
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
		return r.code(r.lines(n), string(n.Language(r.src)))
	case *ast.CodeBlock:
		return r.code(r.lines(n), "")
	case *ast.ThematicBreak:
		return []line{{span{text: strings.Repeat("─", width), style: r.theme.Rule}}}
	case *east.Table:
		return r.table(n, width)
	case *ast.HTMLBlock:
		var out []line
		raw := r.lines(n)
		if n.HasClosure() {
			raw += string(n.ClosureLine.Value(r.src))
		}
		for _, l := range strings.Split(strings.TrimRight(raw, "\n"), "\n") {
			out = append(out, line{span{text: l, style: base}})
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

// list renders list items with their marker; wrapped and nested content hangs
// under the start of the item's text.
func (r *renderer) list(list *ast.List, width int, base theme.Style) []line {
	var out []line
	number := list.Start
	for item := list.FirstChild(); item != nil; item = item.NextSibling() {
		marker := line{span{text: string(list.Marker) + " ", style: r.theme.ListMarker}}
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
		switch c := c.(type) {
		case *ast.Text:
			value := c.Segment.Value(r.src)
			if !c.IsRaw() {
				value = unescape(value)
			}
			out = append(out, span{text: string(value), style: base})
			if c.HardLineBreak() {
				out = append(out, span{text: "\n"})
			} else if c.SoftLineBreak() {
				out = append(out, span{text: " ", style: base})
			}
		case *ast.String:
			out = append(out, span{text: string(c.Value), style: base})
		case *ast.CodeSpan:
			out = append(out, span{text: r.plain(c), style: r.theme.Code.Over(base)})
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
				text:  r.plain(c),
				style: r.theme.LinkText.Over(base),
				link:  r.target(string(c.Destination)),
			})
		case *ast.AutoLink:
			address := string(c.URL(r.src))
			out = append(out, span{
				text:  string(c.Label(r.src)),
				style: r.theme.Link.Over(base),
				link:  address,
			})
		case *ast.RawHTML:
			var b strings.Builder
			for i := 0; i < c.Segments.Len(); i++ {
				segment := c.Segments.At(i)
				b.Write(segment.Value(r.src))
			}
			out = append(out, span{text: b.String(), style: base})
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
