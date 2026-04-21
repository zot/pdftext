// CRC: crc-Doc.md | Seq: seq-open.md, seq-salvage.md
package pdftext

import (
	"errors"
	"io"
	"iter"

	"github.com/zot/pdftext/internal/pagetree"
	"github.com/zot/pdftext/internal/parser"
)

// ErrEncrypted is returned from Open when the PDF is encrypted.
// pdftext refuses decryption because ark's store is plaintext —
// decrypt-then-persist would defeat the encryption the author chose.
var ErrEncrypted = parser.ErrEncrypted

// Option configures parsing behaviour.
type Option func(*options)

type options struct {
	withoutAnalyzer     bool
	analyzerDiagnostics io.Writer
}

// WithoutAnalyzer skips layout analysis. Page.Blocks returns nil while
// Page.Chars and Page.Paths remain populated.
func WithoutAnalyzer() Option {
	return func(o *options) { o.withoutAnalyzer = true }
}

// WithAnalyzerDiagnostics routes per-page clump and table-group
// summaries from the layout analyzer to w. Off by default. Intended
// for investigating misclassifications from downstream callers (e.g.
// ark's PDF chunker); never affects the returned Block structure.
func WithAnalyzerDiagnostics(w io.Writer) Option {
	return func(o *options) { o.analyzerDiagnostics = w }
}

// Doc represents a parsed PDF document.
type Doc struct {
	opts  options
	pdoc  *parser.Document
	pages []*Page
}

// Open parses a PDF from r. size is the total byte length.
//
// Returns ErrEncrypted for password- or certificate-protected PDFs
// without attempting decryption. Malformed PDFs trigger lenient
// recovery; unrecoverable structural failures return an error.
func Open(r io.ReaderAt, size int64, opts ...Option) (*Doc, error) {
	d := &Doc{}
	for _, o := range opts {
		o(&d.opts)
	}
	pdoc, err := parser.Parse(r, size)
	if err != nil {
		if errors.Is(err, parser.ErrEncrypted) {
			return nil, ErrEncrypted
		}
		return nil, err
	}
	d.pdoc = pdoc
	ptPages, err := pagetree.Enumerate(pdoc)
	if err != nil {
		return nil, err
	}
	d.pages = make([]*Page, len(ptPages))
	for i := range ptPages {
		d.pages[i] = &Page{
			doc:    d,
			number: ptPages[i].Number,
			pt:     ptPages[i],
		}
	}
	return d, nil
}

// Close releases resources held by the document.
func (d *Doc) Close() error {
	d.pages = nil
	return nil
}

// Pages iterates the document's pages in reading order, 1-indexed.
func (d *Doc) Pages() iter.Seq[*Page] {
	return func(yield func(*Page) bool) {
		for _, p := range d.pages {
			if !yield(p) {
				return
			}
		}
	}
}
