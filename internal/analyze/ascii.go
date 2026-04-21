// CRC: crc-Analyzer.md
package analyze

import (
	"fmt"
	"strings"
)

// GridASCII renders a page's grid substrate + drawn paths as an
// ASCII picture. Each occupied cell is labelled with a letter that
// identifies its clump (A–Z, then a–z); clumps beyond the 52-letter
// range share `?`. Empty cells with a path segment through them
// render as Unicode box-drawing characters (─ │ ┌ ┬ ┐ ├ ┼ ┤ └ ┴ ┘).
// Other empty cells are `·`.
func GridASCII(chars []Character, paths []Path) string {
	if len(chars) == 0 {
		return "(empty)\n"
	}
	fs := bodyFontSize(chars, 0.10)
	adv := medianAdvance(chars)
	rowHeight := fs / 3
	if rowHeight == 0 {
		rowHeight = 1
	}
	colWidth := adv / 2
	if colWidth == 0 {
		colWidth = 1
	}
	grid := NewGrid(chars, rowHeight, colWidth)
	clumps := FindClumps(grid, chars)
	clumps = MergeStacked(clumps, chars, rowHeight, colWidth)

	// Map char index → clump index.
	charClump := make(map[int]int, len(chars))
	for ci, clump := range clumps {
		for _, idx := range clump.CharIdx {
			charClump[idx] = ci
		}
	}

	// Grid bounds from both char cells and path extents so drawn
	// rules aren't clipped at the content edge.
	maxCol, maxRow := 0, 0
	for cell := range grid.Cells {
		if cell.Col > maxCol {
			maxCol = cell.Col
		}
		if cell.Row > maxRow {
			maxRow = cell.Row
		}
	}
	for _, p := range paths {
		for _, s := range p.Segments {
			for _, pt := range s.Points {
				col, row := pointToCell(pt, grid.OriginX, grid.OriginY, colWidth, rowHeight)
				if col > maxCol {
					maxCol = col
				}
				if row > maxRow {
					maxRow = row
				}
			}
		}
	}
	rows := maxRow + 1
	cols := maxCol + 1
	canvas := make([][]rune, rows)
	for i := range canvas {
		canvas[i] = make([]rune, cols)
		for j := range canvas[i] {
			canvas[i][j] = '·'
		}
	}
	// Path overlay: collect edge bits per cell, then convert to
	// box-drawing glyphs before char labels stamp over them.
	edges := make([][]int, rows)
	for i := range edges {
		edges[i] = make([]int, cols)
	}
	for _, p := range paths {
		drawPath(edges, p, grid.OriginX, grid.OriginY, colWidth, rowHeight)
	}
	for r := range edges {
		for c, e := range edges[r] {
			if e == 0 {
				continue
			}
			if ch, ok := boxChar(e); ok {
				canvas[r][c] = ch
			}
		}
	}
	// Char labels over any path overlay.
	for cell, idxs := range grid.Cells {
		counts := map[int]int{}
		best := -1
		bestN := 0
		for _, idx := range idxs {
			c := charClump[idx]
			counts[c]++
			if counts[c] > bestN {
				best = c
				bestN = counts[c]
			}
		}
		if best < 0 {
			continue
		}
		canvas[cell.Row][cell.Col] = rune(clumpLabel(best))
	}

	var b strings.Builder
	fmt.Fprintf(&b, "grid %d rows × %d cols, rowH=%.2f colW=%.2f, %d clumps, %d paths\n",
		rows, cols, rowHeight, colWidth, len(clumps), len(paths))
	for _, row := range canvas {
		for _, r := range row {
			b.WriteRune(r)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func clumpLabel(i int) byte {
	switch {
	case i < 26:
		return byte('A' + i)
	case i < 52:
		return byte('a' + i - 26)
	}
	return '?'
}

// pointToCell converts a device-space point to the grid cell that
// contains it. OriginY is the top Y of the page content (PDF y-axis
// up), so row grows downward.
func pointToCell(p Point, originX, originY, colWidth, rowHeight float64) (col, row int) {
	col = int((p.X - originX) / colWidth)
	row = int((originY - p.Y) / rowHeight)
	if col < 0 {
		col = 0
	}
	if row < 0 {
		row = 0
	}
	return
}

// Edge bits: a line through a cell can touch any of four sides.
const (
	edgeL = 1 << iota
	edgeR
	edgeU
	edgeD
)

// drawPath rasterizes a path into edge bits on the canvas-sized
// edges matrix. Cubic segments and diagonal lines are skipped —
// tables use axis-aligned line segments exclusively.
func drawPath(edges [][]int, p Path, originX, originY, colWidth, rowHeight float64) {
	var curCol, curRow int
	var startCol, startRow int
	have := false
	for _, s := range p.Segments {
		switch s.Kind {
		case SegMove:
			if len(s.Points) == 0 {
				continue
			}
			curCol, curRow = pointToCell(s.Points[0], originX, originY, colWidth, rowHeight)
			startCol, startRow = curCol, curRow
			have = true
		case SegLine:
			if !have || len(s.Points) == 0 {
				continue
			}
			c2, r2 := pointToCell(s.Points[0], originX, originY, colWidth, rowHeight)
			drawEdge(edges, curCol, curRow, c2, r2)
			curCol, curRow = c2, r2
		case SegClose:
			if !have {
				continue
			}
			drawEdge(edges, curCol, curRow, startCol, startRow)
			curCol, curRow = startCol, startRow
		case SegCubic:
			if len(s.Points) == 3 {
				c2, r2 := pointToCell(s.Points[2], originX, originY, colWidth, rowHeight)
				curCol, curRow = c2, r2
			}
		}
	}
}

// drawEdge sets edge bits along the cells a straight line passes
// through. Only horizontal and vertical lines are marked; diagonal
// segments are skipped.
func drawEdge(edges [][]int, c1, r1, c2, r2 int) {
	if r1 == r2 {
		if c1 == c2 {
			return
		}
		lo, hi := c1, c2
		if lo > hi {
			lo, hi = hi, lo
		}
		if r1 < 0 || r1 >= len(edges) {
			return
		}
		row := edges[r1]
		if lo < 0 {
			lo = 0
		}
		if hi >= len(row) {
			hi = len(row) - 1
		}
		row[lo] |= edgeR
		for c := lo + 1; c < hi; c++ {
			row[c] |= edgeL | edgeR
		}
		row[hi] |= edgeL
		return
	}
	if c1 == c2 {
		lo, hi := r1, r2
		if lo > hi {
			lo, hi = hi, lo
		}
		if c1 < 0 {
			return
		}
		if lo < 0 {
			lo = 0
		}
		if hi >= len(edges) {
			hi = len(edges) - 1
		}
		for r := lo; r <= hi; r++ {
			if c1 >= len(edges[r]) {
				return
			}
		}
		edges[lo][c1] |= edgeD
		for r := lo + 1; r < hi; r++ {
			edges[r][c1] |= edgeU | edgeD
		}
		edges[hi][c1] |= edgeU
	}
}

// boxChar returns the Unicode box-drawing rune for a set of edge
// bits. Returns (0, false) for the empty set.
func boxChar(e int) (rune, bool) {
	switch e {
	case edgeL | edgeR:
		return '─', true
	case edgeU | edgeD:
		return '│', true
	case edgeR | edgeD:
		return '┌', true
	case edgeL | edgeD:
		return '┐', true
	case edgeR | edgeU:
		return '└', true
	case edgeL | edgeU:
		return '┘', true
	case edgeL | edgeR | edgeD:
		return '┬', true
	case edgeL | edgeR | edgeU:
		return '┴', true
	case edgeR | edgeU | edgeD:
		return '├', true
	case edgeL | edgeU | edgeD:
		return '┤', true
	case edgeL | edgeR | edgeU | edgeD:
		return '┼', true
	// Dead-end stubs: a line segment terminating at this cell
	// without a continuation in the opposite direction.
	case edgeL:
		return '╴', true
	case edgeR:
		return '╶', true
	case edgeU:
		return '╵', true
	case edgeD:
		return '╷', true
	}
	return 0, false
}
