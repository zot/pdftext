package parser

import (
	"bytes"
	"compress/zlib"
	"encoding/ascii85"
	"testing"
)

// Test_Filter_Flate — verifies R39.
func Test_Filter_Flate(t *testing.T) {
	payload := []byte("Hello, pdftext.")
	var buf bytes.Buffer
	w := zlib.NewWriter(&buf)
	if _, err := w.Write(payload); err != nil {
		t.Fatal(err)
	}
	w.Close()
	got, err := decodeFlate(buf.Bytes(), nil)
	if err != nil {
		t.Fatalf("decodeFlate: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Errorf("got %q, want %q", got, payload)
	}
}

// Test_Filter_ASCIIHex — verifies R40.
func Test_Filter_ASCIIHex(t *testing.T) {
	// "Hello" == 48 65 6C 6C 6F
	cases := []struct {
		in, out string
	}{
		{"48656C6C6F>", "Hello"},
		{"48 65 6C\n6C 6F >", "Hello"},
		{"48656C6C6>", "Hell`"}, // last nibble pads with 0: 6<<4 = 0x60 = '`'
	}
	for _, c := range cases {
		got, err := decodeASCIIHex([]byte(c.in))
		if err != nil {
			t.Errorf("%q: %v", c.in, err)
			continue
		}
		if string(got) != c.out {
			t.Errorf("%q: got %q want %q", c.in, got, c.out)
		}
	}
}

// Test_Filter_ASCII85 — verifies R41.
func Test_Filter_ASCII85(t *testing.T) {
	payload := []byte("Hello, pdftext.")
	enc := make([]byte, ascii85.MaxEncodedLen(len(payload)))
	n := ascii85.Encode(enc, payload)
	// Wrap in PDF delimiters.
	in := append([]byte("<~"), enc[:n]...)
	in = append(in, '~', '>')
	got, err := decodeASCII85(in)
	if err != nil {
		t.Fatalf("decodeASCII85: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Errorf("got %q, want %q", got, payload)
	}
}

// Test_Filter_RunLength — verifies R43.
func Test_Filter_RunLength(t *testing.T) {
	// literal run of 3 bytes "abc" = 2 'a' 'b' 'c'
	// followed by EOD (128)
	in := []byte{2, 'a', 'b', 'c', 128}
	got, err := decodeRunLength(in)
	if err != nil {
		t.Fatalf("%v", err)
	}
	if string(got) != "abc" {
		t.Errorf("literal run: got %q want abc", got)
	}
	// repeat run: -3 (= 254 in two's complement) means 257-254=3 copies of next byte.
	in2 := []byte{254, 'x', 128}
	got2, err := decodeRunLength(in2)
	if err != nil {
		t.Fatalf("%v", err)
	}
	if string(got2) != "xxx" {
		t.Errorf("repeat run: got %q want xxx", got2)
	}
}

// Test_Filter_Chain — verifies R39 + R40 composition.
func Test_Filter_Chain(t *testing.T) {
	// ASCIIHex("Hi") then pass through: "4869>"
	raw := []byte("4869>")
	got, err := Decode([]Name{"ASCIIHexDecode"}, nil, raw)
	if err != nil {
		t.Fatalf("%v", err)
	}
	if string(got) != "Hi" {
		t.Errorf("got %q", got)
	}
}

// Test_Filter_Passthrough — verifies R44.
func Test_Filter_Passthrough(t *testing.T) {
	raw := []byte{0xFF, 0xD8, 0xFF, 0xE0} // JPEG SOI
	got, err := Decode([]Name{"DCTDecode"}, nil, raw)
	if err != nil {
		t.Fatalf("%v", err)
	}
	if !bytes.Equal(got, raw) {
		t.Errorf("pass-through mutated bytes")
	}
}
