# Test Design: Salvage
**Source:** crc-Salvage.md

## Test: tier0-never-invoked
**Purpose:** A clean parse never invokes Salvage.
**Input:** `testdata/cjk/基督教中国化进程中的圣经新译与去殖民化主义.pdf`.
**Expected:** Every `Block.Confidence == 1.0`; tier-1/2/3 entry points uncalled (observed via test doubles).
**Refs:** R71

## Test: tier1-per-page-recovery
**Purpose:** One page's content-stream failure does not prevent other pages.
**Input:** Synthetic 3-page PDF where the middle page has a malformed content-stream operator.
**Expected:** Pages 1 and 3 emit Paragraph/Heading/Table blocks; page 2 emits `Salvage` blocks with recovered text and `Confidence < 1.0`.
**Refs:** R72, R25

## Test: tier2-structural-recovery
**Purpose:** Malformed xref + unrecoverable page tree triggers raw-byte scan.
**Input:** `testdata/salvage/cover-letter-lambda-mechanics.pdf`.
**Expected:** `Salvage` blocks containing "Cover Letter - Meridian Labs"; no panic; returned error is nil.
**Refs:** R73

## Test: tier3-plain-text-scrape
**Purpose:** If even the stream scan fails, plain-text scrape returns what ASCII remains.
**Input:** Corrupted PDF with no `stream`/`endstream` markers but readable ASCII body.
**Expected:** One `Salvage` block containing the ASCII text; lowest Confidence.
**Refs:** R74

## Test: tier-uniformity
**Purpose:** Every tier produces the same `Block` shape; downstream does not branch.
**Input:** Run all four scenarios through identical consumer code.
**Expected:** Each call yields `[]Block` with the same field set; consumer code is unchanged across tiers.
**Refs:** R75
