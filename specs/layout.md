# Layout Analysis

The analyzer turns accepted characters plus drawn paths plus image
boxes into typed layout blocks per page.

Architecture is three separable stages:

1. **Grid substrate** — a coarse occupancy map of accepted
   characters, independent of what they mean.
2. **Clump finding** — connected-component labelling over
   occupied cells.
3. **Recognizers** — pluggable classifiers that emit typed blocks
   from clumps.

The stages are kept separable so new layout shapes
(Talmud-style wrapping commentaries, circular text blobs, concrete
poetry) slot in as new recognizers rather than core rewrites.

## Grid Substrate

Per-page sizing:

- `rowHeight = median(fontSize) / 3`
- `colWidth  = median(glyph advance) / 2`

Each cell holds the characters whose origin falls inside it, with
a spill rule for characters that straddle cell boundaries.

Orientation clusters get their own grid. Rotated text is analyzed
in its own coordinate frame rather than forced onto the
page-aligned grid. Orientations live in separate grids but their
clumps retain page-frame positions, so cross-orientation spatial
relationships remain visible to recognizers.

The grid is a pixel-like occupancy map. It knows nothing about
paragraphs or tables.

## Clump Finding

Connected-component labelling over occupied cells. Adjacency
rules:

- **Horizontal run:** neighbouring occupied cells on the same row
  merge if the gap between them is ≤ one `colWidth`.
- **Vertical run:** rows merge if their gap is ≤ one `rowHeight`
  and their horizontal extents overlap meaningfully.
- **Diagonal / curvilinear:** relaxed adjacency for text that
  flows along a non-axis-aligned path. Deferred.

Output: a set of clumps per page, each with an occupancy mask, a
bounding hull (possibly non-rectangular), and its characters.

Filled-form text enters the substrate as ordinary `Char` events
(see `extraction.md` § Filled Forms). Form labels and values
cluster into blocks via the usual adjacency rules; no
form-specific recognizer is needed.

## Recognizers

Each recognizer inspects a clump and may emit a typed block.
First recognizer to fire with high confidence wins. Order:

1. **Ruled table.** Drawn axis-aligned rectangles cluster into a
   grid, and the grid's cells bucket the surrounding chars. Cell
   rectangles are extracted from any `re`/4-line-subpath-closed
   path — including invisible ones painted with `n` (Google Docs
   exports every table cell as such a clipping rectangle). A set
   of rectangles qualifies as a grid when ≥ 2 row bands and ≥ 2
   column bands emerge from their top-edges (Y+H) and left-edges
   (X), covering ≥ half of the (row × col) slots. Same-column
   chaining is limited to ~1 median row-height so two tables
   stacked with a heading between them stay separate. Chars
   consumed by a detected grid are removed from the clump
   pipeline so they don't double-emit.
2. **Borderless table.** Rows share ≥ 2 aligned column starts,
   tolerance proportional to `colWidth`. Prose paragraphs whose
   line-wrapping coincidentally aligns word breaks across a few
   rows can produce the same geometric pattern; the recognizer
   rejects these by requiring (a) the inter-column gutter be at
   least roughly twice a typical glyph advance and (b) no
   other clump to sit inside the candidate column layout at the
   same rows — real table rows don't have foreign content poking
   into their cells.
3. **Rotated label.** A rotated clump of **one or two lines**
   adjacent to an axis-aligned clump. The rotation is a
   typesetter's grouping gesture; the rotated clump labels the
   axis-aligned sibling. The label text becomes the first line
   (or first two lines) of the sibling's emitted block — one
   block, not a pair. A rotated title next to a table produces
   a single table block whose text reads "LABEL\n<table rows>";
   same shape for bullet panels and paragraphs. The sibling's
   block kind is preserved; only its text gains prepended lines.

   Rotated clumps of three lines or more are not labels — they
   fall through to the **Irregular block** recognizer. The 2/3
   threshold is tunable against the corpus.

4. **List.** A block whose text is a sequence of lines opening
   with a list marker (bullet glyphs `● ○ ◆ ▪ • · ・` etc., dashes
   `- * – —`, or numeric prefixes `N.` / `N)`). Promotion happens
   after paragraph detection:
   - A Paragraph whose body is majority-marker lines becomes a
     List. If the block's opening lines are non-marker
     "sub-heading" text (e.g. "誰適合成為志工？" above a Chinese
     bullet list), those lines split off into a preceding
     Paragraph and the rest becomes the List.
   - Consecutive List / marker-opening Paragraph blocks with
     matching left-edge X merge into one List. Handles layouts
     that render each bullet as its own paragraph block.
   - Singleton marker-opening Paragraphs merge into the nearest
     preceding List (within a few row-heights, left-edge within a
     few colWidths). Handles stray bullets pushed past an
     intervening block by the sorted reading-order scan.
5. **Heading.** Dominant font size exceeds the page median by
   ≥ 20%.
6. **Paragraph.** Fallback for rectangular clumps.
7. **Irregular block.** Everything else; preserves geometry for
   downstream handling. Multi-line rotated clumps land here. Text
   extraction inside the rotated frame reuses the same
   grid/clump-finding pipeline — the block is simply tagged
   `Irregular` because its orientation isn't page-axis-aligned.

New clump shapes (circular, Talmud) get new recognizers without
touching the substrate or the other recognizers.

## Caption Merging

Lists and Tables often have a lead-in that labels them —
"Melee and Throwable Weapons*" above the Melee table; "You can do
all the normal Dynamic Combat Actions while Engaged…" above the
Push/Pull list. A search indexer querying "Melee" wants the whole
weapons table to surface, not just a disembodied heading. After
block emission the analyzer folds such lead-ins into their target
list/table's `Caption` field.

Two merge passes:

1. **Paragraph lead-in.** The `Paragraph` block immediately above
   a `List`/`Table`, sharing left-edge X within ~20pt and close in
   Y, becomes that block's Caption. The Paragraph block is
   removed so callers don't double-count.
2. **Heading lead-in.** A `Heading` folds into a `List`/`Table`
   only when the list/table is the sole non-trivial block under
   it before the next heading of the same or larger font size.
   Page numbers and footer paragraphs after a claimed target are
   ignored — they don't break the "sole target" rule. A broader
   section heading like "Weapons Tables" that introduces many
   tables stays standalone; a direct-scope heading like "Melee
   and Throwable Weapons*" with one table beneath it is absorbed.

Both passes preserve geometry: CaptionChars copies over so a
match inside Caption resolves to the lead-in's on-page bbox for
PDF preview.

## Hyphen Joining at Line Breaks

PDF producers routinely break words across lines — `char-` on one
line, `acter` on the next. A naive extraction preserves the break
and tokenization sees `char` and `acter` as separate words, missing
every search for `character`. A dictionary-gated join recovers the
word.

Two cases, in priority order:

1. **Soft hyphen (U+00AD).** When a line ends with U+00AD SOFT
   HYPHEN, it is an unambiguous line-break marker the producer
   inserted. Elide the hyphen and the line break; splice the
   fragments. No dictionary lookup needed — the codepoint is the
   signal.

2. **Hyphen-minus (U+002D).** Ambiguous — this is the same
   character used for compound words (`off-the-shelf`), prefixes
   (`non-issue`), and line-break hyphens. Gate the join on a
   dictionary lookup: extract the trailing letter-run before the
   hyphen on the prior line and the leading letter-run of the next
   line, and join only if the concatenation is a known word.
   Otherwise, preserve the hyphen and the line break as written.

Elision is complete: the hyphen's bytes are removed from the
block's `Text` and its slot is removed from `Chars` — no `NoRune`
placeholder remains. A byte-range hit on the rejoined word resolves
to the union of the two source regions on their respective lines,
which is correct: the word physically spans two lines in the source.

Dictionary is the embedded English wordlist at
`internal/dict/words.txt` (~236k entries from Unix
`/usr/share/dict/words`). English-only is a known coverage
limitation; non-English documents will not receive dictionary
joins, but will still benefit from the soft-hyphen rule when the
producer marks line breaks explicitly.

## Rotated-Label Scope Rule

The label scopes the entire adjacent clump, not just the rows or
region its rotated glyphs visually overlap. If a table has
internal row grouping (a rule line, a visible gap, or another
row-divider cue), each group is already its own clump and the
label pairs with whichever clump it sits beside. The label's
vertical extent is never the scope signal; clump adjacency is.

A single rotated label alongside a table is strong evidence it
scopes the whole table, regardless of how much of the table it
visually overlaps. Two or more rotated labels alongside one table
imply per-row-group labelling — row-grouping cues must be present
to partition the table into the matching number of sub-clumps.
If they aren't, the analyzer logs the ambiguity rather than
guessing.

## Output

An ordered list of blocks per page. Each block has:

- `Kind` — one of Paragraph, Heading, Table, List, Image,
  Irregular, Salvage.
- `Text` — reading-order text, with rotated-label prefaces
  prepended where applicable.
- `BBox` — axis-aligned bounding rectangle.
- `Hull` — non-rectangular hull polygon; nil when `BBox` is
  exact.
- `FontSize` — dominant (mode) font size across the block's
  characters, weighted by character count. Mixed-size blocks
  report the size that most of the text reads as, not the
  median or the mean.
- `Chars` — per-byte character placements, aligned with `Text`
  so `Chars[i]` backs `Text[i]`. Slots for inferred whitespace
  (word spaces, line breaks) and UTF-8 continuation bytes have
  `Rune == NoRune`. Ligatures (one glyph, multiple runes in
  `Text` via ToUnicode) share a bbox across their expanded byte
  slots. This makes "given a byte range in Text, find its
  on-page bbox" a direct index, no separate mapping table.
- `Confidence` — 1.0 for clean extraction; less when the block
  comes from a salvage tier.
