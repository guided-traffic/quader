package untrusted_test

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// R-ARCH-028, formats/helm.md R-HELM-005: under EqualCopies a second copy of a file, spelled alike with the same bytes, is passed over and
// counted; whether the first was read whole, in part or not at all does not change that. Every other second entry of a name stays
// refused, and without the option an equal one too (Q-HELM-46). Unit, archives below 1 KiB, milliseconds.
func TestR_ARCH_028_AnEqualCopyOfAFileCountsOnce(t *testing.T) {
	dir := func(tw *tar.Writer, name string) {
		if err := tw.WriteHeader(&tar.Header{Name: name, Typeflag: tar.TypeDir, Mode: 0o755}); err != nil {
			t.Fatal(err)
		}
	}
	twins := tarGz(t, func(tw *tar.Writer) {
		file(t, tw, "c/a", "alpha")
		file(t, tw, "c/b", "beta")
		file(t, tw, "c/a", "alpha")
		file(t, tw, "c/empty", "")
		file(t, tw, "c/a", "alpha")
		file(t, tw, "c/empty", "")
	})
	for how, read := range map[string]func(*untrusted.TarReader) error{
		"not read":     func(*untrusted.TarReader) error { return nil },
		"read":         func(r *untrusted.TarReader) error { _, err := r.ReadEntry(0); return err },
		"streamed":     func(r *untrusted.TarReader) error { _, err := r.Stream(io.Discard); return err },
		"read in part": func(r *untrusted.TarReader) error { _, err := r.Read(make([]byte, 2)); return ignoreEOF(err) },
	} {
		r := untrusted.NewTarGz(context.Background(), bytes.NewReader(twins), untrusted.DefaultLimits(), untrusted.EqualCopies())
		var got []string
		for {
			e, err := r.Next()
			if errors.Is(err, io.EOF) && !untrusted.IsRefused(err) {
				break
			}
			if err != nil {
				t.Fatalf("%s: %v", how, err)
			}
			got = append(got, e.Name)
			if err := read(r); err != nil {
				t.Fatalf("%s: %s: %v", how, e.Name, err)
			}
		}
		if !slices.Equal(got, []string{"c/a", "c/b", "c/empty"}) {
			t.Errorf("%s: handed out %q", how, got)
		}
		if r.Entries() != 6 || r.Files() != 6 || r.Declared() != 19 {
			t.Errorf("%s: %d entries, %d files, %d bytes; a copy counts", how, r.Entries(), r.Files(), r.Declared())
		}
	}
	wantKind(t, walkWith(twins, untrusted.Limits{Entries: 5}, untrusted.EqualCopies()), errs.TooLarge)
	wantKind(t, walkWith(twins, untrusted.Limits{StreamBytes: 18}, untrusted.EqualCopies()), errs.TooLarge)
	if err := walkWith(twins, untrusted.DefaultLimits()); !untrusted.IsRefused(err) || !strings.Contains(err.Error(), `"c/a" is used by two entries`) {
		t.Errorf("without the option: %v", err)
	}

	const differ, twice = `holds the file "c/a" twice, and the two copies differ`, "is used by two entries"
	for name, c := range map[string]struct {
		want  string
		build func(tw *tar.Writer)
	}{
		"other bytes":  {differ, func(tw *tar.Writer) { file(t, tw, "c/a", "alpha"); file(t, tw, "c/a", "ALPHA") }},
		"another size": {differ, func(tw *tar.Writer) { file(t, tw, "c/a", "alpha"); file(t, tw, "c/a", "alpha\n") }},
		"a third copy of other bytes": {differ, func(tw *tar.Writer) {
			file(t, tw, "c/a", "alpha")
			file(t, tw, "c/a", "alpha")
			file(t, tw, "c/a", "omega")
		}},
		"another spelling":           {twice, func(tw *tar.Writer) { file(t, tw, "c/a", "alpha"); file(t, tw, "c/./a", "alpha") }},
		"a directory after the file": {twice, func(tw *tar.Writer) { file(t, tw, "c/a", ""); dir(tw, "c/a/") }},
		"a file after the directory": {twice, func(tw *tar.Writer) { dir(tw, "c/a"); file(t, tw, "c/a", "") }},
		"a directory twice":          {twice, func(tw *tar.Writer) { dir(tw, "c/a/"); dir(tw, "c/a/") }},
		"a link after the file":      {twice, func(tw *tar.Writer) { file(t, tw, "c/a", ""); symlink(t, tw, "c/a", "b", tar.TypeSymlink) }},
		"a file after the link":      {"spelling of the link", func(tw *tar.Writer) { symlink(t, tw, "c/A", "b", tar.TypeSymlink); file(t, tw, "c/a", "") }},
		"a link twice": {twice, func(tw *tar.Writer) {
			symlink(t, tw, "c/a", "b", tar.TypeSymlink)
			symlink(t, tw, "c/a", "b", tar.TypeSymlink)
		}},
		"a copy written through a link": {`lies below the link "C"`, func(tw *tar.Writer) {
			file(t, tw, "c/a", "alpha")
			symlink(t, tw, "C", "d", tar.TypeSymlink)
			file(t, tw, "c/a", "alpha")
		}},
	} {
		t.Run(name, func(t *testing.T) {
			err := walkWith(tarGz(t, c.build), untrusted.DefaultLimits(), untrusted.EqualCopies(), untrusted.ContainedSymlinks())
			wantKind(t, err, errs.Unprocessable)
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("%v, want %q", err, c.want)
			}
			var d *untrusted.CopiesDiffer
			if errors.As(err, &d) != (c.want == differ) || d != nil && d.Name != "c/a" {
				t.Errorf("%v carries %+v", err, d)
			}
		})
	}
}

// R-ARCH-028: what the option hashes of a file nobody read is held to the inflated cap alone, as bytes passed over are without it: not to
// the ratio of an entry and not to the bytes read into memory. Unit, 1 MiB of zeros in 1 KiB, milliseconds.
func TestR_ARCH_028_AFilePassedOverIsHashedWithinTheInflatedCapAlone(t *testing.T) {
	zeros := strings.Repeat("\x00", 1<<20)
	data := tarGz(t, func(tw *tar.Writer) { file(t, tw, "a", zeros); file(t, tw, "a", zeros); file(t, tw, "b", "x") })
	if err := walkWith(data, untrusted.Limits{UncompressedBytes: 1}, untrusted.EqualCopies()); err != nil {
		t.Error(err)
	}
	wantKind(t, walkWith(data, untrusted.Limits{StreamBytes: 1 << 20, Entries: 3}, untrusted.EqualCopies()), errs.TooLarge)
	if err := walkWith(data[:len(data)/2], untrusted.DefaultLimits(), untrusted.EqualCopies()); !untrusted.IsRefused(err) {
		t.Errorf("an archive cut inside a file passed over: %v", err)
	}
}

func ignoreEOF(err error) error {
	if errors.Is(err, io.EOF) {
		return nil
	}
	return err
}
