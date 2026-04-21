# seq-page-extract
**Requirements:** R30, R31, R32, R33, R54, R55, R56, R57, R58, R60, R61, R62, R63, R64, R66, R67, R76, R77, R78, R81, R82, R85, R86, R87, R90, R91, R92

Caller asks for `Blocks()` on a Page; ContentStream runs; Analyzer and Recognizer produce blocks.

```
Caller  Page  ContentStream  FontDec  Clipper  FormReader  Analyzer  Recognizer
  |      |         |            |       |          |          |           |
 Blocks()|         |            |       |          |          |           |
  |----->|         |            |       |          |          |           |
  |      |run()    |            |       |          |          |           |
  |      |-------->|            |       |          |          |           |
  |      |         |for each op |       |          |          |           |
  |      |         |  Tj/TJ     |       |          |          |           |
  |      |         |-[glyph]--->|       |          |          |           |
  |      |         |<-rune,adv--|       |          |          |           |
  |      |         |            |       |          |          |           |
  |      |         |testClip(bb)|       |          |          |           |
  |      |         |-------------------->|         |          |           |
  |      |         |<-- accept ---------|          |          |           |
  |      |         |                                                      |
  |      |         |W/W* → pushClip ---->|         |          |           |
  |      |         |                                                      |
  |      |         |widgets ------------------------>|        |           |
  |      |         |<--- synth chars or /AP stream --|        |           |
  |      |         |                                                      |
  |      |         |m,l,c,re,S,f → DrawnPath                              |
  |      |         |Do(image)    → ImageBox                               |
  |      |<--------|chars,paths,imageBoxes                                |
  |      |                                                                |
  |      |analyze(chars,paths,images) --------------->|                   |
  |      |                                            |buildGrid          |
  |      |                                            |---+ rowH,colW     |
  |      |                                            |<--+               |
  |      |                                            |findClumps         |
  |      |                                            |---+ per orient    |
  |      |                                            |<--+               |
  |      |                                            |per clump:         |
  |      |                                            |------------------>|
  |      |                                            |<-- BlockKind -----|
  |      |                                            |                   |
  |      |<-------------------------------------------|[]Block            |
  |<-----|[]Block                                                         |
```
