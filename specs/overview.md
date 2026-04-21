# pdftext — Overview

Language: Go (1.23+, for stabilized range-over-func iterators).
Environment: importable Go module. No CGO. No external binaries.
License: MIT.

## Motivation

Ark would like to use `seehuhn.de/go/pdf` for PDF text extraction but
it's GPL 3 and Ark is MIT-licensed. We want to keep distribution
options open. pdftext is the minimum viable MIT-licensed Go library
that covers the seehuhn surface area ark would otherwise use, plus a
layout analyzer that operates on character placements.

Scope is bounded by what ark needs, not PDF-spec completeness.
Because pdftext implements only that narrower scope, we expect it
to be smaller and faster than general-purpose Go PDF libraries. Not
a separate goal — a design consequence of the bounded scope, and an
assumption the benchmarks verify.

## Goals

1. Parse PDF files enough to recover every character's page,
   position, bounding box, font size, and Unicode value.
2. Collect graphics-state clipping paths and reject characters
   whose bounding boxes fall entirely outside the clip.
3. Expose a page-level iterator of analyzed layout blocks
   (paragraphs, tables, headings, images, irregular).
4. Handle CJK from day one — ToUnicode CMaps, CID fonts,
   Adobe-GB1, Adobe-CNS1. Latin-only is a bug, not a starting
   point.
5. Recover text from filled AcroForm field values, so searches
   over a document corpus find form-entered data — tax filings,
   invoices, receipts saved as filled PDFs.
6. Degrade gracefully when a PDF is malformed: recover page text,
   or failing that, recover bytes.
7. Stay MIT-compatible in the dependency tree. No GPL or LGPL
   deps.

## Non-goals

- Rendering (no rasterization, no glyph drawing).
- PDF writing or modification.
- Encrypted PDFs (password or certificate). Refused deliberately:
  ark's store is plaintext, so extracting encrypted PDF content
  and persisting it to disk would defeat the encryption the
  author chose. Revisit only if ark gains encrypted storage.
- Form modification, submission, field calculation, or JavaScript
  execution. We read AcroForm values; we don't run them.
- XFA forms (XML-based, deprecated in PDF 2.0).
- Annotations other than filled form widgets — comments,
  highlights, sticky notes are skipped.
- Digital signature validation.
- OCR for scanned PDFs.
- Image decoding. Images are tracked as "box occupied" only.
- Font rendering or embedding.

## License Hygiene

Every direct dependency must be MIT, BSD, Apache-2.0, or ISC.
Prefer stdlib (`compress/zlib`, `compress/lzw`,
`encoding/ascii85`). `go.sum` is audited at each release.
