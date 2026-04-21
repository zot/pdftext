// CRC: crc-Types.md
package pdftext

// NoRune marks an empty slot in Block.Chars. It sits outside the
// valid Unicode range so it never collides with a real codepoint.
const NoRune rune = -1

// BlockKind classifies a layout block.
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

// SegmentKind classifies a path segment.
type SegmentKind int

const (
	SegMove SegmentKind = iota
	SegLine
	SegCubic
	SegClose
)

// Rect is an axis-aligned rectangle in PDF points (origin bottom-left).
type Rect struct {
	X, Y, W, H float64
}

// Point is a 2D point in PDF points.
type Point struct {
	X, Y float64
}

// Char is a single character's placement on a page.
type Char struct {
	Rune        rune    // NoRune for empty slots (inferred whitespace, UTF-8 continuation)
	BBox        Rect
	FontSize    float64
	Orientation float64 // radians; 0 = horizontal LTR
	Origin      Point
	Advance     float64

	// PartiallyClipped is true when the char's bbox crosses the clip boundary
	// but is not fully outside it. Fully-clipped chars are never emitted.
	PartiallyClipped bool
}

// Segment is one portion of a drawn path.
type Segment struct {
	Kind   SegmentKind
	Points []Point
}

// Path is a drawn path from the content stream, used by layout analysis
// to detect table rules and other structural cues.
type Path struct {
	Segments []Segment
	Stroked  bool
	Filled   bool
}

// Block is an analyzed layout block.
//
// Chars is byte-aligned with Text: len(Chars) == len(Text). Chars[i]
// is the Char backing the byte at Text[i]. Slots for inferred
// whitespace and UTF-8 continuation bytes carry Rune == NoRune.
// Ligatures (one glyph mapping to multiple runes via ToUnicode)
// share a bbox across the expanded byte slots.
type Block struct {
	Kind BlockKind
	Text string
	// Caption is a lead-in heading or paragraph that introduces
	// this block — only populated for List and Table. When set,
	// downstream search indexers should concatenate Caption + Text
	// so the lead-in's words land in the same hit as the body.
	Caption string
	Chars   []Char
	// CaptionChars is byte-aligned with Caption, same rules as
	// Chars: a char's BBox locates a hit inside the Caption on the
	// page for preview slicing. nil when Caption is empty.
	CaptionChars []Char
	BBox         Rect
	Hull         []Point // non-rectangular hull; nil when BBox is exact
	FontSize     float64 // dominant (mode) size, weighted by char count
	Confidence   float64 // 1.0 = clean; < 1.0 = partial/salvage
}
