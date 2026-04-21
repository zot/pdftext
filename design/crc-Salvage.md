# Salvage
**Requirements:** R25, R71, R72, R73, R74, R75

Tiered graceful degradation. Produces `Block` values with `Confidence < 1.0` when clean parsing fails at any level.

## Knows
- Raw PDF bytes (for Tier 2 and Tier 3 passes)
- Current failure tier
- Confidence constants per tier

## Does
- Tier 0: not invoked (clean parse path owns the output)
- Tier 1 (per-page failure): walks that page's raw content-stream bytes for text-show operators (`Tj`, `'`, `"`, `TJ`), decodes strings, emits `Salvage` blocks at the page; other pages parse normally
- Tier 2 (structural failure): scans all file bytes for `stream…endstream` pairs, decodes known filters, extracts text operators, emits `Salvage` blocks without page numbers
- Tier 3 (unrecognizable): returns a plain-text scrape of file bytes as one `Salvage` block with the lowest confidence
- Guarantees the same `Block` shape at every tier so downstream code is unchanged

## Collaborators
- Filter: decodes streams found by raw scan
- FontDecoder: glyph-to-Unicode when font info survives
- Doc: routes failures to Salvage rather than errors

## Sequences
- seq-salvage.md
