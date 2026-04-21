// CRC: crc-Parser.md
package parser

// Object is any PDF value. All concrete object types implement it.
type Object interface {
	isObject()
}

type Null struct{}

func (Null) isObject() {}

type Bool bool

func (Bool) isObject() {}

type Integer int64

func (Integer) isObject() {}

type Real float64

func (Real) isObject() {}

// String is a PDF string. Value holds the decoded bytes (after
// escape processing). Hex is true when the source form was <...>.
type String struct {
	Value []byte
	Hex   bool
}

func (String) isObject() {}

// Name is a PDF name object. Stored without the leading '/'.
type Name string

func (Name) isObject() {}

type Array []Object

func (Array) isObject() {}

type Dict map[Name]Object

func (Dict) isObject() {}

// Stream is a PDF stream: a dictionary plus the raw (still-encoded)
// bytes. Decode via Decode using Dict["Filter"] and Dict["DecodeParms"].
type Stream struct {
	Dict Dict
	Raw  []byte
}

func (Stream) isObject() {}

// Ref is an indirect reference.
type Ref struct {
	Num uint32
	Gen uint16
}

func (Ref) isObject() {}

// IntValue returns an integer-valued Object as int64, plus ok.
func IntValue(o Object) (int64, bool) {
	switch v := o.(type) {
	case Integer:
		return int64(v), true
	case Real:
		return int64(v), true
	}
	return 0, false
}

// DictOf returns a Dict-valued Object plus ok.
func DictOf(o Object) (Dict, bool) {
	d, ok := o.(Dict)
	return d, ok
}

// NameOf returns a Name-valued Object plus ok.
func NameOf(o Object) (Name, bool) {
	n, ok := o.(Name)
	return n, ok
}
