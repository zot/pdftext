// CRC: crc-FontDecoder.md
package font

import (
	"github.com/zot/pdftext/internal/parser"
)

// CMap is a minimal ToUnicode CMap lookup table. Supports the
// constructs typical PDF generators emit: bfchar (one-to-one
// mappings) and bfrange (consecutive-range or explicit-array
// mappings).
//
// The full PostScript CMap grammar is richer; we parse what's
// actually produced by the generators in real PDFs. Unknown
// constructs are ignored (best-effort).
type CMap struct {
	chars  map[uint32]rune
	ranges []cmapRange
}

type cmapRange struct {
	lo, hi uint32
	start  rune   // when the destination is a single rune
	codes  []rune // when the destination is an explicit array
	isArr  bool
}

// Lookup resolves a CID/glyph code to a rune.
func (c *CMap) Lookup(code uint32) (rune, bool) {
	if c == nil {
		return 0, false
	}
	if r, ok := c.chars[code]; ok {
		return r, true
	}
	for i := range c.ranges {
		r := &c.ranges[i]
		if code < r.lo || code > r.hi {
			continue
		}
		if r.isArr {
			idx := code - r.lo
			if int(idx) < len(r.codes) {
				return r.codes[idx], true
			}
			continue
		}
		return r.start + rune(code-r.lo), true
	}
	return 0, false
}

// ParseCMap parses a decoded ToUnicode CMap stream.
//
// It drives the content-stream operator walker: bfchar / bfrange
// sections accumulate operands up to the end marker, which we
// then chop into entries. We ignore cmap metadata (registry,
// ordering, codespace ranges) — we care only about the
// CID→Unicode mappings.
func ParseCMap(data []byte) (*CMap, error) {
	cmap := &CMap{chars: map[uint32]rune{}}
	err := parser.ReadContent(data, func(op parser.ContentOp) error {
		switch op.Op {
		case "endbfchar":
			for i := 0; i+1 < len(op.Operands); i += 2 {
				src, ok1 := hexCode(op.Operands[i])
				dst, ok2 := hexRune(op.Operands[i+1])
				if ok1 && ok2 {
					cmap.chars[src] = dst
				}
			}
		case "endbfrange":
			for i := 0; i+2 < len(op.Operands); i += 3 {
				lo, ok1 := hexCode(op.Operands[i])
				hi, ok2 := hexCode(op.Operands[i+1])
				if !ok1 || !ok2 {
					continue
				}
				switch t := op.Operands[i+2].(type) {
				case parser.String:
					if t.Hex {
						cmap.ranges = append(cmap.ranges, cmapRange{
							lo: lo, hi: hi, start: runeFromHex(t.Value),
						})
					}
				case parser.Array:
					codes := make([]rune, 0, len(t))
					for _, el := range t {
						if s, ok := el.(parser.String); ok && s.Hex {
							codes = append(codes, runeFromHex(s.Value))
						}
					}
					cmap.ranges = append(cmap.ranges, cmapRange{
						lo: lo, hi: hi, codes: codes, isArr: true,
					})
				}
			}
		}
		return nil
	})
	if err != nil {
		// Best-effort: return whatever we decoded before the error.
		return cmap, nil
	}
	return cmap, nil
}

func hexCode(o parser.Object) (uint32, bool) {
	s, ok := o.(parser.String)
	if !ok || !s.Hex {
		return 0, false
	}
	var code uint32
	for _, b := range s.Value {
		code = (code << 8) | uint32(b)
	}
	return code, true
}

func hexRune(o parser.Object) (rune, bool) {
	s, ok := o.(parser.String)
	if !ok || !s.Hex || len(s.Value) == 0 {
		return 0, false
	}
	return runeFromHex(s.Value), true
}

// runeFromHex interprets a byte sequence as UTF-16 big-endian code
// units and returns a single-rune representative of the destination.
//
// A single BMP code unit becomes one rune; a surrogate pair becomes
// the combined rune. Multi-code-unit destinations are the subtle
// case: PDF producers commonly map a ligature glyph (ﬀ, ﬁ, …) to
// the *decomposed* sequence "ff", "fi", … in ToUnicode. If we kept
// only the first rune, "different" would emerge as "diferent". So
// when a multi-rune destination matches a known ligature, we return
// the composed ligature codepoint — NFKC downstream then decomposes
// it into the full sequence with byte-aligned character records.
// Unknown multi-rune sequences (base + combining mark, for
// instance) still fall back to the first rune — that residual is
// tracked under O5.
func runeFromHex(b []byte) rune {
	rs := runesFromHex(b)
	switch len(rs) {
	case 0:
		return 0
	case 1:
		return rs[0]
	}
	if lig, ok := ligatureFromRunes(rs); ok {
		return lig
	}
	return rs[0]
}

// runesFromHex decodes the full UTF-16 BE sequence into its rune
// list, handling surrogate pairs.
func runesFromHex(b []byte) []rune {
	var out []rune
	for i := 0; i+1 < len(b); i += 2 {
		hi := uint16(b[i])<<8 | uint16(b[i+1])
		if hi >= 0xD800 && hi <= 0xDBFF && i+3 < len(b) {
			lo := uint16(b[i+2])<<8 | uint16(b[i+3])
			if lo >= 0xDC00 && lo <= 0xDFFF {
				out = append(out, rune(0x10000+(uint32(hi)-0xD800)*0x400+(uint32(lo)-0xDC00)))
				i += 2
				continue
			}
		}
		out = append(out, rune(hi))
	}
	if len(b)%2 == 1 {
		out = append(out, rune(b[len(b)-1]))
	}
	return out
}

// ligatureFromRunes reverses the NFKC decomposition for the Latin
// ligatures PDF producers commonly emit as multi-rune ToUnicode
// destinations. Returning the ligature codepoint lets the existing
// NFKC path in the analyzer handle the decomposition with correct
// byte-alignment for every expanded rune.
func ligatureFromRunes(rs []rune) (rune, bool) {
	switch string(rs) {
	case "ff":
		return '\uFB00', true
	case "fi":
		return '\uFB01', true
	case "fl":
		return '\uFB02', true
	case "ffi":
		return '\uFB03', true
	case "ffl":
		return '\uFB04', true
	case "\u017Ft": // ſt
		return '\uFB05', true
	case "st":
		return '\uFB06', true
	}
	return 0, false
}
