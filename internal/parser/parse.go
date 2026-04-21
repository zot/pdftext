// CRC: crc-Parser.md
package parser

import (
	"fmt"
	"io"
	"strconv"
)

// parseObject reads one Object from the lexer.
func parseObject(l *lexer) (Object, error) {
	tok, err := l.next()
	if err != nil {
		return nil, err
	}
	return parseFromToken(l, tok)
}

func parseFromToken(l *lexer, tok token) (Object, error) {
	switch tok.kind {
	case tokEOF:
		return nil, io.EOF
	case tokWord:
		switch string(tok.bytes) {
		case "null":
			return Null{}, nil
		case "true":
			return Bool(true), nil
		case "false":
			return Bool(false), nil
		default:
			return nil, fmt.Errorf("unexpected keyword %q at offset %d", tok.bytes, tok.pos)
		}
	case tokInt:
		n, err := strconv.ParseInt(string(tok.bytes), 10, 64)
		if err != nil {
			return nil, fmt.Errorf("bad integer %q at offset %d: %w", tok.bytes, tok.pos, err)
		}
		return maybeRef(l, Integer(n))
	case tokReal:
		f, err := strconv.ParseFloat(string(tok.bytes), 64)
		if err != nil {
			return nil, fmt.Errorf("bad real %q at offset %d: %w", tok.bytes, tok.pos, err)
		}
		return Real(f), nil
	case tokString:
		return String{Value: append([]byte(nil), tok.bytes...)}, nil
	case tokHexString:
		return String{Value: append([]byte(nil), tok.bytes...), Hex: true}, nil
	case tokName:
		return Name(string(tok.bytes)), nil
	case tokArrayStart:
		return parseArray(l)
	case tokDictStart:
		return parseDict(l)
	}
	return nil, fmt.Errorf("unexpected token kind %d at offset %d", tok.kind, tok.pos)
}

// maybeRef peeks two tokens ahead to recognise the "N M R" indirect
// reference form. If the lookahead doesn't match, both tokens are
// pushed back and the original integer is returned.
func maybeRef(l *lexer, first Integer) (Object, error) {
	t1, err := l.next()
	if err != nil {
		return first, nil
	}
	if t1.kind != tokInt {
		l.push(t1)
		return first, nil
	}
	t2, err := l.next()
	if err != nil {
		l.push(t1)
		return first, nil
	}
	if t2.kind == tokWord && string(t2.bytes) == "R" {
		gen, perr := strconv.ParseInt(string(t1.bytes), 10, 64)
		if perr != nil {
			l.push(t2)
			l.push(t1)
			return first, nil
		}
		return Ref{Num: uint32(first), Gen: uint16(gen)}, nil
	}
	l.push(t2)
	l.push(t1)
	return first, nil
}

func parseArray(l *lexer) (Array, error) {
	var a Array
	for {
		tok, err := l.next()
		if err != nil {
			return nil, err
		}
		if tok.kind == tokArrayEnd {
			return a, nil
		}
		if tok.kind == tokEOF {
			return nil, fmt.Errorf("unterminated array")
		}
		val, err := parseFromToken(l, tok)
		if err != nil {
			return nil, err
		}
		a = append(a, val)
	}
}

func parseDict(l *lexer) (Dict, error) {
	d := Dict{}
	for {
		tok, err := l.next()
		if err != nil {
			return nil, err
		}
		if tok.kind == tokDictEnd {
			return d, nil
		}
		if tok.kind == tokEOF {
			return nil, fmt.Errorf("unterminated dict")
		}
		if tok.kind != tokName {
			return nil, fmt.Errorf("expected name in dict at offset %d, got token kind %d", tok.pos, tok.kind)
		}
		key := Name(string(tok.bytes))
		val, err := parseObject(l)
		if err != nil {
			return nil, err
		}
		d[key] = val
	}
}

// parseObjectDef reads an object definition starting at l.pos, which
// should point at or just before an "N G obj" sequence. Returns the
// contained object, the stream raw bytes when present, and the number
// of bytes consumed from l.pos.
//
// For a stream object, the returned Object is a Stream whose Raw field
// holds the still-encoded bytes between "stream\n" and "endstream".
func parseObjectDef(l *lexer) (Object, error) {
	// Expect: INT INT "obj"
	t1, err := l.next()
	if err != nil {
		return nil, err
	}
	if t1.kind != tokInt {
		return nil, fmt.Errorf("object def: expected integer at offset %d", t1.pos)
	}
	t2, err := l.next()
	if err != nil {
		return nil, err
	}
	if t2.kind != tokInt {
		return nil, fmt.Errorf("object def: expected gen integer at offset %d", t2.pos)
	}
	t3, err := l.next()
	if err != nil {
		return nil, err
	}
	if t3.kind != tokWord || string(t3.bytes) != "obj" {
		return nil, fmt.Errorf("object def: expected 'obj' at offset %d", t3.pos)
	}

	obj, err := parseObject(l)
	if err != nil {
		return nil, err
	}

	// If next word is "stream", the object is a Stream whose dict is obj.
	peek, err := l.next()
	if err == nil && peek.kind == tokWord && string(peek.bytes) == "stream" {
		dict, ok := obj.(Dict)
		if !ok {
			return nil, fmt.Errorf("stream requires a dict preamble at offset %d", peek.pos)
		}
		// Skip the EOL after "stream": either \n or \r\n.
		if l.pos < len(l.src) && l.src[l.pos] == '\r' {
			l.pos++
		}
		if l.pos < len(l.src) && l.src[l.pos] == '\n' {
			l.pos++
		}
		length := int64(-1)
		if v, ok := dict["Length"]; ok {
			if n, ok := IntValue(v); ok {
				length = n
			}
		}
		var raw []byte
		if length >= 0 && int64(l.pos)+length <= int64(len(l.src)) {
			raw = append([]byte(nil), l.src[l.pos:l.pos+int(length)]...)
			l.pos += int(length)
		} else {
			// Fall back to scanning for "endstream".
			end := findEndstream(l.src, l.pos)
			if end < 0 {
				return nil, fmt.Errorf("no endstream after stream at offset %d", l.pos)
			}
			// Trim trailing newline before endstream.
			trim := end
			for trim > l.pos && (l.src[trim-1] == '\n' || l.src[trim-1] == '\r') {
				trim--
			}
			raw = append([]byte(nil), l.src[l.pos:trim]...)
			l.pos = end
		}
		// Expect "endstream" (best effort).
		_, _ = l.next() // consume "endstream" if present
		return Stream{Dict: dict, Raw: raw}, nil
	}
	// Not a stream. Push the peeked token back (unless it was "endobj").
	if peek.kind == tokWord && string(peek.bytes) == "endobj" {
		return obj, nil
	}
	l.push(peek)
	return obj, nil
}

func findEndstream(src []byte, from int) int {
	const tag = "endstream"
	for i := from; i+len(tag) <= len(src); i++ {
		if string(src[i:i+len(tag)]) == tag {
			return i
		}
	}
	return -1
}
