package cs

import (
	"testing"

	"github.com/zot/pdftext/internal/font"
	"github.com/zot/pdftext/internal/parser"
)

// Test_Matrix_Identity — Identity().Mul(m) == m.
func Test_Matrix_Identity(t *testing.T) {
	m := Matrix{A: 2, B: 0, C: 0, D: 3, E: 5, F: 7}
	if got := Identity().Mul(m); got != m {
		t.Errorf("I*m = %v, want %v", got, m)
	}
	if got := m.Mul(Identity()); got != m {
		t.Errorf("m*I = %v, want %v", got, m)
	}
}

// Test_Matrix_Translate — Translate composes as expected.
func Test_Matrix_Translate(t *testing.T) {
	tx, ty := 10.0, 20.0
	m := Translate(tx, ty)
	x, y := m.Apply(0, 0)
	if x != tx || y != ty {
		t.Errorf("translate(%v,%v) applied to (0,0) = (%v,%v)", tx, ty, x, y)
	}
	// Composition: translate(3,4) then translate(5,6) = translate(8,10)
	combo := Translate(3, 4).Mul(Translate(5, 6))
	if combo.E != 8 || combo.F != 10 {
		t.Errorf("combo = %v, want E=8 F=10", combo)
	}
}

// Test_Interp_BasicText — the canonical cover-letter-style content
// stream emits chars at the expected positions.
func Test_Interp_BasicText(t *testing.T) {
	resolver := &fakeResolver{
		fonts: map[parser.Name]*font.Decoder{
			"F1": helvetica(t),
		},
	}
	var chars []CharEvent
	h := &collect{out: &chars}
	stream := []byte("BT /F1 12 Tf 72 720 Td (Hi) Tj ET")
	if err := Run(stream, Identity(), resolver, h); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(chars) != 2 {
		t.Fatalf("got %d chars, want 2", len(chars))
	}
	if chars[0].Rune != 'H' || chars[1].Rune != 'i' {
		t.Errorf("runes = %c %c, want H i", chars[0].Rune, chars[1].Rune)
	}
	if chars[0].Origin.X != 72 || chars[0].Origin.Y != 720 {
		t.Errorf("first origin = (%v,%v), want (72,720)",
			chars[0].Origin.X, chars[0].Origin.Y)
	}
	if chars[1].Origin.X <= chars[0].Origin.X {
		t.Errorf("second origin.X = %v did not advance past first %v",
			chars[1].Origin.X, chars[0].Origin.X)
	}
}

// Test_Clipper_Basic — rectangle clipping accepts/rejects properly.
func Test_Clipper_Basic(t *testing.T) {
	c := NewClipper(Rect{X: 0, Y: 0, W: 100, H: 100})
	cases := []struct {
		bbox Rect
		want Result
	}{
		{Rect{10, 10, 20, 20}, Inside},
		{Rect{200, 200, 20, 20}, Outside},
		{Rect{90, 90, 20, 20}, Partial},
	}
	for _, tc := range cases {
		got := c.Test(tc.bbox)
		if got != tc.want {
			t.Errorf("Test(%v) = %v, want %v", tc.bbox, got, tc.want)
		}
	}
}

func Test_Clipper_NoClip(t *testing.T) {
	c := NewClipper(Rect{})
	if c.Test(Rect{-100, -100, 10, 10}) != Inside {
		t.Error("no-clip should accept anything")
	}
}

// helpers

type fakeResolver struct {
	fonts map[parser.Name]*font.Decoder
}

func (r *fakeResolver) Font(n parser.Name) (*font.Decoder, error) {
	return r.fonts[n], nil
}

type collect struct {
	out *[]CharEvent
}

func (c *collect) OnChar(ev CharEvent) { *c.out = append(*c.out, ev) }

func helvetica(t *testing.T) *font.Decoder {
	t.Helper()
	dict := parser.Dict{
		"Type":     parser.Name("Font"),
		"Subtype":  parser.Name("Type1"),
		"BaseFont": parser.Name("Helvetica"),
	}
	d, err := font.FromDict(dict, func(o parser.Object) (parser.Object, error) { return o, nil })
	if err != nil {
		t.Fatalf("FromDict: %v", err)
	}
	return d
}
