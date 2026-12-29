package render

import (
	"regexp"
	"strings"
	"testing"

	"github.com/mattn/go-runewidth"

	"github.com/tuunit/squint/internal/theme"
)

func join(rows []Row) string {
	var b strings.Builder
	for _, row := range rows {
		b.WriteString(row.Gutter + row.Text + "\n")
	}
	return b.String()
}

func plain(t *testing.T, src string, width int) string {
	t.Helper()
	th, err := theme.New("dark", nil)
	if err != nil {
		t.Fatal(err)
	}
	return join(Render([]byte(src), Options{Width: width, Theme: th, FillTables: true}))
}

func TestLayout(t *testing.T) {
	tests := []struct {
		name  string
		src   string
		width int
		want  string
	}{
		{
			name:  "markup is hidden and links show their label",
			src:   "# Title\n\nThe **runner** keeps *one* step. See [the plan](https://example.com/x) and `code`.\n",
			width: 60,
			want:  "Title\n\nThe runner keeps one step. See the plan and code.\n",
		},
		{
			name:  "paragraphs wrap between words",
			src:   "one two three four five six\n",
			width: 14,
			want:  "one two three\nfour five six\n",
		},
		{
			name:  "long words are split",
			src:   "abcdefghijklmnop end\n",
			width: 10,
			want:  "abcdefghij\nklmnop end\n",
		},
		{
			name:  "list items hang under their text",
			src:   "- one two three four five six\n  - seven eight nine ten eleven\n- [x] task that wraps around here\n",
			width: 20,
			want: "- one two three four\n  five six\n  - seven eight nine\n    ten eleven\n" +
				"- [x] task that\n      wraps around\n      here\n",
		},
		{
			name:  "numbered items hang under their text",
			src:   "9. one two three four five\n10. six seven eight nine ten\n",
			width: 20,
			want:  "9. one two three\n   four five\n10. six seven eight\n    nine ten\n",
		},
		{
			name:  "block quotes keep their marker on every row",
			src:   "> one two three four\n",
			width: 12,
			want:  "> one two\n> three four\n",
		},
		{
			name:  "rules fill the width",
			src:   "a\n\n---\n\nb\n",
			width: 10,
			want:  "a\n\n──────────\n\nb\n",
		},
		{
			name:  "tables are drawn as a grid that fills the width",
			src:   "| Name | Size |\n| --- | ---: |\n| a | 1 |\n| bb | 22 |\n",
			width: 21,
			want: "┌─────────┬─────────┐\n" +
				"│ Name    │    Size │\n" +
				"├─────────┼─────────┤\n" +
				"│ a       │       1 │\n" +
				"├─────────┼─────────┤\n" +
				"│ bb      │      22 │\n" +
				"└─────────┴─────────┘\n",
		},
		{
			name:  "wide tables wrap their cells and keep short columns",
			src:   "| Key | Text |\n| --- | ---: |\n| a | one two three four |\n",
			width: 20,
			want: "┌─────┬────────────┐\n" +
				"│ Key │       Text │\n" +
				"├─────┼────────────┤\n" +
				"│ a   │    one two │\n" +
				"│     │ three four │\n" +
				"└─────┴────────────┘\n",
		},
		{
			name:  "words are split when a table has no room for them",
			src:   "| K | V |\n| --- | --- |\n| ab | abcdefghijkl |\n",
			width: 15,
			want: "┌────┬────────┐\n" +
				"│ K  │ V      │\n" +
				"├────┼────────┤\n" +
				"│ ab │ abcdef │\n" +
				"│    │ ghijkl │\n" +
				"└────┴────────┘\n",
		},
		{
			name:  "code blocks lose their fences and are not wrapped",
			src:   "```go\nfunc main() { println(\"a long line\") }\n```\n",
			width: 10,
			want:  "func main() { println(\"a long line\") }\n",
		},
		{
			name:  "front matter is shown as is",
			src:   "---\ntitle: x\n---\n\n# H\n",
			width: 20,
			want:  "title: x\n\nH\n",
		},
		{
			name:  "entities and escapes are resolved",
			src:   "a &amp; b \\* c\n",
			width: 20,
			want:  "a & b * c\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := plain(t, tt.src, tt.width); got != tt.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, tt.want)
			}
		})
	}
}

func TestColor(t *testing.T) {
	th, err := theme.New("dark", theme.Palette{"md_strong": "#010203"})
	if err != nil {
		t.Fatal(err)
	}
	src := "# Title\n\n**bold** [label](https://example.com)\n"
	got := join(Render([]byte(src), Options{Width: 40, Theme: th, Color: true, Hyperlinks: true}))
	for _, want := range []string{
		"\x1b[1;4;38;2;157;124;216mTitle\x1b[0m",                        // heading 1: bold, underlined, purple
		"\x1b[1;38;2;1;2;3mbold\x1b[0m",                                 // overridden color
		"\x1b]8;;https://example.com\x1b\\\x1b[4;38;2;86;182;194mlabel", // hyperlink around the label
	} {
		if !strings.Contains(got, want) {
			t.Errorf("output lacks %q:\n%q", want, got)
		}
	}
	if strings.Contains(got, "example.com)") {
		t.Errorf("link target is visible:\n%q", got)
	}
}

func TestBackground(t *testing.T) {
	th, err := theme.New("dark", theme.Palette{"background": "#010203"})
	if err != nil {
		t.Fatal(err)
	}
	opts := Options{Width: 20, Theme: th, Color: true, Background: true}
	out := join(Render([]byte("# Hi\n\ntext **bold**\n"), opts))
	ansi := regexp.MustCompile(`\x1b\[[0-9;]*m`)
	for _, row := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
		// Every row is painted out to the width, and nothing is left unpainted.
		if got := len([]rune(ansi.ReplaceAllString(row, ""))); got != 20 {
			t.Errorf("row %q is %d columns wide, want 20", row, got)
		}
		for _, run := range strings.Split(row, "\x1b[0m") {
			if run != "" && !strings.Contains(run, "48;2;1;2;3m") {
				t.Errorf("run %q has no background", run)
			}
		}
	}

	opts.Background = false
	if out := join(Render([]byte("text\n"), opts)); strings.Contains(out, "48;2") {
		t.Errorf("background painted without being asked for: %q", out)
	}
	opts.Background, opts.Color = true, false
	if out := join(Render([]byte("text\n"), opts)); out != "text\n" {
		t.Errorf("plain output changed by background: %q", out)
	}
}

func TestLineNumbers(t *testing.T) {
	th, err := theme.New("dark", nil)
	if err != nil {
		t.Fatal(err)
	}
	src := "---\nk: v\n---\n# Title\n\none two three four\nfive\n\n```go\na\n\n\tb := 123456789012345\n```\n\n" +
		"| H |\n|---|\n| c |\n\n- <https://a.b>\n- x\n\n---\n"
	got := join(Render([]byte(src), Options{Width: 20, Theme: th, LineNumbers: true, Name: "a.md", Fold: 24}))
	want := strings.Join([]string{
		"─────┬──────────────",
		"     │ File: a.md",
		"─────┼──────────────",
		"   2 │ k: v",
		"     │ ",
		"   4 │ Title",
		"   5 │ ",
		"   6 │ one two three",
		"     │ four five",
		"   8 │ ",
		"  10 │ a",
		"  11 │ ",
		"  12 │         b := 1234",
		"     │ 56789012345",
		"  14 │ ",
		"     │ ┌───┐",
		"  15 │ │ H │",
		"  16 │ ├───┤",
		"  17 │ │ c │",
		"     │ └───┘",
		"  18 │ ",
		"  19 │ - https://a.b",
		"  20 │ - x",
		"  21 │ ",
		"  22 │ ─────────────",
		"─────┴──────────────",
		"",
	}, "\n")
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestFold(t *testing.T) {
	th, err := theme.New("dark", nil)
	if err != nil {
		t.Fatal(err)
	}
	src := "```\r\n日本語日本語\r\n\x1b[2Jabc\r\n```\r\n"
	got := join(Render([]byte(src), Options{Width: 11, Theme: th, Fold: 11}))
	if want := "日本語日本\n語\n[2Jabc\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestTableFits(t *testing.T) {
	src := "| Name | A longer header | 日本語 |\n|:--|:-:|--:|\n" +
		"| **bold** words here | `some_long_identifier` and [a link](https://a.b) | 日本語日本語日本語 |\n| x |\n"
	for width := 20; width < 100; width++ {
		for i, row := range strings.Split(strings.TrimSpace(plain(t, src, width)), "\n") {
			if got := runewidth.StringWidth(row); got != width {
				t.Fatalf("width %d: row %d is %d wide: %s", width, i, got, row)
			}
		}
	}
}
