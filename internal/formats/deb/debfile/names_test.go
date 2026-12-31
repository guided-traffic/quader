package debfile

import (
	"archive/tar"
	"bytes"
	"fmt"
	"runtime"
	"strings"
	"testing"
)

// TestR_DEB_039_TheTargetOfALinkHoldsItsOwnLengthAlone: a link's target is kept without the rest of its entry's headers. Unit tier, 200
// links, 3 MiB of headers.
func TestR_DEB_039_TheTargetOfALinkHoldsItsOwnLengthAlone(t *testing.T) {
	const links, record = 200, 16 << 10
	var data bytes.Buffer
	tw := tar.NewWriter(&data)
	for i := range links {
		if err := tw.WriteHeader(&tar.Header{
			Name: fmt.Sprintf("./usr/lib/l%d", i), Linkname: fmt.Sprintf("é%d", i), Typeflag: tar.TypeSymlink,
			Format: tar.FormatPAX, PAXRecords: map[string]string{"comment": strings.Repeat("x", record)},
		}); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	deb := dataDeb(t, "", data.Bytes())
	before := live()
	c, err := contentsOf(t, deb, "a")
	if err != nil {
		t.Fatal(err)
	}
	if held := live() - before; held > links*record/8 || len(c.Files) != links {
		t.Errorf("%d bytes are held of %d links, want what their names come to", held, len(c.Files))
	}
	runtime.KeepAlive(c)
	runtime.KeepAlive(deb)
	runtime.KeepAlive(&data)
}

func live() int64 {
	var m runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&m)
	return int64(m.HeapAlloc) //nolint:gosec // the heap of a test
}
