// CRC: crc-FontDecoder.md | Seq: seq-page-extract.md
package font

import (
	"pdftext/internal/parser"
)

// Decoder translates PDF glyph codes to Unicode runes and reports
// glyph advance in 1/1000 em. Handles Type 1, TrueType, Type 0 / CID
// (Identity-H/V + predefined CMaps), and Type 3 widths-only fonts.
type Decoder struct {
	Name        parser.Name // /BaseFont
	Subtype     parser.Name // Type1, TrueType, Type0, Type3

	encoding    encodingKind       // applies only to single-byte fonts
	differences map[byte]rune      // /Encoding /Differences
	widths      map[uint32]float64 // code → advance (1/1000 em)
	defaultW    float64
	toUnicode   *CMap              // /ToUnicode

	// Type 0 / CID additions. multiByte is true when the font's
	// Encoding makes each glyph code a 2-byte value (Identity-H/V
	// and most Adobe-defined CMaps).
	isType0   bool
	multiByte bool
}

type encodingKind int

const (
	encWinAnsi encodingKind = iota
	encMacRoman
	encStandard
	encSymbol
	encZapfDingbats
)

// FromDict constructs a Decoder from a PDF font dictionary. For
// Type 0 fonts the outer dict is used directly — descendant font
// metrics are merged automatically via the resolver callback.
func FromDict(fontDict parser.Dict, resolve func(parser.Object) (parser.Object, error)) (*Decoder, error) {
	d := &Decoder{
		encoding: encWinAnsi,
		defaultW: 500,
		widths:   map[uint32]float64{},
	}
	if bf, ok := fontDict["BaseFont"].(parser.Name); ok {
		d.Name = bf
	}
	if st, ok := fontDict["Subtype"].(parser.Name); ok {
		d.Subtype = st
	}
	switch d.Name {
	case "Symbol":
		d.encoding = encSymbol
	case "ZapfDingbats":
		d.encoding = encZapfDingbats
	}

	// Type 0 / CID handling.
	if d.Subtype == "Type0" {
		d.isType0 = true
		d.defaultW = 1000 // CID default
		if enc, ok := fontDict["Encoding"].(parser.Name); ok {
			switch enc {
			case "Identity-H", "Identity-V":
				d.multiByte = true
			default:
				// Most predefined CMaps (UniGB-UCS2-H, GB-EUC-H,
				// UniCNS-UCS2-H, etc.) are 2-byte. Treat as multi-byte
				// and fall back to ToUnicode for decoding.
				d.multiByte = true
			}
		}
		if df, ok := fontDict["DescendantFonts"].(parser.Array); ok && len(df) > 0 {
			if dObj, err := resolve(df[0]); err == nil {
				if desc, ok := dObj.(parser.Dict); ok {
					if w, ok := desc["W"].(parser.Array); ok {
						for code, width := range parseCIDWidths(w) {
							d.widths[code] = width
						}
					}
					if dw, ok := parser.IntValue(desc["DW"]); ok {
						d.defaultW = float64(dw)
					}
				}
			}
		}
	} else {
		// Single-byte font encoding handling.
		if encObj, ok := fontDict["Encoding"]; ok {
			encObj, _ = resolve(encObj)
			switch e := encObj.(type) {
			case parser.Name:
				d.encoding = encodingFromName(e)
			case parser.Dict:
				if base, ok := e["BaseEncoding"].(parser.Name); ok {
					d.encoding = encodingFromName(base)
				}
				if diffs, ok := e["Differences"].(parser.Array); ok {
					d.differences = parseDifferences(diffs)
				}
			}
		}
	}

	// /Widths array indexed from /FirstChar (single-byte fonts).
	if w, ok := fontDict["Widths"].(parser.Array); ok {
		first := int64(0)
		if fc, ok := parser.IntValue(fontDict["FirstChar"]); ok {
			first = fc
		}
		for i, wv := range w {
			if n, ok := parser.IntValue(wv); ok {
				d.widths[uint32(first)+uint32(i)] = float64(n)
			}
		}
	}
	if mw, ok := parser.IntValue(fontDict["MissingWidth"]); ok {
		d.defaultW = float64(mw)
	}

	// /ToUnicode CMap (any font type may have one).
	if tu, ok := fontDict["ToUnicode"]; ok {
		if tuObj, err := resolve(tu); err == nil {
			if stream, ok := tuObj.(parser.Stream); ok {
				if bs, err := parser.DecodeStream(stream); err == nil {
					if cmap, err := ParseCMap(bs); err == nil {
						d.toUnicode = cmap
					}
				}
			}
		}
	}

	// Standard-14 widths when no explicit /Widths was supplied.
	if !d.isType0 && len(d.widths) == 0 {
		for code, w := range standard14Widths(d.Name) {
			d.widths[code] = w
		}
	}
	return d, nil
}

// NextCode reads one glyph code from s starting at pos, returning
// (code, bytes consumed). Single-byte fonts return (s[pos], 1);
// Identity-H / predefined-CMap fonts return (bigEndian16, 2).
func (d *Decoder) NextCode(s []byte, pos int) (uint32, int) {
	if pos >= len(s) {
		return 0, 0
	}
	if d.multiByte {
		if pos+1 < len(s) {
			return uint32(s[pos])<<8 | uint32(s[pos+1]), 2
		}
		return uint32(s[pos]), 1
	}
	return uint32(s[pos]), 1
}

// Rune maps a glyph code to a Unicode rune using the resolution
// order: ToUnicode CMap → Differences → Encoding → .notdef.
// Type 0 fonts without a ToUnicode CMap return U+FFFD (replacement
// character) so missing mappings are visible in extracted text.
func (d *Decoder) Rune(code uint32) rune {
	if d.toUnicode != nil {
		if r, ok := d.toUnicode.Lookup(code); ok {
			return r
		}
	}
	if d.isType0 {
		return '\uFFFD'
	}
	if d.differences != nil {
		if r, ok := d.differences[byte(code)]; ok {
			return r
		}
	}
	switch d.encoding {
	case encWinAnsi:
		return winAnsiToRune(byte(code))
	case encMacRoman:
		return macRomanToRune(byte(code))
	case encStandard:
		return standardToRune(byte(code))
	}
	return rune(code)
}

// Advance returns the glyph advance in 1/1000 em.
func (d *Decoder) Advance(code uint32) float64 {
	if w, ok := d.widths[code]; ok {
		return w
	}
	return d.defaultW
}

// IsType0 reports whether this is a Type 0 / CID font. Used by
// callers that need to know they'll see multi-byte codes.
func (d *Decoder) IsType0() bool { return d.isType0 }

func encodingFromName(n parser.Name) encodingKind {
	switch n {
	case "WinAnsiEncoding":
		return encWinAnsi
	case "MacRomanEncoding":
		return encMacRoman
	case "StandardEncoding":
		return encStandard
	}
	return encWinAnsi
}

func parseDifferences(diffs parser.Array) map[byte]rune {
	out := map[byte]rune{}
	code := byte(0)
	for _, v := range diffs {
		switch e := v.(type) {
		case parser.Integer:
			code = byte(e)
		case parser.Real:
			code = byte(e)
		case parser.Name:
			if r, ok := glyphNameToRune(string(e)); ok {
				out[code] = r
			}
			code++
		}
	}
	return out
}

// parseCIDWidths decodes the /W array from a CIDFont. The array
// has two interleaved forms:
//
//   cid [w1 w2 w3 ...]   // successive CIDs
//   cid1 cid2 w          // CIDs in [cid1,cid2] all have width w
func parseCIDWidths(arr parser.Array) map[uint32]float64 {
	out := map[uint32]float64{}
	i := 0
	for i < len(arr) {
		first, ok := parser.IntValue(arr[i])
		if !ok {
			i++
			continue
		}
		i++
		if i >= len(arr) {
			break
		}
		switch next := arr[i].(type) {
		case parser.Array:
			for j, wv := range next {
				if wn, ok := parser.IntValue(wv); ok {
					out[uint32(first)+uint32(j)] = float64(wn)
				}
			}
			i++
		case parser.Integer:
			last := int64(next)
			i++
			if i >= len(arr) {
				break
			}
			w, _ := parser.IntValue(arr[i])
			for c := first; c <= last; c++ {
				out[uint32(c)] = float64(w)
			}
			i++
		case parser.Real:
			last := int64(next)
			i++
			if i >= len(arr) {
				break
			}
			w, _ := parser.IntValue(arr[i])
			for c := first; c <= last; c++ {
				out[uint32(c)] = float64(w)
			}
			i++
		default:
			i++
		}
	}
	return out
}
