// CRC: crc-Clipper.md | Seq: seq-page-extract.md
package cs

// Clipper tracks an axis-aligned rectangular clip region. MVP supports
// only rectangular clips (Phase 1 per spec R67). Polygonal (Phase 2)
// and cubic-bezier (Phase 3) clip paths are deferred; the MVP path
// for those conservatively accepts and logs once upstream.
type Clipper struct {
	stack []Rect
	cur   Rect
	set   bool
}

// NewClipper returns a clipper that starts with the given page rect as
// its active clip. Pass an empty Rect to disable clipping (accept all).
func NewClipper(page Rect) *Clipper {
	c := &Clipper{}
	if page.W > 0 && page.H > 0 {
		c.cur = page
		c.set = true
	}
	return c
}

// Push saves the current clip on the stack (called by q).
func (c *Clipper) Push() {
	c.stack = append(c.stack, c.cur)
}

// Pop restores the saved clip (called by Q). Noop if the stack is empty.
func (c *Clipper) Pop() {
	if n := len(c.stack); n > 0 {
		c.cur = c.stack[n-1]
		c.stack = c.stack[:n-1]
	}
}

// IntersectRect intersects the current clip with the given rectangle.
func (c *Clipper) IntersectRect(r Rect) {
	if !c.set {
		c.cur = r
		c.set = true
		return
	}
	c.cur = intersect(c.cur, r)
}

// Result describes how a character bbox relates to the clip.
type Result int

const (
	Inside Result = iota
	Outside
	Partial
)

// Test reports whether bbox is fully inside, fully outside, or
// partially inside the current clip. When the clipper has no active
// region, every bbox reports Inside.
func (c *Clipper) Test(bbox Rect) Result {
	if !c.set {
		return Inside
	}
	if bbox.X+bbox.W <= c.cur.X || bbox.X >= c.cur.X+c.cur.W ||
		bbox.Y+bbox.H <= c.cur.Y || bbox.Y >= c.cur.Y+c.cur.H {
		return Outside
	}
	if bbox.X >= c.cur.X && bbox.X+bbox.W <= c.cur.X+c.cur.W &&
		bbox.Y >= c.cur.Y && bbox.Y+bbox.H <= c.cur.Y+c.cur.H {
		return Inside
	}
	return Partial
}

func intersect(a, b Rect) Rect {
	x1 := max2(a.X, b.X)
	y1 := max2(a.Y, b.Y)
	x2 := min2(a.X+a.W, b.X+b.W)
	y2 := min2(a.Y+a.H, b.Y+b.H)
	if x2 < x1 {
		x2 = x1
	}
	if y2 < y1 {
		y2 = y1
	}
	return Rect{X: x1, Y: y1, W: x2 - x1, H: y2 - y1}
}

func max2(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func min2(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}
