# Extraction

The end-to-end pipeline from PDF bytes to character placements and
drawn paths. Layout analysis is a separate concern (see
`layout.md`); this spec covers everything up to the input the
analyzer receives.

## Parsing

Object types: null, boolean, integer, real, literal string, hex
string, name, array, dictionary, stream, indirect reference.

Cross-reference: traditional `xref` tables **and** cross-reference
streams (PDF 1.5+). The test corpus includes PDF 1.6 so this is
required from day one, not deferred.

Stream filters handled:

- Decode: FlateDecode, ASCIIHexDecode, ASCII85Decode, LZWDecode,
  RunLengthDecode.
- Pass-through (bytes retained but not decoded): DCTDecode,
  CCITTFaxDecode — we don't render images.

Incremental updates (multiple xref sections) are handled.

Encryption is refused. Password- or certificate-protected PDFs
return an error from `Open` without attempting decryption. The
rationale is not implementation cost — it's that ark's store is
plaintext, so decrypting an encrypted PDF and persisting its text
to disk would defeat the protection the author chose. If ark ever
gains encrypted storage, this decision can be revisited.

## Lenient Recovery

When the xref table is malformed but content streams are legible,
the parser falls back to scanning the raw bytes for `N M obj`
markers to reconstruct the object table. This absorbs small
hand-written PDFs that strict parsers reject.

## Fonts

Decode enough font information to map glyphs to Unicode and to
measure character bounding boxes:

- Type 1 (standard 14 fonts + Encoding).
- TrueType (Encoding or ToUnicode).
- Type 0 / CID (ToUnicode CMap required).
- Adobe-GB1 and Adobe-CNS1 CID encodings for simplified and
  traditional Chinese respectively.
- Type 3 (widths only; glyph procedures are skipped).

Glyph-to-Unicode resolution order:

1. ToUnicode CMap (if present).
2. Font Encoding (Differences, BaseEncoding).
3. Standard encoding for the font family
   (WinAnsi, MacRoman, StandardLatin).
4. `.notdef` fallback.

CJK correctness is validated by the test corpus, not deferred to a
later polish pass.

## Filled Forms (AcroForm Values)

Some PDFs carry text in form field values rather than in the page
content stream — tax filings, invoices, receipts saved as filled
PDFs. For a search tool over a document corpus, this text must be
recoverable.

In scope:

- Read the document's AcroForm dictionary; enumerate fields with
  values (`V` entry).
- Associate each field with its widget annotation(s) and
  page-relative bounding box.
- Prefer the widget's appearance stream (`/AP /N`) when present —
  it's an ordinary content stream and runs through the same
  interpreter, giving exact per-character placement.
- When the appearance stream is absent or undecodable, synthesize
  `Char` events from the field value at the widget bbox using
  the widget's default appearance font.

Out of scope: form modification, submission, JavaScript, field
calculation, XFA forms, signature validation.

Form-field text flows through the pipeline as ordinary `Char`
events. Label/value pairs cluster into blocks through the normal
layout analyzer — no form-specific block kind is introduced.

## Content Stream Interpretation

A graphics- and text-state machine executes content-stream
operators and emits events:

- `Char` — one per placed glyph: Unicode rune, bounding box,
  font size, orientation, origin, advance. All measurements are
  in **device space**: the text matrix and current transformation
  matrix are applied before the event is emitted. Font size in
  particular is the Euclidean length of the text-space Y basis
  vector through Tm∘CTM, times the nominal Tf size — some PDF
  producers (notably Google Docs CJK exports) set `Tf 1` and
  apply the real visual size through the CTM, and consumers
  would see nonsense glyph heights if text-space size leaked
  through.
- `ClipPush` / `ClipPop` — clip region changes driven by `W`/`W*`
  followed by `n` or a paint op; graphics-state stack via `q`/`Q`.
- `DrawnPath` — stroked, filled, or `n`-terminated (clipping-only)
  paths survive the clip stack. Invisible `n` rectangles are kept
  because many authoring tools use them as cell boundaries for
  tables; the ruled-table recognizer in `layout.md` depends on
  them being observable.
- `ImageBox` — `Do` for an image XObject, tracked as a box only.

Text operators supported: `Tf`, `Tj`, `TJ`, `'`, `"`, `Td`, `TD`,
`Tm`, `T*`, `Tc`, `Tw`, `Tz`, `TL`, `Ts`, `Tr`.

Graphics operators: `q`, `Q`, `cm`, `W`, `W*`, path ops `m`, `l`,
`c`, `v`, `y`, `re`, `h`, paint ops `S`, `s`, `f`, `F`, `f*`,
`B`, `B*`, `b`, `b*`, `n`.

Form XObjects (`Do` pointing at a content stream) execute
recursively with their own CTM and state stack.

## Clipping

Each character's bounding box is tested against the current clip
region. Rejected characters are not emitted. Clipping is staged:

- **Phase 1 — axis-aligned rectangles only.** Required from MVP.
  Covers page CropBox, Form XObject BBox, and most real-world
  clips.
- **Phase 2 — polygonal clip regions** (straight-line boundaries).
  Perp-dot for sidedness, Sutherland-Hodgman for intersection.
  Deferred until a document demands it.
- **Phase 3 — cubic-bezier clip paths.** Line-vs-cubic-bezier via
  the closed-form cubic root. Deferred.

Half-clipped characters are accepted with a flag; downstream may
decide what to do.

## Graceful Degradation (Salvage Tiers)

Salvage is a property of the extractor, not a separate code path
that callers opt into. When the pipeline fails, it degrades
through tiers producing the same `Char`/`Block` types so callers
see a uniform interface.

- **Tier 0 — clean parse.** Normal pipeline. Blocks emitted with
  `Confidence = 1.0`.
- **Tier 1 — partial parse.** One page's content stream fails
  (malformed ops, missing font). That page emits blocks of kind
  `Salvage` with text recovered from raw text-show operators and
  `Confidence < 1.0`. Other pages parse normally.
- **Tier 2 — structural failure.** xref or page tree
  unrecoverable. Scan raw bytes for `stream...endstream` pairs,
  decode known filters, extract text operators. Emit `Salvage`
  blocks with no page number.
- **Tier 3 — nothing recognizable.** Return a best-effort plain-
  text scrape of file bytes as one `Salvage` block with
  `Confidence` at its lowest.

Each tier preserves text retrievability; geometry and reading
order degrade gracefully.
