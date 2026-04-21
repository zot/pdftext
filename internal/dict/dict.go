// Package dict is an embedded English wordlist used by the
// hyphen-join heuristic: `char-\nacter` joins to `character` only
// when the joined form is a real word.
//
// The wordlist is fetched from the eneko/data-repository mirror of
// Unix `/usr/share/dict/words` and committed to the repo so builds
// have no network dependency.
package dict

import (
	"bufio"
	"bytes"
	_ "embed"
	"strings"
	"sync"

	"github.com/ulikunitz/xz"
)

//go:generate sh -c "aspell -l en dump master | sort -u | xz -9 -e -c > words.txt.xz"

//go:embed words.txt.xz
var raw []byte

var (
	once sync.Once
	set  map[string]struct{}
)

// Contains reports whether w is a known word, case-insensitively.
// The wordlist loads on first call.
func Contains(w string) bool {
	once.Do(load)
	_, ok := set[strings.ToLower(w)]
	return ok
}

func load() {
	set = make(map[string]struct{}, 128*1024)
	r, err := xz.NewReader(bytes.NewReader(raw))
	if err != nil {
		return
	}
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := strings.ToLower(strings.TrimSpace(sc.Text()))
		if line != "" {
			set[line] = struct{}{}
		}
	}
}
