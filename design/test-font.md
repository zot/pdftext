# Test Design: FontDecoder
**Source:** crc-FontDecoder.md

## Test: type1-standard
**Purpose:** Standard 14 Type 1 fonts resolve via WinAnsi.
**Input:** A Helvetica Tj of glyph 0x41.
**Expected:** Rune `'A'`; advance equals Helvetica's width for `'A'`.
**Refs:** R47

## Test: truetype-encoding-differences
**Purpose:** TrueType font with `Encoding`/`Differences` decodes correctly.
**Input:** PDF with a TrueType font and a `Differences` array.
**Expected:** Glyph codes map to the differences-adjusted runes.
**Refs:** R48

## Test: cid-simplified-chinese
**Purpose:** Adobe-GB1 CID font with ToUnicode CMap decodes correctly.
**Input:** `testdata/cjk/基督教中国化进程中的圣经新译与去殖民化主义.pdf`.
**Expected:** Character recall passes against `-pdftotext.txt` baseline.
**Refs:** R49, R50

## Test: cid-traditional-chinese
**Purpose:** Adobe-CNS1 CID font with ToUnicode CMap decodes correctly.
**Input:** `testdata/cjk/20260116 國際志工申請細節 10G_直立.pdf`.
**Expected:** Character recall passes.
**Refs:** R49, R51

## Test: type3-widths
**Purpose:** Type 3 widths are read; glyph procedures skipped.
**Input:** Synthesized Type 3 font with `Widths` array only.
**Expected:** Advances correct; no error on the glyph procedure bodies.
**Refs:** R52

## Test: resolution-order
**Purpose:** Glyph→Unicode resolution follows the declared order.
**Input:** Font whose glyphs individually exercise each level (ToUnicode, Encoding, standard, `.notdef`).
**Expected:** Each glyph decodes via the expected level.
**Refs:** R53

## Test: no-font-rendering
**Purpose:** No rasterization or glyph-outline code is present.
**Input:** Static analysis of the `internal/font` package imports.
**Expected:** No `image`, `image/draw`, `golang.org/x/image/font`, or equivalent dependencies.
**Refs:** R16
