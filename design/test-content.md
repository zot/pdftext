# Test Design: ContentStream + Clipper
**Source:** crc-ContentStream.md, crc-Clipper.md

## Test: char-event-basic
**Purpose:** `Tj` produces a `Char` with rune, bbox, font size, origin, advance.
**Input:** PDF with "Hello" in Helvetica 12.
**Expected:** 5 `Char` events at correct positions.
**Refs:** R54, R58

## Test: TJ-kerning
**Purpose:** Numeric kerning in `TJ` adjusts positions without ghost chars.
**Input:** PDF with `[(H) 20 (i)] TJ`.
**Expected:** 2 `Char` events whose positions reflect the 20-unit kern.
**Refs:** R58

## Test: graphics-state-stack
**Purpose:** `q`/`Q` save and restore graphics state.
**Input:** PDF with nested `q ... Q`.
**Expected:** State after `Q` equals state before `q`.
**Refs:** R59

## Test: text-state-operators
**Purpose:** `Tf`, `Tc`, `Tw`, `Tz`, `TL`, `Ts`, `Tr` update text state.
**Input:** PDF exercising each operator before a Tj.
**Expected:** Emitted `Char` carries the corresponding font size, char spacing, etc.
**Refs:** R58

## Test: clip-rect-accept-reject
**Purpose:** Axis-aligned rectangular clipping accepts in-bounds, rejects fully-out-of-bounds.
**Input:** PDF with chars inside and outside a `CropBox`-sized clip.
**Expected:** In-bounds chars emitted; out-of-bounds chars absent.
**Refs:** R66, R67

## Test: clip-partial-flag
**Purpose:** Chars straddling the clip boundary emit with a `PartiallyClipped` flag.
**Input:** Char whose bbox crosses a clip edge.
**Expected:** `Char` is present with `PartiallyClipped == true`.
**Refs:** R70

## Test: form-xobject-recursion
**Purpose:** `Do` on a Form XObject runs its stream with its own CTM and state stack.
**Input:** PDF with a Form XObject "World" invoked at a translated position.
**Expected:** `Char` events for "World" appear at the translated position.
**Refs:** R60

## Test: image-bbox-no-decode
**Purpose:** `Do` on an image XObject emits an `ImageBox`, not decoded pixels.
**Input:** PDF with a JPEG XObject.
**Expected:** One `ImageBox` event; no JPEG decoding occurs.
**Refs:** R15, R57

## Test: drawn-paths
**Purpose:** Path construction + paint emits a `DrawnPath`.
**Input:** PDF with `re`+`S` (stroked rectangle) and `m l`+`S` (stroked line).
**Expected:** Two `DrawnPath` events with correct segments and paint flags.
**Refs:** R56

## Test: deferred-clip-phases-conservative
**Purpose:** Phase 2/3 clip paths do not crash MVP; they conservatively accept.
**Input:** PDF using a polygonal path + `W` + `n`.
**Expected:** No panic; chars accepted; a one-time log notice.
**Refs:** R68, R69
