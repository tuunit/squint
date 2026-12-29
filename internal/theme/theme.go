// Package theme holds the color palettes and the style every Markdown and code
// element is drawn in.
package theme

import (
	"fmt"
	"strconv"
	"strings"
)

// Palette maps token names to colors. A color is "#rrggbb" or an ANSI color
// index from 0 to 255.
type Palette map[string]string

// Dark is the built-in palette for dark terminals.
var Dark = Palette{
	"text":       "#ffffff",
	"muted":      "#808080",
	"background": "#080808",
	"border":     "#484848",
	"error":      "#ef6c6c",
	"warning":    "#f5a742",
	"success":    "#9ee77a",
	"info":       "#7699fe",

	"comment":     "#808080",
	"keyword":     "#9d7cd8",
	"function":    "#fab283",
	"variable":    "#e06c75",
	"string":      "#7fd88f",
	"number":      "#f5a742",
	"type":        "#e5c07b",
	"operator":    "#56b6c2",
	"punctuation": "#eeeeee",

	"md_text":        "#eeeeee",
	"md_heading":     "#9d7cd8",
	"md_link":        "#fab283",
	"md_link_text":   "#56b6c2",
	"md_code":        "#7fd88f",
	"md_block_quote": "#e5c07b",
	"md_emphasis":    "#e5c07b",
	"md_strong":      "#f5a742",
	"md_list_item":   "#fab283",

	"diff_added":   "#4fd6be",
	"diff_removed": "#c53b53",
	"diff_context": "#828bb8",
}

// Light is the built-in palette for light terminals.
var Light = Palette{
	"text":       "#101010",
	"muted":      "#808080",
	"background": "#ffffff",
	"border":     "#b8b8b8",
	"error":      "#ec6262",
	"warning":    "#d68c27",
	"success":    "#62ec62",
	"info":       "#6c8ffe",

	"comment":     "#8a8a8a",
	"keyword":     "#d68c27",
	"function":    "#3b7dd8",
	"variable":    "#d1383d",
	"string":      "#3d9a57",
	"number":      "#d68c27",
	"type":        "#b0851f",
	"operator":    "#318795",
	"punctuation": "#1a1a1a",

	"md_text":        "#1a1a1a",
	"md_heading":     "#d68c27",
	"md_link":        "#3b7dd8",
	"md_link_text":   "#318795",
	"md_code":        "#3d9a57",
	"md_block_quote": "#b0851f",
	"md_emphasis":    "#b0851f",
	"md_strong":      "#d68c27",
	"md_list_item":   "#3b7dd8",

	"diff_added":   "#1e725c",
	"diff_removed": "#c53b53",
	"diff_context": "#7086b5",
}

// Style is how a run of text is drawn. Color is an SGR foreground parameter
// such as "38;2;255;0;0"; empty means the terminal's default.
type Style struct {
	Color     string
	Bold      bool
	Italic    bool
	Underline bool
	Strike    bool
}

// Over layers s on top of base: its color wins when it has one, and the
// attributes of both apply.
func (s Style) Over(base Style) Style {
	out := base
	if s.Color != "" {
		out.Color = s.Color
	}
	out.Bold = out.Bold || s.Bold
	out.Italic = out.Italic || s.Italic
	out.Underline = out.Underline || s.Underline
	out.Strike = out.Strike || s.Strike
	return out
}

// SGR returns the escape sequence parameters that select the style.
func (s Style) SGR() string {
	var parts []string
	if s.Bold {
		parts = append(parts, "1")
	}
	if s.Italic {
		parts = append(parts, "3")
	}
	if s.Underline {
		parts = append(parts, "4")
	}
	if s.Strike {
		parts = append(parts, "9")
	}
	if s.Color != "" {
		parts = append(parts, s.Color)
	}
	return strings.Join(parts, ";")
}

// Theme is the resolved set of styles.
type Theme struct {
	// Markdown.
	Text, Heading1, Heading, Strong, Emphasis, Strike    Style
	Code, CodeBlock, Link, LinkText, ListMarker          Style
	Quote, QuoteMarker, Rule, Border, Unchecked, Checked Style

	// The frame around numbered output.
	LineNumber, FileName Style

	// Background is the page color as an SGR background parameter such as
	// "48;2;8;8;8". It is painted only when asked for.
	Background string

	// Code, by scope: "keyword", "string", "type.builtin", ...
	Syntax map[string]Style
}

// New builds a theme from a built-in palette ("dark" or "light") with
// overrides applied on top.
func New(mode string, overrides Palette) (*Theme, error) {
	base := Dark
	if mode == "light" {
		base = Light
	}
	pal := Palette{}
	for name, value := range base {
		pal[name] = value
	}
	for name, value := range overrides {
		if _, ok := base[name]; !ok {
			return nil, fmt.Errorf("unknown color %q", name)
		}
		pal[name] = value
	}
	colors := map[string]string{}
	for name, value := range pal {
		sgr, err := parseColor(value)
		if err != nil {
			return nil, fmt.Errorf("color %s: %w", name, err)
		}
		colors[name] = sgr
	}
	c := func(name string) Style { return Style{Color: colors[name]} }
	with := func(s Style, attrs Style) Style { return attrs.Over(s) }
	bold, italic, underline := Style{Bold: true}, Style{Italic: true}, Style{Underline: true}

	return &Theme{
		// parseColor returns a foreground parameter: "38;..." becomes "48;...".
		Background:  "4" + colors["background"][1:],
		Text:        c("md_text"),
		Heading1:    with(c("md_heading"), Style{Bold: true, Underline: true}),
		Heading:     with(c("md_heading"), bold),
		Strong:      with(c("md_strong"), bold),
		Emphasis:    with(c("md_emphasis"), italic),
		Strike:      with(c("muted"), Style{Strike: true}),
		Code:        c("md_code"),
		CodeBlock:   c("text"),
		Link:        with(c("md_link"), underline),
		LinkText:    with(c("md_link_text"), underline),
		ListMarker:  c("md_list_item"),
		Quote:       with(c("md_block_quote"), italic),
		QuoteMarker: c("operator"),
		Rule:        c("md_text"),
		Border:      c("border"),
		Unchecked:   c("muted"),
		Checked:     c("success"),
		LineNumber:  c("muted"),
		FileName:    with(c("md_text"), bold),
		Syntax: map[string]Style{
			"comment":             with(c("comment"), italic),
			"string":              c("string"),
			"string.escape":       c("keyword"),
			"string.regexp":       c("keyword"),
			"number":              c("number"),
			"constant":            c("number"),
			"keyword":             with(c("keyword"), italic),
			"keyword.import":      c("keyword"),
			"keyword.function":    c("function"),
			"keyword.type":        with(c("type"), Style{Bold: true, Italic: true}),
			"operator":            c("operator"),
			"punctuation":         c("punctuation"),
			"punctuation.special": c("operator"),
			"variable":            c("variable"),
			"variable.builtin":    c("error"),
			"function":            c("function"),
			"function.builtin":    c("error"),
			"type":                c("type"),
			"type.builtin":        c("error"),
			"tag":                 c("error"),
			"tag.attribute":       c("keyword"),
			"attribute":           c("warning"),
			"label":               c("md_link_text"),
			"diff.plus":           c("diff_added"),
			"diff.minus":          c("diff_removed"),
			"diff.delta":          c("diff_context"),
			"markup.heading":      with(c("md_heading"), bold),
			"markup.strong":       with(c("md_strong"), bold),
			"markup.italic":       with(c("md_emphasis"), italic),
			"error":               with(c("error"), bold),
		},
	}, nil
}

// parseColor turns "#rrggbb" or an ANSI index into an SGR foreground parameter.
func parseColor(value string) (string, error) {
	if strings.HasPrefix(value, "#") && len(value) == 7 {
		n, err := strconv.ParseUint(value[1:], 16, 32)
		if err != nil {
			return "", fmt.Errorf("%q is not a hex color", value)
		}
		return fmt.Sprintf("38;2;%d;%d;%d", n>>16, n>>8&0xff, n&0xff), nil
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < 0 || n > 255 {
		return "", fmt.Errorf("%q is neither #rrggbb nor an ANSI index (0-255)", value)
	}
	return fmt.Sprintf("38;5;%d", n), nil
}
