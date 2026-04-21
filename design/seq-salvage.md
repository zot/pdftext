# seq-salvage
**Requirements:** R25, R71, R72, R73, R74, R75

Failure flow across all four tiers. Each tier yields `Block`s of the same shape; only `Confidence` and geometry fidelity degrade.

```
Doc     Parser        Salvage         Filter
 |        |              |               |
 |parse() |              |               |
 |------->|              |               |
 |        |ok (tier 0)   |               |
 |<-------|(no salvage called)           |
 |                                       |
 |  -- or page-level failure --          |
 |        |              |               |
 |        |tier1(pageBytes)              |
 |        |------------->|               |
 |        |              |scan Tj/'/"/TJ |
 |        |              |---+           |
 |        |              |<--+           |
 |        |              |Salvage Blocks |
 |        |<-------------|(Confidence<1) |
 |<-------|                              |
 |                                       |
 |  -- or structural failure --          |
 |                                       |
 |tier2(allBytes)                        |
 |-------------->|                       |
 |               |scan stream…endstream  |
 |               |---+                   |
 |               |<--+                   |
 |               |for each:              |
 |               |  decodeFilter--------->|
 |               |<----------------------|
 |               |extract text ops       |
 |               |---+                   |
 |               |<--+                   |
 |<--------------|Salvage Blocks (no page) |
 |                                       |
 |  -- or even that fails --             |
 |                                       |
 |tier3(allBytes)                        |
 |-------------->|                       |
 |               |plain-text scrape      |
 |               |---+                   |
 |               |<--+                   |
 |<--------------|one Salvage Block      |
```

In every branch the caller still iterates `Pages()` → `Blocks()` the
same way; the only observable difference is `Block.Kind == Salvage`
and `Block.Confidence < 1.0`.
