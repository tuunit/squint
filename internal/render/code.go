package render

import (
	"strings"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"

	"github.com/tuunit/squint/internal/theme"
)

// scopes maps lexer token types to the theme's syntax scopes. A token type
// without an entry takes its sub-category's, then its category's.
var scopes = map[chroma.TokenType]string{
	chroma.Comment:        "comment",
	chroma.CommentPreproc: "keyword",

	chroma.Keyword:          "keyword",
	chroma.KeywordType:      "type.builtin",
	chroma.KeywordConstant:  "constant",
	chroma.KeywordNamespace: "keyword.import",

	chroma.Name:              "variable",
	chroma.NameBuiltin:       "function.builtin",
	chroma.NameBuiltinPseudo: "variable.builtin",
	chroma.NameFunction:      "function",
	chroma.NameFunctionMagic: "function",
	chroma.NameClass:         "type",
	chroma.NameNamespace:     "type",
	chroma.NameException:     "type",
	chroma.NameConstant:      "constant",
	chroma.NameTag:           "tag",
	chroma.NameAttribute:     "tag.attribute",
	chroma.NameDecorator:     "attribute",
	chroma.NameLabel:         "label",

	chroma.LiteralString:         "string",
	chroma.LiteralStringEscape:   "string.escape",
	chroma.LiteralStringRegex:    "string.regexp",
	chroma.LiteralStringInterpol: "punctuation.special",
	chroma.LiteralNumber:         "number",

	chroma.Operator:     "operator",
	chroma.OperatorWord: "operator",
	chroma.Punctuation:  "punctuation",

	chroma.GenericInserted:   "diff.plus",
	chroma.GenericDeleted:    "diff.minus",
	chroma.GenericSubheading: "diff.delta",
	chroma.GenericHeading:    "markup.heading",
	chroma.GenericStrong:     "markup.strong",
	chroma.GenericEmph:       "markup.italic",
}

func (r *renderer) syntax(token chroma.TokenType) theme.Style {
	for _, t := range []chroma.TokenType{token, token.SubCategory(), token.Category()} {
		if scope, ok := scopes[t]; ok {
			return r.theme.Syntax[scope].Over(r.theme.CodeBlock)
		}
	}
	return r.theme.CodeBlock
}

// code renders a code block: no fences, highlighted when the language is
// known, never wrapped. first is the number of its first source line.
func (r *renderer) code(source, language string, first int) []line {
	source = strings.TrimRight(source, "\n")
	plain := func() []line {
		var out []line
		for i, l := range strings.Split(source, "\n") {
			out = append(out, line{span{text: l, style: r.theme.CodeBlock, source: first + i}})
		}
		return out
	}

	language, _, _ = strings.Cut(strings.TrimSpace(language), " ")
	lexer := lexers.Get(language)
	if language == "" || lexer == nil {
		return plain()
	}
	tokens, err := chroma.Coalesce(lexer).Tokenise(nil, source)
	if err != nil {
		return plain()
	}
	// Every row starts with an empty span that carries its number.
	row := func(i int) line { return line{span{source: first + i}} }
	out := []line{row(0)}
	for token := tokens(); token != chroma.EOF; token = tokens() {
		style := r.syntax(token.Type)
		for i, part := range strings.Split(token.Value, "\n") {
			if i > 0 {
				out = append(out, row(len(out)))
			}
			if part != "" {
				out[len(out)-1] = append(out[len(out)-1], span{text: part, style: style})
			}
		}
	}
	// Lexers end the last line themselves.
	if len(out) > 1 && len(out[len(out)-1]) == 1 {
		out = out[:len(out)-1]
	}
	return out
}
