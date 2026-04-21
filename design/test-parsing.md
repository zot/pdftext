# Test Design: Parser + Filter
**Source:** crc-Parser.md, crc-Filter.md

## Test: tokenize-simple-objects
**Purpose:** Parser recognizes every PDF object type.
**Input:** Hand-rolled PDF carrying `null`, `true`, `false`, `42`, `3.14`, `(foo)`, `<DEAD>`, `/Name`, `[1 2 3]`, `<</K 1>>`, a stream, and an indirect reference.
**Expected:** Each decodes to the correct Go value or struct.
**Refs:** R36

## Test: traditional-xref
**Purpose:** Read a standard xref table.
**Input:** A PDF 1.4 with a classic xref.
**Expected:** Every indirect reference resolves.
**Refs:** R37

## Test: xref-stream
**Purpose:** Read PDF 1.5+ cross-reference streams.
**Input:** `testdata/cjk/20260116 國際志工申請細節 10G_直立.pdf` (PDF 1.6).
**Expected:** Objects resolve through the compressed xref stream.
**Refs:** R38

## Test: incremental-update
**Purpose:** Follow multiple xref sections.
**Input:** Synthesized PDF with one incremental update.
**Expected:** Latest version of each indirect reference wins.
**Refs:** R45

## Test: lenient-xref-recovery
**Purpose:** Recover when the xref table is malformed.
**Input:** `testdata/salvage/cover-letter-lambda-mechanics.pdf`.
**Expected:** Parser reconstructs the object table via raw-byte scan; objects resolve; no error returned.
**Refs:** R46

## Test: reject-encrypted
**Purpose:** Encrypted PDFs return an error without attempting decryption.
**Input:** Synthesized PDF with `/Encrypt` dict.
**Expected:** `Open` returns a non-nil error; decryption is not attempted.
**Refs:** R9

## Test: filter-chain-decode
**Purpose:** Decode each in-scope filter correctly.
**Input:** Streams encoded with FlateDecode, ASCIIHexDecode, ASCII85Decode, LZWDecode, RunLengthDecode.
**Expected:** Round-trip yields the original bytes.
**Refs:** R39, R40, R41, R42, R43

## Test: filter-passthrough
**Purpose:** DCTDecode and CCITTFaxDecode pass through without decode.
**Input:** A PDF with a JPEG XObject.
**Expected:** Parser provides raw bytes marked pass-through; no decode attempted.
**Refs:** R44
