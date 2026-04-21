# Filter
**Requirements:** R39, R40, R41, R42, R43, R44

Decode PDF stream filters. Stateless transformers composed into filter chains.

## Knows
- Supported decode filters: FlateDecode, ASCIIHexDecode, ASCII85Decode, LZWDecode, RunLengthDecode
- Pass-through policy for DCTDecode and CCITTFaxDecode

## Does
- Given a filter-chain declaration and encoded bytes, returns decoded bytes
- For pass-through filters (DCT, CCITTFax), returns encoded bytes wrapped with a marker so consumers don't mistake them for decoded

## Collaborators
- Parser: invoked during stream object resolution

## Sequences
- seq-open.md
- seq-salvage.md
