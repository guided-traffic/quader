package apkfile

import (
	"bytes"
	"fmt"
	"runtime"
	"strings"
	"testing"
)

// TestR_APK_003_TheNameOfAScriptHoldsItsOwnLengthAlone: a script's name is kept as cleaned, not in the spelling it was read from. Unit
// tier, 200 empty scripts, 1 MiB of headers.
func TestR_APK_003_TheNameOfAScriptHoldsItsOwnLengthAlone(t *testing.T) {
	const scripts, steps = 200, 2000
	extra := make([]entry, 0, scripts)
	for i := range scripts {
		extra = append(extra, entry{fmt.Sprintf(".script%d%s", i, strings.Repeat("/.", steps)), ""})
	}
	data := build(t, nil, info(""), extra)
	before := live()
	pkg, err := Read(bytes.NewReader(data), limits)
	if err != nil {
		t.Fatal(err)
	}
	if held := live() - before; held > scripts*steps/2 || len(pkg.Scripts) != scripts {
		t.Errorf("%d bytes are held of %d scripts, want what their names come to", held, len(pkg.Scripts))
	}
	runtime.KeepAlive(pkg)
	runtime.KeepAlive(data)
}

func live() int64 {
	var m runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&m)
	return int64(m.HeapAlloc) //nolint:gosec // the heap of a test
}
