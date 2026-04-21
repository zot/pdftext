// CRC: crc-Filter.md | Seq: seq-open.md, seq-salvage.md
package parser

import (
	"bytes"
	"compress/lzw"
	"compress/zlib"
	"encoding/ascii85"
	"errors"
	"fmt"
	"io"
)

// DecodeStream decodes a Stream using the filter chain declared in its
// dictionary. Applies /Filter (may be a single Name or an Array) with
// /DecodeParms (matching single Dict or Array) in order.
func DecodeStream(s Stream) ([]byte, error) {
	filters, err := streamFilters(s.Dict)
	if err != nil {
		return nil, err
	}
	params := streamParams(s.Dict)
	return Decode(filters, params, s.Raw)
}

func streamFilters(d Dict) ([]Name, error) {
	v, ok := d["Filter"]
	if !ok {
		return nil, nil
	}
	switch f := v.(type) {
	case Name:
		return []Name{f}, nil
	case Array:
		out := make([]Name, 0, len(f))
		for _, e := range f {
			n, ok := e.(Name)
			if !ok {
				return nil, fmt.Errorf("filter entry is not a Name")
			}
			out = append(out, n)
		}
		return out, nil
	case Null:
		return nil, nil
	}
	return nil, fmt.Errorf("unsupported /Filter value type")
}

func streamParams(d Dict) []Dict {
	v, ok := d["DecodeParms"]
	if !ok {
		return nil
	}
	switch p := v.(type) {
	case Dict:
		return []Dict{p}
	case Array:
		out := make([]Dict, len(p))
		for i, e := range p {
			if dd, ok := e.(Dict); ok {
				out[i] = dd
			}
		}
		return out
	case Null:
		return nil
	}
	return nil
}

// Decode applies a PDF stream's filter chain to encoded bytes.
func Decode(filters []Name, params []Dict, encoded []byte) ([]byte, error) {
	data := encoded
	for i, f := range filters {
		var p Dict
		if i < len(params) {
			p = params[i]
		}
		decoded, err := decodeOne(f, p, data)
		if err != nil {
			return nil, fmt.Errorf("filter %s: %w", f, err)
		}
		data = decoded
	}
	return data, nil
}

func decodeOne(name Name, params Dict, data []byte) ([]byte, error) {
	switch name {
	case "FlateDecode", "Fl":
		return decodeFlate(data, params)
	case "ASCIIHexDecode", "AHx":
		return decodeASCIIHex(data)
	case "ASCII85Decode", "A85":
		return decodeASCII85(data)
	case "LZWDecode", "LZW":
		return decodeLZW(data, params)
	case "RunLengthDecode", "RL":
		return decodeRunLength(data)
	case "DCTDecode", "DCT", "CCITTFaxDecode", "CCF", "JBIG2Decode", "JPXDecode":
		// Pass-through: we don't render images.
		return data, nil
	case "Crypt":
		// Encryption is refused at the document level; a stream with
		// /Crypt shouldn't reach here.
		return nil, errors.New("Crypt filter: encrypted streams are not supported")
	}
	return nil, fmt.Errorf("unsupported filter %q", name)
}

func decodeFlate(data []byte, params Dict) ([]byte, error) {
	r, err := zlib.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer r.Close()
	raw, err := io.ReadAll(r)
	if err != nil && err != io.EOF {
		return nil, err
	}
	return applyPredictor(raw, params)
}

func decodeLZW(data []byte, params Dict) ([]byte, error) {
	early := 1
	if params != nil {
		if v, ok := params["EarlyChange"]; ok {
			if n, ok := IntValue(v); ok {
				early = int(n)
			}
		}
	}
	_ = early // Go's compress/lzw assumes EarlyChange=1.
	r := lzw.NewReader(bytes.NewReader(data), lzw.MSB, 8)
	defer r.Close()
	raw, err := io.ReadAll(r)
	if err != nil && err != io.EOF {
		return nil, err
	}
	return applyPredictor(raw, params)
}

func decodeASCIIHex(data []byte) ([]byte, error) {
	out := make([]byte, 0, len(data)/2+1)
	var nyb byte
	haveNyb := false
	for _, b := range data {
		if b == '>' {
			break
		}
		if isWhitespace(b) {
			continue
		}
		v, ok := hexDigit(b)
		if !ok {
			return nil, fmt.Errorf("ASCIIHex: invalid digit %q", b)
		}
		if haveNyb {
			out = append(out, (nyb<<4)|v)
			haveNyb = false
		} else {
			nyb = v
			haveNyb = true
		}
	}
	if haveNyb {
		out = append(out, nyb<<4)
	}
	return out, nil
}

func decodeASCII85(data []byte) ([]byte, error) {
	// Strip whitespace, <~ prefix, ~> suffix.
	cleaned := make([]byte, 0, len(data))
	for _, b := range data {
		if !isWhitespace(b) {
			cleaned = append(cleaned, b)
		}
	}
	d := cleaned
	if bytes.HasPrefix(d, []byte("<~")) {
		d = d[2:]
	}
	if i := bytes.Index(d, []byte("~>")); i >= 0 {
		d = d[:i]
	}
	dst := make([]byte, 4*len(d)+4)
	n, _, err := ascii85.Decode(dst, d, true)
	if err != nil {
		return nil, err
	}
	return dst[:n], nil
}

func decodeRunLength(data []byte) ([]byte, error) {
	out := make([]byte, 0, len(data))
	i := 0
	for i < len(data) {
		b := data[i]
		i++
		switch {
		case b == 128:
			return out, nil // EOD
		case b < 128:
			n := int(b) + 1
			if i+n > len(data) {
				return nil, errors.New("RunLength: truncated literal run")
			}
			out = append(out, data[i:i+n]...)
			i += n
		default:
			if i >= len(data) {
				return nil, errors.New("RunLength: truncated repeat")
			}
			n := 257 - int(b)
			for j := 0; j < n; j++ {
				out = append(out, data[i])
			}
			i++
		}
	}
	return out, nil
}

// applyPredictor reverses PNG or TIFF predictor filtering that may have
// been applied before Flate/LZW compression. Default predictor 1 = no
// filtering.
func applyPredictor(data []byte, params Dict) ([]byte, error) {
	if params == nil {
		return data, nil
	}
	pred := 1
	if v, ok := params["Predictor"]; ok {
		if n, ok := IntValue(v); ok {
			pred = int(n)
		}
	}
	if pred == 1 {
		return data, nil
	}
	columns := 1
	if v, ok := params["Columns"]; ok {
		if n, ok := IntValue(v); ok {
			columns = int(n)
		}
	}
	colors := 1
	if v, ok := params["Colors"]; ok {
		if n, ok := IntValue(v); ok {
			colors = int(n)
		}
	}
	bpc := 8
	if v, ok := params["BitsPerComponent"]; ok {
		if n, ok := IntValue(v); ok {
			bpc = int(n)
		}
	}
	bpp := (colors*bpc + 7) / 8
	rowBytes := (columns*colors*bpc + 7) / 8
	if pred == 2 {
		return applyTIFFPredictor(data, rowBytes, bpp)
	}
	if pred >= 10 && pred <= 15 {
		return applyPNGPredictor(data, rowBytes, bpp)
	}
	return nil, fmt.Errorf("unsupported predictor %d", pred)
}

func applyTIFFPredictor(data []byte, rowBytes, bpp int) ([]byte, error) {
	if rowBytes <= 0 || bpp <= 0 {
		return data, nil
	}
	out := make([]byte, len(data))
	for r := 0; r < len(data); r += rowBytes {
		end := r + rowBytes
		if end > len(data) {
			end = len(data)
		}
		for i := r; i < end; i++ {
			if i-r < bpp {
				out[i] = data[i]
			} else {
				out[i] = data[i] + out[i-bpp]
			}
		}
	}
	return out, nil
}

func applyPNGPredictor(data []byte, rowBytes, bpp int) ([]byte, error) {
	if rowBytes <= 0 {
		return data, nil
	}
	row := rowBytes + 1 // +1 for the filter-type tag byte
	out := make([]byte, 0, len(data))
	prev := make([]byte, rowBytes)
	for i := 0; i+1 <= len(data); i += row {
		end := i + row
		if end > len(data) {
			break
		}
		tag := data[i]
		curr := data[i+1 : end]
		recon := make([]byte, rowBytes)
		switch tag {
		case 0: // None
			copy(recon, curr)
		case 1: // Sub
			for j := 0; j < rowBytes; j++ {
				left := byte(0)
				if j >= bpp {
					left = recon[j-bpp]
				}
				recon[j] = curr[j] + left
			}
		case 2: // Up
			for j := 0; j < rowBytes; j++ {
				recon[j] = curr[j] + prev[j]
			}
		case 3: // Average
			for j := 0; j < rowBytes; j++ {
				left := byte(0)
				if j >= bpp {
					left = recon[j-bpp]
				}
				recon[j] = curr[j] + byte((int(left)+int(prev[j]))/2)
			}
		case 4: // Paeth
			for j := 0; j < rowBytes; j++ {
				left := byte(0)
				if j >= bpp {
					left = recon[j-bpp]
				}
				up := prev[j]
				ul := byte(0)
				if j >= bpp {
					ul = prev[j-bpp]
				}
				recon[j] = curr[j] + paeth(left, up, ul)
			}
		default:
			return nil, fmt.Errorf("PNG predictor: unknown filter tag %d", tag)
		}
		out = append(out, recon...)
		prev = recon
	}
	return out, nil
}

func paeth(a, b, c byte) byte {
	p := int(a) + int(b) - int(c)
	pa := abs(p - int(a))
	pb := abs(p - int(b))
	pc := abs(p - int(c))
	if pa <= pb && pa <= pc {
		return a
	}
	if pb <= pc {
		return b
	}
	return c
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
