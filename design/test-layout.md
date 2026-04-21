# Test Design: Analyzer + Recognizer
**Source:** crc-Analyzer.md, crc-Recognizer.md

## Test: grid-sizing
**Purpose:** Per-page row and column dimensions come from medians.
**Input:** Synthetic char stream with mixed font sizes and advances.
**Expected:** `rowHeight == median(fontSize)/3`; `colWidth == median(advance)/2`.
**Refs:** R76, R77

## Test: grid-spill-rule
**Purpose:** Straddling chars land in a well-defined cell.
**Input:** Char origin exactly on a cell boundary.
**Expected:** Char lands in a deterministic cell per the spill policy (origin quadrant).
**Refs:** R78

## Test: per-orientation-grid
**Purpose:** Rotated text gets its own grid in its own frame, with page-frame positions retained.
**Input:** Page with horizontal and 90°-rotated text regions.
**Expected:** Two orientation clusters; rotated clumps found in the rotated frame; each retains page-frame bbox for cross-orientation adjacency.
**Refs:** R79, R80

## Test: horizontal-run-merge
**Purpose:** Adjacent cells merge if the gap is ≤ colWidth.
**Input:** Two chars separated by one colWidth and another pair by three.
**Expected:** First pair merges; second pair forms two clumps.
**Refs:** R81

## Test: vertical-run-merge
**Purpose:** Rows merge if gap is ≤ rowHeight and horizontal extents overlap.
**Input:** Two rows stacked with appropriate gap and overlap.
**Expected:** Rows merge into one clump.
**Refs:** R82

## Test: ruled-table-recognized
**Purpose:** Ruled-table recognizer matches ≥ 2×2 rule grid.
**Input:** PDF with a 3-column × 4-row ruled table.
**Expected:** One `Table` block spanning the grid.
**Refs:** R85

## Test: borderless-table-recognized
**Purpose:** Borderless-table recognizer matches aligned columns.
**Input:** PDF with 3 rows × 3 columns of aligned text, no rules.
**Expected:** One `Table` block.
**Refs:** R86

## Test: rotated-label-1-line
**Purpose:** Single-line rotated label prepends to the adjacent block.
**Input:** Brochure page (`testdata/cjk/20260116 ...`) with a 1-line rotated title next to a bullet panel.
**Expected:** `Paragraph` block whose `Text` first line is the rotated label.
**Refs:** R87, R93

## Test: rotated-label-2-line
**Purpose:** Two-line rotated label also prepends; sibling's kind preserved.
**Input:** Synthetic page with a 2-line rotated title adjacent to a paragraph.
**Expected:** `Paragraph` block; first two lines are the label.
**Refs:** R87, R88

## Test: rotated-label-3-line-becomes-irregular
**Purpose:** 3+ line rotated content is not a label; becomes Irregular.
**Input:** Synthetic page with a 3-line rotated block.
**Expected:** `Irregular` block.
**Refs:** R89, R92

## Test: rotated-label-whole-table-scope
**Purpose:** One rotated label → whole-table scope, even if glyphs visually overlap only part of the table.
**Input:** 12-row table, rotated label glyphs render over 5 rows, no row-grouping cue.
**Expected:** One `Table` block with the label prepended; no row subdivision.
**Refs:** R93, R94

## Test: rotated-labels-per-row-group
**Purpose:** ≥ 2 rotated labels with row-grouping cues produce per-group blocks.
**Input:** Table with 2 rule-separated row groups, each flanked by a rotated label.
**Expected:** Two `Table` blocks, each prepended with its label.
**Refs:** R95

## Test: rotated-label-ambiguous-logged
**Purpose:** Mismatched label/cue counts are logged, not guessed.
**Input:** Table with 2 rotated labels but only 1 row-group cue.
**Expected:** One warning logged; one `Table` block with both labels concatenated as preface.
**Refs:** R96

## Test: heading-by-size
**Purpose:** Blocks with dominant font ≥ 20% above page median become Headings.
**Input:** PDF with a large-font line above body paragraphs.
**Expected:** One `Heading` block.
**Refs:** R90

## Test: paragraph-fallback
**Purpose:** Plain rectangular axis-aligned clumps fall through to Paragraph.
**Input:** Body of academic paper fixture.
**Expected:** Multiple `Paragraph` blocks.
**Refs:** R91

## Test: irregular-fallback
**Purpose:** Curved or otherwise non-rectangular axis-aligned clumps become Irregular.
**Input:** Synthetic arc of text.
**Expected:** One `Irregular` block preserving geometry.
**Refs:** R92

## Test: block-fontsize-is-mode
**Purpose:** `Block.FontSize` is the character-count-weighted mode.
**Input:** Mixed-size paragraph (80% 12pt body, 10% 10pt caption, 10% 14pt emphasis).
**Expected:** `Block.FontSize == 12.0`.
**Refs:** R24

## Test: block-chars-byte-aligned
**Purpose:** `len(Block.Chars) == len(Block.Text)`; sentinels mark inferred whitespace and UTF-8 continuation bytes.
**Input:** Chinese paragraph with inferred word spaces.
**Expected:** Byte-aligned; `Rune == NoRune` at whitespace and continuation positions; non-NoRune at leading bytes of each character.
**Refs:** R22, R23

## Test: block-confidence-clean
**Purpose:** Clean-extraction blocks carry `Confidence == 1.0`.
**Input:** A clean-parse PDF.
**Expected:** Every `Block.Confidence == 1.0`.
**Refs:** R25, R97

## Test: form-text-clusters
**Purpose:** Form widget chars cluster via the normal adjacency rules; no form-specific recognizer exists.
**Input:** PDF with label + filled field side by side.
**Expected:** Single block containing both; no `FormField` block kind.
**Refs:** R84
