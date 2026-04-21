// CRC: crc-Parser.md | Seq: seq-open.md, seq-salvage.md
package parser

import (
	"errors"
	"fmt"
	"io"
)

// ErrEncrypted is returned when the PDF carries an /Encrypt entry.
// pdftext refuses encrypted PDFs without attempting decryption.
var ErrEncrypted = errors.New("parser: encrypted PDFs are not supported")

// Document is a parsed PDF's object graph with lazy indirect-reference
// resolution.
type Document struct {
	src   []byte
	xref  *xref
	cache map[Ref]Object
}

// Parse reads a PDF from r into a Document. Handles traditional xref,
// cross-reference streams, incremental updates, and lenient recovery
// for malformed xref tables. Returns ErrEncrypted if the PDF is
// encrypted (plaintext store-out policy; see spec R9).
func Parse(r io.ReaderAt, size int64) (*Document, error) {
	src := make([]byte, size)
	n, err := r.ReadAt(src, 0)
	if err != nil && err != io.EOF {
		return nil, fmt.Errorf("read: %w", err)
	}
	src = src[:n]
	x, xerr := readXref(src)
	if xerr != nil {
		return nil, xerr
	}
	if x.trailer != nil {
		if _, enc := x.trailer["Encrypt"]; enc {
			return nil, ErrEncrypted
		}
	}
	return &Document{src: src, xref: x, cache: map[Ref]Object{}}, nil
}

// Trailer returns the PDF's trailer dictionary. May be nil when only
// lenient recovery produced the object table and the trailer keyword
// was missing.
func (d *Document) Trailer() Dict {
	return d.xref.trailer
}

// Root returns the document catalog, following /Root from the trailer.
func (d *Document) Root() (Dict, error) {
	if d.xref.trailer == nil {
		return nil, fmt.Errorf("no trailer available")
	}
	root, ok := d.xref.trailer["Root"]
	if !ok {
		return nil, fmt.Errorf("trailer missing /Root")
	}
	obj, err := d.Deref(root)
	if err != nil {
		return nil, err
	}
	dict, ok := obj.(Dict)
	if !ok {
		return nil, fmt.Errorf("/Root is not a dictionary")
	}
	return dict, nil
}

// Resolve looks up an indirect reference and returns the target
// object. Returns Null{} for unknown objects (the PDF spec permits
// this and some malformed files rely on it).
func (d *Document) Resolve(ref Ref) (Object, error) {
	if cached, ok := d.cache[ref]; ok {
		return cached, nil
	}
	ent, ok := d.xref.entries[ref.Num]
	if !ok || !ent.inUse {
		return Null{}, nil
	}
	if ent.compressed {
		obj, err := d.resolveCompressed(ref, ent)
		if err != nil {
			return nil, err
		}
		d.cache[ref] = obj
		return obj, nil
	}
	if ent.offset >= uint64(len(d.src)) {
		return Null{}, nil
	}
	l := newLexer(d.src)
	l.pos = int(ent.offset)
	obj, err := parseObjectDef(l)
	if err != nil {
		return nil, fmt.Errorf("resolve %d %d R: %w", ref.Num, ref.Gen, err)
	}
	d.cache[ref] = obj
	return obj, nil
}

// Deref resolves an Object that may be a Ref into a concrete object.
// Non-Ref objects pass through unchanged.
func (d *Document) Deref(o Object) (Object, error) {
	seen := map[Ref]bool{}
	for {
		ref, isRef := o.(Ref)
		if !isRef {
			return o, nil
		}
		if seen[ref] {
			return Null{}, nil
		}
		seen[ref] = true
		next, err := d.Resolve(ref)
		if err != nil {
			return nil, err
		}
		o = next
	}
}

// resolveCompressed extracts an object that lives inside an object
// stream (type-2 xref entry). The object stream is itself an indirect
// stream object whose decoded bytes begin with a header of pairs
// (objNum, offsetWithinData) repeated /N times, then /First bytes in
// is the payload.
func (d *Document) resolveCompressed(ref Ref, ent xrefEntry) (Object, error) {
	streamRef := Ref{Num: ent.streamNum, Gen: 0}
	obj, err := d.Resolve(streamRef)
	if err != nil {
		return nil, err
	}
	stream, ok := obj.(Stream)
	if !ok {
		return nil, fmt.Errorf("compressed object %d points to non-stream %d", ref.Num, ent.streamNum)
	}
	data, err := DecodeStream(stream)
	if err != nil {
		return nil, fmt.Errorf("compressed object stream: %w", err)
	}
	count, ok := IntValue(stream.Dict["N"])
	if !ok {
		return nil, fmt.Errorf("object stream missing /N")
	}
	first, ok := IntValue(stream.Dict["First"])
	if !ok {
		return nil, fmt.Errorf("object stream missing /First")
	}
	// Read N pairs (objNum objOffset) from the start of data.
	header := data[:first]
	payload := data[first:]
	lx := newLexer(header)
	offsets := make([]int64, count)
	objNums := make([]uint32, count)
	for i := int64(0); i < count; i++ {
		t1, err := lx.next()
		if err != nil || t1.kind != tokInt {
			return nil, fmt.Errorf("bad object-stream header at entry %d", i)
		}
		t2, err := lx.next()
		if err != nil || t2.kind != tokInt {
			return nil, fmt.Errorf("bad object-stream header at entry %d", i)
		}
		num, _ := parseInt(t1.bytes)
		off, _ := parseInt(t2.bytes)
		objNums[i] = uint32(num)
		offsets[i] = off
	}
	for i, num := range objNums {
		if num == ref.Num {
			lp := newLexer(payload)
			lp.pos = int(offsets[i])
			return parseObject(lp)
		}
	}
	return Null{}, nil
}

func parseInt(b []byte) (int64, error) {
	var v int64
	neg := false
	i := 0
	if len(b) > 0 && (b[0] == '+' || b[0] == '-') {
		if b[0] == '-' {
			neg = true
		}
		i = 1
	}
	for ; i < len(b); i++ {
		c := b[i]
		if c < '0' || c > '9' {
			return 0, fmt.Errorf("bad int %q", b)
		}
		v = v*10 + int64(c-'0')
	}
	if neg {
		v = -v
	}
	return v, nil
}
