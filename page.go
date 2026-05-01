// CRC: crc-Page.md | Seq: seq-page-extract.md
package pdftext

import (
	"fmt"

	"github.com/zot/pdftext/internal/analyze"
	"github.com/zot/pdftext/internal/cs"
	"github.com/zot/pdftext/internal/font"
	"github.com/zot/pdftext/internal/pagetree"
	"github.com/zot/pdftext/internal/parser"
)

// Page is one PDF page. Content-stream interpretation runs lazily on
// the first Chars/Paths/Blocks access; the result is cached.
type Page struct {
	doc    *Doc
	number int
	pt     pagetree.Page

	// lazy caches
	chars  []Char
	paths  []Path
	blocks []Block
	ran    bool
}

// Number returns the 1-indexed page number.
func (p *Page) Number() int {
	return p.number
}

// CRC: crc-Page.md | R138
// CropBox returns the page's visible area (CropBox, or MediaBox when
// no CropBox is defined). Coordinates are in PDF user-space points
// with origin at bottom-left.
func (p *Page) CropBox() Rect {
	cb := p.pt.CropBox
	return Rect{X: cb[0], Y: cb[1], W: cb[2] - cb[0], H: cb[3] - cb[1]}
}

// Chars returns raw per-character placements for callers that bypass
// the analyzer.
func (p *Page) Chars() []Char {
	p.run()
	return p.chars
}

// Paths returns drawn paths for callers implementing custom structural
// recognizers.
func (p *Page) Paths() []Path {
	p.run()
	return p.paths
}

// Blocks returns the analyzed layout blocks on the page, or nil if
// WithoutAnalyzer was set on Open.
func (p *Page) Blocks() []Block {
	if p.doc.opts.withoutAnalyzer {
		return nil
	}
	p.run()
	if p.blocks != nil {
		return p.blocks
	}
	aChars := make([]analyze.Character, len(p.chars))
	for i, c := range p.chars {
		aChars[i] = analyze.Character{
			Rune:        c.Rune,
			BBox:        analyze.Rect{X: c.BBox.X, Y: c.BBox.Y, W: c.BBox.W, H: c.BBox.H},
			FontSize:    c.FontSize,
			Orientation: c.Orientation,
			Origin:      analyze.Point{X: c.Origin.X, Y: c.Origin.Y},
			Advance:     c.Advance,
		}
	}
	aPaths := make([]analyze.Path, len(p.paths))
	for i, pa := range p.paths {
		segs := make([]analyze.Segment, len(pa.Segments))
		for j, s := range pa.Segments {
			pts := make([]analyze.Point, len(s.Points))
			for k, pt := range s.Points {
				pts[k] = analyze.Point{X: pt.X, Y: pt.Y}
			}
			segs[j] = analyze.Segment{Kind: analyze.SegmentKind(s.Kind), Points: pts}
		}
		aPaths[i] = analyze.Path{Segments: segs, Stroked: pa.Stroked, Filled: pa.Filled}
	}
	if w := p.doc.opts.analyzerDiagnostics; w != nil {
		fmt.Fprintf(w, "=== page %d ===\n", p.number)
		fmt.Fprint(w, analyze.ClumpSummary(aChars, aPaths))
		fmt.Fprint(w, analyze.DetectTableGroupsSummary(aChars))
	}
	aBlocks := analyze.Analyze(aChars, aPaths)
	p.blocks = make([]Block, len(aBlocks))
	for i, b := range aBlocks {
		p.blocks[i] = convertBlock(b)
	}
	return p.blocks
}

func convertBlock(b analyze.Block) Block {
	out := Block{
		Kind:       BlockKind(b.Kind),
		Text:       b.Text,
		Caption:    b.Caption,
		BBox:       Rect{X: b.BBox.X, Y: b.BBox.Y, W: b.BBox.W, H: b.BBox.H},
		FontSize:   b.FontSize,
		Confidence: b.Confidence,
	}
	if len(b.CaptionChars) > 0 {
		out.CaptionChars = make([]Char, len(b.CaptionChars))
		for i, ac := range b.CaptionChars {
			out.CaptionChars[i] = Char{
				Rune:        ac.Rune,
				BBox:        Rect{X: ac.BBox.X, Y: ac.BBox.Y, W: ac.BBox.W, H: ac.BBox.H},
				FontSize:    ac.FontSize,
				Orientation: ac.Orientation,
				Origin:      Point{X: ac.Origin.X, Y: ac.Origin.Y},
				Advance:     ac.Advance,
			}
		}
	}
	if len(b.Chars) > 0 {
		out.Chars = make([]Char, len(b.Chars))
		for i, ac := range b.Chars {
			out.Chars[i] = Char{
				Rune:        ac.Rune,
				BBox:        Rect{X: ac.BBox.X, Y: ac.BBox.Y, W: ac.BBox.W, H: ac.BBox.H},
				FontSize:    ac.FontSize,
				Orientation: ac.Orientation,
				Origin:      Point{X: ac.Origin.X, Y: ac.Origin.Y},
				Advance:     ac.Advance,
			}
		}
	}
	return out
}

func (p *Page) run() {
	if p.ran {
		return
	}
	p.ran = true

	stream, err := p.contentStream()
	if err != nil || len(stream) == 0 {
		return
	}

	resolver := &fontResolver{
		doc:       p.doc,
		resources: p.pt.Resources,
		cache:     map[parser.Name]*font.Decoder{},
	}
	var collected []cs.CharEvent
	var collectedPaths []cs.PathEvent
	handler := collectHandler{out: &collected, paths: &collectedPaths}
	if err := cs.Run(stream, cs.Identity(), resolver, &handler); err != nil {
		return
	}

	cropRect := cs.Rect{
		X: p.pt.CropBox[0],
		Y: p.pt.CropBox[1],
		W: p.pt.CropBox[2] - p.pt.CropBox[0],
		H: p.pt.CropBox[3] - p.pt.CropBox[1],
	}
	clipper := cs.NewClipper(cropRect)
	p.chars = make([]Char, 0, len(collected))
	for _, ev := range collected {
		res := clipper.Test(ev.BBox)
		if res == cs.Outside {
			continue
		}
		p.chars = append(p.chars, Char{
			Rune:             ev.Rune,
			BBox:             Rect{X: ev.BBox.X, Y: ev.BBox.Y, W: ev.BBox.W, H: ev.BBox.H},
			FontSize:         ev.FontSize,
			Orientation:      ev.Orientation,
			Origin:           Point{X: ev.Origin.X, Y: ev.Origin.Y},
			Advance:          ev.Advance,
			PartiallyClipped: res == cs.Partial,
		})
	}
	p.paths = convertPaths(collectedPaths)
}

// convertPaths turns cs.PathEvent into the public Path type.
func convertPaths(evs []cs.PathEvent) []Path {
	if len(evs) == 0 {
		return nil
	}
	out := make([]Path, len(evs))
	for i, ev := range evs {
		segs := make([]Segment, len(ev.Segments))
		for j, s := range ev.Segments {
			pts := make([]Point, len(s.Points))
			for k, pt := range s.Points {
				pts[k] = Point{X: pt.X, Y: pt.Y}
			}
			segs[j] = Segment{Kind: SegmentKind(s.Kind), Points: pts}
		}
		out[i] = Path{Segments: segs, Stroked: ev.Stroked, Filled: ev.Filled}
	}
	return out
}

// contentStream decodes the page's /Contents entry into a single
// byte slice, concatenating any array of streams with separating
// newlines.
func (p *Page) contentStream() ([]byte, error) {
	if p.pt.Contents == nil {
		return nil, nil
	}
	obj, err := p.doc.pdoc.Deref(p.pt.Contents)
	if err != nil {
		return nil, err
	}
	switch v := obj.(type) {
	case parser.Stream:
		return parser.DecodeStream(v)
	case parser.Array:
		var out []byte
		for _, e := range v {
			ee, err := p.doc.pdoc.Deref(e)
			if err != nil {
				return nil, err
			}
			if s, ok := ee.(parser.Stream); ok {
				bs, err := parser.DecodeStream(s)
				if err != nil {
					return nil, err
				}
				out = append(out, bs...)
				out = append(out, '\n')
			}
		}
		return out, nil
	}
	return nil, nil
}

// fontResolver looks up fonts in a page's /Resources /Font dict.
type fontResolver struct {
	doc       *Doc
	resources parser.Dict
	cache     map[parser.Name]*font.Decoder
}

func (r *fontResolver) Font(name parser.Name) (*font.Decoder, error) {
	if d, ok := r.cache[name]; ok {
		return d, nil
	}
	fontsObj, _ := r.doc.pdoc.Deref(r.resources["Font"])
	fontsDict, _ := fontsObj.(parser.Dict)
	entry, ok := fontsDict[name]
	if !ok {
		return nil, nil
	}
	resolved, err := r.doc.pdoc.Deref(entry)
	if err != nil {
		return nil, err
	}
	dict, ok := resolved.(parser.Dict)
	if !ok {
		return nil, nil
	}
	dec, err := font.FromDict(dict, r.doc.pdoc.Deref)
	if err != nil {
		return nil, err
	}
	r.cache[name] = dec
	return dec, nil
}

// collectHandler gathers cs.CharEvent and cs.PathEvent into slices
// without filtering. Implements cs.PathHandler via OnPath, so the
// interpreter forwards drawn-path events it would otherwise drop.
type collectHandler struct {
	out   *[]cs.CharEvent
	paths *[]cs.PathEvent
}

func (h *collectHandler) OnChar(c cs.CharEvent) {
	*h.out = append(*h.out, c)
}

func (h *collectHandler) OnPath(p cs.PathEvent) {
	*h.paths = append(*h.paths, p)
}
