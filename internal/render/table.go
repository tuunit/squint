package render

import (
	"strings"

	east "github.com/yuin/goldmark/extension/ast"
)

// table draws a table as a grid: a frame, a rule under the header and between
// rows, cells padded by one column and aligned as the source says.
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
	for _, cells := range rows {
		for i, cell := range cells {
			widths[i] = max(widths[i], cell.width())
		}
	}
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
		l := line{bar}
		for i := 0; i < columns; i++ {
			var cell line
			if i < len(cells) {
				cell = cells[i]
			}
			pad := widths[i] - cell.width()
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
