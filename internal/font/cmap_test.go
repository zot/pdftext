package font

import "testing"

// Test_runeFromHex_Ligatures — ToUnicode CMap entries commonly map
// a ligature glyph to the decomposed Unicode sequence ("ff", "fi",
// …). Returning only the first rune produced "diferent" for
// "different" in real PDFs. The decoder now recomposes known Latin
// ligatures into their single-codepoint form so NFKC downstream can
// decompose them again with correct byte-alignment.
func Test_runeFromHex_Ligatures(t *testing.T) {
	utf16BE := func(rs ...rune) []byte {
		out := make([]byte, 0, len(rs)*2)
		for _, r := range rs {
			if r > 0xFFFF {
				r -= 0x10000
				hi := 0xD800 + (r >> 10)
				lo := 0xDC00 + (r & 0x3FF)
				out = append(out, byte(hi>>8), byte(hi&0xFF), byte(lo>>8), byte(lo&0xFF))
				continue
			}
			out = append(out, byte(r>>8), byte(r&0xFF))
		}
		return out
	}
	cases := []struct {
		name string
		in   []rune
		want rune
	}{
		{"ff", []rune{'f', 'f'}, '\uFB00'},
		{"fi", []rune{'f', 'i'}, '\uFB01'},
		{"fl", []rune{'f', 'l'}, '\uFB02'},
		{"ffi", []rune{'f', 'f', 'i'}, '\uFB03'},
		{"ffl", []rune{'f', 'f', 'l'}, '\uFB04'},
		{"st", []rune{'s', 't'}, '\uFB06'},
		{"single-bmp", []rune{'A'}, 'A'},
		{"surrogate-pair", []rune{0x1D400}, 0x1D400},
		{"unknown-multi-falls-to-first", []rune{'a', 'b'}, 'a'},
	}
	for _, tc := range cases {
		got := runeFromHex(utf16BE(tc.in...))
		if got != tc.want {
			t.Errorf("%s: got %U, want %U", tc.name, got, tc.want)
		}
	}
}

// Test_ParseCMap_LigatureBfchar — end-to-end: a bfchar entry
// mapping a CID to a four-byte "ff" destination lookups to U+FB00.
func Test_ParseCMap_LigatureBfchar(t *testing.T) {
	src := []byte("1 beginbfchar\n<0003> <00660066>\nendbfchar\n")
	cmap, err := ParseCMap(src)
	if err != nil {
		t.Fatalf("ParseCMap: %v", err)
	}
	got, ok := cmap.Lookup(0x0003)
	if !ok {
		t.Fatal("Lookup failed for mapped code")
	}
	if got != '\uFB00' {
		t.Errorf("got %U, want U+FB00 (ﬀ)", got)
	}
}
