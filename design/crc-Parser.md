# Parser
**Requirements:** R9, R36, R37, R38, R45, R46

PDF tokenizer + object resolver + xref traversal. Foundational layer every other component builds on.

## Knows
- Raw PDF bytes (via `io.ReaderAt`)
- File size
- Cross-reference table (traditional or stream form)
- Indirect object cache
- Encryption dictionary presence (for refusal)

## Does
- Tokenizes PDF objects: null, bool, int, real, literal string, hex string, name, array, dict, stream, indirect reference
- Reads traditional `xref` tables
- Reads cross-reference streams (PDF 1.5+)
- Follows incremental-update chains (multiple xref sections)
- Detects `/Encrypt` entries and raises an error; does not attempt decryption
- Lenient recovery: when the xref is malformed, scans raw bytes for `N M obj` markers and reconstructs the object table

## Collaborators
- Filter: decodes stream contents during object resolution

## Sequences
- seq-open.md
- seq-salvage.md
