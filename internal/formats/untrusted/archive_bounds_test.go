package untrusted_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// TestR_CUR_034_EveryBoundOfAnArchiveIsMarked: the refusal of an archive at any bound of the shared readers names the bound: its key, its
// limit, a value past it, the entry the reader stood at where one is known, and that no setting raises it. The limits are lowered so that
// a few entries cross them. Unit, archives of a few kilobytes and one of 160 KiB, milliseconds.
func TestR_CUR_034_EveryBoundOfAnArchiveIsMarked(t *testing.T) {
	ctx := context.Background()
	// walk takes every entry and does do with it.
	walk := func(l untrusted.Limits, do func(*untrusted.TarReader) error, opts ...untrusted.TarOption) func([]byte) error {
		return func(b []byte) error {
			tr := untrusted.NewTarGz(ctx, bytes.NewReader(b), l, append(opts, untrusted.ContainedSymlinks())...)
			for {
				if _, err := tr.Next(); errors.Is(err, io.EOF) {
					return nil
				} else if err != nil {
					return err
				}
				if do == nil {
					continue
				}
				if err := do(tr); err != nil {
					return err
				}
			}
		}
	}
	read := func(tr *untrusted.TarReader) error { _, err := tr.ReadEntry(0); return err }
	stream := func(tr *untrusted.TarReader) error { _, err := tr.Stream(io.Discard); return err }
	files := func(body string, names ...string) []byte {
		return tarGz(t, func(tw *tar.Writer) {
			for _, n := range names {
				file(t, tw, n, body)
			}
		})
	}
	unzip := func(l untrusted.Limits, max int64) func([]byte) error {
		return func(b []byte) error {
			z, err := untrusted.NewZip(ctx, bytes.NewReader(b), int64(len(b)), l)
			if err != nil {
				return err
			}
			for _, e := range z.Entries() {
				if _, err := z.ReadEntry(e, max); err != nil {
					return err
				}
			}
			return nil
		}
	}
	zeros := strings.Repeat("\x00", 160<<10)
	var ended bytes.Buffer // an archive without an entry, and 1.25 MiB of zeros after its end, packed 8:1
	gz, _ := gzip.NewWriterLevel(&ended, gzip.HuffmanOnly)
	_, _ = gz.Write(make([]byte, 5<<18))
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	small := files("content", "a", "b", "c")
	links := linkArchive(t, "a=>b", "b=>c", "c=>d")
	for _, c := range []struct {
		name    string
		archive []byte
		read    func([]byte) error
		key     errs.BoundKey
		limit   int64 // 0: the reader's own, which the case does not lower
		entry   string
	}{
		{"tar: entries", small, walk(untrusted.Limits{Entries: 2}, nil), errs.BoundArchiveEntries, 2, ""},
		{"tar: declared bytes", small, walk(untrusted.Limits{StreamBytes: 10}, nil), errs.BoundArchiveUnpackedBytes, 10, ""},
		{"tar: inflated bytes", ended.Bytes(), walk(untrusted.Limits{Entries: 1, StreamBytes: 1}, nil), errs.BoundArchiveUnpackedBytes, 0, ""},
		{"tar: bytes read together", small, walk(untrusted.Limits{UncompressedBytes: 10}, read), errs.BoundArchiveReadBytes, 10, "b"},
		{"tar: one file", small, walk(untrusted.Limits{ManifestEntryBytes: 6}, read), errs.BoundArchiveEntryBytes, 6, "a"},
		{"tar: names", small, walk(untrusted.Limits{}, nil, untrusted.NameBytes(2)), errs.BoundArchiveNameBytes, 2, ""},
		{"tar: link targets", links, walk(untrusted.Limits{}, nil, untrusted.TargetBytes(2)), errs.BoundArchiveNameBytes, 2, ""},
		{"tar: links followed", links, walk(untrusted.Limits{}, nil, untrusted.LinkWork(1)), errs.BoundArchiveLinkBytes, 0, ""},
		{"tar: ratio of a file read", files(zeros, "z"), walk(untrusted.Limits{Ratio: 2}, read), errs.BoundArchiveRatio, 2, "z"},
		{"tar: ratio of the archive", files(zeros, "z"), walk(untrusted.Limits{Ratio: 2, RatioAllowance: 1 << 10}, stream), errs.BoundArchiveRatio, 2, "z"},
		{"tar: ratio of the zeros after the end", ended.Bytes(), walk(untrusted.Limits{Ratio: 2}, nil), errs.BoundArchiveRatio, 2, ""},
		{"zip: entries", buildZip(t, "a", "b", "c"), unzip(untrusted.Limits{Entries: 2}, 0), errs.BoundArchiveEntries, 2, ""},
		{"zip: declared bytes", buildZip(t, "a", "b", "c"), unzip(untrusted.Limits{StreamBytes: 20}, 0), errs.BoundArchiveUnpackedBytes, 20, ""},
		{"zip: bytes read together", buildZip(t, "a", "b"), unzip(untrusted.Limits{UncompressedBytes: 20}, 100), errs.BoundArchiveReadBytes, 20, "b"},
		{"zip: one file", buildZip(t, "a", "b"), unzip(untrusted.Limits{}, 6), errs.BoundArchiveEntryBytes, 6, "a"},
		{"zip: names", buildZip(t, "a", "b"), unzip(untrusted.Limits{NameBytes: 1}, 100), errs.BoundArchiveNameBytes, 1, ""},
		{"zip: extra fields and comments", nil, func([]byte) error { return untrusted.ExtrasPastTheBound() }, errs.BoundArchiveNameBytes, 0, ""},
		{"ar: members", []byte("!<arch>\n" + strings.Repeat(fmt.Sprintf("%-16s%-12d%-6d%-6d%-8s%-10d`\n", "a", 0, 0, 0, "100644", 0), 9)), func(b []byte) error {
			_, err := untrusted.NewAr(bytes.NewReader(b), int64(len(b)), untrusted.Limits{})
			return err
		}, errs.BoundArchiveEntries, 8, ""},
	} {
		err := c.read(c.archive)
		b, ok := errs.BoundOf(err)
		if !ok || !untrusted.IsTooLarge(err) {
			t.Errorf("%s: %v has no bound", c.name, err)
			continue
		}
		if b.Key != c.key || c.limit != 0 && b.Limit != c.limit || b.Value <= b.Limit || b.Entry != c.entry {
			t.Errorf("%s: %+v, want %s at %d, entry %q", c.name, b, c.key, c.limit, c.entry)
		}
		if b.Raised().By != errs.RaisedByNobody || b.Raised().Setting != "" {
			t.Errorf("%s: raised by %+v, want nobody", c.name, b.Raised())
		}
	}
}
