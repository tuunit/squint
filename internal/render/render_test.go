package render

import (
	"regexp"
	"strings"
	"testing"

	"github.com/tuunit/squint/internal/theme"
)

func plain(t *testing.T, src string, width int) string {
	t.Helper()
	th, err := theme.New("dark", nil)
	if err != nil {
		t.Fatal(err)
	}
	return string(Render([]byte(src), Options{Width: width, Theme: th, FillTables: true}))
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
	got := string(Render([]byte(src), Options{Width: 40, Theme: th, Color: true, Hyperlinks: true}))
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
	out := string(Render([]byte("# Hi\n\ntext **bold**\n"), opts))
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
	if out := string(Render([]byte("text\n"), opts)); strings.Contains(out, "48;2") {
		t.Errorf("background painted without being asked for: %q", out)
	}
	opts.Background, opts.Color = true, false
	if out := string(Render([]byte("text\n"), opts)); out != "text\n" {
		t.Errorf("plain output changed by background: %q", out)
	}
}
