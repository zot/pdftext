// CRC: crc-Analyzer.md
package analyze

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/zot/pdftext/internal/dict"
)

// tryHyphenJoin looks back at the tail of text and forward at the
// leading chars of nextRow. If the prior line ended with a
// line-break hyphen (U+00AD always; U+002D only when the joined
// word is in the dictionary), the hyphen is elided from text and
// chars and the caller skips the row separator. On no-op it
// returns the inputs unchanged.
//
// R132, R133.
func tryHyphenJoin(text []byte, chars []Character, nextRow []Character) ([]byte, []Character, bool) {
	if len(text) == 0 || len(chars) == 0 {
		return text, chars, false
	}
	r, sz := utf8.DecodeLastRune(text)
	if r != '-' && r != '\u00AD' {
		return text, chars, false
	}
	if r != '\u00AD' {
		tail := trailingWord(text[:len(text)-sz])
		head := leadingWord(nextRow)
		if tail == "" || head == "" {
			return text, chars, false
		}
		if !dict.Contains(tail + head) {
			return text, chars, false
		}
	}
	return text[:len(text)-sz], chars[:len(chars)-1], true
}

// trailingWord returns the lowercased run of letters at the end of
// text. Empty if the last rune isn't a letter.
func trailingWord(text []byte) string {
	end := len(text)
	start := end
	for start > 0 {
		r, sz := utf8.DecodeLastRune(text[:start])
		if !unicode.IsLetter(r) {
			break
		}
		start -= sz
	}
	return strings.ToLower(string(text[start:end]))
}

// leadingWord returns the lowercased run of letters at the start of
// row, stopping at the first non-letter rune OR at the first
// word-space gap (same threshold the text emitter uses to infer a
// space between chars). NFKC-normalizes so ligature glyphs (ﬁ, ﬀ)
// expand before dictionary lookup.
func leadingWord(row []Character) string {
	var sb strings.Builder
	prevEndX := -1e18
	for i, c := range row {
		if i > 0 && c.Origin.X-prevEndX > wordSpaceThreshold(c) {
			break
		}
		expanded := norm.NFKC.String(string(c.Rune))
		allLetters := true
		for _, er := range expanded {
			if !unicode.IsLetter(er) {
				allLetters = false
				break
			}
		}
		if !allLetters {
			break
		}
		sb.WriteString(expanded)
		prevEndX = c.BBox.X + c.BBox.W
	}
	return strings.ToLower(sb.String())
}
