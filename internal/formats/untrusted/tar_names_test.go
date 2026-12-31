package untrusted_test

import (
	"archive/tar"
	"bytes"
	"errors"
	"fmt"
	"io"
	"runtime"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// TestR_ARCH_028_AKeptNameHoldsItsOwnLengthAlone: what a tar reader holds of the names, and what a caller holds of the entries it was
// handed, stays within a small multiple of the names' own bytes, whatever else an entry's headers state and however the name is spelled.
// Unit tier, archives of 200 entries generated in memory, 2 MiB inflated each.
func TestR_ARCH_028_AKeptNameHoldsItsOwnLengthAlone(t *testing.T) {
	const entries, record = 200, 8 << 10
	header := func(name string) *tar.Header {
		return &tar.Header{
			Name: name, Typeflag: tar.TypeReg, Mode: 0o644, Format: tar.FormatPAX,
			PAXRecords: map[string]string{"comment": strings.Repeat("x", record)},
		}
	}
	link := func(name, to string) *tar.Header {
		h := header(name)
		h.Typeflag, h.Linkname = tar.TypeSymlink, to
		return h
	}
	hard := func(name, to string) *tar.Header {
		h := link(name, to)
		h.Typeflag = tar.TypeLink
		return h
	}
	for _, c := range []struct {
		what   string
		entry  func(i int) *tar.Header
		opts   []untrusted.TarOption
		reader bool // the caller keeps no entry
	}{
		{what: "files", entry: func(i int) *tar.Header { return header(fmt.Sprintf("é%d", i)) }},
		{
			what:  "files whose names end in slashes and dots",
			entry: func(i int) *tar.Header { return header(fmt.Sprintf("é%d%s", i, strings.Repeat("/.", 2000))) }, reader: true,
		},
		{
			what: "compared files", entry: func(i int) *tar.Header { return header(fmt.Sprintf("./é%d", i)) },
			opts: []untrusted.TarOption{untrusted.EqualCopiesAndModes()},
		},
		{
			what: "reserved names", entry: func(i int) *tar.Header { return header(fmt.Sprintf("é%d/PKG-INFO", i)) },
			opts: []untrusted.TarOption{untrusted.ReservedNames(untrusted.Reserve("*/PKG-INFO"))},
		},
		{
			what: "links", entry: func(i int) *tar.Header { return link(fmt.Sprintf("d/é%d", i), fmt.Sprintf("è%d", i)) },
			opts: []untrusted.TarOption{untrusted.ContainedSymlinks()},
		},
		{what: "hard links", entry: func(i int) *tar.Header {
			if i%2 == 0 {
				return header(fmt.Sprintf("é%d", i))
			}
			return hard(fmt.Sprintf("é%d", i), fmt.Sprintf("é%d", i-1))
		}, opts: []untrusted.TarOption{untrusted.HardLinks(), untrusted.ReservedNames(untrusted.Reserve("PKG-INFO"))}},
	} {
		t.Run(c.what, func(t *testing.T) {
			data := tarGz(t, func(tw *tar.Writer) {
				for i := range entries {
					if err := tw.WriteHeader(c.entry(i)); err != nil {
						t.Fatal(err)
					}
				}
			})
			before := live()
			tr := untrusted.NewTarGz(t.Context(), bytes.NewReader(data), untrusted.Limits{}, c.opts...)
			var kept []untrusted.Entry
			for range entries {
				e, err := tr.Next()
				if err != nil {
					t.Fatal(err)
				}
				if !c.reader {
					kept = append(kept, e)
				}
			}
			if held := int64(live()) - int64(before); held > entries*record/4 {
				t.Errorf("%d bytes are held of %d entries, want what their names come to", held, entries)
			}
			if _, err := tr.Next(); !errors.Is(err, io.EOF) {
				t.Fatal(err)
			}
			runtime.KeepAlive(kept)
			runtime.KeepAlive(data)
		})
	}
}
