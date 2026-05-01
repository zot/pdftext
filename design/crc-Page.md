# Page
**Requirements:** R29, R30, R31, R32, R33, R137, R138

Public handle for one PDF page. Lazy — content-stream interpretation and layout analysis run on first access and cache the result.

## Knows
- 1-indexed page number
- Page dictionary and effective (inherited) resources
- Doc-level options (WithoutAnalyzer)
- Cached chars, paths, image boxes, and blocks (populated on demand)

## Does
- Returns the 1-indexed page number
- Returns the page's CropBox (or MediaBox fallback) as a Rect for callers that need page size
- On first `Blocks()` call: runs ContentStream → Clipper → Analyzer, caches and returns
- Returns raw `Chars()` for callers that bypass the analyzer
- Returns drawn `Paths()` for callers implementing custom rule detection
- Honours `WithoutAnalyzer`: `Blocks()` returns nil; `Chars()` and `Paths()` still populate

## Collaborators
- ContentStream: character/path/imageBox event production
- Clipper: char rejection per current clip region
- FormReader: filled form widget text
- FontDecoder: glyph-to-Unicode on demand
- Analyzer: blocks computation

## Sequences
- seq-page-extract.md
