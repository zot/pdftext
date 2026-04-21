// CRC: crc-ContentStream.md | Seq: seq-page-extract.md
package cs

import (
	"math"

	"github.com/zot/pdftext/internal/font"
	"github.com/zot/pdftext/internal/parser"
)

// Point and Rect mirror the public pdftext types to avoid import
// cycles (internal packages must not import the root package).
type Point struct{ X, Y float64 }
type Rect struct{ X, Y, W, H float64 }

// Matrix is a 3x3 affine transform stored as the six free entries
// (the third column is always [0 0 1]^T).
type Matrix struct {
	A, B, C, D, E, F float64
}

// Identity returns the identity matrix.
func Identity() Matrix { return Matrix{A: 1, D: 1} }

// Translate returns a translation matrix.
func Translate(tx, ty float64) Matrix { return Matrix{A: 1, D: 1, E: tx, F: ty} }

// Mul returns m * n using PDF's row-vector convention: applying m.Mul(n)
// means first m, then n.
func (m Matrix) Mul(n Matrix) Matrix {
	return Matrix{
		A: m.A*n.A + m.B*n.C,
		B: m.A*n.B + m.B*n.D,
		C: m.C*n.A + m.D*n.C,
		D: m.C*n.B + m.D*n.D,
		E: m.E*n.A + m.F*n.C + n.E,
		F: m.E*n.B + m.F*n.D + n.F,
	}
}

// Apply transforms a point (x, y) by m.
func (m Matrix) Apply(x, y float64) (float64, float64) {
	return m.A*x + m.C*y + m.E, m.B*x + m.D*y + m.F
}

// CharEvent is emitted for each placed glyph.
type CharEvent struct {
	Rune        rune
	Origin      Point
	BBox        Rect
	FontSize    float64 // text-space, nominal
	Orientation float64 // radians; 0 = horizontal LTR
	Advance     float64 // device-space width
}

// SegmentKind classifies a path segment. Mirror of pdftext.SegmentKind.
type SegmentKind int

const (
	SegMove SegmentKind = iota
	SegLine
	SegCubic
	SegClose
)

// Segment is one portion of a drawn path. Points are in device space
// (CTM already applied).
type Segment struct {
	Kind   SegmentKind
	Points []Point
}

// PathEvent is emitted when a path is painted — stroked, filled, or
// explicitly discarded with `n`. A single event covers all subpaths
// constructed since the last paint.
type PathEvent struct {
	Segments []Segment
	Stroked  bool
	Filled   bool
}

// Handler receives char events from the interpreter.
type Handler interface {
	OnChar(CharEvent)
}

// PathHandler is an optional interface: handlers that implement it
// receive PathEvent for every painted path. The interpreter checks
// with a type assertion, so Char-only handlers don't need to change.
type PathHandler interface {
	OnPath(PathEvent)
}

// FontResolver maps content-stream font resource names (e.g. "F1") to
// font decoders.
type FontResolver interface {
	Font(name parser.Name) (*font.Decoder, error)
}

// Run drives the interpreter over a decoded content stream.
// initialCTM is typically Identity; pages rotated via /Rotate apply
// a rotation here.
func Run(stream []byte, initialCTM Matrix, resolver FontResolver, handler Handler) error {
	if initialCTM == (Matrix{}) {
		initialCTM = Identity()
	}
	ip := &interp{
		resolver: resolver,
		handler:  handler,
		state: gfxState{
			ctm:    initialCTM,
			hScale: 1,
		},
	}
	if ph, ok := handler.(PathHandler); ok {
		ip.ph = ph
	}
	return parser.ReadContent(stream, ip.dispatch)
}

// gfxState is the full graphics + text state saved by q/Q.
type gfxState struct {
	ctm         Matrix
	fontName    parser.Name
	decoder     *font.Decoder
	fontSize    float64
	charSpacing float64
	wordSpacing float64
	hScale      float64 // Tz / 100; 1.0 by default
	leading     float64 // TL
	rise        float64 // Ts
}

type interp struct {
	resolver FontResolver
	handler  Handler
	ph       PathHandler // nil when handler doesn't implement PathHandler

	state gfxState
	stack []gfxState

	tm  Matrix // text matrix (valid between BT and ET)
	tlm Matrix // text line matrix

	// Path-construction buffer. Segments accumulate on m/l/c/v/y/re/h
	// and flush on any paint op. Points are stored in device space
	// (CTM applied at construction time).
	path    []Segment
	curX    float64 // current point (device space)
	curY    float64
	startX  float64 // subpath start (for implicit close behavior)
	startY  float64
	hasCur  bool
	hasPath bool
}

func (i *interp) dispatch(op parser.ContentOp) error {
	switch op.Op {
	case "BT":
		i.tm = Identity()
		i.tlm = Identity()
	case "ET":
		// nothing; tm/tlm become invalid
	case "Tf":
		if len(op.Operands) >= 2 {
			if n, ok := op.Operands[0].(parser.Name); ok {
				i.state.fontName = n
				dec, _ := i.resolver.Font(n)
				i.state.decoder = dec
			}
			i.state.fontSize = toFloat(op.Operands[1])
		}
	case "Td":
		if len(op.Operands) >= 2 {
			tx := toFloat(op.Operands[0])
			ty := toFloat(op.Operands[1])
			i.tlm = Translate(tx, ty).Mul(i.tlm)
			i.tm = i.tlm
		}
	case "TD":
		if len(op.Operands) >= 2 {
			tx := toFloat(op.Operands[0])
			ty := toFloat(op.Operands[1])
			i.state.leading = -ty
			i.tlm = Translate(tx, ty).Mul(i.tlm)
			i.tm = i.tlm
		}
	case "Tm":
		if len(op.Operands) >= 6 {
			m := Matrix{
				A: toFloat(op.Operands[0]), B: toFloat(op.Operands[1]),
				C: toFloat(op.Operands[2]), D: toFloat(op.Operands[3]),
				E: toFloat(op.Operands[4]), F: toFloat(op.Operands[5]),
			}
			i.tm = m
			i.tlm = m
		}
	case "T*":
		i.tlm = Translate(0, -i.state.leading).Mul(i.tlm)
		i.tm = i.tlm
	case "Tj":
		if len(op.Operands) >= 1 {
			if s, ok := op.Operands[0].(parser.String); ok {
				i.showString(s.Value)
			}
		}
	case "TJ":
		if len(op.Operands) >= 1 {
			if arr, ok := op.Operands[0].(parser.Array); ok {
				i.showArray(arr)
			}
		}
	case "'":
		i.tlm = Translate(0, -i.state.leading).Mul(i.tlm)
		i.tm = i.tlm
		if len(op.Operands) >= 1 {
			if s, ok := op.Operands[0].(parser.String); ok {
				i.showString(s.Value)
			}
		}
	case "\"":
		if len(op.Operands) >= 3 {
			i.state.wordSpacing = toFloat(op.Operands[0])
			i.state.charSpacing = toFloat(op.Operands[1])
			i.tlm = Translate(0, -i.state.leading).Mul(i.tlm)
			i.tm = i.tlm
			if s, ok := op.Operands[2].(parser.String); ok {
				i.showString(s.Value)
			}
		}
	case "Tc":
		if len(op.Operands) >= 1 {
			i.state.charSpacing = toFloat(op.Operands[0])
		}
	case "Tw":
		if len(op.Operands) >= 1 {
			i.state.wordSpacing = toFloat(op.Operands[0])
		}
	case "Tz":
		if len(op.Operands) >= 1 {
			i.state.hScale = toFloat(op.Operands[0]) / 100
		}
	case "TL":
		if len(op.Operands) >= 1 {
			i.state.leading = toFloat(op.Operands[0])
		}
	case "Ts":
		if len(op.Operands) >= 1 {
			i.state.rise = toFloat(op.Operands[0])
		}
	case "q":
		i.stack = append(i.stack, i.state)
	case "Q":
		if n := len(i.stack); n > 0 {
			i.state = i.stack[n-1]
			i.stack = i.stack[:n-1]
		}
	case "cm":
		if len(op.Operands) >= 6 {
			m := Matrix{
				A: toFloat(op.Operands[0]), B: toFloat(op.Operands[1]),
				C: toFloat(op.Operands[2]), D: toFloat(op.Operands[3]),
				E: toFloat(op.Operands[4]), F: toFloat(op.Operands[5]),
			}
			i.state.ctm = m.Mul(i.state.ctm)
		}
	case "m":
		if len(op.Operands) >= 2 {
			i.moveTo(toFloat(op.Operands[0]), toFloat(op.Operands[1]))
		}
	case "l":
		if len(op.Operands) >= 2 {
			i.lineTo(toFloat(op.Operands[0]), toFloat(op.Operands[1]))
		}
	case "c":
		if len(op.Operands) >= 6 {
			i.cubicTo(
				toFloat(op.Operands[0]), toFloat(op.Operands[1]),
				toFloat(op.Operands[2]), toFloat(op.Operands[3]),
				toFloat(op.Operands[4]), toFloat(op.Operands[5]),
			)
		}
	case "v":
		if len(op.Operands) >= 4 {
			// Control 1 = current point.
			i.cubicTo(
				i.curX, i.curY,
				toFloat(op.Operands[0]), toFloat(op.Operands[1]),
				toFloat(op.Operands[2]), toFloat(op.Operands[3]),
			)
		}
	case "y":
		if len(op.Operands) >= 4 {
			x3 := toFloat(op.Operands[2])
			y3 := toFloat(op.Operands[3])
			// Control 2 = endpoint.
			i.cubicTo(
				toFloat(op.Operands[0]), toFloat(op.Operands[1]),
				x3, y3,
				x3, y3,
			)
		}
	case "re":
		if len(op.Operands) >= 4 {
			i.rectangle(
				toFloat(op.Operands[0]), toFloat(op.Operands[1]),
				toFloat(op.Operands[2]), toFloat(op.Operands[3]),
			)
		}
	case "h":
		i.closePath()
	case "S":
		i.flushPath(true, false)
	case "s":
		i.closePath()
		i.flushPath(true, false)
	case "f", "F":
		i.flushPath(false, true)
	case "f*":
		i.flushPath(false, true)
	case "B":
		i.flushPath(true, true)
	case "B*":
		i.flushPath(true, true)
	case "b":
		i.closePath()
		i.flushPath(true, true)
	case "b*":
		i.closePath()
		i.flushPath(true, true)
	case "n":
		// End path without painting; still emit so callers that want
		// to see all drawn geometry (e.g. invisible clipping-only
		// rectangles used as cell bounds) can observe it.
		i.flushPath(false, false)
	// clipping + XObject invocations + state bits we still ignore:
	case "W", "W*",
		"Do",
		"BDC", "BMC", "EMC", "MP", "DP",
		"CS", "cs", "SC", "SCN", "sc", "scn",
		"G", "g", "RG", "rg", "K", "k",
		"i", "d", "J", "j", "M", "w",
		"gs", "ri":
		// ignored (MVP)
	}
	return nil
}

func (i *interp) applyCTM(x, y float64) (float64, float64) {
	return i.state.ctm.Apply(x, y)
}

func (i *interp) moveTo(x, y float64) {
	dx, dy := i.applyCTM(x, y)
	i.path = append(i.path, Segment{Kind: SegMove, Points: []Point{{X: dx, Y: dy}}})
	i.curX, i.curY = dx, dy
	i.startX, i.startY = dx, dy
	i.hasCur = true
	i.hasPath = true
}

func (i *interp) lineTo(x, y float64) {
	if !i.hasCur {
		return
	}
	dx, dy := i.applyCTM(x, y)
	i.path = append(i.path, Segment{Kind: SegLine, Points: []Point{{X: dx, Y: dy}}})
	i.curX, i.curY = dx, dy
	i.hasPath = true
}

func (i *interp) cubicTo(c1x, c1y, c2x, c2y, x, y float64) {
	if !i.hasCur {
		return
	}
	c1dx, c1dy := i.applyCTM(c1x, c1y)
	c2dx, c2dy := i.applyCTM(c2x, c2y)
	dx, dy := i.applyCTM(x, y)
	i.path = append(i.path, Segment{
		Kind: SegCubic,
		Points: []Point{
			{X: c1dx, Y: c1dy},
			{X: c2dx, Y: c2dy},
			{X: dx, Y: dy},
		},
	})
	i.curX, i.curY = dx, dy
	i.hasPath = true
}

func (i *interp) rectangle(x, y, w, h float64) {
	// PDF re op: current point is untouched by the spec, but every
	// reasonable decoder emits a closed 4-side subpath starting at
	// (x, y), going CCW.
	x0, y0 := i.applyCTM(x, y)
	x1, y1 := i.applyCTM(x+w, y)
	x2, y2 := i.applyCTM(x+w, y+h)
	x3, y3 := i.applyCTM(x, y+h)
	i.path = append(i.path,
		Segment{Kind: SegMove, Points: []Point{{X: x0, Y: y0}}},
		Segment{Kind: SegLine, Points: []Point{{X: x1, Y: y1}}},
		Segment{Kind: SegLine, Points: []Point{{X: x2, Y: y2}}},
		Segment{Kind: SegLine, Points: []Point{{X: x3, Y: y3}}},
		Segment{Kind: SegClose},
	)
	i.curX, i.curY = x0, y0
	i.startX, i.startY = x0, y0
	i.hasCur = true
	i.hasPath = true
}

func (i *interp) closePath() {
	if !i.hasPath {
		return
	}
	i.path = append(i.path, Segment{Kind: SegClose})
	i.curX, i.curY = i.startX, i.startY
}

func (i *interp) flushPath(stroked, filled bool) {
	if i.ph != nil && i.hasPath {
		segs := make([]Segment, len(i.path))
		copy(segs, i.path)
		i.ph.OnPath(PathEvent{Segments: segs, Stroked: stroked, Filled: filled})
	}
	i.path = i.path[:0]
	i.hasCur = false
	i.hasPath = false
}

// basisLen returns the device-space length of a text-space basis
// vector (tmX, tmY). The text-space vector is transformed by the
// CTM's linear part (translation ignored) and the Euclidean length
// is returned. Use with (Tm.A, Tm.B) for the text-space X basis
// and (Tm.C, Tm.D) for the text-space Y basis.
func basisLen(tmX, tmY float64, ctm *Matrix) float64 {
	dx := ctm.A*tmX + ctm.C*tmY
	dy := ctm.B*tmX + ctm.D*tmY
	return math.Sqrt(dx*dx + dy*dy)
}

func toFloat(o parser.Object) float64 {
	switch v := o.(type) {
	case parser.Integer:
		return float64(v)
	case parser.Real:
		return float64(v)
	}
	return 0
}

// showString emits one CharEvent per glyph code in a PDF string.
// Single-byte fonts consume one byte per code; Type 0 / CID fonts
// consume two bytes per code (Identity-H and similar).
func (i *interp) showString(s []byte) {
	if i.state.decoder == nil || i.state.fontSize == 0 {
		return
	}
	hs := i.state.hScale
	if hs == 0 {
		hs = 1
	}
	pos := 0
	for pos < len(s) {
		code, n := i.state.decoder.NextCode(s, pos)
		pos += n
		if n == 0 {
			break
		}
		r := i.state.decoder.Rune(code)
		advTS := i.state.decoder.Advance(code) / 1000.0 * i.state.fontSize
		// Transform origin (0, rise) through Tm then CTM.
		x, y := i.tm.Apply(0, i.state.rise)
		dx, dy := i.state.ctm.Apply(x, y)
		// Device-space advance: length of text-space X basis
		// vector (1, 0) after Tm then CTM, multiplied by the
		// text-space advance. Covers rotated text where CTM.A
		// alone is zero.
		devAdv := advTS * basisLen(i.tm.A, i.tm.B, &i.state.ctm)
		if devAdv == 0 {
			devAdv = advTS
		}
		// Device-space font height: length of text-space Y basis
		// vector (0, 1) after Tm then CTM, times nominal
		// fontSize. This reports actual visual glyph height
		// regardless of how PDF producers split the scale
		// between Tf size, Tm, and the CTM (some exports set
		// Tf 1 and move the real size into the CTM).
		fontSizeDev := i.state.fontSize * basisLen(i.tm.C, i.tm.D, &i.state.ctm)
		if fontSizeDev == 0 {
			fontSizeDev = i.state.fontSize
		}
		ev := CharEvent{
			Rune:   r,
			Origin: Point{X: dx, Y: dy},
			BBox:   Rect{X: dx, Y: dy, W: devAdv, H: fontSizeDev},
			// Emit the device-space size. Some PDFs (notably
			// Chinese Google-Docs exports) set `Tf 1` as nominal
			// and apply the actual visual size through the CTM —
			// if we report the text-space size, downstream row/
			// paragraph heuristics see a 1pt font and collapse.
			FontSize: fontSizeDev,
			Advance:  devAdv,
		}
		i.handler.OnChar(ev)
		extra := i.state.charSpacing
		// PDF spec: word spacing applies only to the ASCII space
		// character in single-byte fonts.
		if n == 1 && code == 0x20 {
			extra += i.state.wordSpacing
		}
		tmAdv := (advTS + extra) * hs
		i.tm = Translate(tmAdv, 0).Mul(i.tm)
	}
}

// showArray handles the TJ operator: a mix of strings and numeric
// kerning adjustments.
func (i *interp) showArray(arr parser.Array) {
	for _, el := range arr {
		switch v := el.(type) {
		case parser.String:
			i.showString(v.Value)
		case parser.Integer:
			adj := -float64(v) / 1000.0 * i.state.fontSize
			i.tm = Translate(adj, 0).Mul(i.tm)
		case parser.Real:
			adj := -float64(v) / 1000.0 * i.state.fontSize
			i.tm = Translate(adj, 0).Mul(i.tm)
		}
	}
}
