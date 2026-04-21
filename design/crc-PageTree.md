# PageTree
**Requirements:** R28, R30

Traverses the PDF page-tree structure and inherits resources down the hierarchy.

## Knows
- Root `/Pages` dictionary
- Resource inheritance rules: `MediaBox`, `CropBox`, `Resources`, `Rotate`

## Does
- Enumerates pages in page-tree order
- Computes the effective resource dictionary for each leaf page
- Yields leaf pages as Page handles with fully-resolved resources

## Collaborators
- Parser: reads page-tree nodes and intermediate dicts
- Doc: uses PageTree to back `Doc.Pages()`

## Sequences
- seq-open.md
- seq-page-extract.md
