// CRC: crc-Salvage.md | Seq: seq-salvage.md
package salvage

// Tier identifies the degradation strategy a recovered block came
// from. Every tier produces the same public Block shape; only
// Confidence and geometry fidelity degrade.
type Tier int

const (
	Tier0Clean Tier = iota // not invoked; clean parse owns the output
	Tier1PageFailure
	Tier2Structural
	Tier3Scrape
)

// TODO: Tier1, Tier2, Tier3 entry points.
