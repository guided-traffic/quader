package nupkg

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_CUR_034_EveryBoundOfAPackageIsMarked: the refusal of a package at any bound names the bound, and an operator with the setting only
// where the configuration sets the limit: the entries and the declared bytes always, the ratio and the .nuspec where it lowers them, whose
// default is their maximum. Unit, packages of a few kilobytes, milliseconds.
func TestR_CUR_034_EveryBoundOfAPackageIsMarked(t *testing.T) {
	const operator, nobody = errs.RaisedByOperator, errs.RaisedByNobody
	zeros := make([]byte, 64<<10)
	flat := good().with(ent{name: "lib/zeros.bin", body: zeros})
	readAll := func(max int64) func(*Archive, Entry) error {
		return func(a *Archive, e Entry) error { _, err := a.Read(context.Background(), e, max); return err }
	}
	head := func(a *Archive, e Entry) error { _, err := a.Head(context.Background(), e, 10); return err }
	stream := func(a *Archive, e Entry) error { _, err := a.Stream(context.Background(), e); return err }
	for _, c := range []struct {
		name    string
		pkg     build
		lim     Limits
		read    func(*Archive, Entry) error // of every entry; nil inspects the package
		key     errs.BoundKey
		limit   int64
		entry   string
		by      errs.Raiser
		setting string
	}{
		{"entries", good(), Limits{MaxEntries: 4}, nil, errs.BoundArchiveEntries, 4, "", operator, "nuget.archive.max_entries"},
		{"declared bytes", good(), Limits{MaxUncompressedBytes: 100}, nil, errs.BoundArchiveUnpackedBytes, 100, "", operator, "nuget.archive.max_uncompressed_bytes"},
		{"the .nuspec, lowered", good(), Limits{MaxNuspecBytes: 100}, nil, errs.BoundArchiveEntryBytes, 100, "Acme.Widgets.nuspec", operator, "nuget.archive.max_nuspec_bytes"},
		{
			"the .nuspec",
			build{ents: []ent{{name: "a.nuspec", body: bytes.Repeat([]byte("<!-- x -->"), 150_000), stored: true}}},
			Limits{},
			nil,
			errs.BoundArchiveEntryBytes, 1 << 20, "a.nuspec", nobody, "",
		},
		{"the ratio, lowered", flat, Limits{MaxRatio: 5}, head, errs.BoundArchiveRatio, 5, "lib/zeros.bin", operator, "nuget.archive.max_compression_ratio"},
		{"the ratio", flat, Limits{}, stream, errs.BoundArchiveRatio, DefaultMaxRatio, "lib/zeros.bin", nobody, ""},
		{"the ratio of an entry read", flat, Limits{}, readAll(1 << 20), errs.BoundArchiveRatio, DefaultMaxRatio, "lib/zeros.bin", nobody, ""},
		{"an entry", good(), Limits{}, readAll(500), errs.BoundArchiveEntryBytes, 500, "lib/net8.0/Acme.Widgets.dll", nobody, ""},
		{"the bytes read together", good(), Limits{MaxReadBytes: 500}, readAll(1 << 20), errs.BoundArchiveReadBytes, 500, "lib/net8.0/Acme.Widgets.dll", nobody, ""},
	} {
		data := mustBytes(t, c.pkg)
		_, err := inspect(t, data, c.lim)
		if c.read != nil {
			a, oerr := Open(context.Background(), bytes.NewReader(data), int64(len(data)), c.lim)
			if oerr != nil {
				t.Errorf("%s: %v", c.name, oerr)
				continue
			}
			for _, e := range a.Entries() {
				if strings.HasSuffix(e.Name, "/") {
					continue
				}
				if err = c.read(a, e); err != nil {
					break
				}
			}
		}
		b, ok := errs.BoundOf(err)
		if !ok || b.Key != c.key || b.Limit != c.limit || b.Value <= b.Limit || b.Entry != c.entry {
			t.Errorf("%s: %v, bound %+v, want %s at %d, entry %q", c.name, err, b, c.key, c.limit, c.entry)
		}
		if r := b.Raised(); r.By != c.by || r.Setting != c.setting {
			t.Errorf("%s: raised by %+v, want %s %s", c.name, r, c.by, c.setting)
		}
	}
}
