# Analyzer
**Requirements:** R22, R23, R24, R25, R76, R77, R78, R79, R80, R81, R82, R83, R84, R97, R98, R111, R112, R113, R114, R115, R116, R117, R118, R123, R124, R125, R132, R133, R135, R136

Orchestrates layout analysis from chars and paths to typed blocks. Owns the grid substrate, clump finding, and the block invariants.

## Knows
- Accepted characters for the page (post-clip)
- Drawn paths (for rule detection)
- Image boxes (for occupancy)
- Per-page grid parameters: `rowHeight = median(fontSize) / 3`, `colWidth = median(glyph advance) / 2`
- Grid occupancy for each orientation cluster

## Does
- Clusters characters by orientation
- Builds a coarse occupancy grid per orientation, with a spill rule for cell-straddling chars
- Runs connected-component labelling: horizontal runs merge across ≤ colWidth gaps; vertical runs merge across ≤ rowHeight gaps with horizontal-extent overlap
- Keeps orientation clumps in their own coordinate frame but retains their page-frame positions for recognizers
- Dispatches clumps to the Recognizer catalog in priority order
- Defers diagonal/curvilinear adjacency
- Routes filled-form widget text through the same pipeline (no form-specific recognizer)
- Assembles `Block` values:
  - `Text` in reading order with rotated-label prefaces prepended
  - `BBox` axis-aligned; `Hull` when non-rectangular, nil otherwise
  - `Chars` byte-aligned with `Text`: `len(Chars) == len(Text)`, `Rune == NoRune` for inferred whitespace and UTF-8 continuation bytes
  - `FontSize` = char-count-weighted mode across block characters
  - `Confidence = 1.0` for clean; <1.0 on salvage paths

## Collaborators
- Recognizer: clump → BlockKind classification
- Page: invokes `Analyzer.analyze(...)` on first `Blocks()` call

## Sequences
- seq-page-extract.md
- seq-rotated-label.md
