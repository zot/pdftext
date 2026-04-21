// CRC: crc-Recognizer.md
package analyze

// Concrete recognizer implementations: RuledTable, BorderlessTable,
// RotatedLabel, Heading, Paragraph, Irregular.
//
// Rotated-label scope rules enforced here (see seq-rotated-label.md):
//   - The label scopes the entire adjacent clump, regardless of
//     how much of the clump its glyphs visually overlap.
//   - One rotated label alongside a table → whole-table scope.
//   - N >= 2 rotated labels → expect N row-grouping cues; mismatched
//     counts log the ambiguity rather than guessing.
//
// TODO.
