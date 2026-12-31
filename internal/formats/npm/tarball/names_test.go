package tarball

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"runtime"
	"strings"
	"testing"
)

// TestR_NPM_007_AnInstallPathHoldsItsOwnLengthAlone: what the pass keeps of a name is the path the file is installed at, not the spelling
// it was read from. Unit tier, 1,000 empty files, 2 MiB of headers.
func TestR_NPM_007_AnInstallPathHoldsItsOwnLengthAlone(t *testing.T) {
	const files, steps = 1000, 400
	ents := goodEntries()
	for i := range files {
		ents = append(ents, ent{name: "package/" + strings.Repeat("./", steps) + fmt.Sprintf("f%d", i)})
	}
	data := buildTar(t, ents...)
	before, held := live(), int64(0)
	atEnd := readFunc(func([]byte) (int, error) { // the pass has kept nearly every name when it reads the end of the file
		if held == 0 {
			held = live() - before
		}
		return 0, io.EOF
	})
	if _, err := Validate(context.Background(), io.MultiReader(bytes.NewReader(data), atEnd), Limits{}); err != nil {
		t.Fatal(err)
	}
	if held > files*steps*3/2 {
		t.Errorf("%d bytes are held of %d files, want what their paths come to", held, files)
	}
	runtime.KeepAlive(data)
}

func live() int64 {
	var m runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&m)
	return int64(m.HeapAlloc) //nolint:gosec // the heap of a test
}
