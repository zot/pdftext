package parser

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

// Test_Tokenize_SimpleObjects — verifies R36.
func Test_Tokenize_SimpleObjects(t *testing.T) {
	src := []byte("null true false 42 3.14 (foo) <DEAD> /Name [1 2 3] <</K 1>>")
	l := newLexer(src)
	want := []tokenKind{
		tokWord, tokWord, tokWord,
		tokInt, tokReal,
		tokString, tokHexString,
		tokName,
		tokArrayStart, tokInt, tokInt, tokInt, tokArrayEnd,
		tokDictStart, tokName, tokInt, tokDictEnd,
	}
	for i, w := range want {
		got, err := l.next()
		if err != nil {
			t.Fatalf("tok %d: %v", i, err)
		}
		if got.kind != w {
			t.Errorf("tok %d: got kind %d, want %d (bytes=%q)", i, got.kind, w, got.bytes)
		}
	}
	tail, _ := l.next()
	if tail.kind != tokEOF {
		t.Errorf("expected EOF, got kind %d", tail.kind)
	}
}

// Test_Parse_ArrayAndDict — verifies R36.
func Test_Parse_ArrayAndDict(t *testing.T) {
	src := []byte("<< /Type /Page /Parent 2 0 R /Kids [4 0 R 5 0 R] >>")
	l := newLexer(src)
	obj, err := parseObject(l)
	if err != nil {
		t.Fatalf("parseObject: %v", err)
	}
	d, ok := obj.(Dict)
	if !ok {
		t.Fatalf("expected Dict, got %T", obj)
	}
	if d["Type"] != Name("Page") {
		t.Errorf("Type = %v, want Page", d["Type"])
	}
	parent, ok := d["Parent"].(Ref)
	if !ok || parent.Num != 2 {
		t.Errorf("Parent = %v, want Ref{2,0}", d["Parent"])
	}
	kids, ok := d["Kids"].(Array)
	if !ok || len(kids) != 2 {
		t.Fatalf("Kids = %v", d["Kids"])
	}
	if r0, ok := kids[0].(Ref); !ok || r0.Num != 4 {
		t.Errorf("Kids[0] = %v", kids[0])
	}
}

// Test_Parse_LiteralStringEscapes — verifies R36.
func Test_Parse_LiteralStringEscapes(t *testing.T) {
	src := []byte(`(foo\nbar\\baz\(q\) \101)`)
	l := newLexer(src)
	obj, err := parseObject(l)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	s, ok := obj.(String)
	if !ok {
		t.Fatalf("got %T", obj)
	}
	want := "foo\nbar\\baz(q) A"
	if string(s.Value) != want {
		t.Errorf("got %q, want %q", s.Value, want)
	}
}

// Test_Parse_HexString — verifies R36.
func Test_Parse_HexString(t *testing.T) {
	src := []byte("<48 656C 6C 6F>") // "Hello"
	l := newLexer(src)
	obj, err := parseObject(l)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	s, ok := obj.(String)
	if !ok || !s.Hex {
		t.Fatalf("got %T / hex=%v", obj, s.Hex)
	}
	if string(s.Value) != "Hello" {
		t.Errorf("got %q, want Hello", s.Value)
	}
}

// Test_Parse_Ref_vs_Integer — verifies R36.
func Test_Parse_Ref_vs_Integer(t *testing.T) {
	// "2 0 R" is a ref; "2 0" standalone is two integers.
	src := []byte("[2 0 R 42]")
	l := newLexer(src)
	obj, err := parseObject(l)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	a := obj.(Array)
	if len(a) != 2 {
		t.Fatalf("array len = %d, want 2", len(a))
	}
	if r, ok := a[0].(Ref); !ok || r.Num != 2 {
		t.Errorf("a[0] = %v, want Ref{2,0}", a[0])
	}
	if n, ok := a[1].(Integer); !ok || n != 42 {
		t.Errorf("a[1] = %v, want Integer(42)", a[1])
	}
}

// Test_Parse_CoverLetterFixture — verifies R46 (lenient xref recovery).
// The fixture's xref declares "0 6" but supplies only one free-entry
// row. A strict reader bails; our lenient path must scan for objects.
func Test_Parse_CoverLetterFixture(t *testing.T) {
	path := "../../testdata/salvage/cover-letter-lambda-mechanics.pdf"
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	doc, err := Parse(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	// Expect all five real objects (1..5) to appear in xref.
	for n := uint32(1); n <= 5; n++ {
		if _, ok := doc.xref.entries[n]; !ok {
			t.Errorf("missing object %d in xref", n)
		}
	}
	// /Root must resolve to the catalog.
	root, err := doc.Root()
	if err != nil {
		t.Fatalf("Root: %v", err)
	}
	if root["Type"] != Name("Catalog") {
		t.Errorf("catalog /Type = %v, want Catalog", root["Type"])
	}
	// Follow /Pages → /Kids[0] → /Contents and read the stream.
	pagesObj, err := doc.Deref(root["Pages"])
	if err != nil {
		t.Fatalf("Pages: %v", err)
	}
	pages := pagesObj.(Dict)
	kids := pages["Kids"].(Array)
	pageObj, err := doc.Deref(kids[0])
	if err != nil {
		t.Fatalf("Page: %v", err)
	}
	page := pageObj.(Dict)
	contentsObj, err := doc.Deref(page["Contents"])
	if err != nil {
		t.Fatalf("Contents: %v", err)
	}
	stream, ok := contentsObj.(Stream)
	if !ok {
		t.Fatalf("contents is not a stream: %T", contentsObj)
	}
	if !strings.Contains(string(stream.Raw), "Cover Letter - Meridian Labs") {
		t.Errorf("content stream missing anchor phrase; got %q", stream.Raw)
	}
}

// Test_Parse_Encrypted_Refused — verifies R9.
func Test_Parse_Encrypted_Refused(t *testing.T) {
	// Minimal fake PDF with an /Encrypt entry in the trailer.
	src := []byte(`%PDF-1.4
1 0 obj << /Type /Catalog >> endobj
xref
0 2
0000000000 65535 f
0000000009 00000 n
trailer << /Size 2 /Root 1 0 R /Encrypt 3 0 R >>
startxref
85
%%EOF`)
	_, err := Parse(bytes.NewReader(src), int64(len(src)))
	if err != ErrEncrypted {
		t.Fatalf("expected ErrEncrypted, got %v", err)
	}
}

// Test_Parse_PDF16_XrefStream — verifies R38 (cross-reference streams).
// The brochure is PDF 1.6 and uses xref streams.
func Test_Parse_PDF16_XrefStream(t *testing.T) {
	path := "../../testdata/cjk/20260116 國際志工申請細節 10G_直立.pdf"
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("fixture not available: %v", err)
	}
	doc, err := Parse(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(doc.xref.entries) == 0 {
		t.Fatal("xref empty after parse")
	}
	root, err := doc.Root()
	if err != nil {
		t.Fatalf("Root: %v", err)
	}
	if root["Type"] != Name("Catalog") {
		t.Errorf("catalog /Type = %v, want Catalog", root["Type"])
	}
}
