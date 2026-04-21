// CRC: crc-Analyzer.md
package analyze

// CellIdx is a coordinate in the grid substrate: Col increases
// rightward, Row increases downward (PDF y-axis points up, so Row is
// computed from the page's top Y origin).
type CellIdx struct {
	Col, Row int
}

// Grid is a coarse-resolution occupancy map for one orientation
// cluster. Each cell bucket holds the indices of characters whose
// origin point falls inside it.
//
// Sizing (per spec layout.md):
//
//	RowHeight = median(fontSize) / 3
//	ColWidth  = median(glyph advance) / 2
//
// The grid knows nothing about paragraphs, tables, or any other
// structural interpretation — that's the recognizer's job.
type Grid struct {
	RowHeight, ColWidth float64
	OriginX, OriginY    float64
	Cells               map[CellIdx][]int // char indices
}

// NewGrid buckets chars into a grid. Each char occupies every cell
// its bounding box overlaps (not just its origin cell), so the
// 8-neighbour clump adjacency rule captures chars whose edges are
// within one cell of each other — matching the spec's "gap ≤
// colWidth horizontally, gap ≤ rowHeight vertically" merge rule.
//
// The origin is the top-left of the chars' bounding extent, so Col
// and Row indices are non-negative.
func NewGrid(chars []Character, rowHeight, colWidth float64) *Grid {
	g := &Grid{
		RowHeight: rowHeight,
		ColWidth:  colWidth,
		Cells:     map[CellIdx][]int{},
	}
	if len(chars) == 0 || rowHeight <= 0 || colWidth <= 0 {
		return g
	}
	g.OriginX = chars[0].Origin.X
	g.OriginY = chars[0].Origin.Y
	for _, c := range chars {
		if c.BBox.X < g.OriginX {
			g.OriginX = c.BBox.X
		}
		if top := c.BBox.Y + c.BBox.H; top > g.OriginY {
			g.OriginY = top
		}
	}
	for i, c := range chars {
		x0 := int((c.BBox.X - g.OriginX) / colWidth)
		x1 := int((c.BBox.X + c.BBox.W - g.OriginX) / colWidth)
		y0 := int((g.OriginY - (c.BBox.Y + c.BBox.H)) / rowHeight)
		y1 := int((g.OriginY - c.BBox.Y) / rowHeight)
		if x0 < 0 {
			x0 = 0
		}
		if y0 < 0 {
			y0 = 0
		}
		for col := x0; col <= x1; col++ {
			for row := y0; row <= y1; row++ {
				idx := CellIdx{Col: col, Row: row}
				g.Cells[idx] = append(g.Cells[idx], i)
			}
		}
	}
	return g
}
