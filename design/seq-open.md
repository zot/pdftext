# seq-open
**Requirements:** R9, R26, R27, R36, R37, R38, R45, R46

Caller opens a PDF; Parser resolves xref and page tree; Doc returns.

```
Caller    Doc       Parser     Filter     PageTree
  |         |          |          |          |
  |Open(r,  |          |          |          |
  | size)   |          |          |          |
  |-------->|          |          |          |
  |         |new(r,sz) |          |          |
  |         |--------->|          |          |
  |         |          |readXref  |          |
  |         |          |---+      |          |
  |         |          |<--+ ok?  |          |
  |         |          |          |          |
  |         |          |if bad:   |          |
  |         |          | lenient  |          |
  |         |          |---+      |          |
  |         |          |<--+      |          |
  |         |          |          |          |
  |         |          |/Encrypt? |          |
  |         |          |---+      |          |
  |         |          |<--+ yes→ err         |
  |         |<---------| err      |          |
  |<--------|nil,err   |          |          |
  |         |          |          |          |
  |         |loadPages |          |          |
  |         |----------|--------->|load root |
  |         |          |resolveStream        |
  |         |          |--------->|          |
  |         |          |<---------|          |
  |         |          |          |          |
  |         |<---------|-------------------(tree)
  |<--------|(*Doc,nil)|          |          |
```

Caller receives an open `*Doc` ready for `Pages()`, or an error when
the PDF is encrypted or structurally unrecoverable.
