// CRC: crc-Testing.md
package pdftext_test

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/zot/pdftext"
	"github.com/zot/pdftext/internal/analyze"
)

// Test_OpenAndReadCoverLetter — end-to-end via Page.Chars on the
// salvage fixture. Exercises Parser lenient recovery, PageTree,
// ContentStream, FontDecoder (Helvetica / WinAnsi), and Clipper.
func Test_OpenAndReadCoverLetter(t *testing.T) {
	path := "testdata/salvage/cover-letter-lambda-mechanics.pdf"
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	doc, err := pdftext.Open(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer doc.Close()

	var text strings.Builder
	pageCount := 0
	for page := range doc.Pages() {
		pageCount++
		if page.Number() != pageCount {
			t.Errorf("page.Number() = %d, want %d", page.Number(), pageCount)
		}
		for _, c := range page.Chars() {
			text.WriteRune(c.Rune)
		}
	}
	if pageCount != 1 {
		t.Errorf("page count = %d, want 1", pageCount)
	}
	const want = "Cover Letter - Meridian Labs"
	if !strings.Contains(text.String(), want) {
		t.Errorf("extracted text missing anchor phrase\n  got: %q\n  want substring: %q", text.String(), want)
	}
}

// Test_CharsHaveGeometry — verifies chars have plausible origins
// and advances so downstream layout analysis has something to work
// with.
func Test_CharsHaveGeometry(t *testing.T) {
	path := "testdata/salvage/cover-letter-lambda-mechanics.pdf"
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("fixture missing: %v", err)
	}
	doc, err := pdftext.Open(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer doc.Close()

	for page := range doc.Pages() {
		chars := page.Chars()
		if len(chars) == 0 {
			t.Fatal("no chars emitted")
		}
		first := chars[0]
		if first.BBox.X < 70 || first.BBox.X > 74 {
			t.Errorf("first char origin.X = %v, want near 72", first.BBox.X)
		}
		if first.BBox.Y < 718 || first.BBox.Y > 722 {
			t.Errorf("first char origin.Y = %v, want near 720", first.BBox.Y)
		}
		if first.FontSize != 12 {
			t.Errorf("first char fontSize = %v, want 12", first.FontSize)
		}
		// Characters should march rightward: each Origin.X should exceed
		// the previous one for same-line content.
		for i := 1; i < len(chars); i++ {
			if chars[i].Origin.X < chars[i-1].Origin.X {
				t.Errorf("char %d went left: origin.X %v -> %v",
					i, chars[i-1].Origin.X, chars[i].Origin.X)
				break
			}
		}
	}
}

// Test_CJK_AcademicPaper — simplified-Chinese extraction.
// Covers R49 (Type 0 / CID decoding) and R50 (Adobe-GB1 via ToUnicode).
func Test_CJK_AcademicPaper(t *testing.T) {
	path := "testdata/cjk/基督教中国化进程中的圣经新译与去殖民化主义.pdf"
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("fixture missing: %v", err)
	}
	doc, err := pdftext.Open(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer doc.Close()

	var text strings.Builder
	pageCount := 0
	for page := range doc.Pages() {
		pageCount++
		for _, c := range page.Chars() {
			text.WriteRune(c.Rune)
		}
	}
	if pageCount != 26 {
		t.Errorf("page count = %d, want 26", pageCount)
	}
	// Anchor phrases that must appear per R105.
	anchors := []string{
		"基督教中国化进程中的圣经新译与去殖民化主义", // title
		"Journal for Research of Christianity in China",
		"冯成伟", // author
	}
	for _, a := range anchors {
		if !strings.Contains(text.String(), a) {
			t.Errorf("extracted text missing anchor phrase %q", a)
		}
	}
}

// Test_CJK_Brochure — traditional-Chinese extraction from a PDF 1.6
// file (xref streams + Adobe Illustrator layered output).
// Covers R51 (Adobe-CNS1 via ToUnicode).
func Test_CJK_Brochure(t *testing.T) {
	path := "testdata/cjk/20260116 國際志工申請細節 10G_直立.pdf"
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("fixture missing: %v", err)
	}
	doc, err := pdftext.Open(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer doc.Close()

	var text strings.Builder
	for page := range doc.Pages() {
		for _, c := range page.Chars() {
			text.WriteRune(c.Rune)
		}
	}
	anchors := []string{
		"加入以色列志工計畫",                   // Chinese title
		"Volunteer in Israel Service", // English title
		"何為VOIS",                      // section header
		"十個外邦人",                       // organisation name
	}
	for _, a := range anchors {
		if !strings.Contains(text.String(), a) {
			t.Errorf("brochure: missing anchor phrase %q", a)
		}
	}

	// Page 2 has three bullet (・) lists and one numbered list.
	// Each should be emitted as a List block distinct from the
	// surrounding paragraphs.
	doc2, err := pdftext.Open(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("Open (second pass): %v", err)
	}
	defer doc2.Close()
	var lists []string
	for page := range doc2.Pages() {
		for _, b := range page.Blocks() {
			if b.Kind == pdftext.List {
				lists = append(lists, b.Text)
			}
		}
	}
	if len(lists) < 4 {
		t.Errorf("brochure: got %d List blocks, want ≥4", len(lists))
	}
	listAnchors := []string{
		"年滿18歲",      // bullet list: who qualifies
		"每週35小時",     // bullet list: volunteer tasks
		"6至12個月志工簽證", // bullet list: benefits
		"寄送電子郵件",     // numbered list item 1
	}
	joined := strings.Join(lists, "\n")
	for _, a := range listAnchors {
		if !strings.Contains(joined, a) {
			t.Errorf("brochure: no List block contains %q", a)
		}
	}
	// "誰適合成為志工？" is a sub-heading before a bullet list —
	// it must stay as Paragraph, not a list item.
	for _, list := range lists {
		if strings.Contains(list, "誰適合成為志工") {
			t.Errorf("brochure: sub-heading leaked into List block: %q", list)
		}
	}
}

// Test_Blocks_CoverLetter — Page.Blocks produces a single Paragraph
// block containing the fixture's text, with byte-aligned Chars.
func Test_Blocks_CoverLetter(t *testing.T) {
	raw, err := os.ReadFile("testdata/salvage/cover-letter-lambda-mechanics.pdf")
	if err != nil {
		t.Skipf("fixture missing: %v", err)
	}
	doc, err := pdftext.Open(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer doc.Close()

	for page := range doc.Pages() {
		blocks := page.Blocks()
		if len(blocks) != 1 {
			t.Fatalf("got %d blocks, want 1", len(blocks))
		}
		b := blocks[0]
		if b.Kind != pdftext.Paragraph {
			t.Errorf("Kind = %v, want Paragraph", b.Kind)
		}
		if !strings.Contains(b.Text, "Cover Letter - Meridian Labs") {
			t.Errorf("block text = %q, missing anchor", b.Text)
		}
		if len(b.Chars) != len(b.Text) {
			t.Errorf("byte-alignment broken: len(Chars)=%d len(Text)=%d",
				len(b.Chars), len(b.Text))
		}
	}
}

// Test_TablesFootnotes_Snippet — exercises a Google-Docs-exported
// PDF with headings, bullet lists, tables, footnotes, and an image.
// Confirms text extraction survives; structure recognition (tables
// as Table blocks, lists, footnote separation) is a deferred gap.
func Test_TablesFootnotes_Snippet(t *testing.T) {
	raw, err := os.ReadFile("testdata/tables-footnotes/hollow-snippet.pdf")
	if err != nil {
		t.Skipf("fixture missing: %v", err)
	}
	doc, err := pdftext.Open(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer doc.Close()

	var text strings.Builder
	pageCount := 0
	for page := range doc.Pages() {
		pageCount++
		for _, c := range page.Chars() {
			text.WriteRune(c.Rune)
		}
	}
	if pageCount != 5 {
		t.Errorf("page count = %d, want 5", pageCount)
	}
	anchors := []string{
		"Example of Play",              // heading
		"Life in the Old West in 1885", // subheading
		"Miniscule",                    // table row header
		"Size Category",                // table column header
		"Lovecraftian magic",           // footnote content
	}
	for _, a := range anchors {
		if !strings.Contains(text.String(), a) {
			t.Errorf("hollow-snippet: missing anchor phrase %q", a)
		}
	}

	// The Size Category table must be recognised as a Table block;
	// bullet-list runs must be List blocks (not Table).
	foundTable := false
	foundList := false
	for page := range doc.Pages() {
		for _, b := range page.Blocks() {
			if b.Kind == pdftext.Table && strings.Contains(b.Text, "Miniscule") && strings.Contains(b.Text, "Mammoth") {
				foundTable = true
			}
			if b.Kind == pdftext.List && strings.Contains(b.Text, "Rank:") {
				foundList = true
			}
		}
	}
	if !foundTable {
		t.Error("Size Category table was not detected as a Table block")
	}
	if !foundList {
		t.Error("bullet list on page 2 was not detected as a List block")
	}

	// The Expertise-at-different-Skill-Levels table on page 5 sits
	// to the right of a body paragraph. Must be recognised as a
	// Table via the cross-clump recognizer.
	foundExpertise := false
	for page := range doc.Pages() {
		if page.Number() != 5 {
			continue
		}
		for _, b := range page.Blocks() {
			if b.Kind == pdftext.Table && strings.Contains(b.Text, "Apprentice") && strings.Contains(b.Text, "Grandmaster") {
				foundExpertise = true
			}
		}
	}
	if !foundExpertise {
		t.Error("Expertise (Skill Level / Expertise) table on page 5 was not detected as a Table block")
	}
}

// Test_TablesFootnotes_SpanningTables verifies the ruled-table
// recognizer against a multi-page Google-Docs weapons-table
// corpus. All six weapon / armor tables must be detected as
// distinct Table blocks with the expected headings, and the
// surrounding bullet lists (Influences / Movement / Options)
// must come through as List blocks.
func Test_TablesFootnotes_SpanningTables(t *testing.T) {
	path := "testdata/tables-footnotes/hollow-snippet-spanning-tables.pdf"
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("fixture missing: %v", err)
	}
	doc, err := pdftext.Open(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer doc.Close()

	type table struct {
		page        int
		mustHave    []string // substrings every table must contain
		mustNotHave []string // content from a different table — catches cross-table merges
	}
	// Each expected table identified by unique weapon/armor names.
	// mustNotHave entries catch accidental merging with an adjacent
	// same-column table (e.g. Clinch Fighting leaking into Melee,
	// Ranged Weapons leaking into Polearms).
	want := []table{
		{page: 1, mustHave: []string{"Weapon", "Min Str", "Damage", "Notes", "Ax", "Knife/ Claw", "Blackjack"},
			mustNotHave: []string{"Baton", "Garrote"}}, // Clinch Fighting content
		{page: 2, mustHave: []string{"Lasso (choke)", "Whip Chain", "Spiked Shield"},
			mustNotHave: []string{"Baton", "Garrote"}},
		{page: 2, mustHave: []string{"Baton", "Garrote", "Peg / Brass"},
			mustNotHave: []string{"Lasso", "Mace"}},
		{page: 3, mustHave: []string{"Length", "Quarterstaff", "Halberd"},
			mustNotHave: []string{"Mid-range", "Derringer"}}, // Ranged Weapons content
		{page: 3, mustHave: []string{"Mid-range", "Derringer", "Shotgun", "Molotov"},
			mustNotHave: []string{"Length", "Quarterstaff"}},
		{page: 3, mustHave: []string{"Armor", "Rating", "Influence", "Canvas Coat", "Leather Coat"},
			mustNotHave: []string{"Buckler", "Large Shield"}}, // Shields are on page 4
		{page: 4, mustHave: []string{"Buckler", "Shield", "Large Shield"},
			mustNotHave: []string{"Canvas Coat", "Leather Coat"}}, // Armor (page 3) content
	}

	// Gather Table blocks by page.
	tablesByPage := map[int][]pdftext.Block{}
	for page := range doc.Pages() {
		n := page.Number()
		for _, b := range page.Blocks() {
			if b.Kind == pdftext.Table {
				tablesByPage[n] = append(tablesByPage[n], b)
			}
		}
	}

	totalTables := 0
	for _, ts := range tablesByPage {
		totalTables += len(ts)
	}
	if totalTables != len(want) {
		t.Errorf("total Table blocks = %d, want %d", totalTables, len(want))
	}

	// For each expected table, find a Table block on its page that
	// contains all the mustHave substrings and none of the mustNotHave.
	for i, exp := range want {
		matched := false
		for _, b := range tablesByPage[exp.page] {
			ok := true
			for _, s := range exp.mustHave {
				if !strings.Contains(b.Text, s) {
					ok = false
					break
				}
			}
			for _, s := range exp.mustNotHave {
				if strings.Contains(b.Text, s) {
					ok = false
					break
				}
			}
			if ok {
				matched = true
				break
			}
		}
		if !matched {
			t.Errorf("table %d (page %d) not found with mustHave=%v / mustNotHave=%v",
				i+1, exp.page, exp.mustHave, exp.mustNotHave)
		}
	}

	// Page 1 lists — Influences, Movement, Options should each
	// produce a List block with their canonical first item.
	listAnchors := []string{
		"Engaged +0",   // Influences list
		"Move:",        // Movement list
		"Push / Pull:", // Options list
	}
	var page1Lists []pdftext.Block
	for page := range doc.Pages() {
		if page.Number() != 1 {
			continue
		}
		for _, b := range page.Blocks() {
			if b.Kind == pdftext.List {
				page1Lists = append(page1Lists, b)
			}
		}
	}
	var joinedText string
	for _, b := range page1Lists {
		joinedText += b.Text + "\n"
	}
	for _, a := range listAnchors {
		if !strings.Contains(joinedText, a) {
			t.Errorf("page 1 List blocks missing anchor %q", a)
		}
	}

	// Caption merging: each list's introductory heading/paragraph
	// must ride along in Caption so search returns the lead-in
	// words together with the list body. A missing Caption means
	// the lead-in was left as a separate Paragraph and would
	// search-match independently of its list.
	captionTests := []struct {
		bodyAnchor    string // identifies the list
		captionAnchor string // substring that must appear in its Caption
	}{
		{"Engaged +0", "Influences"},
		{"Move:", "Movement"},
		{"Push / Pull:", "You can do all the normal"},
	}
	for _, ct := range captionTests {
		found := false
		for _, b := range page1Lists {
			if !strings.Contains(b.Text, ct.bodyAnchor) {
				continue
			}
			found = true
			if !strings.Contains(b.Caption, ct.captionAnchor) {
				t.Errorf("list containing %q has Caption=%q, want it to contain %q",
					ct.bodyAnchor, b.Caption, ct.captionAnchor)
			}
			if b.BBox.W <= 0 || b.BBox.H <= 0 {
				t.Errorf("list containing %q has degenerate BBox=%+v", ct.bodyAnchor, b.BBox)
			}
		}
		if !found {
			t.Errorf("no List block contains body anchor %q", ct.bodyAnchor)
		}
	}

	// Melee table caption must carry the "Melee and Throwable
	// Weapons" heading because that heading sits alone above the
	// table on page 1. The sibling "Weapons Tables" heading must
	// NOT be merged — it labels many tables across pages.
	var meleeTable *pdftext.Block
	var weaponsTablesHeading *pdftext.Block
	for page := range doc.Pages() {
		if page.Number() != 1 {
			continue
		}
		for i := range page.Blocks() {
			b := page.Blocks()[i]
			if b.Kind == pdftext.Table && strings.Contains(b.Text, "Ax") && strings.Contains(b.Text, "Knife") {
				bb := b
				meleeTable = &bb
			}
			if b.Kind == pdftext.Heading && strings.Contains(b.Text, "Weapons Tables") {
				bb := b
				weaponsTablesHeading = &bb
			}
		}
	}
	if meleeTable == nil {
		t.Fatal("Melee table not found on page 1")
	}
	if !strings.Contains(meleeTable.Caption, "Melee and Throwable Weapons") {
		t.Errorf("Melee table Caption=%q, want it to contain 'Melee and Throwable Weapons'", meleeTable.Caption)
	}
	// CaptionChars must be byte-aligned with Caption so a search
	// hit inside the caption resolves to an on-page bbox.
	if len(meleeTable.CaptionChars) != len(meleeTable.Caption) {
		t.Errorf("Melee table: len(CaptionChars)=%d, len(Caption)=%d — alignment broken",
			len(meleeTable.CaptionChars), len(meleeTable.Caption))
	}
	if weaponsTablesHeading == nil {
		t.Error("'Weapons Tables' heading should remain standalone (not merged into a table), but no heading found")
	}
}

// Test_FalseTables_POST2DRAFT verifies that POST-2-DRAFT.pdf — a
// blog-post PDF with inline italic runs and no actual tables — does
// not produce any Table blocks. Inline font switches (italic
// "I, Robot" / "Foundation", monospace tool names) create X-gaps
// in the content stream that the borderless-table detector used
// to mistake for column boundaries.
func Test_FalseTables_POST2DRAFT(t *testing.T) {
	path := "testdata/false-tables/POST-2-DRAFT.pdf"
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("fixture missing: %v", err)
	}
	doc, err := pdftext.Open(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer doc.Close()

	var tableSamples []string
	for page := range doc.Pages() {
		for _, b := range page.Blocks() {
			if b.Kind == pdftext.Table {
				snippet := b.Text
				if len(snippet) > 80 {
					snippet = snippet[:80] + "…"
				}
				tableSamples = append(tableSamples,
					"page "+itoa(page.Number())+": "+snippet)
			}
		}
	}
	if len(tableSamples) != 0 {
		t.Errorf("POST-2-DRAFT.pdf has no tables, but %d Table blocks were detected:",
			len(tableSamples))
		for _, s := range tableSamples {
			t.Errorf("  %s", s)
		}
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// Test_FalseTables_ClumpDump is a diagnostic helper, not a pass/fail
// test. When -v is set, it prints the clumps the analyzer sees for
// page 1 of POST-2-DRAFT.pdf so we can understand why false-positive
// Table blocks appear. Gated behind -short=false so normal runs skip it.
func Test_FalseTables_ClumpDump(t *testing.T) {
	if testing.Short() {
		t.Skip("diagnostic dump skipped under -short")
	}
	raw, err := os.ReadFile("testdata/false-tables/POST-2-DRAFT.pdf")
	if err != nil {
		t.Skipf("fixture missing: %v", err)
	}
	doc, err := pdftext.Open(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer doc.Close()
	for page := range doc.Pages() {
		n := page.Number()
		if n != 1 && n != 5 && n != 7 {
			continue
		}
		chars := page.Chars()
		achars := make([]analyze.Character, len(chars))
		for i, c := range chars {
			achars[i] = analyze.Character{
				Rune:        c.Rune,
				BBox:        analyze.Rect{X: c.BBox.X, Y: c.BBox.Y, W: c.BBox.W, H: c.BBox.H},
				FontSize:    c.FontSize,
				Orientation: c.Orientation,
				Origin:      analyze.Point{X: c.Origin.X, Y: c.Origin.Y},
				Advance:     c.Advance,
			}
		}
		t.Logf("page %d clumps:\n%s", n, analyze.ClumpSummary(achars, nil))
		t.Logf("page %d groups:\n%s", n, analyze.DetectTableGroupsSummary(achars))
	}
}

// Test_OpenEncrypted — verifies encrypted PDFs are refused per R9.
func Test_OpenEncrypted(t *testing.T) {
	src := []byte(`%PDF-1.4
1 0 obj << /Type /Catalog >> endobj
xref
0 2
0000000000 65535 f
0000000009 00000 n
trailer << /Size 2 /Root 1 0 R /Encrypt 3 0 R >>
startxref
85
%%EOF`)
	_, err := pdftext.Open(bytes.NewReader(src), int64(len(src)))
	if err != pdftext.ErrEncrypted {
		t.Fatalf("expected ErrEncrypted, got %v", err)
	}
}
