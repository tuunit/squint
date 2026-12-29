package render

import (
	"strings"

	"github.com/mattn/go-runewidth"
	east "github.com/yuin/goldmark/extension/ast"
)

// table draws a table as a grid: a frame, a rule under the header and between
// rows, cells padded by one column and aligned as the source says. Cells wrap
// when the table would be wider than width.
func (r *renderer) table(table *east.Table, width int) []line {
	var rows [][]line // rows of cells
	header := -1
	delimiter := 0 // source line of the row under the header
	for row := table.FirstChild(); row != nil; row = row.NextSibling() {
		base := r.theme.Text
		if _, ok := row.(*east.TableHeader); ok {
			base = r.theme.Heading
			header = len(rows)
			if n := r.lineAt(row.Pos()); n > 0 {
				delimiter = n + 1
			}
		}
		var cells []line
		for cell := row.FirstChild(); cell != nil; cell = cell.NextSibling() {
			cells = append(cells, trim(r.inline(cell, base)))
		}
		rows = append(rows, cells)
	}

	columns := len(table.Alignments)
	for _, cells := range rows {
		columns = max(columns, len(cells))
	}
	if columns == 0 {
		return nil
	}
	widths := make([]int, columns)
	words := make([]int, columns) // widest word per column
	for _, cells := range rows {
		for i, cell := range cells {
			widths[i] = max(widths[i], cell.width())
			for _, s := range cell {
				for _, word := range pieces(s.text) {
					words[i] = max(words[i], runewidth.StringWidth(word))
				}
			}
		}
	}
	// Each column takes a bar and two blanks besides its text, plus a last bar.
	widths = shrink(widths, words, width-3*columns-1)
	if r.opts.FillTables {
		total := columns + 1
		for _, w := range widths {
			total += w + 2
		}
		if extra := width - total; extra > 0 {
			for i := range widths {
				widths[i] += extra / columns
				if i < extra%columns {
					widths[i]++
				}
			}
		}
	}

	rule := func(left, mid, right string) line {
		parts := make([]string, columns)
		for i, w := range widths {
			parts[i] = strings.Repeat("─", w+2)
		}
		return line{span{text: left + strings.Join(parts, mid) + right, style: r.theme.Border}}
	}
	bar := span{text: "│", style: r.theme.Border}

	out := []line{rule("┌", "┬", "┐")}
	for n, cells := range rows {
		wrapped := make([][]line, columns)
		height := 1
		for i, cell := range cells {
			wrapped[i] = wrap(cell, widths[i])
			height = max(height, len(wrapped[i]))
		}
		for y := range height {
			l := line{bar}
			for i := range columns {
				var cell line
				if y < len(wrapped[i]) {
					cell = wrapped[i][y]
				}
				pad := max(widths[i]-cell.width(), 0)
				left := 0
				if i < len(table.Alignments) {
					switch table.Alignments[i] {
					case east.AlignRight:
						left = pad
					case east.AlignCenter:
						left = pad / 2
					}
				}
				l = append(l, span{text: strings.Repeat(" ", left+1)})
				l = append(l, cell...)
				l = append(l, span{text: strings.Repeat(" ", pad-left+1)}, bar)
			}
			out = append(out, l)
		}
		if n == len(rows)-1 {
			out = append(out, rule("└", "┴", "┘"))
		} else {
			separator := rule("├", "┼", "┤")
			if n == header {
				separator[0].source = delimiter
			}
			out = append(out, separator)
		}
	}
	return out
}

// minColumn is the narrowest a column is shrunk to; a wide character needs it.
const minColumn = 2

// shrink narrows columns until they take at most total together. The widest
// give way first, and none gets narrower than its longest word unless there is
// no room for all the words; then the longest words are split.
func shrink(widths, words []int, total int) []int {
	sum := func(widths []int) int {
		n := 0
		for _, w := range widths {
			n += w
		}
		return n
	}
	if sum(widths) <= total {
		return widths
	}
	low, high := words, widths
	if sum(words) > total {
		low, high = make([]int, len(words)), words
		for i, w := range words {
			low[i] = min(w, minColumn)
		}
	}
	// Raise a common limit for all columns as far as the room allows, then hand
	// out what is left one by one.
	out := low
	for limit := 1; ; limit++ {
		next := make([]int, len(low))
		for i := range next {
			next[i] = max(low[i], min(high[i], limit))
		}
		if sum(next) > total {
			break
		}
		out = next
	}
	out = append([]int(nil), out...)
	left := total - sum(out)
	for i := range out {
		// Only columns at the limit can grow; those held up by a long word are
		// wide enough already.
		if left > 0 && out[i] < high[i] {
			out[i]++
			left--
		}
	}
	return out
}

// trim drops blank spans from both ends of a cell.
func trim(spans []span) line {
	for len(spans) > 0 && isSpace(spans[0].text) {
		spans = spans[1:]
	}
	for len(spans) > 0 && isSpace(spans[len(spans)-1].text) {
		spans = spans[:len(spans)-1]
	}
	return spans
}
