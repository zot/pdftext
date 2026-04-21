// CRC: crc-PageTree.md | Seq: seq-open.md, seq-page-extract.md
package pagetree

import (
	"fmt"

	"github.com/zot/pdftext/internal/parser"
)

// Resolver is the minimal parser surface needed for traversal.
type Resolver interface {
	Root() (parser.Dict, error)
	Deref(parser.Object) (parser.Object, error)
}

// Page is one leaf of the PDF page tree, with resources already
// inherited and /Contents left for the caller to resolve and decode.
type Page struct {
	Number    int         // 1-indexed
	Dict      parser.Dict // the leaf page dict itself
	Resources parser.Dict // effective (inherited) resources
	MediaBox  [4]float64
	CropBox   [4]float64
	Rotate    int
	Contents  parser.Object // /Contents entry (stream ref, array, etc.)
}

// Enumerate walks the page tree and returns pages in order.
func Enumerate(r Resolver) ([]Page, error) {
	root, err := r.Root()
	if err != nil {
		return nil, err
	}
	pagesRef, ok := root["Pages"]
	if !ok {
		return nil, fmt.Errorf("catalog missing /Pages")
	}
	pagesObj, err := r.Deref(pagesRef)
	if err != nil {
		return nil, err
	}
	pagesDict, ok := pagesObj.(parser.Dict)
	if !ok {
		return nil, fmt.Errorf("/Pages is not a dict")
	}
	var pages []Page
	ctx := inherit{}
	if err := walk(r, pagesDict, ctx, &pages); err != nil {
		return nil, err
	}
	for i := range pages {
		pages[i].Number = i + 1
	}
	return pages, nil
}

type inherit struct {
	resources parser.Dict
	mediaBox  [4]float64
	cropBox   [4]float64
	rotate    int
	setMedia  bool
	setCrop   bool
	setRotate bool
}

func walk(r Resolver, node parser.Dict, ctx inherit, out *[]Page) error {
	// Inherit resources / mediabox / cropbox / rotate. Each of
	// these entries may be an indirect reference, so Deref before
	// type-asserting or we silently lose the inheritance.
	if raw, ok := node["Resources"]; ok {
		if resolved, err := r.Deref(raw); err == nil {
			if res, ok := resolved.(parser.Dict); ok {
				ctx.resources = res
			}
		}
	}
	if raw, ok := node["MediaBox"]; ok {
		if resolved, err := r.Deref(raw); err == nil {
			if mb, ok := resolved.(parser.Array); ok {
				ctx.mediaBox = toRect(mb, r)
				ctx.setMedia = true
			}
		}
	}
	if raw, ok := node["CropBox"]; ok {
		if resolved, err := r.Deref(raw); err == nil {
			if cb, ok := resolved.(parser.Array); ok {
				ctx.cropBox = toRect(cb, r)
				ctx.setCrop = true
			}
		}
	}
	if rot, ok := parser.IntValue(node["Rotate"]); ok {
		ctx.rotate = int(rot)
		ctx.setRotate = true
	}

	// Intermediate nodes carry /Kids. Leaves don't — they have
	// /Contents or /MediaBox or neither (blank leaf). Using /Kids as
	// the discriminator is more robust than /Type, which some PDFs omit.
	if kidsObj, ok := node["Kids"]; ok {
		kidsResolved, err := r.Deref(kidsObj)
		if err != nil {
			return err
		}
		kids, ok := kidsResolved.(parser.Array)
		if !ok {
			return nil
		}
		for _, k := range kids {
			child, err := r.Deref(k)
			if err != nil {
				return err
			}
			childDict, ok := child.(parser.Dict)
			if !ok {
				continue
			}
			if err := walk(r, childDict, ctx, out); err != nil {
				return err
			}
		}
		return nil
	}
	// Leaf page. Resources may have come from a parent node.
	resources := ctx.resources
	if raw, ok := node["Resources"]; ok {
		if resolved, err := r.Deref(raw); err == nil {
			if v, ok := resolved.(parser.Dict); ok {
				resources = v
			}
		}
	}
	page := Page{
		Dict:      node,
		Resources: resources,
		MediaBox:  ctx.mediaBox,
		CropBox:   ctx.cropBox,
		Rotate:    ctx.rotate,
		Contents:  node["Contents"],
	}
	if !ctx.setCrop {
		page.CropBox = page.MediaBox
	}
	*out = append(*out, page)
	return nil
}

func toRect(arr parser.Array, r Resolver) [4]float64 {
	if len(arr) < 4 {
		return [4]float64{}
	}
	var out [4]float64
	for i := 0; i < 4; i++ {
		v, err := r.Deref(arr[i])
		if err != nil {
			continue
		}
		switch n := v.(type) {
		case parser.Integer:
			out[i] = float64(n)
		case parser.Real:
			out[i] = float64(n)
		}
	}
	return out
}
