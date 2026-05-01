# Requirements

## Feature: project-setup
**Source:** specs/overview.md

- **R1:** The library is a Go module targeting Go 1.23 or later.
- **R2:** The library uses no CGO and no external binaries.
- **R3:** The library is distributed under the MIT license.
- **R4:** Every direct dependency is licensed MIT, BSD, Apache-2.0, or ISC.
- **R5:** `go.sum` is audited at each release to verify the dependency-license policy.
- **R6:** (inferred) Standard-library packages are preferred over third-party equivalents when they cover the need (`compress/zlib`, `compress/lzw`, `encoding/ascii85`).

## Feature: scope-negatives
**Source:** specs/overview.md

- **R7:** The library performs no rasterization or glyph rendering.
- **R8:** The library does not write or modify PDF files.
- **R9:** The library refuses password- or certificate-protected PDFs by returning an error from `Open`, without attempting decryption. Rationale: ark's store is plaintext.
- **R10:** The library does not modify form data, submit forms, execute form JavaScript, or calculate form fields.
- **R11:** The library does not parse XFA (XML-based) forms.
- **R12:** The library does not extract text from annotations other than filled form widgets (comments, highlights, sticky notes are skipped).
- **R13:** The library does not validate digital signatures.
- **R14:** The library does not perform OCR on scanned PDFs.
- **R15:** The library does not decode images; images are tracked as bounding boxes only.
- **R16:** The library does not embed or subset fonts.

## Feature: public-api
**Source:** specs/api.md

- **R17:** The public package path is `pdftext`.
- **R18:** The public types exposed are `Doc`, `Page`, `Block`, `Char`, `Path`, `Segment`, `Rect`, and `Point`.
- **R19:** `BlockKind` enumerates `Paragraph`, `Heading`, `Table`, `Image`, `Irregular`, and `Salvage`.
- **R20:** `SegmentKind` enumerates `SegMove`, `SegLine`, `SegCubic`, and `SegClose`.
- **R21:** The constant `NoRune` equals `-1` and marks empty `Char` slots.
- **R22:** `len(Block.Chars) == len(Block.Text)`: `Block.Chars` is byte-aligned with `Block.Text`.
- **R23:** Slots in `Block.Chars` corresponding to inferred whitespace or UTF-8 continuation bytes have `Rune == NoRune`.
- **R24:** `Block.FontSize` is the character-count-weighted mode of the block's character font sizes.
- **R25:** `Block.Confidence` is `1.0` for clean extraction and less than `1.0` for salvage or partial-parse blocks.
- **R26:** `Open(r io.ReaderAt, size int64, opts ...Option) (*Doc, error)` parses a PDF from the reader.
- **R27:** `(*Doc).Close() error` releases resources held by the document.
- **R28:** `(*Doc).Pages() iter.Seq[*Page]` iterates pages in reading order.
- **R29:** `(*Page).Number() int` returns the 1-indexed page number.
- **R138:** `(*Page).CropBox() Rect` returns the page's visible area in PDF user-space points (origin bottom-left), falling back to MediaBox when no CropBox is defined. Callers derive page size as `(X+W, Y+H)`.
- **R30:** `(*Page).Blocks() []Block` returns the analyzed layout blocks on the page.
- **R31:** `(*Page).Chars() []Char` returns raw character placements for callers bypassing the analyzer.
- **R32:** `(*Page).Paths() []Path` returns drawn paths for callers implementing custom rule detection.
- **R33:** `WithoutAnalyzer() Option` causes `Blocks()` to return nil while `Chars()` and `Paths()` remain populated.
- **R134:** `WithAnalyzerDiagnostics(io.Writer) Option` routes per-page clump and table-group summaries from the layout analyzer to the supplied writer; off by default, does not affect returned Block structure.
- **R137:** `(*Page).Blocks()` returns blocks in reading order — major key: top edge (`BBox.Y + BBox.H`) descending (top-to-bottom in PDF's bottom-origin coordinates); minor key: left edge (`BBox.X`) ascending (left-to-right). A tolerance proportional to the smallest block height keeps side-by-side blocks with slightly-different top edges grouped into the same visual row.
- **R34:** `Open` returns a non-nil error for unrecoverable failures (unreadable source, encrypted PDF, structural failure beyond Tier 2).
- **R35:** Partial parse errors do not fail `Open`; affected pages emit `Salvage` blocks with `Confidence < 1.0`.

## Feature: parsing
**Source:** specs/extraction.md

- **R36:** The parser handles object types null, boolean, integer, real, literal string, hex string, name, array, dictionary, stream, and indirect reference.
- **R37:** The parser handles traditional `xref` tables.
- **R38:** The parser handles cross-reference streams (PDF 1.5+).
- **R39:** The parser decodes FlateDecode streams.
- **R40:** The parser decodes ASCIIHexDecode streams.
- **R41:** The parser decodes ASCII85Decode streams.
- **R42:** The parser decodes LZWDecode streams.
- **R43:** The parser decodes RunLengthDecode streams.
- **R44:** The parser preserves but does not decode DCTDecode and CCITTFaxDecode streams.
- **R45:** The parser handles incremental updates (multiple xref sections).
- **R46:** When the xref table is malformed but content streams are legible, the parser reconstructs the object table by scanning raw bytes for `N M obj` markers.

## Feature: fonts
**Source:** specs/extraction.md

- **R47:** The library decodes Type 1 fonts using the standard 14 fonts plus Encoding dictionaries.
- **R48:** The library decodes TrueType fonts using Encoding or ToUnicode mappings.
- **R49:** The library decodes Type 0 / CID fonts using ToUnicode CMap.
- **R50:** The library decodes Adobe-GB1 CID-keyed fonts (simplified Chinese).
- **R51:** The library decodes Adobe-CNS1 CID-keyed fonts (traditional Chinese).
- **R52:** The library decodes Type 3 font widths and skips glyph procedures.
- **R53:** Glyph-to-Unicode resolution order is: ToUnicode CMap → font Encoding → standard encoding for the font family → `.notdef` fallback.

## Feature: content-stream
**Source:** specs/extraction.md

- **R54:** The content-stream interpreter emits a `Char` event per placed glyph carrying Unicode rune, bounding box, font size, orientation, origin, and advance.
- **R55:** The interpreter emits `ClipPush` and `ClipPop` events when the clip region changes via `W`/`W*` plus paint, or via graphics-state stack `q`/`Q`.
- **R56:** The interpreter emits `DrawnPath` events for stroked or filled paths that survive the clip stack.
- **R57:** The interpreter emits `ImageBox` events for image XObject invocations without decoding the image.
- **R58:** The interpreter handles text operators `Tf`, `Tj`, `TJ`, `'`, `"`, `Td`, `TD`, `Tm`, `T*`, `Tc`, `Tw`, `Tz`, `TL`, `Ts`, `Tr`.
- **R59:** The interpreter handles graphics operators `q`, `Q`, `cm`, `W`, `W*`, `m`, `l`, `c`, `v`, `y`, `re`, `h`, `S`, `s`, `f`, `F`, `f*`, `B`, `B*`, `b`, `b*`, `n`.
- **R60:** Form XObjects invoked via `Do` execute recursively with their own CTM and graphics-state stack.

## Feature: forms
**Source:** specs/extraction.md

- **R61:** The library reads the AcroForm dictionary and enumerates fields with `V` entries.
- **R62:** Each filled field is associated with its widget annotation(s) and page-relative bounding box.
- **R63:** When a widget's appearance stream (`/AP /N`) is present, the library runs it through the content-stream interpreter for exact character placement.
- **R64:** When the appearance stream is absent or undecodable, `Char` events are synthesized at the widget bbox using the widget's default appearance font.
- **R65:** Form text flows through as ordinary `Char` events; no form-specific block kind is introduced.

## Feature: clipping
**Source:** specs/extraction.md

- **R66:** Characters whose bounding boxes fall entirely outside the current axis-aligned rectangular clip region are rejected before emission.
- **R67:** Axis-aligned rectangular clipping (Phase 1) is required from MVP.
- **R68:** Polygonal clipping (Phase 2) is deferred until a real document demands it.
- **R69:** Cubic-bezier clipping (Phase 3) is deferred until a real document demands it.
- **R70:** Partially-clipped characters are accepted with a flag indicating partial visibility.

## Feature: salvage
**Source:** specs/extraction.md

- **R71:** Tier 0 (clean parse) emits blocks with `Confidence == 1.0`.
- **R72:** Tier 1: when a single page's content stream fails, that page emits blocks of `Kind == Salvage` with `Confidence < 1.0` while other pages parse normally.
- **R73:** Tier 2: when the xref or page tree is unrecoverable, the library scans raw bytes for `stream...endstream` pairs, decodes known filters, extracts text operators, and emits `Salvage` blocks with no page number.
- **R74:** Tier 3: when no structure is recognizable, the library returns a plain-text scrape of file bytes as one `Salvage` block with the lowest confidence.
- **R75:** Every salvage tier produces the same `Block` shape; geometry and reading order degrade, but text retrievability is preserved.

## Feature: grid-substrate
**Source:** specs/layout.md

- **R76:** Per-page grid row height is `median(fontSize) / 3`.
- **R77:** Per-page grid column width is `median(glyph advance) / 2`.
- **R78:** Characters are bucketed into grid cells by origin position, with a spill rule for characters straddling cell boundaries.
- **R79:** Each orientation cluster has its own grid in its own coordinate frame.
- **R80:** Orientation clumps retain their page-frame positions so recognizers can see cross-orientation spatial relationships.

## Feature: clump-finding
**Source:** specs/layout.md

- **R81:** Horizontally-adjacent occupied cells on the same row merge into a horizontal run if the gap between them is ≤ one column width.
- **R82:** Vertically-adjacent rows merge into a vertical run if their gap is ≤ one row height and their horizontal extents overlap meaningfully.
- **R83:** Diagonal and curvilinear adjacency are deferred until a document demands them.
- **R84:** Filled-form widget text enters the substrate as ordinary `Char` events and clusters into clumps via the standard adjacency rules.

## Feature: recognizers
**Source:** specs/layout.md

- **R85:** The ruled-table recognizer matches clumps containing a ≥ 2×2 grid of horizontal and vertical rule segments inside the clump bbox.
- **R86:** The borderless-table recognizer matches clumps whose rows share ≥ 2 aligned column starts, with tolerance proportional to column width.
- **R135:** The borderless-table detector rejects candidate column pairs whose inter-clump gutter is narrower than ~2 × median glyph advance (a prose word-gap rather than a table-cell gutter).
- **R136:** The borderless-table detector rejects a candidate group when any clump outside the group has chars inside the group's X-range at one of the group's aligned Y-rows (body prose split around inline font changes, not a table).
- **R87:** The rotated-label recognizer matches a rotated clump of one or two lines adjacent to an axis-aligned clump, prepending the rotated text as the first line (or lines) of the adjacent block.
- **R88:** The rotated-label recognizer preserves the adjacent block's kind (Table, Paragraph, etc.); it does not emit a separate Heading block.
- **R89:** Rotated clumps of three or more lines are not labels and fall through to the Irregular recognizer.
- **R90:** The heading recognizer matches blocks whose dominant font size exceeds the page median by ≥ 20%.
- **R91:** The paragraph recognizer is the fallback for rectangular clumps.
- **R92:** The Irregular recognizer preserves geometry for downstream handling; multi-line rotated clumps land here.

## Feature: rotated-label-scope
**Source:** specs/layout.md

- **R93:** A rotated label scopes its entire adjacent clump, regardless of how much of the clump its glyphs visually overlap.
- **R94:** When a table has exactly one rotated label, that label scopes the whole table.
- **R95:** When a table has two or more rotated labels, each label scopes a row group that must be demarcated by row-grouping cues (rule lines or gaps).
- **R96:** When the number of rotated labels does not match the number of row-group cues, the analyzer logs the ambiguity rather than guessing a partition.

## Feature: output-block
**Source:** specs/layout.md

- **R97:** Each emitted `Block` carries `Kind`, `Text`, `BBox`, `Hull` (or nil if rectangular), `FontSize`, `Chars`, and `Confidence`.
- **R98:** `Block.Text` is in reading order with rotated-label prefaces prepended where applicable.

## Feature: test-corpus
**Source:** specs/testing.md

- **R99:** `testdata/cjk/` contains the CJK correctness corpus with at least one simplified-Chinese and one traditional-Chinese document.
- **R100:** `testdata/salvage/` contains the lenient-parse corpus with at least one PDF that strict parsers (seehuhn) reject.
- **R101:** Each corpus PDF has a `<stem>-pdftotext.txt` baseline generated by poppler's `pdftotext` default mode.
- **R102:** Each corpus PDF has a `<stem>-claude.txt` baseline from Claude vision transcription, treated as a frozen snapshot.
- **R103:** Once pdftext runs, each corpus PDF has a `<stem>-pdftext.txt` committed from pdftext's output.

## Feature: ci-gate
**Source:** specs/testing.md

- **R104:** CI requires character recall: every non-whitespace rune in a document's pdftotext baseline appears in pdftext's output in the same relative order.
- **R105:** CI requires anchor-phrase presence: hand-picked phrases per document appear contiguously in the expected block kind.
- **R106:** CI verifies that running headers and footers emit as their own blocks rather than inline with body text.
- **R107:** Unit tests cover each component (parser, font decoder, content-stream interpreter, clipper, grid, clump finder, each recognizer).

## Feature: benchmarks
**Source:** specs/testing.md

- **R108:** Before integration into ark, pdftext's CJK extraction correctness on ark's real corpus matches or exceeds seehuhn's.
- **R109:** Before integration into ark, pdftext's throughput on ark's real corpus matches or exceeds seehuhn's.
- **R110:** Before integration into ark, pdftext's resident memory on large PDFs is no higher than seehuhn's.

## Feature: list-detection
**Source:** specs/layout.md

- **R111:** A Paragraph whose body is a sequence of lines opening with a list marker (bullet glyph, dash, or numeric `N.` / `N)` prefix) promotes to a `List` block.
- **R112:** A Paragraph that opens with non-marker sub-heading lines followed by marker lines splits into a preceding Paragraph plus a List; the sub-heading does not render as a bullet.
- **R113:** Consecutive List / marker-opening Paragraph blocks with matching left-edge X merge into a single List block.
- **R114:** A singleton marker-opening Paragraph merges into the nearest preceding List whose left edge is within a few column-widths, catching bullets whose reading-order scan was interrupted by an intervening block.

## Feature: caption-merge
**Source:** specs/layout.md, specs/api.md

- **R115:** `Block.Caption` is populated on `List` and `Table` blocks with the lead-in heading or paragraph that introduces them; an indexer concatenates Caption + Text for a single search hit.
- **R116:** The Paragraph block immediately above a List or Table, X-aligned within ~20pt and close in Y, is absorbed as the target block's Caption and removed.
- **R117:** A Heading block absorbs into a List or Table only when exactly one list/table sits under it before the next heading of the same or larger font size; intervening content after a claimed target (page numbers, footers) is ignored.
- **R118:** `Block.CaptionChars` is byte-aligned with `Block.Caption` — `len(CaptionChars) == len(Caption)`, same NoRune rules as `Chars` — so a match inside the caption resolves to an on-page bbox.

## Feature: ruled-rectangles
**Source:** specs/layout.md

- **R119:** The ruled-table recognizer extracts cells from any axis-aligned rectangle in the drawn paths — stroked, filled, or clip-only (`n` operator).
- **R120:** Rectangles cluster into a grid when ≥ 2 row bands and ≥ 2 column bands emerge from their top-edges and left-edges, with the set covering ≥ half of (rows × cols).
- **R121:** Same-column chaining is limited to ~one median row-height of Y-gap so two tables stacked with a heading or footnote between them stay separate.
- **R122:** Chars inside a detected grid are assigned to their enclosing cell by point-in-rectangle and removed from the clump-based pipeline so they don't emit twice.

## Feature: text-normalization
**Source:** specs/api.md

- **R123:** `Block.Text` and `Block.Caption` are emitted in Unicode NFKC normalized form so ligatures (`ﬁ`, `ﬂ`, `ﬃ`, `ﬀ`, `ﬄ`), fullwidth Latin, superscript digits, and other compatibility characters decompose to their base-form runes for text indexing.
- **R124:** When a source glyph's rune decomposes into multiple runes, every byte of the expansion in `Chars` or `CaptionChars` carries the originating glyph's BBox so a byte-range in the string resolves to one on-page region.
- **R125:** `Page.Chars()` returns un-normalized per-glyph events — the source rune is kept intact for callers that need the exact input.

## Feature: device-space-geometry
**Source:** specs/extraction.md

- **R126:** `Char.FontSize` and `Char.BBox` are in device space: the text matrix and current transformation matrix are applied before the event is emitted.
- **R127:** Font size is the Euclidean length of the text-space Y basis vector through the combined Tm ∘ CTM transform, times the nominal `Tf` size — correct for rotated, sheared, and scale-via-CTM cases.

## Feature: hyphen-join
**Source:** specs/layout.md

- **R132:** When a line ends with U+00AD SOFT HYPHEN, the analyzer elides the hyphen and the following line break unconditionally and splices the surrounding fragments into one token.
- **R133:** When a line ends with U+002D HYPHEN-MINUS and the concatenation of the trailing letter-run on that line with the leading letter-run of the next line is a known English word (per `internal/dict`), the analyzer elides the hyphen and the line break; otherwise both are preserved. Elision removes the hyphen's bytes from `Block.Text` and its entry from `Block.Chars` — no `NoRune` placeholder remains.

## Feature: cli-verify
**Source:** specs/testing.md

- **R128:** The CLI supports `pdftext -verify <file.pdf>`: it reads a baseline text blob from stdin, extracts the PDF, and prints a comparison of the two token sets instead of the usual extraction output.
- **R129:** `-verify` tokenization extracts runs matching `[\p{L}\p{N}]+` from both sides and lowercases them, so mismatches never come from differing word regexes.
- **R130:** `-verify` preserves per-token occurrence counts and reports them in the "only-in-one-side" lists, but computes the Jaccard similarity on set membership — presence/absence is the signal, frequency alone is noise.
- **R131:** The `-verify` extraction side concatenates `Block.Caption` and `Block.Text` across every block on every page, matching what an ark-style indexer consumes.
