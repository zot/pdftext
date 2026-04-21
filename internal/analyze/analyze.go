// CRC: crc-Analyzer.md | Seq: seq-page-extract.md, seq-rotated-label.md
package analyze

import (
	"sort"
	"strconv"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// Analyze turns a page's characters into typed layout Blocks.
//
// Current implementation is a minimum viable analyzer: row grouping
// by Y coordinate, paragraph splitting on vertical gaps, heading
// detection by dominant font size. Tables, rotated labels, and
// non-rectangular recognizers are stubbed for follow-up work.
//
// If paths is non-empty, the ruled-table recognizer runs first and
// emits Table blocks for any detected grids; chars inside those
// tables are removed from the pipeline so the clump-based pass only
// sees the remaining content.
func Analyze(chars []Character, paths []Path) []Block {
	if len(chars) == 0 {
		return nil
	}
	var preBlocks []Block
	if len(paths) > 0 {
		ruledBlocks, consumed := detectRuledTables(chars, paths)
		if len(ruledBlocks) > 0 {
			preBlocks = ruledBlocks
			// Drop the chars that ended up inside detected cells.
			kept := chars[:0:0]
			for i, c := range chars {
				if !consumed[i] {
					kept = append(kept, c)
				}
			}
			chars = kept
		}
	}
	if len(chars) == 0 {
		sortBlocksReadingOrder(preBlocks)
		return preBlocks
	}
	// "Body" size on a page: among font sizes used by ≥10% of chars,
	// pick the largest. Plain mode fails when long footnote runs
	// outnumber body chars; a plain-median would then misclassify
	// body as heading relative to the smaller footnote mode.
	// Heading sizes are rarely >10% of the page char count, so this
	// rule reliably selects the body line without being pulled down
	// by footnotes.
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

	// Build grid substrate and find clumps.
	grid := NewGrid(grid2Input(chars), rowHeight, colWidth)
	clumps := FindClumps(grid, chars)
	// Post-pass: merge clumps that share X-range and are Y-stacked.
	// Table cells with wider row spacing (e.g., 1.5× leading) end up
	// as independent per-row clumps after FindClumps; this fuses them
	// into column-clumps so cross-clump table detection can match
	// aligned rows across adjacent columns.
	clumps = MergeStacked(clumps, chars, rowHeight, colWidth)

	// Cross-clump table detection: X-disjoint clumps whose row
	// Y-values align form a table (e.g. side-by-side column strips
	// with no X-overlap). These get merged into one analysis group
	// so row-based detection sees all cells together.
	tableGroups, remaining := detectCrossClumpTables(clumps, chars, rowHeight, adv)

	// Extend each table group to absorb any remaining clump whose
	// bbox sits entirely within the group's Y-range. Captures short
	// cells (single-row notes, stray column-header fragments, a
	// lone variant like Hammer's "-1" in a "-"-dominated column)
	// that cannot individually qualify as columns but are plainly
	// interior to the table.
	// Expand each group, merge groups whose column spans align AND
	// whose Y-ranges are close enough to plausibly be the same
	// table, then expand again so rows sitting between the merged
	// halves (or above them) get pulled in.
	for i, tg := range tableGroups {
		tableGroups[i], remaining = expandTableGroup(tg, clumps, remaining, rowHeight, chars)
	}
	tableGroups = mergeAlignedGroups(tableGroups, clumps, colWidth, rowHeight)
	for i, tg := range tableGroups {
		tableGroups[i], remaining = expandTableGroup(tg, clumps, remaining, rowHeight, chars)
	}

	var blocks []Block
	runGroup := func(indices []int, columns []float64) {
		var groupChars []Character
		for _, ci := range indices {
			for _, charIdx := range clumps[ci].CharIdx {
				groupChars = append(groupChars, chars[charIdx])
			}
		}
		blocks = append(blocks, analyzeClump(groupChars, fs, colWidth, columns)...)
	}

	for _, tg := range tableGroups {
		runGroup(tg, columnsFromClumps(tg, clumps))
	}

	// The rest go through X-overlap clustering so single-column
	// flows merge and multi-column layouts stay separated.
	remClumps := make([]Clump, len(remaining))
	for i, ci := range remaining {
		remClumps[i] = clumps[ci]
	}
	for _, group := range groupByXOverlap(remClumps) {
		// Map group-local indices back to original clump indices.
		orig := make([]int, len(group))
		for k, idx := range group {
			orig[k] = remaining[idx]
		}
		runGroup(orig, nil)
	}

	blocks = append(blocks, preBlocks...)
	blocks = promoteParagraphLists(blocks)
	blocks = mergeAdjacentLists(blocks)
	blocks = attachStraggerListItems(blocks)
	sortBlocksReadingOrder(blocks)
	blocks = mergeCaptions(blocks)
	return blocks
}

// mergeCaptions folds a lead-in Paragraph or Heading block into the
// List/Table block that follows it. Keeps contextual words in the
// same text chunk so downstream search returns the whole introduced
// region (lead-in + body) as a single hit.
//
// Paragraph lead-in: the Paragraph block immediately above a List
// or Table, X-aligned with it and separated by less than a couple
// of text-line heights. Typical case: "You can do all the normal
// Dynamic Combat Actions while Engaged with some modifications:"
// above the Push/Pull list.
//
// Heading lead-in: a Heading block is folded in only when the
// list/table is the sole block beneath it before the next heading
// of the same or larger font size. Typical case: "Melee and
// Throwable Weapons*" — only the Melee table sits under it before
// the page 2 heading arrives. Headings that introduce multiple
// sibling tables (like "Weapons Tables") stay standalone so their
// labels aren't dropped.
func mergeCaptions(blocks []Block) []Block {
	if len(blocks) < 2 {
		return blocks
	}
	removed := make([]bool, len(blocks))
	// Pass 1: paragraph lead-ins.
	for i := range blocks {
		if blocks[i].Kind != List && blocks[i].Kind != Table {
			continue
		}
		prev := -1
		for k := i - 1; k >= 0; k-- {
			if !removed[k] {
				prev = k
				break
			}
		}
		if prev < 0 || blocks[prev].Kind != Paragraph {
			continue
		}
		if !captionFits(blocks[prev], blocks[i]) {
			continue
		}
		setCaption(&blocks[i], blocks[prev].Text, blocks[prev].Chars)
		removed[prev] = true
	}
	// Pass 2: heading lead-ins. A heading is absorbed only when
	// exactly one list/table sits between it and the next
	// comparable-or-higher heading, with no other content.
	for i := range blocks {
		if removed[i] || blocks[i].Kind != Heading {
			continue
		}
		hFS := blocks[i].FontSize
		target := -1
		onlyOne := true
		for j := i + 1; j < len(blocks); j++ {
			if removed[j] {
				continue
			}
			b := blocks[j]
			if b.Kind == Heading && b.FontSize >= hFS-0.1 {
				// Next heading of same/higher level: closes the
				// heading's scope. Everything that was under the
				// heading has been considered by now.
				break
			}
			if b.Kind == List || b.Kind == Table {
				if target >= 0 {
					// Two or more tables/lists under one heading
					// — heading serves them both, stays standalone.
					onlyOne = false
					break
				}
				target = j
				continue
			}
			// Non-list/table block.
			if target < 0 {
				// Content before any table/list → the heading
				// introduces that content, not a list/table.
				onlyOne = false
				break
			}
			// Content AFTER a table/list we've already claimed —
			// typically a page-number paragraph or footnote.
			// Ignore and keep scanning for another table/list.
		}
		if target < 0 || !onlyOne {
			continue
		}
		setCaption(&blocks[target], blocks[i].Text, blocks[i].Chars)
		removed[i] = true
	}
	out := blocks[:0:0]
	for i, b := range blocks {
		if !removed[i] {
			out = append(out, b)
		}
	}
	return out
}

// captionFits reports whether lead is plausibly a caption of body:
// lead sits just above body, is roughly the same left-edge X, and
// is vertically close enough to read as an introduction.
func captionFits(lead, body Block) bool {
	if absf(lead.BBox.X-body.BBox.X) > 20 {
		return false
	}
	leadBottom := lead.BBox.Y
	bodyTop := body.BBox.Y + body.BBox.H
	// leadBottom should be at or just above bodyTop. A small
	// negative (overlap) is fine because heading ascenders often
	// reach into the next block's top margin.
	gap := leadBottom - bodyTop
	return gap >= -5 && gap <= 30
}

// setCaption attaches text (and its byte-aligned chars) as a
// caption, preserving any existing caption by prepending the new
// one. The caption is trimmed on both sides to drop leading /
// trailing whitespace, and chars is trimmed to match.
//
// CaptionChars stays byte-aligned with Caption so a search hit
// inside the caption resolves to the right on-page bbox via the
// corresponding Char, same contract as Chars / Text.
func setCaption(b *Block, text string, chars []Character) {
	trimmed, trimmedChars := trimCaption(text, chars)
	if trimmed == "" {
		return
	}
	if b.Caption == "" {
		b.Caption = trimmed
		b.CaptionChars = trimmedChars
		return
	}
	// Prepend new text + newline separator, then existing caption.
	b.Caption = trimmed + "\n" + b.Caption
	sep := []Character{{Rune: NoRune}}
	combined := make([]Character, 0, len(trimmedChars)+1+len(b.CaptionChars))
	combined = append(combined, trimmedChars...)
	combined = append(combined, sep...)
	combined = append(combined, b.CaptionChars...)
	b.CaptionChars = combined
}

// trimCaption trims leading and trailing whitespace from a caption
// text and its byte-aligned chars slice together, so the two
// remain aligned after trimming.
func trimCaption(text string, chars []Character) (string, []Character) {
	start := 0
	for start < len(text) && isCaptionWS(text[start]) {
		start++
	}
	end := len(text)
	for end > start && isCaptionWS(text[end-1]) {
		end--
	}
	if start == 0 && end == len(text) {
		return text, chars
	}
	if start >= end {
		return "", nil
	}
	// chars may be shorter than text if the upstream block was
	// constructed without byte alignment — guard against that.
	cs := chars
	if len(cs) == len(text) {
		cs = append([]Character(nil), chars[start:end]...)
	}
	return text[start:end], cs
}

func isCaptionWS(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r'
}

// attachStraggerListItems finds singleton Paragraph blocks that
// open with a list marker and merges them into the nearest
// preceding List whose column they extend. This catches cases
// where a single bullet wraps onto a third column of the page or
// sits below an intervening block that interrupted the sorted
// scan in mergeAdjacentLists.
func attachStraggerListItems(blocks []Block) []Block {
	const xTol = 35.0
	removed := make([]bool, len(blocks))
	for i := range blocks {
		if blocks[i].Kind != Paragraph {
			continue
		}
		if !startsWithListMarker(blocks[i].Text) {
			continue
		}
		// Find the closest List above this paragraph whose left
		// edge is within xTol of the paragraph's left edge.
		best := -1
		bestGap := 1e18
		orphanTop := blocks[i].BBox.Y + blocks[i].BBox.H
		for j := range blocks {
			if i == j || removed[j] || blocks[j].Kind != List {
				continue
			}
			if absf(blocks[j].BBox.X-blocks[i].BBox.X) > xTol {
				continue
			}
			listBottom := blocks[j].BBox.Y
			gap := listBottom - orphanTop
			if gap < 0 {
				continue
			}
			if gap < bestGap {
				bestGap = gap
				best = j
			}
		}
		if best < 0 {
			continue
		}
		blocks[best] = mergeIntoList(blocks, []int{best, i})
		removed[i] = true
	}
	out := blocks[:0]
	for i, b := range blocks {
		if !removed[i] {
			out = append(out, b)
		}
	}
	return out
}

// promoteParagraphLists converts a Paragraph block whose body is
// primarily list items into a List block. When the paragraph opens
// with one or more non-marker "heading" lines followed by list
// items, the paragraph is split into a preceding Paragraph holding
// the heading plus a List for the items — so a sub-heading like
// "誰適合成為志工？" isn't rendered with its own bullet.
func promoteParagraphLists(blocks []Block) []Block {
	var out []Block
	for _, b := range blocks {
		if b.Kind != Paragraph || !looksLikeList(b.Text) {
			out = append(out, b)
			continue
		}
		lines := splitLines(b.Text)
		// Find the first line that starts a list run. Anything
		// before that stays as a paragraph; the rest becomes a
		// list.
		firstMarker := -1
		for i, ln := range lines {
			if startsWithListMarker(ln) {
				firstMarker = i
				break
			}
		}
		if firstMarker <= 0 {
			// Whole block is a list, or no marker (shouldn't
			// happen given looksLikeList).
			b.Kind = List
			out = append(out, b)
			continue
		}
		head := joinLines(lines[:firstMarker])
		tail := joinLines(lines[firstMarker:])
		// Chars is byte-aligned with Text. The \n separating head
		// from tail sits at byte index len(head); skip it to find
		// the tail's char range.
		splitAt := len(head)
		var headChars, tailChars []Character
		if splitAt <= len(b.Chars) {
			headChars = b.Chars[:splitAt]
			if splitAt+1 <= len(b.Chars) {
				tailChars = b.Chars[splitAt+1:]
			}
		}
		headBlock := b
		headBlock.Text = head
		headBlock.Kind = Paragraph
		headBlock.Chars = headChars
		headBlock.BBox = charsBBox(headChars, b.BBox)
		tailBlock := b
		tailBlock.Text = tail
		tailBlock.Kind = List
		tailBlock.Chars = tailChars
		tailBlock.BBox = charsBBox(tailChars, b.BBox)
		out = append(out, headBlock, tailBlock)
	}
	return out
}

// charsBBox returns the bounding box of a char slice. Falls back
// to the provided fallback when no char carries a real bbox
// (e.g. all NoRune fillers).
func charsBBox(chars []Character, fallback Rect) Rect {
	var minX, minY, maxX, maxY float64 = 1e18, 1e18, -1e18, -1e18
	have := false
	for _, c := range chars {
		if c.BBox.W == 0 && c.BBox.H == 0 {
			continue
		}
		have = true
		if c.BBox.X < minX {
			minX = c.BBox.X
		}
		if c.BBox.Y < minY {
			minY = c.BBox.Y
		}
		if c.BBox.X+c.BBox.W > maxX {
			maxX = c.BBox.X + c.BBox.W
		}
		if c.BBox.Y+c.BBox.H > maxY {
			maxY = c.BBox.Y + c.BBox.H
		}
	}
	if !have {
		return fallback
	}
	return Rect{X: minX, Y: minY, W: maxX - minX, H: maxY - minY}
}

func joinLines(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	total := 0
	for _, l := range lines {
		total += len(l) + 1
	}
	b := make([]byte, 0, total)
	for i, l := range lines {
		if i > 0 {
			b = append(b, '\n')
		}
		b = append(b, l...)
	}
	return string(b)
}

// mergeAdjacentLists joins consecutive Paragraph or List blocks
// that each begin with a list marker into one List block. Items
// authored with extra vertical spacing (so each item parses as its
// own paragraph) otherwise stay fragmented.
func mergeAdjacentLists(blocks []Block) []Block {
	if len(blocks) < 2 {
		return blocks
	}
	// Copy into Y-descending order so we can scan runs of blocks
	// that sit at consecutive positions on the page.
	order := make([]int, len(blocks))
	for i := range order {
		order[i] = i
	}
	sort.Slice(order, func(i, j int) bool {
		bi, bj := blocks[order[i]], blocks[order[j]]
		topI := bi.BBox.Y + bi.BBox.H
		topJ := bj.BBox.Y + bj.BBox.H
		if topI != topJ {
			return topI > topJ
		}
		return bi.BBox.X < bj.BBox.X
	})
	consumed := make([]bool, len(blocks))
	var out []Block
	for k := 0; k < len(order); k++ {
		idx := order[k]
		if consumed[idx] {
			continue
		}
		b := blocks[idx]
		if (b.Kind == Paragraph || b.Kind == List) && startsWithListMarker(b.Text) {
			run := []int{idx}
			for m := k + 1; m < len(order); m++ {
				next := blocks[order[m]]
				if next.Kind != Paragraph && next.Kind != List {
					break
				}
				if !startsWithListMarker(next.Text) {
					break
				}
				// Require X-alignment of the left edge so
				// unrelated lists further right don't merge in.
				if absf(next.BBox.X-b.BBox.X) > 8 {
					break
				}
				run = append(run, order[m])
			}
			if len(run) > 1 {
				out = append(out, mergeIntoList(blocks, run))
				for _, r := range run {
					consumed[r] = true
				}
				continue
			}
		}
		consumed[idx] = true
		out = append(out, b)
	}
	return out
}

func mergeIntoList(blocks []Block, idxs []int) Block {
	var text []byte
	var chars []Character
	var minX, minY, maxX, maxY float64 = 1e18, 1e18, -1e18, -1e18
	sizeCounts := map[float64]int{}
	for i, bi := range idxs {
		b := blocks[bi]
		if i > 0 {
			text = append(text, '\n')
			chars = append(chars, Character{Rune: NoRune})
		}
		text = append(text, b.Text...)
		chars = append(chars, b.Chars...)
		if b.BBox.X < minX {
			minX = b.BBox.X
		}
		if b.BBox.Y < minY {
			minY = b.BBox.Y
		}
		if b.BBox.X+b.BBox.W > maxX {
			maxX = b.BBox.X + b.BBox.W
		}
		if b.BBox.Y+b.BBox.H > maxY {
			maxY = b.BBox.Y + b.BBox.H
		}
		sizeCounts[b.FontSize]++
	}
	return Block{
		Kind:       List,
		Text:       string(text),
		Chars:      chars,
		BBox:       Rect{X: minX, Y: minY, W: maxX - minX, H: maxY - minY},
		FontSize:   dominantSize(sizeCounts),
		Confidence: 1.0,
	}
}

// looksLikeList reports whether a multi-line block is a list. Two
// or more lines opening with a list marker is enough: continuation
// lines (wraps) between marker lines don't hurt the detection —
// the markdown renderer joins them back into their owning bullet.
func looksLikeList(text string) bool {
	marked := 0
	for _, line := range splitLines(text) {
		if startsWithListMarker(line) {
			marked++
		}
	}
	return marked >= 2
}

// startsWithListMarker reports whether a line opens with a bullet
// glyph or a numeric "N." / "N)" prefix. Leading whitespace is
// ignored.
func startsWithListMarker(s string) bool {
	s = trimLeadingSpace(s)
	if s == "" {
		return false
	}
	r, sz := firstRune(s)
	if isBulletRune(r) {
		return true
	}
	if r >= '0' && r <= '9' {
		// Accept "N." or "N)" possibly multi-digit, with optional
		// space after. A bare paragraph starting with a number
		// without the terminator is not a list.
		i := sz
		for i < len(s) {
			r2, sz2 := firstRune(s[i:])
			if r2 >= '0' && r2 <= '9' {
				i += sz2
				continue
			}
			if r2 == '.' || r2 == ')' {
				return true
			}
			break
		}
	}
	return false
}

func isBulletRune(r rune) bool {
	switch r {
	case '●', '○', '◆', '◇', '▪', '▫', '■', '□', '•', '·',
		'⬤', '◉', '◎', '★', '☆',
		'・', '‧', '∙',
		'🞐', '🞆', '🛆',
		'-', '*', '–', '—':
		return true
	}
	return false
}

func splitLines(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}

func trimLeadingSpace(s string) string {
	for i, r := range s {
		if r != ' ' && r != '\t' {
			return s[i:]
		}
	}
	return ""
}

func firstRune(s string) (rune, int) {
	return utf8.DecodeRuneInString(s)
}

// grid2Input returns chars unchanged; a thin shim so the call site
// reads linearly at the top of Analyze.
func grid2Input(chars []Character) []Character { return chars }

// detectCrossClumpTables finds sets of X-disjoint clumps whose row
// Y-values align, indicating they're column-strips of a table.
// Returns (table groups as slices of clump indices, remaining clump
// indices that don't participate in a table).
//
// medianAdv is the page's median glyph advance — used to reject pairs
// whose gutter is no wider than a typical inter-word gap. Prose with
// coincidentally aligned word breaks across a few lines produces
// X-disjoint clumps that otherwise satisfy the row-alignment criteria;
// a gutter narrower than ~2 glyph advances is a giveaway that the
// "column boundary" is really just line-wrapping happening to split
// at the same X position each time (see testdata/false-tables).
func detectCrossClumpTables(clumps []Clump, chars []Character, rowHeight, medianAdv float64) ([][]int, []int) {
	const minAligned = 3
	const ratioThreshold = 0.7
	const gutterAdvances = 2.0
	gutterMin := gutterAdvances * medianAdv
	n := len(clumps)
	if n < 2 {
		remaining := make([]int, n)
		for i := range remaining {
			remaining[i] = i
		}
		return nil, remaining
	}
	rows := make([][]float64, n)
	for i := range clumps {
		rows[i] = clumpRows(clumps[i], chars, rowHeight)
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
	tol := rowHeight
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			bi, bj := clumps[i].BBox, clumps[j].BBox
			if bi.X < bj.X+bj.W && bj.X < bi.X+bi.W {
				continue // X overlaps; not a table pair
			}
			aligned := countAlignedFloats(rows[i], rows[j], tol)
			if aligned < minAligned {
				continue
			}
			long := len(rows[i])
			if len(rows[j]) > long {
				long = len(rows[j])
			}
			// Require ≥ratioThreshold of the LONGER clump's rows to
			// align. Body (many rows) paired with a 5-row table
			// column would otherwise match the 5/5 of the shorter
			// clump and chain-absorb the table.
			if float64(aligned)/float64(long) < ratioThreshold {
				continue
			}
			// Gutter width: a real column separation is substantially
			// wider than a normal inter-word gap. Prose paragraphs
			// whose line-wrapping coincidentally aligns word breaks
			// across rows produce narrow gutters — reject those.
			gap := bj.X - (bi.X + bi.W)
			if bj.X+bj.W < bi.X {
				gap = bi.X - (bj.X + bj.W)
			}
			if gap < gutterMin {
				continue
			}
			union(i, j)
		}
	}
	byRoot := map[int][]int{}
	for i := 0; i < n; i++ {
		byRoot[find(i)] = append(byRoot[find(i)], i)
	}
	var tableGroups [][]int
	var remaining []int
	for _, g := range byRoot {
		if len(g) < 2 {
			remaining = append(remaining, g[0])
			continue
		}
		// Interleaved-clump filter: if there are clumps OUTSIDE the
		// group whose chars lie inside the group's X range AND at
		// the same Y as the group's aligned rows, this "table"
		// is really the remnants of a paragraph whose line-wrap
		// happened to align across rows, with the missing words
		// sitting in separate clumps that the gutter filter
		// rejected from joining. Real tables don't have foreign
		// clumps poking into their column layout at their own rows.
		if groupHasInterleavedClumps(g, clumps, chars, rowHeight) {
			remaining = append(remaining, g...)
			continue
		}
		tableGroups = append(tableGroups, g)
	}
	return tableGroups, remaining
}

// groupHasInterleavedClumps reports whether any clump not in the
// group has chars inside the group's X-range at one of the group's
// aligned Y-rows. Such clumps are strong evidence that the candidate
// "table" is really a fragmented prose paragraph.
func groupHasInterleavedClumps(group []int, clumps []Clump, chars []Character, rowHeight float64) bool {
	inGroup := make(map[int]bool, len(group))
	for _, ci := range group {
		inGroup[ci] = true
	}
	// Compute group's X-range and set of aligned row Y values.
	var minX, maxX float64 = 1e18, -1e18
	rowSet := map[int]struct{}{}
	for _, ci := range group {
		cl := clumps[ci]
		if cl.BBox.X < minX {
			minX = cl.BBox.X
		}
		if r := cl.BBox.X + cl.BBox.W; r > maxX {
			maxX = r
		}
		for _, idx := range cl.CharIdx {
			rowSet[int(chars[idx].Origin.Y/rowHeight)] = struct{}{}
		}
	}
	for ci, cl := range clumps {
		if inGroup[ci] {
			continue
		}
		for _, idx := range cl.CharIdx {
			c := chars[idx]
			if _, ok := rowSet[int(c.Origin.Y/rowHeight)]; !ok {
				continue
			}
			if c.BBox.X >= minX && c.BBox.X+c.BBox.W <= maxX {
				return true
			}
		}
	}
	return false
}

// groupRowFills returns the per-row fill fraction (content / span)
// across the combined chars of a candidate table group. Diagnostic
// use only.
func groupRowFills(group []int, clumps []Clump, chars []Character, rowHeight float64) []float64 {
	var idxs []int
	for _, ci := range group {
		idxs = append(idxs, clumps[ci].CharIdx...)
	}
	if len(idxs) < 2 {
		return nil
	}
	byRow := map[int][]int{}
	for _, i := range idxs {
		key := int(chars[i].Origin.Y / rowHeight)
		byRow[key] = append(byRow[key], i)
	}
	fills := make([]float64, 0, len(byRow))
	for _, rowIdxs := range byRow {
		if len(rowIdxs) < 2 {
			continue
		}
		minX := chars[rowIdxs[0]].BBox.X
		maxX := chars[rowIdxs[0]].BBox.X + chars[rowIdxs[0]].BBox.W
		content := 0.0
		for _, i := range rowIdxs {
			c := chars[i]
			if c.BBox.X < minX {
				minX = c.BBox.X
			}
			if right := c.BBox.X + c.BBox.W; right > maxX {
				maxX = right
			}
			content += c.Advance
		}
		span := maxX - minX
		if span <= 0 {
			continue
		}
		fills = append(fills, content/span)
	}
	return fills
}

// expandTableGroup adds remaining clumps that are cells of the
// table. Two passes:
//
//  1. Interior cells — any remaining clump whose bbox lies entirely
//     within the group's Y-range. Catches short Notes cells and
//     stray one-row fragments (Hammer's "-1") that cannot qualify
//     as columns on their own.
//
//  2. Adjacent rows — iteratively extend the group's Y-range to
//     include clumps close in Y that either fit inside one column's
//     X-range (normal cell) OR whose own cell-starts align with the
//     group's columns (a whole-row clump like a column-header line
//     that spans multiple columns).
//
// The adjacent-rows pass is iterative: each addition extends the Y
// range, admitting further clumps, until no more match.
func expandTableGroup(group []int, clumps []Clump, remaining []int, rowHeight float64, chars []Character) ([]int, []int) {
	if len(group) == 0 {
		return group, remaining
	}
	minY, maxY := groupYRange(group, clumps)
	const slack = 0.5
	var stillRemaining []int
	for _, ci := range remaining {
		bb := clumps[ci].BBox
		if bb.Y >= minY-slack && bb.Y+bb.H <= maxY+slack {
			group = append(group, ci)
		} else {
			stillRemaining = append(stillRemaining, ci)
		}
	}
	// Expansion reaches a few rows beyond the current group so that
	// a row sitting above or below (e.g. the page-top header or a
	// first weapon row above a group formed lower on the page) gets
	// pulled in. Keeping it bounded prevents runaway absorption of
	// unrelated content further down.
	yGap := 6 * rowHeight
	const edgeTol = 2.0
	gapThreshold := 2 * rowHeight
	for {
		spans := columnSpans(group, clumps)
		minY, maxY = groupYRange(group, clumps)
		added := false
		next := stillRemaining[:0]
		for _, ci := range stillRemaining {
			bb := clumps[ci].BBox
			yNear := bb.Y+bb.H >= minY-yGap && bb.Y <= maxY+yGap
			if !yNear {
				next = append(next, ci)
				continue
			}
			// Narrow cell: clump fits entirely inside one column.
			// The rightmost column is treated as open-ended on the
			// right so a wide Notes cell (wider than any cell the
			// group has seen so far) still counts.
			fits := false
			for i, s := range spans {
				if bb.X < s.X-edgeTol {
					continue
				}
				if i == len(spans)-1 || bb.X+bb.W <= s.End+edgeTol {
					fits = true
					break
				}
			}
			// Wide row: multi-cell clump whose own cell-starts
			// each land on a different group column. Handles
			// header rows like "Weapon Min Str Damage Notes"
			// that come out of the parser as a single clump.
			if !fits && clumpCellsAlignColumns(clumps[ci], chars, spans, gapThreshold) {
				fits = true
			}
			if fits {
				group = append(group, ci)
				added = true
				continue
			}
			next = append(next, ci)
		}
		stillRemaining = next
		if !added {
			break
		}
	}
	return group, stillRemaining
}

// clumpCellsAlignColumns reports whether a clump's cell-starts (by
// X) align with the group's column spans. Used to pull a single
// multi-column clump (e.g. a column-header line) into a table
// group whose other cells are narrow one-column clumps.
func clumpCellsAlignColumns(c Clump, chars []Character, spans []columnSpan, gapThreshold float64) bool {
	if len(c.CharIdx) == 0 || len(spans) < 2 {
		return false
	}
	cs := make([]Character, len(c.CharIdx))
	for i, idx := range c.CharIdx {
		cs[i] = chars[idx]
	}
	sort.Slice(cs, func(i, j int) bool {
		if cs[i].Origin.Y != cs[j].Origin.Y {
			return cs[i].Origin.Y > cs[j].Origin.Y
		}
		return cs[i].Origin.X < cs[j].Origin.X
	})
	// Use the topmost line's cell starts.
	topY := cs[0].Origin.Y
	var lineChars []Character
	for _, ch := range cs {
		if topY-ch.Origin.Y > gapThreshold {
			break
		}
		lineChars = append(lineChars, ch)
	}
	sort.Slice(lineChars, func(i, j int) bool {
		return lineChars[i].Origin.X < lineChars[j].Origin.X
	})
	starts := cellStartsX(row{chars: lineChars}, gapThreshold)
	if len(starts) < 2 {
		return false
	}
	matched := 0
	for _, s := range starts {
		for _, sp := range spans {
			if s >= sp.X-4 && s <= sp.End+4 {
				matched++
				break
			}
		}
	}
	return matched == len(starts) && matched >= 2
}

// mergeAlignedGroups combines table groups whose column spans align
// AND whose Y-ranges are close. Two tables with the same column
// structure but separated by a heading (like Polearms above Ranged
// Weapons) should stay separate — the large Y-gap between them
// signals the intervening heading. We only merge when the gap is
// comparable to the table's own row spacing (e.g. a multi-line
// note between continuous rows).
func mergeAlignedGroups(groups [][]int, clumps []Clump, colWidth, rowHeight float64) [][]int {
	n := len(groups)
	if n < 2 {
		return groups
	}
	spans := make([][]columnSpan, n)
	for i, g := range groups {
		spans[i] = columnSpans(g, clumps)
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
	tol := colWidth * 3
	// Merge cautiously: only reunite table halves that are almost
	// touching (one short row between them). Bigger gaps suggest a
	// heading or unrelated content sits between — keep them apart.
	yTol := 4 * rowHeight
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			if !columnsAlign(spans[i], spans[j], tol) {
				continue
			}
			iMin, iMax := groupYRange(groups[i], clumps)
			jMin, jMax := groupYRange(groups[j], clumps)
			var gap float64
			switch {
			case iMin >= jMax:
				gap = iMin - jMax
			case jMin >= iMax:
				gap = jMin - iMax
			default:
				gap = 0
			}
			if gap > yTol {
				continue
			}
			ri, rj := find(i), find(j)
			if ri != rj {
				parent[ri] = rj
			}
		}
	}
	byRoot := map[int][]int{}
	for i := 0; i < n; i++ {
		r := find(i)
		byRoot[r] = append(byRoot[r], groups[i]...)
	}
	out := make([][]int, 0, len(byRoot))
	for _, g := range byRoot {
		out = append(out, g)
	}
	return out
}

// columnsAlign reports whether two column-span sequences describe
// the same table structure: same count, and each paired column's
// X-ranges overlap. Overlap (not start-match) handles the case
// where data values in a column are centered or right-aligned —
// the column's X range shifts from one group's cells to another's.
func columnsAlign(a, b []columnSpan, tol float64) bool {
	_ = tol
	if len(a) != len(b) || len(a) == 0 {
		return false
	}
	for i := range a {
		lo := a[i].X
		if b[i].X > lo {
			lo = b[i].X
		}
		hi := a[i].End
		if b[i].End < hi {
			hi = b[i].End
		}
		if hi-lo <= 0 {
			return false
		}
	}
	return true
}

// groupYRange returns the min Y and max Y+H across a group's clumps.
func groupYRange(group []int, clumps []Clump) (float64, float64) {
	bb := clumps[group[0]].BBox
	minY, maxY := bb.Y, bb.Y+bb.H
	for _, i := range group[1:] {
		b := clumps[i].BBox
		if b.Y < minY {
			minY = b.Y
		}
		if b.Y+b.H > maxY {
			maxY = b.Y + b.H
		}
	}
	return minY, maxY
}

// clumpRows returns the distinct Y baselines of chars in the clump,
// sorted descending (PDF y-axis points up).
func clumpRows(c Clump, chars []Character, rowHeight float64) []float64 {
	ys := make([]float64, 0, len(c.CharIdx))
	for _, idx := range c.CharIdx {
		ys = append(ys, chars[idx].Origin.Y)
	}
	sort.Sort(sort.Reverse(sort.Float64Slice(ys)))
	var rows []float64
	for _, y := range ys {
		if len(rows) == 0 || rows[len(rows)-1]-y > rowHeight {
			rows = append(rows, y)
		}
	}
	return rows
}

// countAlignedFloats counts how many values in a have a match in b
// within tolerance.
func countAlignedFloats(a, b []float64, tol float64) int {
	count := 0
	for _, av := range a {
		for _, bv := range b {
			if absf(av-bv) <= tol {
				count++
				break
			}
		}
	}
	return count
}

// groupByXOverlap clusters clumps via union-find on X-range overlap.
// Two clumps with any positive X-interval overlap are in the same
// group; X-disjoint clumps are separate. Used to split multi-column
// page layouts while keeping single-flow pages intact.
func groupByXOverlap(clumps []Clump) [][]int {
	n := len(clumps)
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
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			a, b := clumps[i].BBox, clumps[j].BBox
			// Overlap width.
			lo := a.X
			if b.X > lo {
				lo = b.X
			}
			hi := a.X + a.W
			if b.X+b.W < hi {
				hi = b.X + b.W
			}
			overlap := hi - lo
			if overlap <= 0 {
				continue
			}
			// Require overlap ≥ 30% of the narrower clump to avoid
			// merging when clump edges just graze each other (body
			// paragraph ending at X=440 vs. sidebar table starting
			// at X=419 → tiny [419,440] overlap that shouldn't merge
			// the column groups).
			narrow := a.W
			if b.W < narrow {
				narrow = b.W
			}
			if narrow > 0 && overlap/narrow < 0.30 {
				continue
			}
			union(i, j)
		}
	}
	byRoot := map[int][]int{}
	for i := 0; i < n; i++ {
		r := find(i)
		byRoot[r] = append(byRoot[r], i)
	}
	out := make([][]int, 0, len(byRoot))
	for _, g := range byRoot {
		out = append(out, g)
	}
	return out
}

// analyzeClump runs row-based paragraph/table/list recognition on
// one clump's chars. pageBodyFS is the page-level body font size so
// heading detection stays relative to the page, not the clump.
//
// Table detection runs only when columns is non-nil: the caller
// identified this group as a table via clump-level analysis
// (detectCrossClumpTables + expandTableGroup) and supplies column
// X-positions derived from the clumps. Paragraph groups skip the
// logical-row / table path and go straight to per-paragraph
// emission — body prose with incidental wide intra-line gaps
// won't get misclassified as a table.
func analyzeClump(chars []Character, pageBodyFS, colWidth float64, columns []float64) []Block {
	if len(chars) == 0 {
		return nil
	}
	rowHeight := pageBodyFS / 3
	if rowHeight <= 0 {
		rowHeight = 1
	}
	lines := groupRows(chars, rowHeight)
	spacing := dominantRowSpacing(lines)
	if columns != nil {
		lrows := splitLogicalRows(lines, columns, colWidth)
		tableRanges := findTableRanges(lrows, columns, colWidth)
		return buildBlocks(lrows, tableRanges, columns, spacing*1.5, colWidth, pageBodyFS)
	}
	// Paragraph path: split lines on large X-gaps. Two text
	// columns placed side by side often share near-identical Y
	// baselines; without this split they'd merge into one "row"
	// with left and right column content interleaved. Table
	// clumps take the columns-!=-nil branch above and are
	// unaffected.
	lines = splitLinesByXGap(lines, 8*colWidth)
	paras := splitParagraphs(lines, spacing*1.5)
	var blocks []Block
	for _, p := range paras {
		blocks = append(blocks, buildBlock(p, colWidth, pageBodyFS))
	}
	return blocks
}

// splitLinesByXGap breaks a line into multiple lines when two
// consecutive chars are separated by more than minGap along X.
// Used on the paragraph path to split rows that span two columns
// of side-by-side content — left-column chars and right-column
// chars often share near-identical Y baselines.
func splitLinesByXGap(lines []row, minGap float64) []row {
	if minGap <= 0 {
		return lines
	}
	out := make([]row, 0, len(lines))
	emit := func(y float64, chars []Character) {
		resortSubBaselines(chars)
		out = append(out, row{y: y, chars: chars})
	}
	for _, r := range lines {
		if len(r.chars) < 2 {
			out = append(out, r)
			continue
		}
		cur := []Character{r.chars[0]}
		prevEnd := r.chars[0].BBox.X + r.chars[0].BBox.W
		for _, c := range r.chars[1:] {
			if c.Origin.X-prevEnd > minGap {
				emit(r.y, cur)
				cur = []Character{c}
			} else {
				cur = append(cur, c)
			}
			if end := c.BBox.X + c.BBox.W; end > prevEnd {
				prevEnd = end
			}
		}
		emit(r.y, cur)
	}
	return out
}

// resortSubBaselines re-sorts a segment's chars using rounded-Y
// as the primary key and actual-X as the tiebreaker. A segment
// is already bounded by column-break X gaps, so the reorder is
// scoped to chars that share a column — chars on a slightly
// higher baseline (numbered-list "10." above its body "抵達...")
// come first even when a later glyph on the lower baseline has a
// smaller X origin than a period on the higher baseline. Rounding
// absorbs sub-point baseline jitter so chars at the "same"
// baseline within printing tolerance still sort by X.
func resortSubBaselines(chars []Character) {
	if len(chars) < 2 {
		return
	}
	// Cheap check: skip unless the segment has meaningful Y
	// variation. Most rows are constant-Y; saving the sort keeps
	// the common case fast and stable.
	minY, maxY := chars[0].Origin.Y, chars[0].Origin.Y
	for _, c := range chars[1:] {
		if c.Origin.Y < minY {
			minY = c.Origin.Y
		}
		if c.Origin.Y > maxY {
			maxY = c.Origin.Y
		}
	}
	if maxY-minY < 0.5 {
		return
	}
	sort.SliceStable(chars, func(a, b int) bool {
		ya := roundY(chars[a].Origin.Y)
		yb := roundY(chars[b].Origin.Y)
		if ya != yb {
			return ya > yb
		}
		return chars[a].Origin.X < chars[b].Origin.X
	})
}

// columnsFromClumps derives column X-positions for a table group by
// collapsing clumps that X-overlap into a single column and taking
// each column's leftmost X. This yields one column per visual cell
// band regardless of internal word gaps (e.g. "Min Str" header
// spans one clump and becomes one column, not two).
func columnsFromClumps(group []int, clumps []Clump) []float64 {
	spans := columnSpans(group, clumps)
	out := make([]float64, len(spans))
	for i, s := range spans {
		out[i] = s.X
	}
	return out
}

type columnSpan struct{ X, End float64 }

// columnSpans returns (X, End) for each column, formed by
// collapsing X-overlapping clumps.
func columnSpans(group []int, clumps []Clump) []columnSpan {
	if len(group) == 0 {
		return nil
	}
	sorted := append([]int(nil), group...)
	sort.Slice(sorted, func(a, b int) bool {
		return clumps[sorted[a]].BBox.X < clumps[sorted[b]].BBox.X
	})
	var spans []columnSpan
	for _, ci := range sorted {
		bb := clumps[ci].BBox
		if len(spans) > 0 && bb.X < spans[len(spans)-1].End {
			if e := bb.X + bb.W; e > spans[len(spans)-1].End {
				spans[len(spans)-1].End = e
			}
			continue
		}
		spans = append(spans, columnSpan{bb.X, bb.X + bb.W})
	}
	return spans
}

// logicalRow groups one or more lines that together form a single
// table row. Cells within a row may span multiple lines (wrapped
// paragraphs); cells may also start on different lines within the
// row (center-aligned cells). Cell boundaries are defined by the
// column-gap rule: a new logical row begins whenever a line
// populates a column that had already been populated and then
// emptied within the current row.
type logicalRow struct {
	lines []row
}

// linePopulatedCols returns, for each column, whether the line has
// any cell falling into that column. Assignment uses columnOf, so
// results match how buildTableBlock places chars — a cell whose
// start is between column X's still pops its column.
func linePopulatedCols(r row, columns []float64, colWidth float64) []bool {
	pop := make([]bool, len(columns))
	if len(columns) == 0 {
		return pop
	}
	gapThreshold := 2 * colWidth
	for _, s := range cellStartsX(r, gapThreshold) {
		pop[columnOf(s, columns, colWidth)] = true
	}
	return pop
}

// columnOf returns the column index a char belongs to — the last
// column whose X is ≤ the char's origin (within colWidth slack).
func columnOf(x float64, columns []float64, colWidth float64) int {
	if len(columns) == 0 {
		return 0
	}
	tol := colWidth
	if tol < 2 {
		tol = 2
	}
	best := 0
	for i, cx := range columns {
		if x >= cx-tol {
			best = i
		} else {
			break
		}
	}
	return best
}

// splitLogicalRows groups lines into logical table rows.
//
// A line starts a new logical row if:
//   - Column-gap: some column that was previously populated in the
//     current row went empty and now re-populates. A gap proves the
//     cell's paragraph ended; the new appearance is a new cell →
//     new row.
//   - Leading-column reuse: both this line and the line immediately
//     before populate the leftmost column AND this line populates
//     more than just that column. Two consecutive "full" rows
//     sharing the key column are different rows. The "more than
//     just col 0" guard prevents a weapon name wrapping onto a
//     col-0-only second line from being split off.
func splitLogicalRows(lines []row, columns []float64, colWidth float64) []logicalRow {
	if len(lines) == 0 {
		return nil
	}
	if len(columns) == 0 {
		return []logicalRow{{lines: append([]row(nil), lines...)}}
	}
	perLine := make([][]bool, len(lines))
	for i, l := range lines {
		perLine[i] = linePopulatedCols(l, columns, colWidth)
	}
	var out []logicalRow
	startIdx := 0
	hasBeen := append([]bool(nil), perLine[0]...)
	lastIdx := make([]int, len(columns))
	for c := range lastIdx {
		if perLine[0][c] {
			lastIdx[c] = 0
		} else {
			lastIdx[c] = -1
		}
	}
	for i := 1; i < len(lines); i++ {
		cur := perLine[i]
		prev := perLine[i-1]
		// Column-gap: any col populated here that was previously
		// populated in this row, with an empty line in between.
		colGap := false
		for c, p := range cur {
			if p && hasBeen[c] && i > lastIdx[c]+1 {
				colGap = true
				break
			}
		}
		// Leading-column reuse: this line and the previous both
		// populate the leftmost column, and this line populates
		// at least as many columns as the previous did (minus
		// one for tolerance of a single empty cell). Weaker
		// continuation lines — like a wrapped weapon name with
		// a trailing notes-wrap — stay attached because their
		// populated count is well below the previous row's.
		popCur := 0
		for _, p := range cur {
			if p {
				popCur++
			}
		}
		popPrev := 0
		for _, p := range prev {
			if p {
				popPrev++
			}
		}
		leadReuse := cur[0] && prev[0] && popCur >= popPrev-1
		if colGap || leadReuse {
			out = append(out, logicalRow{lines: append([]row(nil), lines[startIdx:i]...)})
			startIdx = i
			for c := range hasBeen {
				hasBeen[c] = cur[c]
				if cur[c] {
					lastIdx[c] = i
				} else {
					lastIdx[c] = -1
				}
			}
			continue
		}
		for c, p := range cur {
			if p {
				hasBeen[c] = true
				lastIdx[c] = i
			}
		}
	}
	out = append(out, logicalRow{lines: append([]row(nil), lines[startIdx:]...)})
	return out
}

// sortBlocksReadingOrder sorts blocks top-to-bottom, left-to-right.
// PDF y-axis points up, so "top" is highest Y. Blocks whose top
// edges are within one row height of each other are considered on
// the same reading row and sorted left-to-right.
// R137: Blocks reach Page.Blocks() in reading order — top edge
// descending (PDF top-to-bottom), left edge ascending within a
// visual row. Tolerance is the shortest block height on the page
// so a short heading sitting alongside a tall paragraph still
// reads as part of the same row.
func sortBlocksReadingOrder(blocks []Block) {
	epsilon := 0.0
	for _, b := range blocks {
		if b.BBox.H > 0 && (epsilon == 0 || b.BBox.H < epsilon) {
			epsilon = b.BBox.H
		}
	}
	if epsilon == 0 {
		epsilon = 1
	}
	sort.SliceStable(blocks, func(i, j int) bool {
		topI := blocks[i].BBox.Y + blocks[i].BBox.H
		topJ := blocks[j].BBox.Y + blocks[j].BBox.H
		if absf(topI-topJ) > epsilon {
			return topI > topJ
		}
		return blocks[i].BBox.X < blocks[j].BBox.X
	})
}

// findTableRanges returns half-open logical-row index ranges that
// form a borderless table. A range is a run of ≥minRows consecutive
// logical rows each populating ≥minCells of the inferred columns.
//
// Column inference already ensures the columns are globally
// consistent, so per-row alignment is implicit: a logical row's
// "cells" are simply which of the inferred columns it populates
// across its constituent lines.
func findTableRanges(lrows []logicalRow, columns []float64, colWidth float64) [][2]int {
	const minCells = 2
	const minRows = 3
	if len(columns) < minCells {
		return nil
	}
	cellCount := make([]int, len(lrows))
	for i, lr := range lrows {
		pop := make([]bool, len(columns))
		for _, l := range lr.lines {
			for c, p := range linePopulatedCols(l, columns, colWidth) {
				if p {
					pop[c] = true
				}
			}
		}
		n := 0
		for _, p := range pop {
			if p {
				n++
			}
		}
		cellCount[i] = n
	}
	var ranges [][2]int
	i := 0
	for i < len(lrows) {
		if cellCount[i] < minCells {
			i++
			continue
		}
		j := i + 1
		for j < len(lrows) && cellCount[j] >= minCells {
			j++
		}
		if j-i >= minRows {
			ranges = append(ranges, [2]int{i, j})
		}
		i = j
	}
	return ranges
}

// cellStartsX returns the X positions where a new cell begins on a
// row — the first char's X, plus the X of any char whose leading
// edge is more than gapThreshold past the previous char's trailing
// edge.
func cellStartsX(r row, gapThreshold float64) []float64 {
	if len(r.chars) == 0 {
		return nil
	}
	starts := []float64{r.chars[0].Origin.X}
	prevEnd := r.chars[0].BBox.X + r.chars[0].BBox.W
	for _, c := range r.chars[1:] {
		if c.Origin.X-prevEnd > gapThreshold {
			starts = append(starts, c.Origin.X)
		}
		if end := c.BBox.X + c.BBox.W; end > prevEnd {
			prevEnd = end
		}
	}
	return starts
}

// buildBlocks assembles Table blocks for detected ranges and
// paragraph/heading blocks for the rest, in reading order.
func buildBlocks(lrows []logicalRow, tableRanges [][2]int, columns []float64, bigGap, colWidth, fs float64) []Block {
	var blocks []Block
	rangeIdx := 0
	i := 0
	flattenRange := func(lo, hi int) []row {
		var out []row
		for _, lr := range lrows[lo:hi] {
			out = append(out, lr.lines...)
		}
		return out
	}
	for i < len(lrows) {
		if rangeIdx < len(tableRanges) && tableRanges[rangeIdx][0] == i {
			hi := tableRanges[rangeIdx][1]
			run := lrows[i:hi]
			blk := buildTableBlock(run, columns, colWidth)
			if isBulletListLogical(run, columns, colWidth) {
				blk.Kind = List
			}
			blocks = append(blocks, blk)
			i = hi
			rangeIdx++
			continue
		}
		nextStart := len(lrows)
		if rangeIdx < len(tableRanges) {
			nextStart = tableRanges[rangeIdx][0]
		}
		flat := flattenRange(i, nextStart)
		paras := splitParagraphs(flat, bigGap)
		for _, p := range paras {
			blocks = append(blocks, buildBlock(p, colWidth, fs))
		}
		i = nextStart
	}
	return blocks
}

// isBulletListLogical reports whether every logical row looks like a
// bullet-list entry: exactly two columns populated, with the first
// column a short (≤ 2 rune) glyph. Works on logical rows so that
// multi-line bullet bodies don't disqualify the list.
func isBulletListLogical(lrows []logicalRow, columns []float64, colWidth float64) bool {
	if len(columns) != 2 || len(lrows) == 0 {
		return false
	}
	for _, lr := range lrows {
		var firstCell []Character
		var secondCell []Character
		for _, l := range lr.lines {
			for _, c := range l.chars {
				switch columnOf(c.Origin.X, columns, colWidth) {
				case 0:
					firstCell = append(firstCell, c)
				case 1:
					secondCell = append(secondCell, c)
				}
			}
		}
		if len(firstCell) == 0 || len(secondCell) == 0 {
			return false
		}
		if runeCount(firstCell) > 2 {
			return false
		}
	}
	return true
}

func runeCount(chars []Character) int {
	n := 0
	for _, c := range chars {
		if c.Rune != NoRune && c.Rune != ' ' {
			n++
		}
	}
	return n
}

// buildTableBlock assembles a Table block from logical rows.
// Cells within a row are separated by tab; rows are separated by
// newline. Multi-line cell content is joined with spaces so the
// cell stays on a single tabbed line.
func buildTableBlock(lrows []logicalRow, columns []float64, colWidth float64) Block {
	text := []byte{}
	chars := []Character{}
	var minX, minY, maxX, maxY float64 = 1e18, 1e18, -1e18, -1e18
	sizeCounts := map[float64]int{}

	emitChar := func(c Character) {
		text, chars = appendChar(text, chars, c)
		if c.BBox.X < minX {
			minX = c.BBox.X
		}
		if c.BBox.Y < minY {
			minY = c.BBox.Y
		}
		if c.BBox.X+c.BBox.W > maxX {
			maxX = c.BBox.X + c.BBox.W
		}
		if c.BBox.Y+c.BBox.H > maxY {
			maxY = c.BBox.Y + c.BBox.H
		}
		sizeCounts[c.FontSize]++
	}
	emitFiller := func(b byte) {
		text = append(text, b)
		chars = append(chars, Character{Rune: NoRune})
	}

	for rIdx, lr := range lrows {
		// Distribute chars into columns, preserving line order.
		cellChars := make([][]Character, len(columns))
		for _, l := range lr.lines {
			for _, c := range l.chars {
				col := columnOf(c.Origin.X, columns, colWidth)
				cellChars[col] = append(cellChars[col], c)
			}
		}
		if rIdx > 0 {
			var firstCell []Character
			for _, chs := range cellChars {
				if len(chs) > 0 {
					firstCell = chs
					break
				}
			}
			var joined bool
			text, chars, joined = tryHyphenJoin(text, chars, firstCell)
			if !joined {
				emitFiller('\n')
			}
		}
		for cIdx, chs := range cellChars {
			if cIdx > 0 {
				emitFiller('\t')
			}
			var prevEndX float64 = -1e18
			var prevY float64
			have := false
			for _, ch := range chs {
				if have {
					// Line break within cell → space, reset X.
					if prevY-ch.Origin.Y > 0.5 {
						emitFiller(' ')
						prevEndX = -1e18
					} else if ch.Origin.X-prevEndX > wordSpaceThreshold(ch) {
						emitFiller(' ')
					}
				}
				emitChar(ch)
				if end := ch.BBox.X + ch.BBox.W; end > prevEndX {
					prevEndX = end
				}
				prevY = ch.Origin.Y
				have = true
			}
		}
	}
	return Block{
		Kind:       Table,
		Text:       string(text),
		Chars:      chars,
		BBox:       Rect{X: minX, Y: minY, W: maxX - minX, H: maxY - minY},
		FontSize:   dominantSize(sizeCounts),
		Confidence: 1.0,
	}
}

type row struct {
	y    float64 // baseline Y
	chars []Character
}

func groupRows(chars []Character, tol float64) []row {
	cs := append([]Character(nil), chars...)
	sort.Slice(cs, func(i, j int) bool {
		if cs[i].Origin.Y != cs[j].Origin.Y {
			return cs[i].Origin.Y > cs[j].Origin.Y // PDF y-axis up
		}
		return cs[i].Origin.X < cs[j].Origin.X
	})
	var out []row
	for _, c := range cs {
		if n := len(out); n > 0 && absf(out[n-1].y-c.Origin.Y) <= tol {
			out[n-1].chars = append(out[n-1].chars, c)
			continue
		}
		out = append(out, row{y: c.Origin.Y, chars: []Character{c}})
	}
	for i := range out {
		// Pure X sort at the row level. Any sub-baseline
		// reordering (numbered list "10." above "抵達..." in the
		// CJK brochure) happens per-segment after
		// splitLinesByXGap splits off separate columns, so the
		// reorder never crosses a column break.
		sort.Slice(out[i].chars, func(a, b int) bool {
			return out[i].chars[a].Origin.X < out[i].chars[b].Origin.X
		})
		out[i].chars = dropOverlappingSpaces(out[i].chars)
	}
	return out
}

// roundY returns Y rounded to the nearest point so within-row
// sorting is insensitive to tiny baseline wiggle (font hinting,
// PDF float-to-glyph rounding) but still respects deliberate
// sub-row Y differences of about half a point or more.
func roundY(y float64) float64 {
	if y >= 0 {
		return float64(int64(y + 0.5))
	}
	return float64(int64(y - 0.5))
}

// dropOverlappingSpaces removes ASCII space characters that didn't
// advance the text cursor — some PDF producers (Google Docs via
// Skia) emit zero-displacement spaces as styling artifacts,
// splitting words like "Miniscule" into "M iniscule" during text
// assembly.
//
// The check is origin-to-origin distance: a real word space sits
// an advance-width past the previous glyph's origin, while a
// zero-displacement space has essentially the same origin as the
// previous glyph. Comparing against the previous glyph's BBox
// right-edge would wrongly drop real spaces because `BBox.W` is
// the advance width — padded with right-side bearing and TJ
// kerning — so real spaces after narrow-ink glyphs like "d" or
// "i" still fall inside that bbox. Origin-to-origin skips that
// trap.
func dropOverlappingSpaces(row []Character) []Character {
	out := make([]Character, 0, len(row))
	for _, c := range row {
		if c.Rune == ' ' && len(out) > 0 {
			prev := out[len(out)-1]
			threshold := 1.0
			if t := prev.FontSize * 0.15; t > threshold {
				threshold = t
			}
			if c.Origin.X-prev.Origin.X < threshold {
				continue
			}
		}
		out = append(out, c)
	}
	return out
}

func dominantRowSpacing(rows []row) float64 {
	if len(rows) < 2 {
		return 0
	}
	gaps := make([]float64, 0, len(rows)-1)
	for i := 1; i < len(rows); i++ {
		gap := rows[i-1].y - rows[i].y
		if gap > 0 {
			gaps = append(gaps, gap)
		}
	}
	if len(gaps) == 0 {
		return 0
	}
	sort.Float64s(gaps)
	// 25th percentile: resistant to paragraph/section/page-break outliers
	// that dominate a median of the full gap list.
	return gaps[len(gaps)/4]
}

func splitParagraphs(rows []row, bigGap float64) [][]row {
	if len(rows) == 0 {
		return nil
	}
	var out [][]row
	cur := []row{rows[0]}
	for i := 1; i < len(rows); i++ {
		gap := rows[i-1].y - rows[i].y
		if bigGap > 0 && gap > bigGap {
			out = append(out, cur)
			cur = nil
		}
		cur = append(cur, rows[i])
	}
	if len(cur) > 0 {
		out = append(out, cur)
	}
	return out
}

// buildBlock materialises a Block from a list of rows.
func buildBlock(rows []row, colWidth, pageMedianFS float64) Block {
	text := []byte{}
	chars := []Character{}
	var minX, minY, maxX, maxY float64 = 1e18, 1e18, -1e18, -1e18
	sizeCounts := map[float64]int{}

	for rIdx, r := range rows {
		if rIdx > 0 {
			var joined bool
			text, chars, joined = tryHyphenJoin(text, chars, r.chars)
			if !joined {
				text = append(text, '\n')
				chars = append(chars, Character{Rune: NoRune})
			}
		}
		prevEndX := -1e18
		for cIdx, c := range r.chars {
			if cIdx > 0 && c.Origin.X-prevEndX > wordSpaceThreshold(c) {
				text = append(text, ' ')
				chars = append(chars, Character{Rune: NoRune})
			}
			text, chars = appendChar(text, chars, c)
			if c.BBox.X < minX {
				minX = c.BBox.X
			}
			if c.BBox.Y < minY {
				minY = c.BBox.Y
			}
			if c.BBox.X+c.BBox.W > maxX {
				maxX = c.BBox.X + c.BBox.W
			}
			if c.BBox.Y+c.BBox.H > maxY {
				maxY = c.BBox.Y + c.BBox.H
			}
			sizeCounts[c.FontSize]++
			prevEndX = c.BBox.X + c.BBox.W
		}
	}

	dom := dominantSize(sizeCounts)
	kind := Paragraph
	if pageMedianFS > 0 && dom > pageMedianFS*1.2 {
		kind = Heading
	}

	return Block{
		Kind:       kind,
		Text:       string(text),
		Chars:      chars,
		BBox:       Rect{X: minX, Y: minY, W: maxX - minX, H: maxY - minY},
		FontSize:   dom,
		Confidence: 1.0,
	}
}

func encodeRune(r rune) []byte {
	if r < 0 || r == NoRune {
		return []byte{0xEF, 0xBF, 0xBD} // U+FFFD replacement
	}
	if r > 0x10FFFF {
		return []byte{0xEF, 0xBF, 0xBD}
	}
	buf := make([]byte, utf8.RuneLen(r))
	utf8.EncodeRune(buf, r)
	return buf
}

// wordSpaceThreshold returns the origin-to-origin gap past the
// previous glyph's advance-end beyond which we infer a word space.
// Word spaces in practice are roughly `fontSize * 0.25` wide;
// within-word kerning rarely exceeds `fontSize * 0.05`. Setting
// the threshold at `fontSize * 0.15` sits above kerning and below
// a real word-space, so advance-gap word-space inference works
// even when the PDF encoded the space as a TJ kern rather than a
// space glyph (common in web-to-PDF nav / button layouts). A 0.75
// pt floor keeps the threshold sane for small fonts.
func wordSpaceThreshold(c Character) float64 {
	t := c.FontSize * 0.15
	if t < 0.75 {
		t = 0.75
	}
	return t
}

// appendChar writes c into text and chars in NFKC-normalized form.
// When a source rune decomposes into multiple output runes
// (typographic ligature ﬁ → f,i; fullwidth Latin Ａ → A; digit
// superscripts ² → 2; etc.), each expanded rune is emitted
// separately but every byte in the expansion carries the source
// glyph's bbox so Chars stays byte-aligned with Text and any byte
// range resolves to the same on-page region for preview.
// The first byte of each expanded rune carries the rune in its
// Rune field; UTF-8 continuation bytes carry NoRune.
func appendChar(text []byte, chars []Character, c Character) ([]byte, []Character) {
	if c.Rune == NoRune || c.Rune < 0 || c.Rune > 0x10FFFF {
		runeBytes := encodeRune(c.Rune)
		text = append(text, runeBytes...)
		for i := range runeBytes {
			if i == 0 {
				chars = append(chars, c)
			} else {
				chars = append(chars, Character{Rune: NoRune, BBox: c.BBox})
			}
		}
		return text, chars
	}
	src := string(c.Rune)
	normalized := norm.NFKC.String(src)
	for _, r := range normalized {
		perRune := c
		perRune.Rune = r
		runeBytes := encodeRune(r)
		text = append(text, runeBytes...)
		for i := range runeBytes {
			if i == 0 {
				chars = append(chars, perRune)
			} else {
				chars = append(chars, Character{Rune: NoRune, BBox: c.BBox})
			}
		}
	}
	return text, chars
}

func dominantSize(counts map[float64]int) float64 {
	best := 0.0
	bestN := 0
	for size, n := range counts {
		if n > bestN {
			best = size
			bestN = n
		}
	}
	return best
}

func bodyFontSize(chars []Character, threshold float64) float64 {
	counts := map[float64]int{}
	for _, c := range chars {
		if c.FontSize > 0 {
			counts[c.FontSize]++
		}
	}
	if len(counts) == 0 {
		return 0
	}
	total := len(chars)
	min := int(float64(total) * threshold)
	best := 0.0
	for size, n := range counts {
		if n < min {
			continue
		}
		if size > best {
			best = size
		}
	}
	if best > 0 {
		return best
	}
	// No size meets the threshold; fall back to the most-common size.
	bestN := 0
	for size, n := range counts {
		if n > bestN {
			best = size
			bestN = n
		}
	}
	return best
}

func medianAdvance(chars []Character) float64 {
	vals := make([]float64, 0, len(chars))
	for _, c := range chars {
		if c.Advance > 0 {
			vals = append(vals, c.Advance)
		}
	}
	return medianOf(vals)
}

func medianOf(vals []float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	sort.Float64s(vals)
	return vals[len(vals)/2]
}

// DetectTableGroupsSummary returns a diagnostic dump of the table
// groups detectCrossClumpTables identifies, including each group's
// clumps, bbox, and per-row fill fractions. Used by tests to
// investigate table-detection heuristics on real fixtures.
func DetectTableGroupsSummary(chars []Character) string {
	if len(chars) == 0 {
		return "(no chars)\n"
	}
	fs := bodyFontSize(chars, 0.10)
	adv := medianAdvance(chars)
	rowH := fs / 3
	if rowH == 0 {
		rowH = 1
	}
	colW := adv / 2
	if colW == 0 {
		colW = 1
	}
	grid := NewGrid(chars, rowH, colW)
	clumps := FindClumps(grid, chars)
	clumps = MergeStacked(clumps, chars, rowH, colW)
	groups, _ := detectCrossClumpTables(clumps, chars, rowH, adv)
	var b []byte
	b = append(b, []byte("detected groups: ")...)
	b = strconv.AppendInt(b, int64(len(groups)), 10)
	b = append(b, '\n')
	for gi, g := range groups {
		fills := groupRowFills(g, clumps, chars, rowH)
		sort.Float64s(fills)
		var median float64
		if len(fills) > 0 {
			median = fills[len(fills)/2]
		}
		b = append(b, []byte("  group ")...)
		b = strconv.AppendInt(b, int64(gi), 10)
		b = append(b, []byte(" median-fill=")...)
		b = strconv.AppendFloat(b, median, 'f', 2, 64)
		b = append(b, []byte(" fills=[")...)
		for fi, f := range fills {
			if fi > 0 {
				b = append(b, ',')
			}
			b = strconv.AppendFloat(b, f, 'f', 2, 64)
		}
		b = append(b, []byte("]\n")...)
		for _, idx := range g {
			cl := clumps[idx]
			sample := make([]byte, 0, 40)
			ids := append([]int(nil), cl.CharIdx...)
			sort.Slice(ids, func(a, c int) bool {
				ca := chars[ids[a]]
				cc := chars[ids[c]]
				if ca.Origin.Y != cc.Origin.Y {
					return ca.Origin.Y > cc.Origin.Y
				}
				return ca.Origin.X < cc.Origin.X
			})
			for _, cix := range ids {
				if len(sample) > 40 {
					sample = append(sample, []byte("…")...)
					break
				}
				r := chars[cix].Rune
				if r == 0 || r == NoRune {
					continue
				}
				sample = append(sample, []byte(string(r))...)
			}
			b = append(b, []byte("    clump bbox=(")...)
			b = strconv.AppendFloat(b, cl.BBox.X, 'f', 1, 64)
			b = append(b, ',')
			b = strconv.AppendFloat(b, cl.BBox.Y, 'f', 1, 64)
			b = append(b, []byte(")+(")...)
			b = strconv.AppendFloat(b, cl.BBox.W, 'f', 1, 64)
			b = append(b, ',')
			b = strconv.AppendFloat(b, cl.BBox.H, 'f', 1, 64)
			b = append(b, []byte(") text=")...)
			b = append(b, sample...)
			b = append(b, '\n')
		}
	}
	return string(b)
}

// ClumpSummary returns a diagnostic dump of the clumps the analyzer
// would see for chars. Each clump is described by its bbox, char
// count, and a short head-of-text sample in reading order. Used by
// tests investigating clump/table misclassifications.
func ClumpSummary(chars []Character, paths []Path) string {
	if len(chars) == 0 {
		return "(no chars)\n"
	}
	fs := bodyFontSize(chars, 0.10)
	adv := medianAdvance(chars)
	rowH := fs / 3
	if rowH == 0 {
		rowH = 1
	}
	colW := adv / 2
	if colW == 0 {
		colW = 1
	}
	grid := NewGrid(chars, rowH, colW)
	clumps := FindClumps(grid, chars)
	clumps = MergeStacked(clumps, chars, rowH, colW)
	sort.Slice(clumps, func(i, j int) bool {
		return clumps[i].BBox.Y > clumps[j].BBox.Y
	})
	var b []byte
	b = append(b, []byte("fs=")...)
	b = strconv.AppendFloat(b, fs, 'f', 2, 64)
	b = append(b, []byte(" adv=")...)
	b = strconv.AppendFloat(b, adv, 'f', 2, 64)
	b = append(b, []byte(" rowH=")...)
	b = strconv.AppendFloat(b, rowH, 'f', 2, 64)
	b = append(b, []byte(" colW=")...)
	b = strconv.AppendFloat(b, colW, 'f', 2, 64)
	b = append(b, []byte(" clumps=")...)
	b = strconv.AppendInt(b, int64(len(clumps)), 10)
	b = append(b, '\n')
	for i, cl := range clumps {
		ids := append([]int(nil), cl.CharIdx...)
		sort.Slice(ids, func(a, c int) bool {
			ca := chars[ids[a]]
			cc := chars[ids[c]]
			if ca.Origin.Y != cc.Origin.Y {
				return ca.Origin.Y > cc.Origin.Y
			}
			return ca.Origin.X < cc.Origin.X
		})
		sample := make([]byte, 0, 60)
		for _, idx := range ids {
			if len(sample) > 60 {
				sample = append(sample, []byte("…")...)
				break
			}
			r := chars[idx].Rune
			if r == 0 || r == NoRune {
				continue
			}
			sample = append(sample, []byte(string(r))...)
		}
		b = append(b, []byte("  #")...)
		b = strconv.AppendInt(b, int64(i), 10)
		b = append(b, []byte(" bbox=(")...)
		b = strconv.AppendFloat(b, cl.BBox.X, 'f', 1, 64)
		b = append(b, ',')
		b = strconv.AppendFloat(b, cl.BBox.Y, 'f', 1, 64)
		b = append(b, []byte(")+(")...)
		b = strconv.AppendFloat(b, cl.BBox.W, 'f', 1, 64)
		b = append(b, ',')
		b = strconv.AppendFloat(b, cl.BBox.H, 'f', 1, 64)
		b = append(b, []byte(") n=")...)
		b = strconv.AppendInt(b, int64(len(cl.CharIdx)), 10)
		b = append(b, []byte(" text=")...)
		b = append(b, sample...)
		b = append(b, '\n')
	}
	return string(b)
}

func absf(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}
