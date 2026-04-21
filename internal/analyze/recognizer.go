// CRC: crc-Recognizer.md | Seq: seq-rotated-label.md
package analyze

// Recognizer classifies a Clump into a typed block. Concrete
// recognizers live in recognizers.go.
//
// Dispatch order (first high-confidence match wins):
//  1. RuledTable
//  2. BorderlessTable
//  3. RotatedLabel  (1-2 line rotated clump adjacent to axis-aligned)
//  4. Heading
//  5. Paragraph
//  6. Irregular    (fallback, incl. 3+ line rotated clumps)
//
// TODO.
type Recognizer interface {
	Name() string
}
