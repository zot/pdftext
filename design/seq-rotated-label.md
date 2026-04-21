# seq-rotated-label
**Requirements:** R87, R88, R89, R92, R93, R94, R95, R96

A rotated clump becomes a prefix line on its adjacent sibling's block — one block, not a pair.

```
Analyzer                Recognizer
   |                        |
   |findClumps              |
   |---+                    |
   |<--+ clumps by orient.  |
   |                        |
   |for each clump c:       |
   |----------------------->|
   |                        |is c rotated?
   |                        |---+
   |                        |<--+
   |                        |
   |                        |if no: normal dispatch
   |                        |  (RuledTable/Borderless/
   |                        |   Heading/Paragraph/
   |                        |   Irregular)
   |                        |
   |                        |if yes and lines(c) <= 2:
   |                        |  find adjacent axis-
   |                        |  aligned sibling s
   |                        |---+
   |                        |<--+ s
   |                        |
   |                        |classify s normally
   |                        |---+
   |                        |<--+ s.kind
   |                        |
   |                        |prepend c.text to s.text
   |                        |kind of emitted block
   |                        |  == s.kind
   |                        |c is consumed
   |<-----------------------|block (sibling-kind)
   |
   |if yes and lines(c) >= 3:
   |----------------------->|
   |                        |emit Irregular for c
   |<-----------------------|block (Irregular)
   |
   |cardinality check for tables:
   |  1 rotated label → whole-table scope
   |  N>=2 rotated labels → require N row-grouping
   |  cues; else log ambiguity and emit one block
   |  with concatenated label preface
```
