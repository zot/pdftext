# FormReader
**Requirements:** R10, R11, R12, R61, R62, R63, R64, R65

Reads filled AcroForm field values and delivers their text into the content-stream pipeline.

## Knows
- `/AcroForm` dictionary
- Field hierarchy (fields may have kids; inheritable attributes like `/DA`, `/Ff`)
- Widget annotations and their page-relative bounding boxes
- XFA detection (refuses with a log)

## Does
- Enumerates fields with `V` entries
- Associates each filled field with its widget annotation(s) and page
- When `/AP /N` appearance stream is present: invokes ContentStream on it for exact character placement
- When appearance stream absent/undecodable: synthesizes `Char` events at the widget bbox using the widget's default-appearance font
- Skips non-widget annotations (comment, highlight, sticky-note, stamp)
- Refuses XFA-only forms with a one-time log; does not execute form JavaScript; does not modify form data

## Collaborators
- Parser: reads AcroForm dict and widget annotations
- ContentStream: consumes appearance streams; receives synthetic `Char` events
- FontDecoder: default-appearance font resolution

## Sequences
- seq-page-extract.md
