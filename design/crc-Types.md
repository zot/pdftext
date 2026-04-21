# Types
**Requirements:** R18, R19, R20, R21

Public type declarations for the root `pdftext` package. Pure data; no behavior beyond field layout and constant values.

## Knows
- `Block`, `Char`, `Path`, `Segment`, `Rect`, `Point` struct layouts
- `BlockKind` enum values: `Paragraph`, `Heading`, `Table`, `Image`, `Irregular`, `Salvage`
- `SegmentKind` enum values: `SegMove`, `SegLine`, `SegCubic`, `SegClose`
- `NoRune` constant = `-1`

## Does
- Declares the public API's value types

## Collaborators
- Doc: exposes these types in its public signatures
- Page: returns slices of these types
- Analyzer: produces `Block` values honouring the declared invariants
- ContentStream: produces `Char` values honouring the declared invariants

## Sequences
- (none — declarations only)
