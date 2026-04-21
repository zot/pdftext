// CRC: crc-Parser.md
package parser

import "fmt"

// ContentOp is one PDF content-stream instruction: a list of operand
// objects followed by an operator name.
type ContentOp struct {
	Operands []Object
	Op       string
}

// ReadContent parses a decoded content-stream byte slice and calls
// visit for every operator encountered. Errors from visit abort the
// walk and are returned.
func ReadContent(src []byte, visit func(ContentOp) error) error {
	l := newLexer(src)
	var operands []Object
	for {
		tok, err := l.next()
		if err != nil {
			return err
		}
		if tok.kind == tokEOF {
			return nil
		}
		if tok.kind == tokWord {
			switch string(tok.bytes) {
			case "true":
				operands = append(operands, Bool(true))
				continue
			case "false":
				operands = append(operands, Bool(false))
				continue
			case "null":
				operands = append(operands, Null{})
				continue
			}
			op := ContentOp{Operands: operands, Op: string(tok.bytes)}
			if err := visit(op); err != nil {
				return err
			}
			operands = operands[:0]
			continue
		}
		obj, err := parseFromToken(l, tok)
		if err != nil {
			return fmt.Errorf("content stream: %w", err)
		}
		operands = append(operands, obj)
	}
}
