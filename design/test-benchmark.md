# Test Design: Benchmarks
**Source:** specs/testing.md
**Requirements:** R108, R109, R110

These benchmarks gate integration into ark, not routine CI. Each run compares pdftext against seehuhn on the same input set.

## Test: bench-cjk-correctness
**Purpose:** pdftext's CJK extraction correctness matches or exceeds seehuhn's.
**Input:** Ark's real corpus of CJK PDFs (private; the `testdata/cjk/` seeds participate).
**Expected:** Character F-score of pdftext output vs. ground truth ≥ seehuhn's score on the same corpus.
**Refs:** R108

## Test: bench-throughput
**Purpose:** pdftext throughput matches or exceeds seehuhn's on ark's corpus.
**Input:** Ark's real corpus; each engine parses the full set.
**Expected:** Pages/second from pdftext ≥ pages/second from seehuhn. Slower results warrant investigation before integration; they do not unlock integration.
**Refs:** R109

## Test: bench-memory
**Purpose:** pdftext resident memory on large PDFs ≤ seehuhn's.
**Input:** Large PDFs (hundreds of pages), worst cases in ark's corpus.
**Expected:** Peak RSS of pdftext ≤ peak RSS of seehuhn on the same inputs.
**Refs:** R110
