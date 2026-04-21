// CRC: crc-Analyzer.md
package analyze

// Clump is a connected component of occupied grid cells.
//
// Adjacency rule: two occupied cells are in the same clump if they
// lie within one cell of each other in any of the 8 directions. This
// approximates the spec's "gap ≤ colWidth horizontally, gap ≤
// rowHeight vertically" rule given that a grid cell is one colWidth
// wide and one rowHeight tall.
type Clump struct {
	CharIdx []int
	BBox    Rect
	Cells   map[CellIdx]bool
}

// FindClumps returns the connected components of g.Cells. Each
// clump's CharIdx slice is deduplicated (a char may occupy multiple
// cells in the grid since cells are indexed by bbox, not origin).
func FindClumps(g *Grid, chars []Character) []Clump {
	visited := map[CellIdx]bool{}
	var clumps []Clump
	for start := range g.Cells {
		if visited[start] {
			continue
		}
		c := Clump{Cells: map[CellIdx]bool{}}
		seen := map[int]bool{}
		stack := []CellIdx{start}
		for len(stack) > 0 {
			cur := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if visited[cur] {
				continue
			}
			visited[cur] = true
			idxs, ok := g.Cells[cur]
			if !ok {
				continue
			}
			c.Cells[cur] = true
			for _, i := range idxs {
				if !seen[i] {
					seen[i] = true
					c.CharIdx = append(c.CharIdx, i)
				}
			}
			for dc := -1; dc <= 1; dc++ {
				for dr := -1; dr <= 1; dr++ {
					if dc == 0 && dr == 0 {
						continue
					}
					n := CellIdx{Col: cur.Col + dc, Row: cur.Row + dr}
					if _, ok := g.Cells[n]; ok && !visited[n] {
						stack = append(stack, n)
					}
				}
			}
		}
		c.BBox = bboxOf(chars, c.CharIdx)
		clumps = append(clumps, c)
	}
	return clumps
}

// MergeStacked combines clumps that share X-range and are stacked
// vertically (no Y-overlap) into a single clump. Tables with wider
// row spacing than the grid adjacency can capture (e.g., padded
// table cells with 1.5× leading) end up as per-cell clumps after
// FindClumps; this pass re-combines them into one column-clump per
// vertical strip so downstream recognizers see a column, not a
// scatter of independent cells.
//
// Rule: merge A and B when their X-ranges are edge-aligned (left or
// right edge within one colWidth), their widths are both narrow
// (table-cell-sized, not paragraph-width), their Y-ranges are
// disjoint (stacked), and the Y-gap between them is ≤ maxRows ×
// rowHeight. Edge alignment keeps unrelated wide clumps (e.g., a
// heading that happens to cover a bullet's X range) from being
// treated as a stacked column.
func MergeStacked(clumps []Clump, chars []Character, rowHeight, colWidth float64) []Clump {
	n := len(clumps)
	if n < 2 {
		return clumps
	}
	parent := make([]int, n)
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(x int) int {
		if parent[x] != x {
			parent[x] = find(parent[x])
		}
		return parent[x]
	}
	union := func(a, b int) {
		ra, rb := find(a), find(b)
		if ra != rb {
			parent[ra] = rb
		}
	}
	const maxRows = 10.0
	// Only merge narrow clumps (table cells). Wide body paragraphs
	// don't need merging — FindClumps already produces one clump
	// per paragraph via line-to-line adjacency. Without this cap,
	// a narrow table-cell clump can chain through a body clump
	// that happens to X-overlap it, absorbing the whole table into
	// the body.
	maxNarrow := 25 * rowHeight
	edgeTol := colWidth
	if edgeTol < 2 {
		edgeTol = 2
	}
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			a, b := clumps[i].BBox, clumps[j].BBox
			if a.W > maxNarrow || b.W > maxNarrow {
				continue
			}
			// Require left- OR right-edge alignment so a wide clump
			// containing a narrow one's X range doesn't merge.
			leftDiff := absf(a.X - b.X)
			rightDiff := absf((a.X + a.W) - (b.X + b.W))
			if leftDiff > edgeTol && rightDiff > edgeTol {
				continue
			}
			// Require Y-disjoint (stacked), not overlapping.
			var yGap float64
			switch {
			case a.Y >= b.Y+b.H:
				yGap = a.Y - (b.Y + b.H)
			case b.Y >= a.Y+a.H:
				yGap = b.Y - (a.Y + a.H)
			default:
				continue
			}
			if yGap > maxRows*rowHeight {
				continue
			}
			union(i, j)
		}
	}
	byRoot := map[int]*Clump{}
	for i, c := range clumps {
		r := find(i)
		if byRoot[r] == nil {
			byRoot[r] = &Clump{Cells: map[CellIdx]bool{}}
		}
		m := byRoot[r]
		m.CharIdx = append(m.CharIdx, c.CharIdx...)
		for k := range c.Cells {
			m.Cells[k] = true
		}
	}
	out := make([]Clump, 0, len(byRoot))
	for _, m := range byRoot {
		m.BBox = bboxOf(chars, m.CharIdx)
		out = append(out, *m)
	}
	return out
}

// bboxOf returns the union bbox of chars at the given indices.
func bboxOf(chars []Character, idxs []int) Rect {
	if len(idxs) == 0 {
		return Rect{}
	}
	c := chars[idxs[0]]
	minX := c.BBox.X
	minY := c.BBox.Y
	maxX := c.BBox.X + c.BBox.W
	maxY := c.BBox.Y + c.BBox.H
	for _, i := range idxs[1:] {
		b := chars[i].BBox
		if b.X < minX {
			minX = b.X
		}
		if b.Y < minY {
			minY = b.Y
		}
		if b.X+b.W > maxX {
			maxX = b.X + b.W
		}
		if b.Y+b.H > maxY {
			maxY = b.Y + b.H
		}
	}
	return Rect{X: minX, Y: minY, W: maxX - minX, H: maxY - minY}
}
