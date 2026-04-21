package pagetree

import (
	"bytes"
	"os"
	"testing"

	"github.com/zot/pdftext/internal/parser"
)

// Test_Walk_ResourcesIsIndirect — real-world PDFs (Google Docs
// exports, among others) carry /Resources as an indirect
// reference rather than an inline dict. The walker must Deref
// that reference or the page loses its font table — every Tj
// downstream sees a nil decoder and drops its characters
// silently.
func Test_Walk_ResourcesIsIndirect(t *testing.T) {
	resourceDict := parser.Dict{
		"Font": parser.Dict{"F1": parser.Name("dummyFont")},
	}
	pageDict := parser.Dict{
		"Type":      parser.Name("Page"),
		"Resources": parser.Ref{Num: 3},
		"MediaBox":  parser.Array{parser.Integer(0), parser.Integer(0), parser.Integer(612), parser.Integer(792)},
	}
	pagesDict := parser.Dict{
		"Type": parser.Name("Pages"),
		"Kids": parser.Array{parser.Ref{Num: 2}},
	}
	r := fakeResolver{objs: map[parser.Ref]parser.Object{
		{Num: 2}: pageDict,
		{Num: 3}: resourceDict,
	}}
	var pages []Page
	if err := walk(r, pagesDict, inherit{}, &pages); err != nil {
		t.Fatalf("walk: %v", err)
	}
	if len(pages) != 1 {
		t.Fatalf("got %d pages, want 1", len(pages))
	}
	if pages[0].Resources == nil {
		t.Fatal("Resources is nil — indirect /Resources reference was not Deref'd")
	}
	if _, ok := pages[0].Resources["Font"].(parser.Dict); !ok {
		t.Errorf("Resources[\"Font\"] missing or wrong type: %T", pages[0].Resources["Font"])
	}
}

type fakeResolver struct {
	objs map[parser.Ref]parser.Object
}

func (r fakeResolver) Root() (parser.Dict, error) {
	return nil, nil
}

func (r fakeResolver) Deref(o parser.Object) (parser.Object, error) {
	if ref, ok := o.(parser.Ref); ok {
		return r.objs[ref], nil
	}
	return o, nil
}

// Test_Enumerate_CoverLetter — single-page fixture.
func Test_Enumerate_CoverLetter(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/salvage/cover-letter-lambda-mechanics.pdf")
	if err != nil {
		t.Skipf("fixture missing: %v", err)
	}
	doc, err := parser.Parse(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	pages, err := Enumerate(doc)
	if err != nil {
		t.Fatalf("Enumerate: %v", err)
	}
	if len(pages) != 1 {
		t.Fatalf("got %d pages, want 1", len(pages))
	}
	page := pages[0]
	if page.Number != 1 {
		t.Errorf("page number = %d, want 1", page.Number)
	}
	if page.Resources == nil {
		t.Error("resources not populated (expected inherited /Font)")
	}
	if page.MediaBox != [4]float64{0, 0, 612, 792} {
		t.Errorf("mediabox = %v, want [0 0 612 792]", page.MediaBox)
	}
	if page.Contents == nil {
		t.Error("contents missing")
	}
}
