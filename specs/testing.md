# Testing Strategy

## Test Corpus

`testdata/cjk/` anchors the CJK correctness work. Seeded 2026-04-19:

- `基督教中国化进程中的圣经新译与去殖民化主义.pdf` — simplified
  Chinese, 10-page academic paper, PDF 1.4.
- `20260116 國際志工申請細節 10G_直立.pdf` — traditional Chinese
  brochure, 2 pages, PDF 1.6. Forces cross-reference-stream
  support in the parser from the start.

Both filenames exercise Unicode filesystem handling.

`testdata/salvage/` anchors the lenient-parse and graceful-
degradation work. Seed file (added 2026-04-19):

- `cover-letter-lambda-mechanics.pdf` — 502-byte fixture with a
  malformed xref table. Renders in browsers, rejected by strict
  parsers (seehuhn). Exercises Tier 1 salvage: content stream is
  legible even though the xref is not.

`testdata/tables-footnotes/` anchors the structure-recognition work
(tables, lists, footnotes, images). Seed file (added 2026-04-19):

- `hollow-snippet.pdf` — 5-page Google-Docs export (Chrome / Skia
  PDF producer) from Bill's game. Contains headings, body
  paragraphs, bullet lists with mixed bullet glyphs (●, 🞐, ◇,
  🛆, 🞆), a multi-column table (Size Category → Height / Weight
  / etc.), footnotes with superscript markers, and an embedded
  image. Text extraction works end-to-end today; Table and list
  recognizers (see Gaps D2, D3) will promote the current flat-row
  rendering to structured blocks.

The corpus will grow as more documents arrive. New documents go
under `testdata/<category>/`.

## Three-Baseline Reference Files

For each PDF in the corpus, three text baselines may live next to
it with suffixed stems:

- `<stem>-pdftotext.txt` — poppler `pdftotext` default-mode
  output. Content-stream decode baseline; carries ToUnicode bugs
  straight through.
- `<stem>-claude.txt` — Claude's vision-based transcription,
  frozen snapshot. Visual-OCR baseline; may confuse visually
  similar glyphs but catches encoding bugs that fool pdftotext.
- `<stem>-pdftext.txt` — pdftext's own output, committed once the
  extractor runs.

Three baselines make disagreements diagnostic:

- pdftotext + Claude agree, pdftext disagrees → pdftext bug.
- pdftext + Claude agree, pdftotext disagrees → pdftotext
  encoding bug.
- pdftotext + pdftext agree, Claude disagrees → visual
  transcription error in the Claude file.
- All three agree → the common case and the target.

Claude baselines are frozen snapshots. Regeneration is
non-deterministic, so regenerating one is a deliberate act.

## Test Gate

CI reads every file in `testdata/` and requires:

1. **Character recall.** Every non-whitespace rune in the
   `-pdftotext.txt` baseline appears in pdftext's output in the
   same relative order. Catches encoding regressions and missing
   glyphs — the failure modes that matter for CJK.
2. **Anchor phrases.** A small hand-picked list of phrases per
   document (title, abstract first line, keywords) must appear
   contiguously in the expected block kind.
3. **Header / footer separation.** Running headers and footers
   appear as their own blocks, not inline with body text — a
   deliberate divergence from pdftotext that we verify rather
   than fail on.

The pdftotext baseline is a floor, not a target. pdftext is
expected to exceed it on structure; the gate ensures it doesn't
regress on character recovery.

## Unit Tests

Per-component unit tests live alongside their packages. Parser,
font decoder, content-stream interpreter, clipper, grid, clump
finder, and each recognizer all have their own test files with
focused fixtures (synthetic PDFs or prebuilt state objects).

## CLI Verify Mode

`pdftext -verify <file.pdf>` is an interactive spot-check harness for
development. It reads a baseline text blob from stdin (expected to be
`pdftotext` output for the same PDF, though any text works), extracts
the PDF itself, tokenizes both, and prints a comparison instead of
the usual extraction. The output is comparison info — token counts
per side, Jaccard similarity, and the tokens unique to each side —
not extracted text.

Tokenization is Unicode-aware: runs of letters and digits
(`[\p{L}\p{N}]+`) are extracted and lowercased. Both sides are
tokenized with the same rule so mismatches are never an artifact of
differing word regexes.

Per-token occurrence counts are preserved so a token that appears
five times on one side and twice on the other shows both numbers,
but set membership drives the Jaccard number and the
"only-in-one-side" lists. The two tools disagreeing on a token's
existence at all is the signal; disagreeing on frequency alone is
noise at this granularity.

The extraction side concatenates `Block.Caption` and `Block.Text`
for every block on every page, matching what an ark-style indexer
sees. "Only in pdftotext" tokens point at decode or recognition
losses; "only in pdftext" tokens point at hidden text, OCR
divergence, or recognizer spurious output.

## Benchmarking

Once pdftext is ready to integrate into ark, benchmark against
seehuhn on ark's real corpus: throughput, resident memory, and CJK
correctness. Pass criteria:

- **CJK correctness** matches or exceeds seehuhn.
- **Throughput** matches or exceeds seehuhn. Because pdftext
  targets only ark's needs, it is expected to be faster; a
  slower result is a smell worth investigating before
  integration.
- **Resident memory** is no higher than seehuhn on large PDFs.
