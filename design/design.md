# pdftext — Design

## Intent

Extract every character's position, bounding box, and Unicode value
from a PDF, cluster them into typed layout blocks, and expose both
raw chars and analyzed blocks through a small Go API. Bounded by
ark's needs; MIT-licensed; no GPL or CGO dependencies; CJK-correct
from day one; graceful when PDFs are malformed.

## Architecture

Five layers, each testable in isolation:

1. **Parsing** (`Parser`, `Filter`) — tokenize PDF bytes, resolve
   indirect references, decode stream filters, reconstruct xref
   when malformed.
2. **Document** (`Doc`, `Page`, `PageTree`, `FontDecoder`,
   `FormReader`) — navigate the page tree, inherit resources,
   decode fonts (including CJK CID fonts), read filled AcroForm
   values.
3. **Content stream** (`ContentStream`, `Clipper`) — drive the
   graphics/text state machine; emit `Char`, `DrawnPath`,
   `ImageBox` events; reject chars that fall outside the clip.
4. **Salvage** (`Salvage`) — tier 0 clean / tier 1 per-page
   recovery / tier 2 structural recovery / tier 3 byte scrape.
5. **Analysis** (`Analyzer`, `Recognizer`) — grid substrate →
   clump finding → recognizer catalog → typed blocks.

The public API lives in the root package `pdftext`. Everything
else lives under `internal/…` so we retain freedom to refactor
without breaking importers.

## Cross-cutting Concerns

### error-reporting
`Open` returns a non-nil error only for unrecoverable failures —
unreadable bytes, encrypted PDF, structural collapse beyond Tier-2
recovery. Every other failure manifests as `Salvage` blocks with
`Confidence < 1.0`. Callers iterate `Pages` and `Blocks` either
way; they don't branch on parse cleanliness.

### salvage-is-always-available
Salvage is a property of the extractor, not a separate code path.
Each tier produces the same `Block` type, so downstream
consumers (layout analyzer, ark chunker) do not special-case
salvaged pages.

### license-hygiene
Every direct dependency is MIT, BSD, Apache-2.0, or ISC. Prefer
stdlib (`compress/zlib`, `compress/lzw`, `encoding/ascii85`).
`go.sum` is audited at release. No CGO.

### orientation
Rotated text is not a special case. Every orientation cluster
gets its own grid; recognizers look across orientations for
label-target pairs; multi-line rotated content becomes an
`Irregular` block.

### encrypted-refusal
Encrypted PDFs are refused at `Open` rather than decrypted. Ark's
store is plaintext, so decrypt-then-persist would defeat the
encryption the author chose.

## Artifacts

### CRC Cards
- [x] crc-Module.md → `go.mod`, `LICENSE`
- [x] crc-Types.md → `types.go`
- [x] crc-Doc.md → `doc.go`
- [x] crc-Page.md → `page.go`
- [x] crc-Parser.md → `internal/parser/parser.go`, `internal/parser/xref.go`, `internal/parser/lex.go`, `internal/parser/parse.go`, `internal/parser/types.go`
- [x] crc-Filter.md → `internal/parser/filter.go`
- [x] crc-FontDecoder.md → `internal/font/font.go`, `internal/font/cmap.go`
- [x] crc-PageTree.md → `internal/pagetree/pagetree.go`
- [x] crc-ContentStream.md → `internal/cs/cs.go`
- [x] crc-Clipper.md → `internal/cs/clip.go`
- [ ] crc-FormReader.md → `internal/form/form.go`
- [ ] crc-Salvage.md → `internal/salvage/salvage.go`
- [x] crc-Analyzer.md → `internal/analyze/analyze.go`, `internal/analyze/grid.go`, `internal/analyze/clump.go`
- [ ] crc-Recognizer.md → `internal/analyze/recognizer.go`, `internal/analyze/recognizers.go`
- [ ] crc-Testing.md → `corpus_test.go`, `bench_test.go`
- [x] crc-CLI.md → `cmd/pdftext/main.go`

### Sequences
- [ ] seq-open.md → `doc.go`, `internal/parser/parser.go`
- [ ] seq-page-extract.md → `page.go`, `internal/cs/cs.go`, `internal/analyze/analyze.go`
- [ ] seq-salvage.md → `internal/salvage/salvage.go`, `doc.go`
- [ ] seq-rotated-label.md → `internal/analyze/analyze.go`, `internal/analyze/recognizers.go`

### Test Designs
- [x] test-parsing.md → `internal/parser/parser_test.go`, `internal/parser/filter_test.go`
- [x] test-font.md → `internal/font/font_test.go`, `internal/font/cmap_test.go`
- [x] test-content.md → `internal/cs/cs_test.go`, `internal/cs/clip_test.go`
- [ ] test-form.md → `internal/form/form_test.go`
- [ ] test-salvage.md → `internal/salvage/salvage_test.go`
- [x] test-layout.md → `internal/analyze/analyze_test.go`, `internal/analyze/recognizer_test.go`
- [ ] test-corpus.md → `corpus_test.go`
- [ ] test-benchmark.md → `bench_test.go`
- [x] test-verify.md → `cmd/pdftext/main.go`

## Gaps

### Design → Code (Dn)

- [x] D1: Grid substrate + clump-finding pipeline
  - `internal/analyze/grid.go` and `internal/analyze/clump.go`
    implement the spec's coarse occupancy map and connected-
    component labelling. The substrate is used by the borderless-
    table recognizer; paragraph/heading classification still runs
    through row-based grouping (adequate for single-column bodies).
    Wiring the full clump-based dispatch is a follow-up refactor,
    tracked under A1.
- [ ] D2: Ruled-table recognizer (R85)
- [x] D3: Borderless-table recognizer (R86)
- [ ] D4: Rotated-label recognizer with scope/cardinality rules
      (R87–R89, R93–R96)
- [ ] D5: Explicit Irregular block emission (R92) — current classifier
      emits Paragraph as default fallback
- [ ] D6: Orientation clusters (R79, R80) — rotated text not yet
      analysed in its own coordinate frame
- [ ] D7: FormReader — AcroForm value extraction including
      appearance streams (R10–R12, R61–R65)
- [ ] D8: Explicit Salvage tiers (R71–R75). Parser does implicit
      Tier-1 recovery via lenient xref; no Tier-2 byte-scan or
      Tier-3 plain-text scrape yet.
- [ ] D9: Polygonal (Phase 2) and cubic-bezier (Phase 3) clipping
      (R68, R69)

### Oversights (On)

- [ ] O1: Benchmarks vs. seehuhn (R108–R110) not wired up
  - [ ] Harness for CJK correctness on ark's real corpus
  - [ ] Throughput measurement
  - [ ] Resident memory measurement
- [ ] O2: Character-recall CI gate (R104) — anchor-phrase tests
      exist, but the full subsequence check against pdftotext
      baselines is not automated
- [ ] O3: Header/footer separation (R106) not yet tested or
      implemented; running headers appear as ordinary blocks
- [ ] O4: Standard-14 widths use the Regular face for bold/italic
      variants — slight horizontal-positioning inaccuracy for
      non-regular faces
- [ ] O5: CMap parser recomposes known Latin ligatures (ﬀ, ﬁ, ﬂ,
      ﬃ, ﬄ, ﬅ, ﬆ) from multi-rune ToUnicode destinations so NFKC
      downstream can decompose them again with correct byte-
      alignment. Unknown multi-rune destinations (base + combining
      mark, uncommon script sequences) still collapse to the first
      rune. Surrogate pairs are handled correctly.
- [ ] O6: Spanning tables (tables that continue across pages) —
      `testdata/tables-footnotes/hollow-snippet-spanning-tables.pdf`
      exercises Melee/Clinch/Polearm/Ranged/Armor/Shield tables.
      Current detection catches some but misses rows interleaved
      with "Notes"/annotation paragraphs. Needs richer recognition.
- [ ] O7: Uniform row/col gap heuristic — tables have regularly
      spaced row baselines and column starts; body prose has
      irregular gaps. Exploiting this as a positive signal
      (alongside the current alignment check) would raise table
      recall on dense layouts like the weapon tables.

### Code → Design (Cn)

- [x] C1: `cmd/pdftext/main.go` is the end-user CLI (text, markdown,
      json formats, plus `-verify` comparison mode). Now anchored by
      `crc-CLI.md` and `test-verify.md`.

### Approved (An)

- [ ] A1: Substrate/clump/recognizer separation remains the intended
      architecture. The direct row-grouping is an MVP; the
      architecture commitment stands for when a real document needs
      Talmud-style or non-rectangular recognition.
- [ ] A2: ToUnicode is the primary CID→Unicode path. CID fonts
      without a ToUnicode CMap produce `U+FFFD` per glyph — gap
      made visible rather than silently wrong. A predefined
      Adobe CID-to-Unicode fallback (Adobe-GB1-UCS2, etc.) is a
      future option.
