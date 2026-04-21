# Module
**Requirements:** R1, R2, R3, R4, R5, R6

Project configuration: Go module declaration, license, dependency policy. Not runtime code; these files exist at repository root and gate the build.

## Knows
- Go toolchain version requirement (1.22+)
- MIT license text
- Allowed dependency licenses (MIT, BSD, Apache-2.0, ISC)

## Does
- Declares the Go module `pdftext`
- Enforces a CGO-disabled, no-external-binaries build
- Audits `go.sum` at release time for license compliance
- Prefers stdlib alternatives over third-party dependencies

## Collaborators
- (infrastructure, not runtime)

## Sequences
- (none)
