# CLI
**Requirements:** R128, R129, R130, R131

The `pdftext` command-line tool — a wrapper around the public `pdftext`
API for development, testing, and ad-hoc extraction. Thin by design;
every feature here is a shallow translation of a public-API call into
a format the user asked for.

## Knows
- The parsed `*Doc` for one invocation
- The selected output format and flags
- Stdin, when -verify is active

## Does
- Parse command-line flags and dispatch to the chosen mode
- Render extraction output (text / markdown / json / grid)
- Run the -verify comparison harness: tokenize stdin and
  extraction, emit set-diff with counts and Jaccard

## Collaborators
- pdftext.Doc: source of pages, blocks, chars, paths
- analyze: grid rendering for `-format grid`

## Sequences
- test-verify.md
