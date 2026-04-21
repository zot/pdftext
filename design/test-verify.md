# Test Design: CLI Verify Mode
**Source:** specs/testing.md
**Requirements:** R128, R129, R130, R131

Spot-check harness. Reads baseline text from stdin, extracts the PDF,
reports token-set divergence. Lives alongside the CLI rather than in
an internal package because its only caller is `cmd/pdftext/main.go`.

## Test: verify dispatches when flag is set
**Purpose:** `-verify` takes precedence over `-format` — the run must
emit comparison, not extraction.
**Input:** `-verify` true, stdin populated, valid PDF path.
**Expected:** output begins with comparison header
(`pdftotext tokens`, `pdftext tokens`, `jaccard`), no JSON or
paragraph text appears.
**Refs:** R128

## Test: word regex is Unicode letters-and-digits
**Purpose:** Guard against the difference between `\w+` (ASCII-only
in some regex flavors) and the Unicode-aware `[\p{L}\p{N}]+`.
**Input:** string mixing Latin, CJK, digits, and punctuation.
**Expected:** tokens include every maximal run of letters/digits,
case-folded; punctuation and whitespace are separators and never
tokens themselves.
**Refs:** R129

## Test: counts preserved, jaccard is set-based
**Purpose:** A token appearing 5× on one side and 2× on the other
must show both counts in the by-side lists, but must not inflate
the intersection or union sizes used for Jaccard.
**Input:** two token lists with deliberately skewed counts.
**Expected:** Jaccard computed on `set ∩` over `set ∪`; per-side
count outputs carry the full frequency.
**Refs:** R130

## Test: extraction concatenates Caption + Text
**Purpose:** A token that lives only in a `Block.Caption` must
appear on the pdftext side — an ark-style indexer sees both.
**Input:** PDF whose sole "unique" token sits in a List caption.
**Expected:** that token is not reported as only-in-pdftotext.
**Refs:** R131
