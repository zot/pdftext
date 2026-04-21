# Test Design: FormReader
**Source:** crc-FormReader.md

## Test: acroform-text-field-value
**Purpose:** A filled text field emits its value at the widget bbox.
**Input:** PDF with a filled text field "John Doe" at widget `(100, 700, 200, 20)`.
**Expected:** `Char` events for "John Doe" at the widget position.
**Refs:** R61, R62, R64

## Test: appearance-stream-preferred
**Purpose:** When `/AP /N` is present, it runs through the interpreter for exact placement.
**Input:** PDF whose widget `/N` stream renders "John Doe" with specific glyph offsets.
**Expected:** `Char` bboxes match the `/N` stream's actual glyph placements.
**Refs:** R63

## Test: no-ap-synthesis-fallback
**Purpose:** Missing `/AP` falls back to synthesis using the default appearance font.
**Input:** PDF with a filled text field and `/DA` string but no `/AP` dict.
**Expected:** `Char` events synthesized at widget bbox using the `/DA` font.
**Refs:** R64

## Test: refuse-xfa
**Purpose:** XFA-only forms are refused with a log; content-stream text still extracts.
**Input:** PDF with an `/XFA` entry and no regular AcroForm fields.
**Expected:** One log line; no additional form text; content streams process normally.
**Refs:** R11

## Test: no-form-javascript
**Purpose:** Form `/AA` actions are not executed.
**Input:** PDF with a field action setting a sentinel file.
**Expected:** Sentinel is never written; extraction completes normally.
**Refs:** R10

## Test: skip-non-form-annotations
**Purpose:** Text/highlight/stamp annotations are ignored.
**Input:** PDF with a `/Text` annotation whose `Contents` is "todo: fix".
**Expected:** "todo: fix" does not appear in any `Block`.
**Refs:** R12

## Test: form-text-joins-layout
**Purpose:** Form values flow through the normal clump-finding pipeline.
**Input:** PDF with label "Name:" in the content stream and "John Doe" in a filled field immediately after.
**Expected:** Single `Paragraph` block whose `Text` reads "Name: John Doe".
**Refs:** R65
