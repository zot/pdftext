// CRC: crc-Parser.md
package parser

import (
	"errors"
	"fmt"
)

type tokenKind int

const (
	tokEOF tokenKind = iota
	tokWord       // keyword or unrecognized identifier
	tokInt        // integer literal
	tokReal       // real literal
	tokString     // (...) literal string, bytes are post-escape
	tokHexString  // <...> hex string, bytes are decoded
	tokName       // /Name, bytes are post-hex-escape
	tokDictStart  // <<
	tokDictEnd    // >>
	tokArrayStart // [
	tokArrayEnd   // ]
)

type token struct {
	kind  tokenKind
	bytes []byte
	pos   int // byte offset in src where the token begins
}

// lexer tokenizes PDF syntax over a byte slice. Supports pushback
// for one-token lookahead used by the indirect-reference detector.
type lexer struct {
	src   []byte
	pos   int
	saved []token
}

func newLexer(src []byte) *lexer {
	return &lexer{src: src}
}

func (l *lexer) push(t token) {
	l.saved = append(l.saved, t)
}

func isWhitespace(b byte) bool {
	switch b {
	case ' ', '\t', '\r', '\n', '\f', 0:
		return true
	}
	return false
}

func isDelimiter(b byte) bool {
	switch b {
	case '(', ')', '<', '>', '[', ']', '{', '}', '/', '%':
		return true
	}
	return false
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

func (l *lexer) skipWhitespaceAndComments() {
	for l.pos < len(l.src) {
		b := l.src[l.pos]
		if isWhitespace(b) {
			l.pos++
			continue
		}
		if b == '%' {
			for l.pos < len(l.src) && l.src[l.pos] != '\n' && l.src[l.pos] != '\r' {
				l.pos++
			}
			continue
		}
		return
	}
}

func (l *lexer) next() (token, error) {
	if n := len(l.saved); n > 0 {
		t := l.saved[n-1]
		l.saved = l.saved[:n-1]
		return t, nil
	}
	l.skipWhitespaceAndComments()
	if l.pos >= len(l.src) {
		return token{kind: tokEOF, pos: l.pos}, nil
	}
	start := l.pos
	b := l.src[l.pos]
	switch b {
	case '<':
		if l.pos+1 < len(l.src) && l.src[l.pos+1] == '<' {
			l.pos += 2
			return token{kind: tokDictStart, pos: start}, nil
		}
		return l.hexString(start)
	case '>':
		if l.pos+1 < len(l.src) && l.src[l.pos+1] == '>' {
			l.pos += 2
			return token{kind: tokDictEnd, pos: start}, nil
		}
		return token{}, fmt.Errorf("stray '>' at offset %d", start)
	case '[':
		l.pos++
		return token{kind: tokArrayStart, pos: start}, nil
	case ']':
		l.pos++
		return token{kind: tokArrayEnd, pos: start}, nil
	case '(':
		return l.literalString(start)
	case '/':
		return l.name(start)
	}
	return l.word(start)
}

func (l *lexer) literalString(start int) (token, error) {
	l.pos++
	depth := 1
	var buf []byte
	for l.pos < len(l.src) && depth > 0 {
		b := l.src[l.pos]
		switch b {
		case '(':
			depth++
			buf = append(buf, b)
			l.pos++
		case ')':
			depth--
			if depth == 0 {
				l.pos++
				return token{kind: tokString, bytes: buf, pos: start}, nil
			}
			buf = append(buf, b)
			l.pos++
		case '\\':
			l.pos++
			if l.pos >= len(l.src) {
				return token{}, errors.New("unterminated escape in literal string")
			}
			c := l.src[l.pos]
			switch c {
			case 'n':
				buf = append(buf, '\n')
				l.pos++
			case 'r':
				buf = append(buf, '\r')
				l.pos++
			case 't':
				buf = append(buf, '\t')
				l.pos++
			case 'b':
				buf = append(buf, '\b')
				l.pos++
			case 'f':
				buf = append(buf, '\f')
				l.pos++
			case '(', ')', '\\':
				buf = append(buf, c)
				l.pos++
			case '\r':
				l.pos++
				if l.pos < len(l.src) && l.src[l.pos] == '\n' {
					l.pos++
				}
			case '\n':
				l.pos++
			case '0', '1', '2', '3', '4', '5', '6', '7':
				val := byte(c - '0')
				l.pos++
				for i := 0; i < 2 && l.pos < len(l.src); i++ {
					d := l.src[l.pos]
					if d < '0' || d > '7' {
						break
					}
					val = val*8 + (d - '0')
					l.pos++
				}
				buf = append(buf, val)
			default:
				buf = append(buf, c)
				l.pos++
			}
		default:
			buf = append(buf, b)
			l.pos++
		}
	}
	if depth != 0 {
		return token{}, errors.New("unterminated literal string")
	}
	return token{kind: tokString, bytes: buf, pos: start}, nil
}

func (l *lexer) hexString(start int) (token, error) {
	l.pos++ // consume '<'
	var buf []byte
	var nyb byte
	haveNyb := false
	for l.pos < len(l.src) {
		b := l.src[l.pos]
		if b == '>' {
			if haveNyb {
				buf = append(buf, nyb<<4)
			}
			l.pos++
			return token{kind: tokHexString, bytes: buf, pos: start}, nil
		}
		if isWhitespace(b) {
			l.pos++
			continue
		}
		v, ok := hexDigit(b)
		if !ok {
			return token{}, fmt.Errorf("invalid hex digit %q at offset %d", b, l.pos)
		}
		if haveNyb {
			buf = append(buf, (nyb<<4)|v)
			haveNyb = false
		} else {
			nyb = v
			haveNyb = true
		}
		l.pos++
	}
	return token{}, errors.New("unterminated hex string")
}

func (l *lexer) name(start int) (token, error) {
	l.pos++ // consume '/'
	var buf []byte
	for l.pos < len(l.src) {
		b := l.src[l.pos]
		if isWhitespace(b) || isDelimiter(b) {
			break
		}
		if b == '#' {
			if l.pos+2 >= len(l.src) {
				return token{}, errors.New("truncated '#' escape in name")
			}
			hi, ok1 := hexDigit(l.src[l.pos+1])
			lo, ok2 := hexDigit(l.src[l.pos+2])
			if !ok1 || !ok2 {
				return token{}, errors.New("invalid '#' escape in name")
			}
			buf = append(buf, (hi<<4)|lo)
			l.pos += 3
			continue
		}
		buf = append(buf, b)
		l.pos++
	}
	return token{kind: tokName, bytes: buf, pos: start}, nil
}

func (l *lexer) word(start int) (token, error) {
	for l.pos < len(l.src) {
		b := l.src[l.pos]
		if isWhitespace(b) || isDelimiter(b) {
			break
		}
		l.pos++
	}
	bs := l.src[start:l.pos]
	if isNumber(bs) {
		if hasDot(bs) {
			return token{kind: tokReal, bytes: bs, pos: start}, nil
		}
		return token{kind: tokInt, bytes: bs, pos: start}, nil
	}
	return token{kind: tokWord, bytes: bs, pos: start}, nil
}

func isNumber(b []byte) bool {
	if len(b) == 0 {
		return false
	}
	i := 0
	if b[0] == '+' || b[0] == '-' {
		i++
	}
	if i >= len(b) {
		return false
	}
	digits := false
	dot := false
	for ; i < len(b); i++ {
		c := b[i]
		if c >= '0' && c <= '9' {
			digits = true
			continue
		}
		if c == '.' && !dot {
			dot = true
			continue
		}
		return false
	}
	return digits
}

func hasDot(b []byte) bool {
	for _, c := range b {
		if c == '.' {
			return true
		}
	}
	return false
}
