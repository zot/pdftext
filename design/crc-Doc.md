# Doc
**Requirements:** R7, R8, R13, R14, R17, R26, R27, R28, R34, R35, R134

Public handle for a parsed PDF document. Entry point to the library.

## Knows
- Underlying `io.ReaderAt` and size
- Parsed object model (via Parser)
- Page-tree root (via PageTree)
- Doc-wide options (e.g., WithoutAnalyzer, WithAnalyzerDiagnostics)

## Does
- Implements `Open(r, size, opts...) (*Doc, error)`
- Refuses encrypted PDFs — returns an error without attempting decryption
- Enumerates pages via `Pages() iter.Seq[*Page]`
- Releases resources on `Close()`
- Routes unrecoverable parse failures to a returned error; recoverable failures surface as Salvage blocks on affected pages
- Defines the library's architectural scope: no rendering, no writing, no OCR, no signature validation

## Collaborators
- Parser: low-level object parsing and xref traversal
- PageTree: page enumeration and resource inheritance
- Page: per-page handle
- Salvage: fallback path for Tier-1+ failures

## Sequences
- seq-open.md
- seq-salvage.md
