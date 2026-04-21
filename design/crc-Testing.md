# Testing
**Requirements:** R99, R100, R101, R102, R103, R104, R105, R106, R107, R108, R109, R110

The test harness as a shipped component: the `testdata/` corpus, the CI gates, the per-component unit tests, and the seehuhn-comparison benchmarks. Lives in test files, not runtime code.

## Knows
- Directory layout: `testdata/cjk/` (CJK correctness), `testdata/salvage/` (lenient-parse fixtures)
- Per-PDF baseline files: `<stem>-pdftotext.txt`, `<stem>-claude.txt`, `<stem>-pdftext.txt`
- Anchor-phrase tables per document
- Seehuhn comparator wiring

## Does
- Walks `testdata/` and runs character-recall subsequence checks against each `-pdftotext.txt` baseline
- Runs anchor-phrase checks: hand-picked phrases must appear contiguously in the expected `Block.Kind`
- Verifies running headers and footers do not inline into body blocks
- Declares per-component unit-test files under `internal/*` packages
- Runs integration benchmarks (CJK correctness, throughput, resident memory) against seehuhn before integration into ark
- Gates pdftext's integration into ark: correctness ≥ seehuhn, throughput ≥ seehuhn, memory ≤ seehuhn

## Collaborators
- Doc, Page, Block: the public types under test
- Parser, FontDecoder, ContentStream, Clipper, Salvage, Analyzer, Recognizer: each has a unit test file

## Sequences
- (none; test execution is direct)
