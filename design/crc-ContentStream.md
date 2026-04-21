# ContentStream
**Requirements:** R15, R54, R55, R56, R57, R58, R59, R60, R126, R127

The graphics- and text-state interpreter. Executes PDF content-stream operators and emits `Char`, `DrawnPath`, `ImageBox` events.

## Knows
- Graphics-state stack (pushed by `q`, popped by `Q`)
- Text state: font, size, matrix, leading, char spacing, word spacing, horizontal scale, rise, render mode
- Current Transformation Matrix (CTM)
- Current path (from `m`, `l`, `c`, `v`, `y`, `re`, `h`)

## Does
- Executes text operators: `Tf`, `Tj`, `TJ`, `'`, `"`, `Td`, `TD`, `Tm`, `T*`, `Tc`, `Tw`, `Tz`, `TL`, `Ts`, `Tr`
- Executes graphics operators: `q`, `Q`, `cm`; path construction (`m`, `l`, `c`, `v`, `y`, `re`, `h`); paint ops (`S`, `s`, `f`, `F`, `f*`, `B`, `B*`, `b`, `b*`, `n`)
- Executes clip operators `W` / `W*` (delegates to Clipper)
- Emits `Char` events per placed glyph carrying rune (via FontDecoder), bbox, font size, orientation, origin, advance
- Emits `DrawnPath` events for strokes and fills that survive the clip stack
- Emits `ImageBox` events for `Do` on image XObjects without decoding the image
- Recurses into Form XObjects with a fresh graphics-state stack and their own CTM

## Collaborators
- FontDecoder: glyph-to-Unicode and advance lookup
- Clipper: clip-region push/pop/test, char rejection
- FormReader: injects widget-appearance events and/or synthetic chars into the stream

## Sequences
- seq-page-extract.md
