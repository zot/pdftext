# Recognizer
**Requirements:** R85, R86, R87, R88, R89, R90, R91, R92, R93, R94, R95, R96, R119, R120, R121, R122

Catalog of pluggable clump classifiers. First recognizer to fire with high confidence wins.

## Knows
- Current clump (occupancy mask, chars, bbox, orientation, line count)
- Page context: median font size, row height, drawn paths, sibling clumps
- Adjacency information between orientation clusters

## Does
- **RuledTable**: clump contains a ≥ 2×2 grid of horizontal and vertical rule segments inside its bbox
- **BorderlessTable**: clump's rows share ≥ 2 aligned column starts (tolerance ∝ colWidth)
- **RotatedLabel**: a rotated clump of 1–2 lines adjacent to an axis-aligned clump. Prepends the rotated text as the first line(s) of the sibling's emitted block; sibling's kind is preserved (Table/Paragraph/etc.), no separate Heading block emerges.
- **Heading**: dominant font size ≥ 20% above the page median
- **Paragraph**: fallback for rectangular axis-aligned clumps
- **Irregular**: fallback for everything else, including 3+ line rotated clumps
- Enforces rotated-label scope: a label scopes the entire adjacent clump regardless of which rows its glyphs visually overlap
- Enforces cardinality: one rotated label → whole clump; N ≥ 2 rotated labels → need N row-group cues in the table; mismatched counts log the ambiguity rather than guessing

## Collaborators
- Analyzer: invokes the catalog per clump

## Sequences
- seq-rotated-label.md
