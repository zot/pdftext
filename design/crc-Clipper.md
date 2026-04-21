# Clipper
**Requirements:** R66, R67, R68, R69, R70

Tracks the active clipping region and decides char visibility.

## Knows
- Clip-region stack (aligned with graphics-state stack)
- Current clip as a set of axis-aligned rectangles (MVP Phase 1)
- Placeholder for Phase 2 (polygons) and Phase 3 (cubic beziers), which are deferred

## Does
- Push/pop clip regions on `q` / `Q`
- Intersect new clip from `W` / `W*` into the current clip
- Test a character bbox:
  - fully outside clip → reject
  - fully inside → accept clean
  - partially inside → accept with `PartiallyClipped` flag
- When a clip path uses non-rectangular geometry (Phase 2/3 deferred), conservatively accept and log once

## Collaborators
- ContentStream: calls Clipper for every emitted `Char`

## Sequences
- seq-page-extract.md
