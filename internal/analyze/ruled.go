// CRC: crc-Recognizer.md
package analyze

import "sort"

// detectRuledTables extracts tables from explicit cell rectangles in
// the drawn paths. PDFs authored by Google Docs (and many others)
// draw each table cell as an axis-aligned rectangle — stroked,
// filled, or merely used as a clipping region via `n`. When those
// rectangles are present, the table's row and column boundaries
// are exact: we don't need to infer columns or detect "logical rows"
// at all.
//
// Returns the Table blocks and a per-char consumed flag so the
// caller can strip consumed chars from the clump-based pipeline.
func detectRuledTables(chars []Character, paths []Path) ([]Block, []bool) {
	rects := rectanglesFromPaths(paths)
	rects = dropPageSized(rects, chars)
	if len(rects) < 4 {
		return nil, nil
	}
	grids := clusterIntoGrids(rects)
	consumed := make([]bool, len(chars))
	var blocks []Block
	for _, g := range grids {
		blk, cells := buildRuledTable(g, chars)
		if blk == nil {
			continue
		}
		for _, ci := range cells {
			consumed[ci] = true
		}
		blocks = append(blocks, *blk)
	}
	return blocks, consumed
}

// rectanglesFromPaths returns the axis-aligned rectangles drawn by
// paths — whether stroked, filled, or unpainted (clipping). Each
// returned Rect is a cell or other rectangular region.
func rectanglesFromPaths(paths []Path) []Rect {
	var out []Rect
	for _, p := range paths {
		if r, ok := pathAsRect(p); ok {
			out = append(out, r)
		}
	}
	return out
}

// pathAsRect decodes a path as an axis-aligned rectangle. Matches
// both the 5-segment (Move, 3×Line, Close) form emitted by the `re`
// operator and the equivalent explicit-segment form.
func pathAsRect(p Path) (Rect, bool) {
	pts := make([]Point, 0, 4)
	for _, s := range p.Segments {
		switch s.Kind {
		case SegMove, SegLine:
			if len(s.Points) == 0 {
				return Rect{}, false
			}
			pts = append(pts, s.Points[len(s.Points)-1])
		case SegClose:
			// fine
		case SegCubic:
			return Rect{}, false
		}
	}
	if len(pts) != 4 {
		return Rect{}, false
	}
	// Axis-aligned if opposite sides have matching X/Y.
	minX, maxX := pts[0].X, pts[0].X
	minY, maxY := pts[0].Y, pts[0].Y
	for _, pt := range pts[1:] {
		if pt.X < minX {
			minX = pt.X
		}
		if pt.X > maxX {
			maxX = pt.X
		}
		if pt.Y < minY {
			minY = pt.Y
		}
		if pt.Y > maxY {
			maxY = pt.Y
		}
	}
	const eps = 0.5
	corners := [4]Point{{minX, minY}, {maxX, minY}, {maxX, maxY}, {minX, maxY}}
	for _, pt := range pts {
		matched := false
		for _, c := range corners {
			if absf(pt.X-c.X) <= eps && absf(pt.Y-c.Y) <= eps {
				matched = true
				break
			}
		}
		if !matched {
			return Rect{}, false
		}
	}
	return Rect{X: minX, Y: minY, W: maxX - minX, H: maxY - minY}, true
}

// dropPageSized removes rectangles that enclose the content area —
// typically the page background, full-page clip, or similarly large
// regions. A rectangle counts as page-sized if it contains every
// char's origin.
func dropPageSized(rects []Rect, chars []Character) []Rect {
	if len(chars) == 0 {
		return rects
	}
	minCX, maxCX := chars[0].Origin.X, chars[0].Origin.X
	minCY, maxCY := chars[0].Origin.Y, chars[0].Origin.Y
	for _, c := range chars[1:] {
		if c.Origin.X < minCX {
			minCX = c.Origin.X
		}
		if c.Origin.X > maxCX {
			maxCX = c.Origin.X
		}
		if c.Origin.Y < minCY {
			minCY = c.Origin.Y
		}
		if c.Origin.Y > maxCY {
			maxCY = c.Origin.Y
		}
	}
	out := rects[:0:0]
	for _, r := range rects {
		if r.X <= minCX+1 && r.X+r.W >= maxCX-1 &&
			r.Y <= minCY+1 && r.Y+r.H >= maxCY-1 {
			continue
		}
		out = append(out, r)
	}
	return out
}

// clusterIntoGrids groups rectangles into tables. Two rectangles
// belong to the same table if they share a row (Y-overlap with any
// tolerated offset) or a column (X-overlap). A valid grid has ≥2
// rows and ≥2 columns.
//
// Row/column tolerance is set generously (a few points) because
// some authors offset cells within a row by a point or two — e.g.
// Google Docs gives the Notes cell a slightly different height
// from the Weapon/Damage cells, so their Y-starts differ by ~1 pt.
// A tight tolerance would assign them to separate rows.
func clusterIntoGrids(rects []Rect) [][]Rect {
	if len(rects) == 0 {
		return nil
	}
	n := len(rects)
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
	const tol = 3.0
	// Column-chaining tolerance: two rectangles in the same column
	// only merge if they're vertically close — adjacent rows of the
	// same table. A bigger gap means a heading or other content
	// sits between them, so they belong to different tables even
	// when their cells use the same X template.
	medianH := medianRectHeight(rects)
	if medianH <= 0 {
		medianH = 10
	}
	// Cells in adjacent rows of the same table touch (gap ≈ 0);
	// cells from different tables have a heading between them
	// (gap of tens of points). One median row-height is well
	// above the intra-table case and well below the inter-table
	// case.
	yChainMax := medianH
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			a, b := rects[i], rects[j]
			sameRow := absf((a.Y+a.H)-(b.Y+b.H)) <= tol
			sameCol := absf(a.X-b.X) <= tol && absf((a.X+a.W)-(b.X+b.W)) <= tol
			if sameRow {
				union(i, j)
				continue
			}
			if sameCol {
				yGap := yRangeGap(a, b)
				if yGap <= yChainMax {
					union(i, j)
				}
			}
		}
	}
	byRoot := map[int][]Rect{}
	for i, r := range rects {
		byRoot[find(i)] = append(byRoot[find(i)], r)
	}
	var grids [][]Rect
	for _, g := range byRoot {
		if gridQualifies(g) {
			grids = append(grids, g)
		}
	}
	return grids
}

// gridQualifies reports whether a set of rectangles looks like a
// table grid: at least 2 distinct row bands and 2 distinct column
// bands, with rectangles covering most (row, col) positions.
func gridQualifies(rects []Rect) bool {
	if len(rects) < 4 {
		return false
	}
	rows := clusterRowYs(rects, 3.0)
	cols := clusterFloats(rectXs(rects), 3.0)
	if len(rows) < 2 || len(cols) < 2 {
		return false
	}
	// Require reasonable coverage: at least half of (rows × cols)
	// slots have a rectangle. Sparse matches are likely coincidental.
	coverage := float64(len(rects)) / float64(len(rows)*len(cols))
	return coverage >= 0.5
}

// clusterRowYs clusters rectangles by row using their top edges
// (Y+H). Top stays consistent even when a cell extends downward
// (e.g. a Notes cell tall enough for two lines). Returns each
// cluster's top-Y.
func clusterRowYs(rects []Rect, tol float64) []float64 {
	if len(rects) == 0 {
		return nil
	}
	tops := make([]float64, len(rects))
	for i, r := range rects {
		tops[i] = r.Y + r.H
	}
	return clusterFloats(tops, tol)
}

// medianRectHeight returns the median H of a rectangle set.
func medianRectHeight(rects []Rect) float64 {
	if len(rects) == 0 {
		return 0
	}
	hs := make([]float64, len(rects))
	for i, r := range rects {
		hs[i] = r.H
	}
	sort.Float64s(hs)
	return hs[len(hs)/2]
}

// yRangeGap returns the vertical distance between two rectangles'
// Y-ranges. Zero when they overlap or touch.
func yRangeGap(a, b Rect) float64 {
	aTop := a.Y + a.H
	bTop := b.Y + b.H
	if b.Y >= aTop {
		return b.Y - aTop
	}
	if a.Y >= bTop {
		return a.Y - bTop
	}
	return 0
}

func rectXs(rects []Rect) []float64 {
	out := make([]float64, len(rects))
	for i, r := range rects {
		out[i] = r.X
	}
	return out
}

// clusterFloats returns the distinct cluster centers of values,
// where two values belong to the same cluster if they are within
// tol of each other.
func clusterFloats(vals []float64, tol float64) []float64 {
	if len(vals) == 0 {
		return nil
	}
	sorted := append([]float64(nil), vals...)
	sort.Float64s(sorted)
	out := []float64{sorted[0]}
	for _, v := range sorted[1:] {
		if v-out[len(out)-1] > tol {
			out = append(out, v)
		}
	}
	return out
}

// buildRuledTable converts a grid (set of cell rectangles) into a
// Table block. Returns nil if the grid has no chars at all.
func buildRuledTable(rects []Rect, chars []Character) (*Block, []int) {
	const tol = 3.0
	rowYs := clusterRowYs(rects, tol)
	colXs := clusterFloats(rectXs(rects), tol)
	sort.Sort(sort.Reverse(sort.Float64Slice(rowYs))) // PDF y-axis up: top first
	sort.Float64s(colXs)
	rowCount := len(rowYs)
	colCount := len(colXs)
	if rowCount == 0 || colCount == 0 {
		return nil, nil
	}
	// Per-cell rectangle lookup: rows × cols grid, some may be nil
	// if the original didn't draw that cell.
	cellRect := make([][]*Rect, rowCount)
	for i := range cellRect {
		cellRect[i] = make([]*Rect, colCount)
	}
	for i := range rects {
		topY := rects[i].Y + rects[i].H
		ri := indexOf(topY, rowYs, tol, true)
		ci := indexOf(rects[i].X, colXs, tol, false)
		if ri < 0 || ci < 0 {
			continue
		}
		if cellRect[ri][ci] == nil {
			cellRect[ri][ci] = &rects[i]
		}
	}
	// Table bbox = union of all cell rects.
	var tbMinX, tbMaxX, tbMinY, tbMaxY float64 = 1e18, -1e18, 1e18, -1e18
	for _, r := range rects {
		if r.X < tbMinX {
			tbMinX = r.X
		}
		if r.X+r.W > tbMaxX {
			tbMaxX = r.X + r.W
		}
		if r.Y < tbMinY {
			tbMinY = r.Y
		}
		if r.Y+r.H > tbMaxY {
			tbMaxY = r.Y + r.H
		}
	}
	// Assign chars to cells. A char belongs to the cell that
	// contains its origin point.
	cellChars := make([][][]Character, rowCount)
	for i := range cellChars {
		cellChars[i] = make([][]Character, colCount)
	}
	var consumed []int
	for idx, c := range chars {
		x, y := c.Origin.X, c.Origin.Y
		if x < tbMinX-0.5 || x > tbMaxX+0.5 || y < tbMinY-0.5 || y > tbMaxY+0.5 {
			continue
		}
		ri, ci := -1, -1
		for r := 0; r < rowCount; r++ {
			for col := 0; col < colCount; col++ {
				cr := cellRect[r][col]
				if cr == nil {
					continue
				}
				if x >= cr.X-0.5 && x <= cr.X+cr.W+0.5 &&
					y >= cr.Y-0.5 && y <= cr.Y+cr.H+0.5 {
					ri, ci = r, col
					break
				}
			}
			if ri >= 0 {
				break
			}
		}
		if ri < 0 {
			continue
		}
		cellChars[ri][ci] = append(cellChars[ri][ci], c)
		consumed = append(consumed, idx)
	}
	hasAny := false
	for _, row := range cellChars {
		for _, cell := range row {
			if len(cell) > 0 {
				hasAny = true
				break
			}
		}
		if hasAny {
			break
		}
	}
	if !hasAny {
		return nil, nil
	}
	// Build text.
	var text []byte
	outChars := []Character{}
	sizeCounts := map[float64]int{}
	emitFiller := func(b byte) {
		text = append(text, b)
		outChars = append(outChars, Character{Rune: NoRune})
	}
	for r, row := range cellChars {
		if r > 0 {
			emitFiller('\n')
		}
		for c, cell := range row {
			if c > 0 {
				emitFiller('\t')
			}
			// Sort cell chars by Y desc, X asc.
			sort.Slice(cell, func(i, j int) bool {
				if cell[i].Origin.Y != cell[j].Origin.Y {
					return cell[i].Origin.Y > cell[j].Origin.Y
				}
				return cell[i].Origin.X < cell[j].Origin.X
			})
			var prevEndX float64 = -1e18
			var prevY float64
			have := false
			for _, ch := range cell {
				if have {
					if prevY-ch.Origin.Y > 0.5 {
						emitFiller(' ')
						prevEndX = -1e18
					} else if ch.Origin.X-prevEndX > 0.5 {
						// Only insert space if there's a real
						// gap; consecutive chars run together.
						if ch.Origin.X-prevEndX > 1.0 {
							emitFiller(' ')
						}
					}
				}
				text, outChars = appendChar(text, outChars, ch)
				if end := ch.BBox.X + ch.BBox.W; end > prevEndX {
					prevEndX = end
				}
				prevY = ch.Origin.Y
				sizeCounts[ch.FontSize]++
				have = true
			}
		}
	}
	blk := &Block{
		Kind:       Table,
		Text:       string(text),
		Chars:      outChars,
		BBox:       Rect{X: tbMinX, Y: tbMinY, W: tbMaxX - tbMinX, H: tbMaxY - tbMinY},
		FontSize:   dominantSize(sizeCounts),
		Confidence: 1.0,
	}
	return blk, consumed
}

// indexOf returns the index of the cluster in clusters that v falls
// into within tol; -1 if none. If descending, the cluster list is
// sorted from high to low.
func indexOf(v float64, clusters []float64, tol float64, descending bool) int {
	_ = descending
	best := -1
	bestD := tol + 1
	for i, c := range clusters {
		d := absf(v - c)
		if d < bestD {
			bestD = d
			best = i
		}
	}
	if bestD > tol {
		return -1
	}
	return best
}
