// CRC: crc-CLI.md | Seq: test-verify.md
// pdftext — extract text from a PDF. Emits either plain text (one
// page per section, Y-jump line breaks) or JSON with structured
// Pages → Blocks → Chars for tests and benchmarks. The -verify flag
// switches to a comparison harness against a stdin baseline.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/zot/pdftext"
	"github.com/zot/pdftext/internal/analyze"

	"golang.org/x/text/unicode/norm"
)

func main() {
	format := flag.String("format", "text", "output format: text | markdown | json | grid")
	pretty := flag.Bool("pretty", false, "pretty-print JSON (no-op for text)")
	includeChars := flag.Bool("chars", false, "JSON: include per-character detail inside each Block")
	stats := flag.Bool("stats", false, "emit a final stats block with timing and counts (stderr)")
	verify := flag.Bool("verify", false, "read baseline text from stdin, print token-set comparison with PDF extraction")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "usage: %s [flags] <file.pdf>\n\nFlags:\n", os.Args[0])
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() < 1 {
		flag.Usage()
		os.Exit(2)
	}
	path := flag.Arg(0)

	raw, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, "read:", err)
		os.Exit(1)
	}
	start := time.Now()
	doc, err := pdftext.Open(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		fmt.Fprintln(os.Stderr, "open:", err)
		os.Exit(1)
	}
	defer doc.Close()

	if *verify {
		if err := runVerify(doc, os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "verify:", err)
			os.Exit(1)
		}
	} else {
		switch *format {
		case "text":
			emitText(doc)
		case "markdown", "md":
			emitMarkdown(doc)
		case "json":
			emitJSON(doc, path, *pretty, *includeChars)
		case "grid":
			emitGrid(doc)
		default:
			fmt.Fprintln(os.Stderr, "unknown format:", *format)
			os.Exit(2)
		}
	}

	if *stats {
		elapsed := time.Since(start)
		pages := 0
		chars := 0
		blocks := 0
		for page := range doc.Pages() {
			pages++
			for _, b := range page.Blocks() {
				blocks++
				chars += len(b.Chars)
			}
		}
		fmt.Fprintf(os.Stderr, "pdftext: %d pages, %d blocks, %d chars in %s (%.1f pages/sec)\n",
			pages, blocks, chars, elapsed, float64(pages)/elapsed.Seconds())
	}
}

func emitText(doc *pdftext.Doc) {
	for page := range doc.Pages() {
		fmt.Printf("=== Page %d ===\n\n", page.Number())
		var sb strings.Builder
		prevY := -1e18
		for _, c := range page.Chars() {
			if prevY != -1e18 && absf(prevY-c.Origin.Y) > c.FontSize*0.5 {
				sb.WriteByte('\n')
			}
			sb.WriteString(norm.NFKC.String(string(c.Rune)))
			prevY = c.Origin.Y
		}
		fmt.Println(sb.String())
		fmt.Println()
	}
}

func emitGrid(doc *pdftext.Doc) {
	for page := range doc.Pages() {
		fmt.Printf("=== Page %d ===\n", page.Number())
		chars := page.Chars()
		achars := make([]analyze.Character, len(chars))
		for i, c := range chars {
			achars[i] = analyze.Character{
				Rune:        c.Rune,
				BBox:        analyze.Rect{X: c.BBox.X, Y: c.BBox.Y, W: c.BBox.W, H: c.BBox.H},
				FontSize:    c.FontSize,
				Orientation: c.Orientation,
				Origin:      analyze.Point{X: c.Origin.X, Y: c.Origin.Y},
				Advance:     c.Advance,
			}
		}
		paths := page.Paths()
		apaths := make([]analyze.Path, len(paths))
		for i, p := range paths {
			segs := make([]analyze.Segment, len(p.Segments))
			for j, s := range p.Segments {
				pts := make([]analyze.Point, len(s.Points))
				for k, pt := range s.Points {
					pts[k] = analyze.Point{X: pt.X, Y: pt.Y}
				}
				segs[j] = analyze.Segment{Kind: analyze.SegmentKind(s.Kind), Points: pts}
			}
			apaths[i] = analyze.Path{Segments: segs, Stroked: p.Stroked, Filled: p.Filled}
		}
		fmt.Print(analyze.GridASCII(achars, apaths))
		fmt.Println()
	}
}

func emitMarkdown(doc *pdftext.Doc) {
	first := true
	for page := range doc.Pages() {
		if !first {
			fmt.Println()
		}
		first = false
		fmt.Printf("# Page %d\n\n", page.Number())
		for _, b := range page.Blocks() {
			switch b.Kind {
			case pdftext.Heading:
				fmt.Printf("## %s\n\n", mdEscape(collapseLines(b.Text)))
			case pdftext.Table:
				if b.Caption != "" {
					fmt.Printf("%s\n\n", b.Caption)
				}
				fmt.Printf("*[table — structure recognizer deferred]*\n\n%s\n\n", b.Text)
			case pdftext.List:
				if b.Caption != "" {
					fmt.Printf("%s\n\n", b.Caption)
				}
				// A List block's text is newline-separated lines.
				// Lines that open with a marker start a new bullet;
				// lines that don't continue the previous bullet.
				// Lines with tabs (ruled bullet-lists) take "BULLET\tBODY".
				var cur string
				flush := func() {
					if cur == "" {
						return
					}
					fmt.Printf("- %s\n", cur)
					cur = ""
				}
				for _, line := range strings.Split(b.Text, "\n") {
					line = strings.TrimSpace(line)
					if line == "" {
						continue
					}
					if tab := strings.Index(line, "\t"); tab >= 0 {
						flush()
						cur = strings.TrimSpace(line[tab+1:])
						continue
					}
					if hasListMarker(line) {
						flush()
						cur = dropListMarker(line)
						continue
					}
					if cur == "" {
						cur = line
					} else {
						cur += " " + line
					}
				}
				flush()
				fmt.Println()
			case pdftext.Image:
				fmt.Printf("![image](#)\n\n")
			case pdftext.Salvage:
				fmt.Printf("> *[salvage, confidence %.2f]*\n> %s\n\n",
					b.Confidence, strings.ReplaceAll(b.Text, "\n", "\n> "))
			case pdftext.Irregular:
				fmt.Printf("*[irregular block]*\n\n%s\n\n", b.Text)
			default: // paragraph
				fmt.Printf("%s\n\n", b.Text)
			}
		}
	}
}

// collapseLines folds intra-block line breaks into spaces so a
// heading rendered across wrapped lines still becomes one markdown
// header line.
func collapseLines(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.Join(strings.Fields(s), " ")
	return s
}

// mdEscape escapes the few characters that would otherwise be
// interpreted as markdown syntax inside a heading or bullet.
func mdEscape(s string) string {
	repl := strings.NewReplacer(
		`\`, `\\`,
		"#", `\#`,
		"*", `\*`,
		"_", `\_`,
		"`", "\\`",
	)
	return repl.Replace(s)
}

func emitJSON(doc *pdftext.Doc, source string, pretty, includeChars bool) {
	out := docOut{Source: source}
	for page := range doc.Pages() {
		p := pageOut{Number: page.Number()}
		for _, b := range page.Blocks() {
			bo := blockOut{
				Kind:       kindString(b.Kind),
				Text:       b.Text,
				Caption:    b.Caption,
				BBox:       newRect(b.BBox),
				FontSize:   b.FontSize,
				Confidence: b.Confidence,
			}
			if len(b.Hull) > 0 {
				bo.Hull = newPoints(b.Hull)
			}
			if includeChars {
				bo.Chars = newChars(b.Chars)
			}
			p.Blocks = append(p.Blocks, bo)
		}
		out.Pages = append(out.Pages, p)
	}
	enc := json.NewEncoder(os.Stdout)
	if pretty {
		enc.SetIndent("", "  ")
	}
	if err := enc.Encode(out); err != nil {
		fmt.Fprintln(os.Stderr, "encode:", err)
		os.Exit(1)
	}
}

type docOut struct {
	Source string    `json:"source"`
	Pages  []pageOut `json:"pages"`
}

type pageOut struct {
	Number int        `json:"number"`
	Blocks []blockOut `json:"blocks"`
}

type blockOut struct {
	Kind       string     `json:"kind"`
	Text       string     `json:"text"`
	Caption    string     `json:"caption,omitempty"`
	BBox       rectOut    `json:"bbox"`
	Hull       []pointOut `json:"hull,omitempty"`
	FontSize   float64    `json:"fontSize"`
	Confidence float64    `json:"confidence"`
	Chars      []charOut  `json:"chars,omitempty"`
}

type charOut struct {
	Rune             string   `json:"rune,omitempty"` // empty for NoRune slot
	BBox             rectOut  `json:"bbox"`
	FontSize         float64  `json:"fontSize,omitempty"`
	Orientation      float64  `json:"orientation,omitempty"`
	Origin           pointOut `json:"origin"`
	Advance          float64  `json:"advance,omitempty"`
	PartiallyClipped bool     `json:"partiallyClipped,omitempty"`
}

type rectOut struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

type pointOut struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

func newRect(r pdftext.Rect) rectOut {
	return rectOut{X: r.X, Y: r.Y, W: r.W, H: r.H}
}

func newPoints(ps []pdftext.Point) []pointOut {
	out := make([]pointOut, len(ps))
	for i, p := range ps {
		out[i] = pointOut{X: p.X, Y: p.Y}
	}
	return out
}

func newChars(cs []pdftext.Char) []charOut {
	out := make([]charOut, len(cs))
	for i, c := range cs {
		out[i] = charOut{
			Rune:             runeString(c.Rune),
			BBox:             newRect(c.BBox),
			FontSize:         c.FontSize,
			Orientation:      c.Orientation,
			Origin:           pointOut{X: c.Origin.X, Y: c.Origin.Y},
			Advance:          c.Advance,
			PartiallyClipped: c.PartiallyClipped,
		}
	}
	return out
}

func kindString(k pdftext.BlockKind) string {
	switch k {
	case pdftext.Paragraph:
		return "paragraph"
	case pdftext.Heading:
		return "heading"
	case pdftext.Table:
		return "table"
	case pdftext.List:
		return "list"
	case pdftext.Image:
		return "image"
	case pdftext.Irregular:
		return "irregular"
	case pdftext.Salvage:
		return "salvage"
	}
	return fmt.Sprintf("kind-%d", int(k))
}

func runeString(r rune) string {
	if r == pdftext.NoRune || r < 0 {
		return ""
	}
	return string(r)
}

// hasListMarker reports whether a line opens with a bullet glyph
// or a numeric "N." / "N)" prefix.
func hasListMarker(s string) bool {
	if s == "" {
		return false
	}
	r, sz := utf8.DecodeRuneInString(s)
	if isBulletRune(r) {
		return true
	}
	if r >= '0' && r <= '9' {
		i := sz
		for i < len(s) {
			r2, sz2 := utf8.DecodeRuneInString(s[i:])
			if r2 >= '0' && r2 <= '9' {
				i += sz2
				continue
			}
			return r2 == '.' || r2 == ')'
		}
	}
	return false
}

// dropListMarker strips the leading bullet / "N." / "N)" prefix
// from a list-item line and returns the remainder, trimmed.
func dropListMarker(s string) string {
	r, sz := utf8.DecodeRuneInString(s)
	if isBulletRune(r) {
		return strings.TrimSpace(s[sz:])
	}
	if r >= '0' && r <= '9' {
		i := sz
		for i < len(s) {
			r2, sz2 := utf8.DecodeRuneInString(s[i:])
			if r2 >= '0' && r2 <= '9' {
				i += sz2
				continue
			}
			if r2 == '.' || r2 == ')' {
				return strings.TrimSpace(s[i+sz2:])
			}
			break
		}
	}
	return s
}

func isBulletRune(r rune) bool {
	switch r {
	case '●', '○', '◆', '◇', '▪', '▫', '■', '□', '•', '·',
		'⬤', '◉', '◎', '★', '☆',
		'・', '‧', '∙',
		'🞐', '🞆', '🛆',
		'-', '*', '–', '—':
		return true
	}
	return false
}

func absf(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}

// Seq: test-verify.md | R128, R129, R130, R131
// runVerify reads a baseline text blob from in, extracts the PDF on
// doc, tokenizes both, and writes a comparison to out. It is a
// spot-check harness for development — the output is comparison
// info, never extracted text.
func runVerify(doc *pdftext.Doc, in io.Reader, out io.Writer) error {
	baseline, err := io.ReadAll(bufio.NewReader(in))
	if err != nil {
		return fmt.Errorf("read stdin: %w", err)
	}
	ptot := tokenCount(string(baseline))

	var sb strings.Builder
	for page := range doc.Pages() {
		for _, b := range page.Blocks() {
			if b.Caption != "" {
				sb.WriteString(b.Caption)
				sb.WriteByte(' ')
			}
			if b.Text != "" {
				sb.WriteString(b.Text)
				sb.WriteByte(' ')
			}
		}
	}
	ptxt := tokenCount(sb.String())

	inter := 0
	for w := range ptxt {
		if _, ok := ptot[w]; ok {
			inter++
		}
	}
	union := len(ptxt) + len(ptot) - inter
	jaccard := 0.0
	if union > 0 {
		jaccard = float64(inter) / float64(union)
	}

	fmt.Fprintf(out, "pdftotext tokens : %d (unique)\n", len(ptot))
	fmt.Fprintf(out, "pdftext tokens   : %d (unique)\n", len(ptxt))
	fmt.Fprintf(out, "intersection     : %d\n", inter)
	fmt.Fprintf(out, "union            : %d\n", union)
	fmt.Fprintf(out, "jaccard          : %.4f\n", jaccard)

	onlyPtot := diffTokens(ptot, ptxt)
	onlyPtxt := diffTokens(ptxt, ptot)
	fmt.Fprintf(out, "\nonly in pdftotext (%d):\n", len(onlyPtot))
	writeTokenList(out, onlyPtot)
	fmt.Fprintf(out, "\nonly in pdftext (%d):\n", len(onlyPtxt))
	writeTokenList(out, onlyPtxt)
	return nil
}

// Seq: test-verify.md | R129, R130
// wordRe matches maximal runs of Unicode letters and digits. Both
// sides tokenize with this same pattern so a mismatch is never an
// artifact of differing regexes.
var wordRe = regexp.MustCompile(`[\p{L}\p{N}]+`)

func tokenCount(s string) map[string]int {
	m := make(map[string]int)
	for _, w := range wordRe.FindAllString(s, -1) {
		m[strings.ToLower(w)]++
	}
	return m
}

type tokenCountPair struct {
	word  string
	count int
}

func diffTokens(a, b map[string]int) []tokenCountPair {
	out := make([]tokenCountPair, 0, len(a))
	for w, n := range a {
		if _, ok := b[w]; !ok {
			out = append(out, tokenCountPair{word: w, count: n})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].count != out[j].count {
			return out[i].count > out[j].count
		}
		return out[i].word < out[j].word
	})
	return out
}

func writeTokenList(out io.Writer, toks []tokenCountPair) {
	for _, t := range toks {
		fmt.Fprintf(out, "  %5d  %s\n", t.count, t.word)
	}
}
