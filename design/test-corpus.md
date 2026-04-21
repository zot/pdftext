# Test Design: Corpus CI
**Source:** specs/testing.md
**Requirements:** R99, R100, R101, R102, R103, R104, R105, R106, R107

## Test: character-recall
**Purpose:** Every non-whitespace rune in the pdftotext baseline appears in pdftext's output in the same relative order.
**Input:** Each PDF under `testdata/` with its `-pdftotext.txt` sibling.
**Expected:** The pdftotext non-whitespace rune sequence is a subsequence of pdftext's emitted text (whitespace and Claude divergences ignored).
**Refs:** R104

## Test: anchor-phrases-academic
**Purpose:** Hand-picked phrases from the academic paper appear contiguously in the expected block kind.
**Input:** `testdata/cjk/基督教中国化进程中的圣经新译与去殖民化主义.pdf`. Anchors:
- "基督教中国化进程中的圣经新译与去殖民化主义" → `Heading`
- "本文旨在研究二十世纪下半叶至今的中文圣经翻译" → `Paragraph`
- "基督教中国化、圣经汉译、去殖民主义" → `Paragraph`
**Expected:** Each phrase appears contiguously in at least one `Block` of the expected kind.
**Refs:** R105

## Test: anchor-phrases-brochure
**Purpose:** Rotated section titles in the brochure appear as the first line of their adjacent block.
**Input:** `testdata/cjk/20260116 國際志工申請細節 10G_直立.pdf`. Anchors:
- "誰適合成為志工？" → first line of a `Paragraph` block
- "志工任務精選" → first line of a `Paragraph` block
- "VOIS 計劃為你提供" → first line of a `Paragraph` block
**Expected:** Each rotated title is the leading line of its adjacent clump's block.
**Refs:** R105, R87

## Test: header-footer-separation
**Purpose:** Running headers and footers do not appear inline with body text.
**Input:** Academic paper PDF (has a "Journal for Research of Christianity in China" running header).
**Expected:** The header text sits in its own block (Paragraph or Heading), not inside body-paragraph blocks.
**Refs:** R106

## Test: corpus-baseline-coverage
**Purpose:** Every corpus PDF has the required baseline files.
**Input:** File-system walk of `testdata/`.
**Expected:** For every `*.pdf`, a matching `<stem>-pdftotext.txt` exists. Claude and pdftext baselines exist where expected.
**Refs:** R101, R102, R103

## Test: corpus-salvage
**Purpose:** The salvage corpus exists and pdftext extracts its text despite strict-parser rejection.
**Input:** `testdata/salvage/`.
**Expected:** Directory is non-empty; at least one PDF rejected by seehuhn is processed by pdftext with non-empty text output.
**Refs:** R100, R73

## Test: unit-test-coverage
**Purpose:** Each component package has tests.
**Input:** Glob for `_test.go` under `internal/`.
**Expected:** `internal/parser`, `internal/font`, `internal/cs`, `internal/form`, `internal/salvage`, `internal/analyze` each contain test files.
**Refs:** R107
