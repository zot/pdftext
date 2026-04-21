// CRC: crc-FontDecoder.md
package font

import "github.com/zot/pdftext/internal/parser"

// winAnsiToRune returns the Unicode rune for a WinAnsi byte code.
// Covers ASCII plus the common Windows-1252-like code points in 0x80–0xFF.
func winAnsiToRune(c byte) rune {
	if c < 0x80 {
		return rune(c)
	}
	r := winAnsi[c-0x80]
	if r == 0 {
		return rune(c)
	}
	return r
}

// WinAnsi (Windows-1252) mapping for 0x80..0xFF. 0 means "undefined".
var winAnsi = [128]rune{
	0x20AC, 0, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021,
	0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0, 0x017D, 0,
	0, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014,
	0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0, 0x017E, 0x0178,
	0x00A0, 0x00A1, 0x00A2, 0x00A3, 0x00A4, 0x00A5, 0x00A6, 0x00A7,
	0x00A8, 0x00A9, 0x00AA, 0x00AB, 0x00AC, 0x00AD, 0x00AE, 0x00AF,
	0x00B0, 0x00B1, 0x00B2, 0x00B3, 0x00B4, 0x00B5, 0x00B6, 0x00B7,
	0x00B8, 0x00B9, 0x00BA, 0x00BB, 0x00BC, 0x00BD, 0x00BE, 0x00BF,
	0x00C0, 0x00C1, 0x00C2, 0x00C3, 0x00C4, 0x00C5, 0x00C6, 0x00C7,
	0x00C8, 0x00C9, 0x00CA, 0x00CB, 0x00CC, 0x00CD, 0x00CE, 0x00CF,
	0x00D0, 0x00D1, 0x00D2, 0x00D3, 0x00D4, 0x00D5, 0x00D6, 0x00D7,
	0x00D8, 0x00D9, 0x00DA, 0x00DB, 0x00DC, 0x00DD, 0x00DE, 0x00DF,
	0x00E0, 0x00E1, 0x00E2, 0x00E3, 0x00E4, 0x00E5, 0x00E6, 0x00E7,
	0x00E8, 0x00E9, 0x00EA, 0x00EB, 0x00EC, 0x00ED, 0x00EE, 0x00EF,
	0x00F0, 0x00F1, 0x00F2, 0x00F3, 0x00F4, 0x00F5, 0x00F6, 0x00F7,
	0x00F8, 0x00F9, 0x00FA, 0x00FB, 0x00FC, 0x00FD, 0x00FE, 0x00FF,
}

// macRomanToRune: stub. For ASCII, same as WinAnsi. Latin-1
// extensions differ; we can flesh out when a real document demands it.
func macRomanToRune(c byte) rune {
	if c < 0x80 {
		return rune(c)
	}
	return rune(c)
}

// standardToRune: Adobe StandardEncoding. For ASCII, matches identity.
// Non-ASCII ranges differ from WinAnsi but are rarely seen in modern
// PDFs. Stub falls through.
func standardToRune(c byte) rune {
	if c < 0x80 {
		return rune(c)
	}
	return rune(c)
}

// glyphNameToRune maps Adobe glyph names to Unicode runes. Supports
// the common subset; returns (0, false) for unknown names.
func glyphNameToRune(name string) (rune, bool) {
	if r, ok := glyphNames[name]; ok {
		return r, true
	}
	// Adobe's /uniXXXX or /uXXXXXX convention
	if len(name) == 7 && name[:3] == "uni" {
		var r rune
		for _, c := range name[3:] {
			d, ok := hexDigit(byte(c))
			if !ok {
				return 0, false
			}
			r = (r << 4) | rune(d)
		}
		return r, true
	}
	return 0, false
}

func hexDigit(b byte) (byte, bool) {
	switch {
	case b >= '0' && b <= '9':
		return b - '0', true
	case b >= 'a' && b <= 'f':
		return b - 'a' + 10, true
	case b >= 'A' && b <= 'F':
		return b - 'A' + 10, true
	}
	return 0, false
}

// glyphNames is a subset of the Adobe Glyph List (AGL). Enough to
// cover typical Latin font /Differences; expand as corpora demand.
var glyphNames = map[string]rune{
	"space": 0x20, "exclam": 0x21, "quotedbl": 0x22, "numbersign": 0x23,
	"dollar": 0x24, "percent": 0x25, "ampersand": 0x26, "quoteright": 0x2019,
	"parenleft": 0x28, "parenright": 0x29, "asterisk": 0x2A, "plus": 0x2B,
	"comma": 0x2C, "hyphen": 0x2D, "period": 0x2E, "slash": 0x2F,
	"zero": 0x30, "one": 0x31, "two": 0x32, "three": 0x33, "four": 0x34,
	"five": 0x35, "six": 0x36, "seven": 0x37, "eight": 0x38, "nine": 0x39,
	"colon": 0x3A, "semicolon": 0x3B, "less": 0x3C, "equal": 0x3D, "greater": 0x3E,
	"question": 0x3F, "at": 0x40,
	"A": 0x41, "B": 0x42, "C": 0x43, "D": 0x44, "E": 0x45, "F": 0x46,
	"G": 0x47, "H": 0x48, "I": 0x49, "J": 0x4A, "K": 0x4B, "L": 0x4C,
	"M": 0x4D, "N": 0x4E, "O": 0x4F, "P": 0x50, "Q": 0x51, "R": 0x52,
	"S": 0x53, "T": 0x54, "U": 0x55, "V": 0x56, "W": 0x57, "X": 0x58,
	"Y": 0x59, "Z": 0x5A,
	"bracketleft": 0x5B, "backslash": 0x5C, "bracketright": 0x5D,
	"asciicircum": 0x5E, "underscore": 0x5F, "quoteleft": 0x2018,
	"a": 0x61, "b": 0x62, "c": 0x63, "d": 0x64, "e": 0x65, "f": 0x66,
	"g": 0x67, "h": 0x68, "i": 0x69, "j": 0x6A, "k": 0x6B, "l": 0x6C,
	"m": 0x6D, "n": 0x6E, "o": 0x6F, "p": 0x70, "q": 0x71, "r": 0x72,
	"s": 0x73, "t": 0x74, "u": 0x75, "v": 0x76, "w": 0x77, "x": 0x78,
	"y": 0x79, "z": 0x7A,
	"braceleft": 0x7B, "bar": 0x7C, "braceright": 0x7D, "asciitilde": 0x7E,
	"nbspace": 0xA0, "exclamdown": 0xA1, "cent": 0xA2, "sterling": 0xA3,
	"yen": 0xA5, "section": 0xA7, "copyright": 0xA9, "registered": 0xAE,
	"trademark": 0x2122, "endash": 0x2013, "emdash": 0x2014,
	"bullet": 0x2022, "ellipsis": 0x2026, "Euro": 0x20AC,
}

// standard14Widths returns the per-glyph-code widths (in 1/1000 em)
// for the PDF standard 14 fonts. The result is a sparse map keyed by
// byte code assuming WinAnsi layout for Latin fonts.
func standard14Widths(name parser.Name) map[uint32]float64 {
	// Per-font table. For non-standard fonts, callers fall back to MissingWidth.
	switch name {
	case "Helvetica", "Helvetica-Bold", "Helvetica-Oblique", "Helvetica-BoldOblique":
		return helveticaWidths
	case "Times-Roman", "Times-Bold", "Times-Italic", "Times-BoldItalic":
		return timesWidths
	case "Courier", "Courier-Bold", "Courier-Oblique", "Courier-BoldOblique":
		return courierWidths
	}
	return nil
}

// Widths excerpted from Adobe's Standard 14 AFMs. Covers the WinAnsi
// printable ASCII range. Bytes not in the map default to MissingWidth.
// These are exact for the "Regular" face and close for the bold/italic
// variants — sufficient for text extraction; layout-critical uses
// should read real AFM data.
var helveticaWidths = baseLatinWidths(
	"!\"#$%&'()*+,-./0123456789:;<=>?@ABCDEFGHIJKLMNOPQRSTUVWXYZ[\\]^_`abcdefghijklmnopqrstuvwxyz{|}~",
	[]int{278, 355, 556, 556, 889, 667, 191, 333, 333, 389, 584, 278, 333, 278, 278,
		556, 556, 556, 556, 556, 556, 556, 556, 556, 556, 278, 278, 584, 584, 584,
		556, 1015,
		667, 667, 722, 722, 667, 611, 778, 722, 278, 500, 667, 556, 833, 722, 778,
		667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611,
		278, 278, 278, 469, 556, 222,
		556, 556, 500, 556, 556, 278, 556, 556, 222, 222, 500, 222, 833, 556, 556,
		556, 556, 333, 500, 278, 556, 500, 722, 500, 500, 500,
		334, 260, 334, 584},
	278, // space
)

var timesWidths = baseLatinWidths(
	"!\"#$%&'()*+,-./0123456789:;<=>?@ABCDEFGHIJKLMNOPQRSTUVWXYZ[\\]^_`abcdefghijklmnopqrstuvwxyz{|}~",
	[]int{333, 408, 500, 500, 833, 778, 180, 333, 333, 500, 564, 250, 333, 250, 278,
		500, 500, 500, 500, 500, 500, 500, 500, 500, 500, 278, 278, 564, 564, 564,
		444, 921,
		722, 667, 667, 722, 611, 556, 722, 722, 333, 389, 722, 611, 889, 722, 722,
		556, 722, 667, 556, 611, 722, 722, 944, 722, 722, 611,
		333, 278, 333, 469, 500, 333,
		444, 500, 444, 500, 444, 333, 500, 500, 278, 278, 500, 278, 778, 500, 500,
		500, 500, 333, 389, 278, 500, 500, 722, 500, 500, 444,
		480, 200, 480, 541},
	250,
)

var courierWidths = allSameWidth(600)

func baseLatinWidths(chars string, widths []int, spaceWidth float64) map[uint32]float64 {
	m := map[uint32]float64{0x20: spaceWidth}
	if len(chars) != len(widths) {
		// Prefer silent mismatch → all defaults; widths table mismatch
		// is a build-time bug that tests catch.
		return m
	}
	for i, c := range []byte(chars) {
		m[uint32(c)] = float64(widths[i])
	}
	return m
}

func allSameWidth(w float64) map[uint32]float64 {
	m := map[uint32]float64{}
	for c := uint32(0x20); c < 0x80; c++ {
		m[c] = w
	}
	return m
}
