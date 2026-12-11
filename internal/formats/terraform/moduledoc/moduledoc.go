// Package moduledoc finds the README of a Terraform module in its archive (formats/terraform.md R-TF-022, Q-TF-70): the file at the
// module's root, which is the root of the archive as Terraform and OpenTofu unpack a registry module (a remote stores GitHub's archive
// without its top directory, R-TF-017), README.md first, then the other spellings in the order Helm ranks a chart's (README.markdown and
// README.txt, then README), the case of the name ignored. A README below the root is not the module's: a submodule's
// (modules/<name>/README.md) and an example's (examples/<name>/README.md) are left.
//
//	archive.tar.gz                      taken
//	├── README.md                       yes, rank 3
//	├── readme.txt                      only without a README.md (rank 2)
//	├── main.tf
//	├── modules/vpc/README.md           no: below the root
//	└── examples/basic/README.md        no: below the root
//
// The text is cut at rows.MaxReadmeBytes, made valid UTF-8 and ended at a NUL; an empty one is none. The renderer of the package screens
// sanitizes it when it is shown (R-UI-008). The archives are read through the bounded readers of internal/formats/untrusted and nothing
// is unpacked. It is a leaf the format (the publish and a remote's fill read the README in the pass that checks the archive) and its
// data port (the job terraform-reindex reads it from the stored archive) share; it imports only internal/formats/untrusted, the format's
// rows and the standard library.
package moduledoc

import (
	"context"
	"errors"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// Limits are the bounds of a pass over a module archive (R-TF-004): a module is small, a pass inflates at most 1 GiB, and no entry is
// read into memory beyond the README's bound. The format declares them as its own, so a publish, a fill and the reindex read one way.
var Limits = untrusted.Limits{Entries: 10_000, Ratio: 100, StreamBytes: 1 << 30}

// Rank orders the names of a README at the module's root: 3 for README.md, 2 for README.markdown and README.txt, 1 for README, 0 for any
// other name and for every name below the root. name is relative to the archive's root; a leading "./", as tar writes it, is dropped.
func Rank(name string) int {
	name = strings.TrimPrefix(name, "./")
	if strings.Contains(name, "/") {
		return 0
	}
	switch strings.ToLower(name) {
	case "readme.md":
		return 3
	case "readme.markdown", "readme.txt":
		return 2
	case "readme":
		return 1
	}
	return 0
}

// Finder keeps the best README of one walk over an archive's entries.
type Finder struct {
	best rows.Readme
	rank int
}

// Wants reports whether the regular file name is a README at the module's root that outranks the one the finder holds.
func (f *Finder) Wants(name string) bool { return Rank(name) > f.rank }

// Take reads a file Wants: read copies the whole entry to the writer it is handed, so that a bounded reader sees every byte of it; the
// finder keeps the first rows.MaxReadmeBytes. An error of read is returned as it is; an empty text changes nothing.
func (f *Finder) Take(name string, read func(io.Writer) error) error {
	c := &capped{}
	if err := read(c); err != nil {
		return err
	}
	if text := Text(c.buf, c.cut); text != "" {
		f.best, f.rank = rows.Readme{File: strings.TrimPrefix(name, "./"), Text: text}, Rank(name)
	}
	return nil
}

// Done reports that the finder holds a README.md, which no other file outranks.
func (f *Finder) Done() bool { return f.rank == 3 }

// Readme is the README found; the zero value for none.
func (f *Finder) Readme() rows.Readme { return f.best }

// capped keeps the first rows.MaxReadmeBytes written to it and counts the rest away.
type capped struct {
	buf []byte
	cut bool
}

func (c *capped) Write(p []byte) (int, error) {
	n := len(p)
	if room := rows.MaxReadmeBytes - len(c.buf); n > room {
		c.cut = true
		p = p[:max(room, 0)]
	}
	c.buf = append(c.buf, p...)
	return n, nil
}

// Text is the stored form of a README's bytes: a rune that the cut at the bound split is dropped, an invalid sequence becomes U+FFFD,
// the text ends at its first NUL, which no text holds and PostgreSQL does not store, a byte order mark is dropped, and the result is at
// most rows.MaxReadmeBytes long. A text of white space alone is none (""). cut says the bytes were cut at the bound.
func Text(b []byte, cut bool) string {
	if cut {
		// The last rune may have been split by the bound: drop its start rather than show a replacement character.
		for i := len(b) - 1; i >= 0 && i >= len(b)-utf8.UTFMax; i-- {
			if utf8.RuneStart(b[i]) {
				if !utf8.FullRune(b[i:]) {
					b = b[:i]
				}
				break
			}
		}
	}
	s := strings.ToValidUTF8(string(b), "\ufffd")
	if i := strings.IndexByte(s, 0); i >= 0 {
		s = s[:i]
	}
	s = strings.TrimPrefix(s, "\ufeff")
	// A replacement character is longer than the byte it replaces: hold the bound on a rune's start.
	for len(s) > rows.MaxReadmeBytes {
		_, n := utf8.DecodeLastRuneInString(s)
		s = s[:len(s)-n]
	}
	if strings.TrimSpace(s) == "" {
		return ""
	}
	return s
}

// FromTarGz reads the README of the module in a gzip-compressed tar archive, through the bounded reader with l. The walk stops at a
// README.md. A refusal of the reader or a bound crossed is the reader's error (untrusted.IsRefused, untrusted.IsTooLarge); the failure
// of the source is its own.
func FromTarGz(ctx context.Context, r io.Reader, l untrusted.Limits) (rows.Readme, error) {
	t := untrusted.NewTarGz(ctx, r, l)
	var f Finder
	for !f.Done() {
		e, err := t.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return rows.Readme{}, err
		}
		if e.Dir || e.Link || !f.Wants(e.Name) {
			continue
		}
		if err := f.Take(e.Name, func(w io.Writer) error { _, err := t.Stream(w); return err }); err != nil {
			return rows.Readme{}, err
		}
	}
	return f.Readme(), nil
}

// FromZip reads the README of the module in a zip archive of size bytes, through the bounded reader with l.
func FromZip(ctx context.Context, ra io.ReaderAt, size int64, l untrusted.Limits) (rows.Readme, error) {
	z, err := untrusted.NewZip(ctx, ra, size, l)
	if err != nil {
		return rows.Readme{}, err
	}
	return FromZipReader(z)
}

// FromZipReader reads the README of the module in an opened zip archive within the bounds it was opened with: the root's files from
// the highest rank down, in the archive's order within a rank, until one has text. Only those files are read.
func FromZipReader(z *untrusted.ZipReader) (rows.Readme, error) {
	var f Finder
	for rank := 3; rank > 0; rank-- {
		for _, e := range z.Entries() {
			if e.Dir || Rank(e.Name) != rank {
				continue
			}
			if err := f.Take(e.Name, func(w io.Writer) error { _, err := z.StreamEntry(e, 0, w); return err }); err != nil {
				return rows.Readme{}, err
			}
			if f.rank > 0 {
				return f.Readme(), nil
			}
		}
	}
	return rows.Readme{}, nil
}
