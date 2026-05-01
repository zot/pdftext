# Public API

Package: `pdftext`.

The public surface is the contract. Design and implementation
exist to satisfy it. Changes here must flow back to this spec
before the design changes.

## Types

```go
package pdftext

type Doc struct { /* parsed document */ }
type Page struct { /* one page */ }

type Block struct {
    Kind       BlockKind
    Text       string
    // Chars is byte-aligned with Text: len(Chars) == len(Text).
    // Chars[i] is the Char backing the byte at Text[i]. Empty slots
    // (inferred whitespace, UTF-8 continuation bytes) have
    // Rune == NoRune.
    Chars      []Char
    // Caption is the lead-in heading or paragraph that introduced
    // this block. Populated only for List and Table kinds. A search
    // indexer must concatenate Caption + Text so the lead-in's
    // words land in the same hit as the body; a match inside
    // Caption still points at the same on-page region via
    // CaptionChars.
    Caption      string
    // CaptionChars is byte-aligned with Caption, same rules as
    // Chars: len(CaptionChars) == len(Caption), Rune == NoRune for
    // continuation bytes, the Char's BBox locates the matched
    // span on the page for PDF preview.
    CaptionChars []Char
    BBox       Rect
    Hull       []Point // non-rectangular hull; nil when BBox is exact
    FontSize   float64 // dominant (mode) size across the block's chars, weighted by char count
    Confidence float64 // 1.0 = clean; < 1.0 = partial/salvage
}

// NoRune marks an empty Char slot in Block.Chars.
// Out-of-range for Unicode so it never collides with a real codepoint.
const NoRune rune = -1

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

type Char struct {
    Rune        rune    // NoRune for empty slots (inferred whitespace, UTF-8 continuation)
    BBox        Rect
    FontSize    float64
    Orientation float64 // radians; 0 = horizontal LTR
    Origin      Point
    Advance     float64
}

type Path struct {
    Segments []Segment
    Stroked  bool
    Filled   bool
}

type Segment struct {
    Kind   SegmentKind // Move, Line, Cubic, Close
    Points []Point
}

type SegmentKind int
const (
    SegMove SegmentKind = iota
    SegLine
    SegCubic
    SegClose
)

type Rect  struct { X, Y, W, H float64 }
type Point struct { X, Y float64 }
```

## Functions

```go
// Open parses a PDF from the reader. Size is the total byte length.
func Open(r io.ReaderAt, size int64, opts ...Option) (*Doc, error)

// Close releases resources held by the document.
func (d *Doc) Close() error

// Pages iterates every page in reading order, 1-indexed internally.
func (d *Doc) Pages() iter.Seq[*Page]

// Number returns the 1-indexed page number.
func (p *Page) Number() int

// CropBox returns the page's visible area in PDF user-space points
// (origin bottom-left). Falls back to MediaBox when no CropBox is
// defined. Callers compute page size as (X+W, Y+H).
func (p *Page) CropBox() Rect

// Blocks returns the analyzed layout blocks on this page, in
// reading order: top-to-bottom (major), left-to-right (minor).
// Side-by-side blocks whose top edges differ by less than the
// shortest block's height still sort by X, so multi-column
// layouts read column-by-column within each visual row.
func (p *Page) Blocks() []Block

// Chars returns raw character placements (bypass the analyzer).
func (p *Page) Chars() []Char

// Paths returns drawn paths (for custom rule detection).
func (p *Page) Paths() []Path
```

## Options

```go
type Option func(*options)

// WithoutAnalyzer skips layout analysis.
// Blocks() returns nil; Chars() and Paths() still populate.
func WithoutAnalyzer() Option

// WithAnalyzerDiagnostics routes per-page clump and table-group
// summaries from the layout analyzer to w. Off by default.
// Intended for downstream callers (e.g. ark) to investigate
// table-detection misclassifications without rebuilding the
// library.
func WithAnalyzerDiagnostics(w io.Writer) Option
```

## Unicode Normalization

`Block.Text` and `Block.Caption` are emitted in Unicode NFKC
normalized form. Compatibility characters that PDFs commonly
carry — typographic ligatures `ﬁ ﬂ ﬃ ﬄ ﬀ`, fullwidth Latin
`ＡＢＣ`, digit superscripts, ensembled punctuation — decompose
to their base-form runes so search indexers can match
`ﬁnancial` against `financial` without an extra pass.

`Chars` and `CaptionChars` stay byte-aligned with their strings
after expansion. When one source glyph decomposes into multiple
runes (ligature `ﬁ` → `f` then `i`), every expanded rune is
written as a separate UTF-8 rune in the text and every byte of
those runes carries the **same** BBox back to the originating
glyph. The first byte of each expanded rune carries the
expanded rune in its `Rune` field; UTF-8 continuation bytes
carry `NoRune`. A byte-range in Text resolves to one or more
adjacent Chars, all of which point at the same on-page region
— exactly what a text indexer needs for highlighting.

Per-glyph `Char` events returned by `Page.Chars()` are **not**
normalized; they keep the PDF's as-reported rune so callers that
care about the exact source string can see the ligature or
fullwidth form intact.

## Error Signalling

`Open` returns non-nil error for unrecoverable failures:
unreadable source, encrypted PDF, structural parse failure beyond
Tier-2 salvage.

Partial parse errors do not fail `Open`. Affected pages emit
`Salvage` blocks with `Confidence < 1.0`.
