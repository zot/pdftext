# FontDecoder
**Requirements:** R16, R47, R48, R49, R50, R51, R52, R53

Translates PDF glyph codes to Unicode runes and glyph widths. Handles Type 1, TrueType, Type 0 / CID, and Type 3 fonts. No rendering.

## Knows
- Font dictionary (with descendant fonts for Type 0)
- ToUnicode CMap (when present)
- Font Encoding (Differences, BaseEncoding)
- Standard encodings (WinAnsi, MacRoman, StandardLatin)
- Predefined CID collections: Adobe-GB1 (simplified Chinese), Adobe-CNS1 (traditional Chinese)
- Glyph widths

## Does
- Maps glyph code → Unicode rune using the resolution order: ToUnicode → Encoding → standard → `.notdef`
- Returns glyph advance in text-space units
- Supports Type 1 standard 14 fonts + Encoding
- Supports TrueType with Encoding or ToUnicode
- Supports Type 0 / CID (ToUnicode required)
- Supports Type 3 widths; skips glyph procedures
- Never rasterizes or embeds fonts

## Collaborators
- Parser: provides font dictionaries
- ContentStream: asks for rune and advance per Tj/TJ glyph

## Sequences
- seq-page-extract.md
