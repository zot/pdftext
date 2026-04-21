// CRC: crc-Parser.md
package parser

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strconv"
)

// xrefEntry describes one object's location in the PDF body.
type xrefEntry struct {
	offset     uint64 // byte offset in src (for uncompressed)
	gen        uint16
	inUse      bool
	compressed bool
	streamNum  uint32 // object stream containing this object (when compressed)
	streamIdx  uint16 // index within the object stream
}

// xref holds a resolved cross-reference table plus the trailer dict.
type xref struct {
	entries map[uint32]xrefEntry
	trailer Dict
}

// readXref builds an xref from the PDF bytes. It tries, in order:
//  1. Follow startxref → parse xref (traditional or stream form).
//  2. Follow /Prev chain for incremental updates.
//  3. On any failure or obvious incompleteness, lenient recovery by
//     scanning for "N M obj" markers (and locating the trailer by
//     keyword).
//
// readXref never returns a nil xref when err is nil; if the result
// came from lenient recovery it has a non-empty entries map but the
// trailer may be nil if no trailer keyword survived.
func readXref(src []byte) (*xref, error) {
	x, perr := readXrefNormal(src)
	if perr == nil && xrefLooksComplete(x) {
		return x, nil
	}
	// Fall back to lenient recovery.
	lx := lenientXref(src)
	if len(lx.entries) == 0 {
		if perr != nil {
			return nil, fmt.Errorf("xref unrecoverable: %w", perr)
		}
		return nil, fmt.Errorf("xref unrecoverable")
	}
	// Merge: the declared xref may have valid entries; prefer them for
	// objects it declared, but take lenient-scanned positions for
	// objects the declared table missed.
	if x != nil {
		for num, ent := range x.entries {
			if _, ok := lx.entries[num]; !ok {
				lx.entries[num] = ent
			}
		}
		if lx.trailer == nil {
			lx.trailer = x.trailer
		}
	}
	return lx, nil
}

func xrefLooksComplete(x *xref) bool {
	if x == nil || x.trailer == nil {
		return false
	}
	sz, ok := x.trailer["Size"]
	if !ok {
		return true // no Size declared; accept what we have
	}
	n, ok := IntValue(sz)
	if !ok {
		return true
	}
	// Size includes object 0 (free). Require at least half the declared
	// entries to be present before we trust the table.
	want := int(n) - 1 // exclude obj 0
	if want <= 0 {
		return true
	}
	return len(x.entries) >= (want+1)/2
}

// readXrefNormal reads the declared xref by following startxref and any
// /Prev chain. Populates entries and the newest trailer seen.
func readXrefNormal(src []byte) (*xref, error) {
	off, err := findStartxref(src)
	if err != nil {
		return nil, err
	}
	result := &xref{entries: map[uint32]xrefEntry{}}
	seen := map[int64]bool{}
	for {
		if seen[off] {
			break
		}
		seen[off] = true
		trailer, nextOff, err := readXrefAt(src, off, result.entries)
		if err != nil {
			return result, err
		}
		if result.trailer == nil {
			result.trailer = trailer
		}
		if nextOff <= 0 {
			break
		}
		off = nextOff
	}
	return result, nil
}

// findStartxref scans from the end of src for "startxref" then reads
// the integer on the following line.
func findStartxref(src []byte) (int64, error) {
	idx := bytes.LastIndex(src, []byte("startxref"))
	if idx < 0 {
		return 0, fmt.Errorf("no startxref marker")
	}
	l := newLexer(src)
	l.pos = idx + len("startxref")
	tok, err := l.next()
	if err != nil {
		return 0, err
	}
	if tok.kind != tokInt {
		return 0, fmt.Errorf("startxref not followed by integer at offset %d", tok.pos)
	}
	n, err := strconv.ParseInt(string(tok.bytes), 10, 64)
	if err != nil {
		return 0, err
	}
	return n, nil
}

// readXrefAt reads an xref section (traditional or stream form) at the
// given offset. Populates entries in-place (newer entries don't
// overwrite pre-existing ones, so the newest xref seen wins when this
// is called for the head first, then for each /Prev). Returns the
// trailer dict for this section and the /Prev offset if present.
func readXrefAt(src []byte, off int64, entries map[uint32]xrefEntry) (Dict, int64, error) {
	if off < 0 || off >= int64(len(src)) {
		return nil, 0, fmt.Errorf("xref offset %d out of range", off)
	}
	l := newLexer(src)
	l.pos = int(off)
	first, err := l.next()
	if err != nil {
		return nil, 0, err
	}
	// Traditional table: begins with the literal word "xref".
	if first.kind == tokWord && string(first.bytes) == "xref" {
		trailer, err := readTraditionalXref(l, entries)
		if err != nil {
			return nil, 0, err
		}
		prev := prevOffset(trailer)
		return trailer, prev, nil
	}
	// Cross-reference stream: the offset points to an object definition.
	// Push the token back so parseObjectDef sees it.
	l.push(first)
	obj, err := parseObjectDef(l)
	if err != nil {
		return nil, 0, err
	}
	stream, ok := obj.(Stream)
	if !ok {
		return nil, 0, fmt.Errorf("xref offset does not point to a stream or xref keyword")
	}
	if err := readXrefStream(stream, entries); err != nil {
		return nil, 0, err
	}
	prev := prevOffset(stream.Dict)
	return stream.Dict, prev, nil
}

func prevOffset(trailer Dict) int64 {
	if trailer == nil {
		return 0
	}
	if v, ok := trailer["Prev"]; ok {
		if n, ok := IntValue(v); ok {
			return n
		}
	}
	return 0
}

// readTraditionalXref consumes the body of a classic "xref ... trailer"
// section. Lexer is positioned just past the "xref" keyword.
func readTraditionalXref(l *lexer, entries map[uint32]xrefEntry) (Dict, error) {
	for {
		tok, err := l.next()
		if err != nil {
			return nil, err
		}
		if tok.kind == tokWord && string(tok.bytes) == "trailer" {
			td, err := parseObject(l)
			if err != nil {
				return nil, err
			}
			d, ok := td.(Dict)
			if !ok {
				return nil, fmt.Errorf("trailer is not a dict")
			}
			return d, nil
		}
		if tok.kind != tokInt {
			return nil, fmt.Errorf("expected xref subsection header at offset %d", tok.pos)
		}
		first, err := strconv.ParseInt(string(tok.bytes), 10, 64)
		if err != nil {
			return nil, err
		}
		tok2, err := l.next()
		if err != nil {
			return nil, err
		}
		if tok2.kind != tokInt {
			return nil, fmt.Errorf("expected xref subsection count at offset %d", tok2.pos)
		}
		count, err := strconv.ParseInt(string(tok2.bytes), 10, 64)
		if err != nil {
			return nil, err
		}
		// Each entry: "oooooooooo ggggg f|n" (20 bytes with EOL).
		// Use byte-level reading to skip over EOL flexibly.
		l.skipWhitespaceAndComments()
		for i := int64(0); i < count; i++ {
			if l.pos+20 > len(l.src) {
				return nil, fmt.Errorf("truncated xref entry at offset %d", l.pos)
			}
			entry := l.src[l.pos : l.pos+20]
			l.pos += 20
			// Parse the 20-byte entry "OOOOOOOOOO GGGGG f|n  "
			offBytes := entry[0:10]
			genBytes := entry[11:16]
			flag := entry[17]
			offNum, err1 := strconv.ParseUint(string(bytes.TrimSpace(offBytes)), 10, 64)
			genNum, err2 := strconv.ParseUint(string(bytes.TrimSpace(genBytes)), 10, 16)
			if err1 != nil || err2 != nil {
				// Entry couldn't be parsed; bail so the lenient path can
				// pick up.
				return nil, fmt.Errorf("malformed xref entry at offset %d", l.pos-20)
			}
			num := uint32(first) + uint32(i)
			if _, dup := entries[num]; dup {
				continue
			}
			entries[num] = xrefEntry{
				offset: offNum,
				gen:    uint16(genNum),
				inUse:  flag == 'n',
			}
		}
	}
}

// readXrefStream decodes a PDF 1.5+ cross-reference stream and populates
// entries.
func readXrefStream(s Stream, entries map[uint32]xrefEntry) error {
	// Decode stream bytes through its filter chain.
	data, err := DecodeStream(s)
	if err != nil {
		return err
	}
	// W = [w1 w2 w3]
	wArr, ok := s.Dict["W"].(Array)
	if !ok || len(wArr) < 3 {
		return fmt.Errorf("xref stream missing W array")
	}
	w := [3]int{}
	for i := 0; i < 3; i++ {
		n, ok := IntValue(wArr[i])
		if !ok {
			return fmt.Errorf("xref stream W entry %d not integer", i)
		}
		w[i] = int(n)
	}
	row := w[0] + w[1] + w[2]
	if row == 0 {
		return fmt.Errorf("xref stream W row width is zero")
	}
	// Index = [first1 count1 first2 count2 ...] or [0 Size] default.
	var ranges []int64
	if idxArr, ok := s.Dict["Index"].(Array); ok {
		for _, v := range idxArr {
			n, ok := IntValue(v)
			if !ok {
				return fmt.Errorf("xref stream Index has non-integer")
			}
			ranges = append(ranges, n)
		}
	} else {
		size, ok := IntValue(s.Dict["Size"])
		if !ok {
			return fmt.Errorf("xref stream missing Size")
		}
		ranges = []int64{0, size}
	}
	pos := 0
	for i := 0; i+1 < len(ranges); i += 2 {
		first := ranges[i]
		count := ranges[i+1]
		for j := int64(0); j < count; j++ {
			if pos+row > len(data) {
				return fmt.Errorf("xref stream truncated at row %d", j)
			}
			// Default type is 1 (uncompressed) if w[0] is 0.
			typ := uint64(1)
			if w[0] > 0 {
				typ = readBE(data[pos : pos+w[0]])
			}
			f2 := readBE(data[pos+w[0] : pos+w[0]+w[1]])
			f3 := readBE(data[pos+w[0]+w[1] : pos+row])
			pos += row
			num := uint32(first + j)
			switch typ {
			case 0:
				if _, dup := entries[num]; !dup {
					entries[num] = xrefEntry{inUse: false, gen: uint16(f3)}
				}
			case 1:
				if _, dup := entries[num]; !dup {
					entries[num] = xrefEntry{offset: f2, gen: uint16(f3), inUse: true}
				}
			case 2:
				if _, dup := entries[num]; !dup {
					entries[num] = xrefEntry{
						compressed: true,
						streamNum:  uint32(f2),
						streamIdx:  uint16(f3),
						inUse:      true,
					}
				}
			default:
				// Unknown type - skip.
			}
		}
	}
	return nil
}

func readBE(b []byte) uint64 {
	switch len(b) {
	case 0:
		return 0
	case 1:
		return uint64(b[0])
	case 2:
		return uint64(binary.BigEndian.Uint16(b))
	case 4:
		return uint64(binary.BigEndian.Uint32(b))
	case 8:
		return binary.BigEndian.Uint64(b)
	}
	var v uint64
	for _, c := range b {
		v = (v << 8) | uint64(c)
	}
	return v
}

// lenientXref scans src for "N M obj" markers and builds an xref from
// the positions found. Best-effort trailer location via the last
// "trailer" keyword.
func lenientXref(src []byte) *xref {
	x := &xref{entries: map[uint32]xrefEntry{}}
	i := 0
	for i < len(src) {
		// Advance to start of line (either at position 0 or after a newline).
		// Scan forward for the next digit.
		// Look for pattern: ^[0-9]+ [0-9]+ obj
		j := i
		for j < len(src) && src[j] >= '0' && src[j] <= '9' {
			j++
		}
		if j > i && j < len(src) && src[j] == ' ' {
			k := j + 1
			m := k
			for m < len(src) && src[m] >= '0' && src[m] <= '9' {
				m++
			}
			if m > k && m+4 <= len(src) && src[m] == ' ' &&
				src[m+1] == 'o' && src[m+2] == 'b' && src[m+3] == 'j' {
				num, _ := strconv.ParseUint(string(src[i:j]), 10, 32)
				gen, _ := strconv.ParseUint(string(src[k:m]), 10, 16)
				if _, dup := x.entries[uint32(num)]; !dup {
					x.entries[uint32(num)] = xrefEntry{
						offset: uint64(i),
						gen:    uint16(gen),
						inUse:  true,
					}
				}
				i = m + 4
				continue
			}
		}
		// Advance past next newline.
		for i < len(src) && src[i] != '\n' {
			i++
		}
		if i < len(src) {
			i++
		}
	}
	// Locate the trailer dict via the last "trailer" keyword.
	if tIdx := bytes.LastIndex(src, []byte("trailer")); tIdx >= 0 {
		l := newLexer(src)
		l.pos = tIdx + len("trailer")
		if obj, err := parseObject(l); err == nil {
			if d, ok := obj.(Dict); ok {
				x.trailer = d
			}
		}
	}
	return x
}
