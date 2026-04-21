package analyze

import (
	"fmt"
	"strings"
	"testing"
)

// Test_BlocksReadingOrder_R137 — verifies sortBlocksReadingOrder
// orders blocks top-to-bottom (by top edge) as major and
// left-to-right (by left edge) as minor within a visual row.
// Includes a side-by-side pair whose top edges differ by less than
// the shortest block height — those must still sort left-first.
func Test_BlocksReadingOrder_R137(t *testing.T) {
	mk := func(label string, x, y, w, h float64) Block {
		return Block{Text: label, BBox: Rect{X: x, Y: y, W: w, H: h}}
	}
	// All Y values are BBox.Y (PDF bottom-origin). Top edge = Y + H.
	// Layout (top-to-bottom, left-to-right):
	//   header (top=800)
	//   left (top=720)      right (top=719)   ← 1pt top-edge delta, same visual row
	//   footer (top=50)
	blocks := []Block{
		mk("footer", 100, 30, 200, 20), // top=50
		mk("right", 300, 700, 150, 19), // top=719
		mk("header", 100, 780, 400, 20), // top=800
		mk("left", 100, 700, 150, 20),  // top=720
	}
	sortBlocksReadingOrder(blocks)
	want := []string{"header", "left", "right", "footer"}
	got := []string{blocks[0].Text, blocks[1].Text, blocks[2].Text, blocks[3].Text}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("position %d: got %q, want %q (full order: %v)",
				i, got[i], want[i], got)
		}
	}
}

// Test_ClumpBridge_TJGaps — diagnostic: synthesize a run of chars
// like the POST-2-DRAFT body line "Six weeks later, Opus 4.6"
// (uniform 2.79pt advance, ~6.6pt origin-to-origin inter-word gaps,
// no explicit space chars). Reports whether they form one clump or
// many. Drives the fix for the false-tables regression.
func Test_ClumpBridge_TJGaps(t *testing.T) {
	fs := 9.9626
	adv := 2.7895
	mk := func(r rune, x float64) Character {
		return Character{
			Rune:     r,
			FontSize: fs,
			Origin:   Point{X: x, Y: 468},
			BBox:     Rect{X: x, Y: 468, W: adv, H: fs},
			Advance:  adv,
		}
	}
	// Word boundaries mirror the real PDF: each glyph is placed at
	// the previous origin + adv; spaces add an extra ~3.8pt slack.
	words := []string{"Six", "weeks", "later", "Opus", "brought"}
	x := 133.768
	var chars []Character
	for wi, w := range words {
		if wi > 0 {
			x += 3.79 // origin-to-origin inter-word gap ≈ 6.58 (adv + 3.79)
		}
		for _, r := range w {
			chars = append(chars, mk(r, x))
			x += adv
		}
	}
	rowH := fs / 3
	colW := adv / 2
	grid := NewGrid(chars, rowH, colW)
	clumps := FindClumps(grid, chars)
	t.Logf("1-line synthetic: %d chars → %d clumps (rowH=%.2f colW=%.2f)",
		len(chars), len(clumps), rowH, colW)
	for i, cl := range clumps {
		sample := ""
		for _, idx := range cl.CharIdx {
			sample += string(chars[idx].Rune)
		}
		t.Logf("  clump %d bbox=%+v chars=%q", i, cl.BBox, sample)
	}
}

// Test_ClumpBridge_TwoLines — same synthesis but with two stacked
// lines so 8-neighbour diagonal adjacency can potentially bridge
// same-column gaps via the adjacent line.
func Test_ClumpBridge_TwoLines(t *testing.T) {
	fs := 9.9626
	adv := 2.7895
	mk := func(r rune, x, y float64) Character {
		return Character{
			Rune:     r,
			FontSize: fs,
			Origin:   Point{X: x, Y: y},
			BBox:     Rect{X: x, Y: y, W: adv, H: fs},
			Advance:  adv,
		}
	}
	layWord := func(word string, x, y float64) (end float64, out []Character) {
		for _, r := range word {
			out = append(out, mk(r, x, y))
			x += adv
		}
		return x, out
	}
	lineY1 := 468.0
	lineY2 := 456.0
	var chars []Character
	// Line 1: "Six weeks later Opus brought"
	x := 133.768
	for _, w := range []string{"Six", "weeks", "later", "Opus", "brought"} {
		var piece []Character
		x, piece = layWord(w, x, lineY1)
		chars = append(chars, piece...)
		x += 3.79
	}
	// Line 2: same words, same starting x — same column structure
	x = 133.768
	for _, w := range []string{"documented", "in", "the", "first", "post"} {
		var piece []Character
		x, piece = layWord(w, x, lineY2)
		chars = append(chars, piece...)
		x += 3.79
	}
	rowH := fs / 3
	colW := adv / 2
	grid := NewGrid(chars, rowH, colW)
	clumps := FindClumps(grid, chars)
	clumps = MergeStacked(clumps, chars, rowH, colW)
	t.Logf("2-line synthetic: %d chars → %d clumps (rowH=%.2f colW=%.2f)",
		len(chars), len(clumps), rowH, colW)
	for i, cl := range clumps {
		sample := ""
		for _, idx := range cl.CharIdx {
			sample += string(chars[idx].Rune)
		}
		if len(sample) > 60 {
			sample = sample[:60] + "…"
		}
		t.Logf("  clump %d bbox=(%.1f,%.1f)+(%.1f,%.1f) chars=%q",
			i, cl.BBox.X, cl.BBox.Y, cl.BBox.W, cl.BBox.H, sample)
	}
	_ = fmt.Sprintf // avoid unused import if fmt isn't used
}

// Test_Analyze_SingleLine — one row of chars becomes one Paragraph.
func Test_Analyze_SingleLine(t *testing.T) {
	chars := hello12pt()
	blocks := Analyze(chars, nil)
	if len(blocks) != 1 {
		t.Fatalf("got %d blocks, want 1", len(blocks))
	}
	b := blocks[0]
	if b.Kind != Paragraph {
		t.Errorf("Kind = %v, want Paragraph", b.Kind)
	}
	if b.Text != "Hello" {
		t.Errorf("Text = %q, want Hello", b.Text)
	}
	if len(b.Chars) != len(b.Text) {
		t.Errorf("Chars len = %d, want %d (byte-aligned with Text)", len(b.Chars), len(b.Text))
	}
	if b.FontSize != 12 {
		t.Errorf("FontSize = %v, want 12", b.FontSize)
	}
}

// Test_Analyze_Heading — larger dominant size triggers Heading.
func Test_Analyze_Heading(t *testing.T) {
	// 24pt heading near the top of the page, separated by a clear
	// vertical gap from several tight-packed 12pt body lines.
	heading := make([]Character, 0, 5)
	for i, r := range "Title" {
		heading = append(heading, Character{
			Rune:     r,
			BBox:     Rect{X: float64(i * 14), Y: 800, W: 14, H: 24},
			FontSize: 24,
			Origin:   Point{X: float64(i * 14), Y: 800},
			Advance:  14,
		})
	}
	// Body is 20 lines of 20 chars each (400 chars) — the heading's
	// 5 chars then falls below the 10% threshold used by bodyFontSize,
	// matching how real documents distribute characters.
	var body []Character
	for line := 0; line < 20; line++ {
		y := 720 - float64(line)*14
		for i := 0; i < 20; i++ {
			body = append(body, Character{
				Rune:     rune('a' + (i % 26)),
				BBox:     Rect{X: float64(i * 7), Y: y, W: 7, H: 12},
				FontSize: 12,
				Origin:   Point{X: float64(i * 7), Y: y},
				Advance:  7,
			})
		}
	}
	chars := append(heading, body...)
	blocks := Analyze(chars, nil)
	if len(blocks) < 2 {
		t.Fatalf("got %d blocks, want >= 2", len(blocks))
	}
	var h *Block
	for i := range blocks {
		if blocks[i].FontSize == 24 {
			h = &blocks[i]
		}
	}
	if h == nil {
		t.Fatal("no 24pt block found")
	}
	if h.Kind != Heading {
		t.Errorf("heading Kind = %v, want Heading", h.Kind)
	}
}

// Test_Analyze_ByteAligned_CJK — verifies len(Chars)==len(Text) for
// multi-byte runes.
func Test_Analyze_ByteAligned_CJK(t *testing.T) {
	chars := []Character{
		{Rune: '中', BBox: Rect{X: 0, Y: 100, W: 12, H: 12}, FontSize: 12, Origin: Point{X: 0, Y: 100}, Advance: 12},
		{Rune: '文', BBox: Rect{X: 12, Y: 100, W: 12, H: 12}, FontSize: 12, Origin: Point{X: 12, Y: 100}, Advance: 12},
	}
	blocks := Analyze(chars, nil)
	if len(blocks) != 1 {
		t.Fatalf("got %d blocks", len(blocks))
	}
	b := blocks[0]
	if b.Text != "中文" {
		t.Errorf("Text = %q, want 中文", b.Text)
	}
	if len(b.Chars) != len(b.Text) {
		t.Errorf("len(Chars) = %d, len(Text) = %d", len(b.Chars), len(b.Text))
	}
	// 中 is 3 bytes: Chars[0] has real rune, Chars[1,2] are NoRune.
	if b.Chars[0].Rune != '中' {
		t.Errorf("Chars[0].Rune = %v, want 中", b.Chars[0].Rune)
	}
	if b.Chars[1].Rune != NoRune || b.Chars[2].Rune != NoRune {
		t.Errorf("Chars[1,2] should be NoRune, got %v, %v",
			b.Chars[1].Rune, b.Chars[2].Rune)
	}
	if b.Chars[3].Rune != '文' {
		t.Errorf("Chars[3].Rune = %v, want 文", b.Chars[3].Rune)
	}
}

// Test_Analyze_RowBreaks — Y gap > 1.5 * dominant spacing splits paragraphs.
func Test_Analyze_RowBreaks(t *testing.T) {
	// Two lines close together then a big gap and another line.
	mk := func(s string, y float64) []Character {
		cs := make([]Character, len(s))
		for i, r := range s {
			cs[i] = Character{
				Rune:     r,
				BBox:     Rect{X: float64(i * 7), Y: y, W: 7, H: 12},
				FontSize: 12,
				Origin:   Point{X: float64(i * 7), Y: y},
				Advance:  7,
			}
		}
		return cs
	}
	chars := append(append(mk("one", 760), mk("two", 746)...), mk("faraway", 600)...)
	blocks := Analyze(chars, nil)
	if len(blocks) != 2 {
		t.Fatalf("got %d blocks, want 2", len(blocks))
	}
	if !strings.Contains(blocks[0].Text, "one") || !strings.Contains(blocks[0].Text, "two") {
		t.Errorf("first block = %q, want to contain 'one' and 'two'", blocks[0].Text)
	}
	if !strings.Contains(blocks[1].Text, "faraway") {
		t.Errorf("second block = %q, want to contain 'faraway'", blocks[1].Text)
	}
}

// Test_Analyze_BorderlessTable — four rows of three cells each,
// cells aligned within tolerance, should become a Table block.
func Test_Analyze_BorderlessTable(t *testing.T) {
	// Columns at X = 10, 100, 200 on each of 4 rows at Y = 720, 706, 692, 678.
	cols := []float64{10, 100, 200}
	var chars []Character
	for row := 0; row < 4; row++ {
		y := 720 - float64(row)*14
		for ci, cx := range cols {
			for i, r := range []rune{'A' + rune(row), 'B' + rune(ci)} {
				chars = append(chars, Character{
					Rune:     r,
					BBox:     Rect{X: cx + float64(i*7), Y: y, W: 7, H: 12},
					FontSize: 12,
					Origin:   Point{X: cx + float64(i*7), Y: y},
					Advance:  7,
				})
			}
		}
	}
	blocks := Analyze(chars, nil)
	var tbl *Block
	for i := range blocks {
		if blocks[i].Kind == Table {
			tbl = &blocks[i]
			break
		}
	}
	if tbl == nil {
		t.Fatalf("expected a Table block, got: %v", kinds(blocks))
	}
	if !strings.Contains(tbl.Text, "\t") {
		t.Errorf("Table text missing tab separator: %q", tbl.Text)
	}
	if !strings.Contains(tbl.Text, "\n") {
		t.Errorf("Table text missing row separator: %q", tbl.Text)
	}
}

// Test_Analyze_BulletList — aligned 2-column rows whose first cell is
// a single short bullet character should become a List, not a Table.
func Test_Analyze_BulletList(t *testing.T) {
	var chars []Character
	for row := 0; row < 4; row++ {
		y := 720 - float64(row)*14
		// bullet at x=10, width ~7
		chars = append(chars, Character{
			Rune:     '●',
			BBox:     Rect{X: 10, Y: y, W: 7, H: 12},
			FontSize: 12,
			Origin:   Point{X: 10, Y: y},
			Advance:  7,
		})
		// body starts at x=30
		for i, r := range "item" {
			chars = append(chars, Character{
				Rune:     r,
				BBox:     Rect{X: 30 + float64(i*7), Y: y, W: 7, H: 12},
				FontSize: 12,
				Origin:   Point{X: 30 + float64(i*7), Y: y},
				Advance:  7,
			})
		}
	}
	blocks := Analyze(chars, nil)
	var lst *Block
	for i := range blocks {
		if blocks[i].Kind == List {
			lst = &blocks[i]
		}
		if blocks[i].Kind == Table {
			t.Errorf("got Table; bullet list should be List, text=%q", blocks[i].Text)
		}
	}
	if lst == nil {
		t.Fatalf("expected a List block, got kinds %v", kinds(blocks))
	}
}

func kinds(bs []Block) []BlockKind {
	out := make([]BlockKind, len(bs))
	for i, b := range bs {
		out[i] = b.Kind
	}
	return out
}

// Test_Analyze_LigatureNormalization — a single glyph carrying
// the ligature rune ﬁ (U+FB01) decomposes via NFKC into "f" + "i"
// in Block.Text. Both expanded runes back-reference the same
// glyph's BBox so a search hit on either "financial" or
// "ﬁnancial" resolves to the same on-page region.
func Test_Analyze_LigatureNormalization(t *testing.T) {
	chars := []Character{
		{Rune: 'o', BBox: Rect{X: 0, Y: 100, W: 7, H: 12}, FontSize: 12, Origin: Point{X: 0, Y: 100}, Advance: 7},
		{Rune: 'ﬁ', BBox: Rect{X: 7, Y: 100, W: 10, H: 12}, FontSize: 12, Origin: Point{X: 7, Y: 100}, Advance: 10},
		{Rune: 'n', BBox: Rect{X: 17, Y: 100, W: 7, H: 12}, FontSize: 12, Origin: Point{X: 17, Y: 100}, Advance: 7},
	}
	blocks := Analyze(chars, nil)
	if len(blocks) != 1 {
		t.Fatalf("got %d blocks, want 1", len(blocks))
	}
	b := blocks[0]
	if b.Text != "ofin" {
		t.Errorf("Text = %q, want %q (ﬁ should NFKC-decompose to fi)", b.Text, "ofin")
	}
	if len(b.Chars) != len(b.Text) {
		t.Errorf("len(Chars) = %d, len(Text) = %d — byte-alignment violated", len(b.Chars), len(b.Text))
	}
	// The ligature's two expanded runes must back-reference the
	// same source bbox (X=7, W=10), not the neighbouring glyphs.
	ligatureF := b.Chars[1]
	ligatureI := b.Chars[2]
	if ligatureF.Rune != 'f' {
		t.Errorf("Chars[1].Rune = %q, want 'f'", ligatureF.Rune)
	}
	if ligatureI.Rune != 'i' {
		t.Errorf("Chars[2].Rune = %q, want 'i'", ligatureI.Rune)
	}
	if ligatureF.BBox != (Rect{X: 7, Y: 100, W: 10, H: 12}) {
		t.Errorf("Chars[1].BBox = %+v, want {7,100,10,12}", ligatureF.BBox)
	}
	if ligatureI.BBox != (Rect{X: 7, Y: 100, W: 10, H: 12}) {
		t.Errorf("Chars[2].BBox = %+v, want {7,100,10,12}", ligatureI.BBox)
	}
}

// Test_DropOverlappingSpaces — a real word space after a glyph
// whose advance width overshoots its visible ink (typical of
// TJ-kerned nav buttons) must be preserved. A zero-displacement
// space emitted at the previous glyph's origin is still dropped.
func Test_DropOverlappingSpaces(t *testing.T) {
	// Mirrors the SoFi "Find My Rate" button: 'd' advance 15.2,
	// space at origin +7.4pt — inside the advance box but a real
	// forward space.
	real := []Character{
		{Rune: 'd', FontSize: 12, Origin: Point{X: 497.373, Y: 741}, BBox: Rect{X: 497.373, Y: 741, W: 15.228, H: 12}},
		{Rune: ' ', FontSize: 12, Origin: Point{X: 504.809, Y: 741}, BBox: Rect{X: 504.809, Y: 741, W: 5.028, H: 12}},
		{Rune: 'M', FontSize: 12, Origin: Point{X: 507.264, Y: 741}, BBox: Rect{X: 507.264, Y: 741, W: 22.848, H: 12}},
	}
	kept := dropOverlappingSpaces(real)
	if len(kept) != 3 {
		t.Errorf("real word space got dropped: kept %d of 3", len(kept))
	}

	// Zero-displacement space (Google Docs artifact): space origin
	// essentially equals previous glyph's origin. Must be dropped.
	artifact := []Character{
		{Rune: 'M', FontSize: 12, Origin: Point{X: 100, Y: 200}, BBox: Rect{X: 100, Y: 200, W: 10, H: 12}},
		{Rune: ' ', FontSize: 12, Origin: Point{X: 100.2, Y: 200}, BBox: Rect{X: 100.2, Y: 200, W: 5, H: 12}},
		{Rune: 'i', FontSize: 12, Origin: Point{X: 110, Y: 200}, BBox: Rect{X: 110, Y: 200, W: 5, H: 12}},
	}
	filtered := dropOverlappingSpaces(artifact)
	if len(filtered) != 2 {
		t.Errorf("zero-displacement space survived: len=%d, want 2", len(filtered))
	}
	for _, c := range filtered {
		if c.Rune == ' ' {
			t.Error("zero-displacement space was kept")
		}
	}
}

// Test_WordSpaceFromTJGap — when a PDF encodes word spaces as
// TJ cursor advances (no space glyph), buildBlock must infer a
// space from the origin-to-origin gap. The SoFi fintech PDF's
// demographics-disclaimer block at the bottom of page 9 is this
// pattern: "If you" emits as I,f,y,o,u with ~2pt gap between f's
// advance-end and y's origin — the gap IS the word space.
func Test_WordSpaceFromTJGap(t *testing.T) {
	// Two words with a 2pt origin-to-advance-end gap, fontSize 8.5.
	// Char metrics mirror the SoFi PDF.
	mk := func(r rune, x, w float64) Character {
		return Character{
			Rune:     r,
			FontSize: 8.5,
			Origin:   Point{X: x, Y: 23.25},
			BBox:     Rect{X: x, Y: 23.25, W: w, H: 8.5},
			Advance:  w,
		}
	}
	chars := []Character{
		mk('I', 73.500, 2.876),
		mk('f', 76.376, 3.510),
		mk('y', 81.953, 6.162),  // ← 2.07pt gap from f's advance-end
		mk('o', 88.115, 6.211),
		mk('u', 94.326, 6.571),
		mk('s', 102.965, 5.440), // ← 2.07pt gap from u's advance-end
		mk('e', 108.405, 6.006),
	}
	blocks := Analyze(chars, nil)
	if len(blocks) != 1 {
		t.Fatalf("got %d blocks, want 1", len(blocks))
	}
	want := "If you se"
	if blocks[0].Text != want {
		t.Errorf("Text = %q, want %q (TJ-gap word spaces must be inferred)", blocks[0].Text, want)
	}
}

// Test_SubBaselineSort_ScopedToColumn — when a "row" (chars
// within rowHeight tol of each other in Y) spans multiple
// columns, sub-baseline reordering must NOT cross the column
// break. Otherwise SoFi's "Customer Support:" (Y=751.50, X=43)
// gets shuffled behind "Mon-Thu 5:00 AM - 7:00 PM PT" (Y=753.75,
// X=312) because 753.75 > 751.50, producing "PTCustomer Support:".
func Test_SubBaselineSort_ScopedToColumn(t *testing.T) {
	mk := func(r rune, x, y, w, fs float64) Character {
		return Character{
			Rune:     r,
			FontSize: fs,
			Origin:   Point{X: x, Y: y},
			BBox:     Rect{X: x, Y: y, W: w, H: fs},
			Advance:  w,
		}
	}
	// Left column: "C" "S" (a stand-in for Customer Support) at fs=11.25, Y=751.50.
	// Right column: "P" "T" (stand-in for the schedule) at fs=9, Y=753.75.
	// Same rowHeight bucket; 269pt X gap between them.
	chars := []Character{
		mk('C', 43.50, 751.50, 8.49, 11.25),
		mk('S', 52.00, 751.50, 7.00, 11.25),
		mk('P', 431.45, 753.75, 5.85, 9),
		mk('T', 437.30, 753.75, 4.99, 9),
	}
	blocks := Analyze(chars, nil)
	// Depending on downstream paragraph-splitting, the two
	// columns may come out as one block with both tokens or as
	// two separate blocks in reading order. Either is fine; what
	// matters is that the left-column "C" is never *after* the
	// right-column "P" in the flattened output.
	var combined string
	for _, b := range blocks {
		combined += b.Text
	}
	cIdx := -1
	pIdx := -1
	for i, r := range combined {
		if r == 'C' && cIdx < 0 {
			cIdx = i
		}
		if r == 'P' && pIdx < 0 {
			pIdx = i
		}
	}
	if cIdx < 0 || pIdx < 0 {
		t.Fatalf("missing C or P in output: %q", combined)
	}
	if cIdx > pIdx {
		t.Errorf("column order broken: %q (right-column 'P' appeared before left-column 'C')", combined)
	}
}

// Test_Analyze_HyphenJoin_DictHit — two lines where line 1 ends
// with `char-` and line 2 starts with `acter`. `character` is in
// the dictionary, so the analyzer elides the hyphen and the
// newline, producing `character` as a single token.
// R133.
func Test_Analyze_HyphenJoin_DictHit(t *testing.T) {
	chars := twoLineHyphen("char-", "acter", 12)
	blocks := Analyze(chars, nil)
	if len(blocks) != 1 {
		t.Fatalf("got %d blocks, want 1", len(blocks))
	}
	txt := blocks[0].Text
	if strings.Contains(txt, "-") || strings.Contains(txt, "\n") {
		t.Errorf("hyphen not elided: %q", txt)
	}
	if !strings.Contains(txt, "character") {
		t.Errorf("joined token missing: %q", txt)
	}
	if len(blocks[0].Chars) != len(txt) {
		t.Errorf("byte-alignment broken: %d chars vs %d bytes", len(blocks[0].Chars), len(txt))
	}
}

// Test_Analyze_HyphenJoin_DictMiss — `off-` + `thebar` is not in
// the dictionary, so both the hyphen and the newline survive.
// R133.
func Test_Analyze_HyphenJoin_DictMiss(t *testing.T) {
	chars := twoLineHyphen("off-", "thebar", 12)
	blocks := Analyze(chars, nil)
	if len(blocks) != 1 {
		t.Fatalf("got %d blocks, want 1", len(blocks))
	}
	txt := blocks[0].Text
	if !strings.Contains(txt, "-\n") {
		t.Errorf("hyphen-newline should survive dict miss: %q", txt)
	}
}

// Test_Analyze_HyphenJoin_SoftHyphen — a U+00AD soft hyphen joins
// unconditionally, no dictionary check needed.
// R132.
func Test_Analyze_HyphenJoin_SoftHyphen(t *testing.T) {
	chars := twoLineHyphen("gobble\u00AD", "dygook", 12)
	blocks := Analyze(chars, nil)
	if len(blocks) != 1 {
		t.Fatalf("got %d blocks, want 1", len(blocks))
	}
	txt := blocks[0].Text
	if strings.ContainsRune(txt, '\u00AD') || strings.Contains(txt, "\n") {
		t.Errorf("SHY should have been elided unconditionally: %q", txt)
	}
	if !strings.Contains(txt, "gobbledygook") {
		t.Errorf("SHY join did not splice: %q", txt)
	}
}

// twoLineHyphen synthesizes two stacked lines at the given font
// size. First line ends with the final rune of `first`; second line
// starts with `second`. Origins are wide enough apart to stay in
// distinct rows but close enough to land in the same paragraph.
func twoLineHyphen(first, second string, fs float64) []Character {
	var out []Character
	x := 0.0
	for _, r := range first {
		out = append(out, Character{
			Rune:     r,
			BBox:     Rect{X: x, Y: 720, W: 7, H: fs},
			FontSize: fs,
			Origin:   Point{X: x, Y: 720},
			Advance:  7,
		})
		x += 7
	}
	x = 0
	for _, r := range second {
		out = append(out, Character{
			Rune:     r,
			BBox:     Rect{X: x, Y: 720 - fs, W: 7, H: fs},
			FontSize: fs,
			Origin:   Point{X: x, Y: 720 - fs},
			Advance:  7,
		})
		x += 7
	}
	return out
}

func hello12pt() []Character {
	chars := make([]Character, 5)
	for i, r := range "Hello" {
		chars[i] = Character{
			Rune:     r,
			BBox:     Rect{X: float64(i * 7), Y: 720, W: 7, H: 12},
			FontSize: 12,
			Origin:   Point{X: float64(i * 7), Y: 720},
			Advance:  7,
		}
	}
	return chars
}
