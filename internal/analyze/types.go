// CRC: crc-Analyzer.md
package analyze

// NoRune mirrors pdftext.NoRune so internal code can avoid importing
// the root package (which would cycle).
const NoRune rune = -1

// Character is the analyze package's view of one PDF glyph.
// Layout mirrors pdftext.Char's non-flag fields so conversions are
// field-by-field at the public boundary.
type Character struct {
	Rune        rune
	BBox        Rect
	FontSize    float64
	Orientation float64
	Origin      Point
	Advance     float64
}

// Rect is an axis-aligned rectangle in PDF points (bottom-left origin).
type Rect struct{ X, Y, W, H float64 }

// Point is a 2D point.
type Point struct{ X, Y float64 }

// SegmentKind mirrors pdftext.SegmentKind.
type SegmentKind int

const (
	SegMove SegmentKind = iota
	SegLine
	SegCubic
	SegClose
)

// Segment is one portion of a drawn path.
type Segment struct {
	Kind   SegmentKind
	Points []Point
}

// Path is a drawn path in device space.
type Path struct {
	Segments []Segment
	Stroked  bool
	Filled   bool
}

// BlockKind mirrors pdftext.BlockKind.
type BlockKind int

const (
	Paragraph BlockKind = iota
	Heading
	Table
	List
	Image
	Irregular
	Salvage
)

// Block is the analyzer's output for one layout region. Chars is
// byte-aligned with Text: len(Chars) == len(Text); inferred
// whitespace and UTF-8 continuation bytes carry Rune == NoRune.
//
// Caption carries the lead-in heading or paragraph that introduces
// a list or table — e.g. the "Melee and Throwable Weapons*" line
// above the Melee table, or the "You can do all…" paragraph above
// the Push/Pull list. It is set by the analyzer's post-pass when
// such a lead-in is immediately above the block and X-aligned with
// it; the lead-in block is removed so callers don't double-count.
type Block struct {
	Kind         BlockKind
	Text         string
	Caption      string
	Chars        []Character
	CaptionChars []Character
	BBox         Rect
	FontSize     float64 // char-count-weighted mode
	Confidence   float64 // 1.0 for clean analysis
}
