package crate

import (
	"context"
	"errors"
	"io"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// About is what [package] says of a crate for the people who look at it (R-CARGO-023): a remote's crate is described by it, a publish by
// its JSON. A value of another type than Cargo writes is left out and refuses nothing.
type About struct {
	Description, License, LicenseFile   string
	Homepage, Documentation, Repository string
	Keywords, Categories, Authors       []string
	// Readme are the paths below the package's folder at which the README may be, the first first: the one the manifest names, Cargo's
	// own names where it names none, and none where it says false or names a file outside the package.
	Readme []string
}

// about reads what p, the table [package], says of the crate.
func about(p map[string]any) About {
	a := About{
		Description: said(p, "description"), License: said(p, "license"), LicenseFile: said(p, either(p, "license-file", "license_file")),
		Homepage: said(p, "homepage"), Documentation: said(p, "documentation"), Repository: said(p, "repository"),
		Keywords: saidList(p, "keywords"), Categories: saidList(p, "categories"), Authors: saidList(p, "authors"),
	}
	switch v := p["readme"].(type) {
	case nil:
		a.Readme = []string{"README.md", "README.txt", "README"} // what Cargo looks for, in its order
	case bool:
		if v {
			a.Readme = []string{"README.md"}
		}
	case string:
		if at := path.Clean(v); v != "" && at != "." && !path.IsAbs(at) && at != ".." && !strings.HasPrefix(at, "../") {
			a.Readme = []string{at}
		}
	}
	return a
}

func said(p map[string]any, key string) string {
	s, _ := p[key].(string)
	return s
}

func saidList(p map[string]any, key string) []string {
	raw, _ := p[key].([]any)
	var out []string
	for _, v := range raw {
		if s, ok := v.(string); ok && s != "" {
			out = append(out, s)
		}
	}
	return out
}

// Readme is a crate's README read from its .crate: File is its path below the package's folder, Text its content as valid UTF-8, and Cut
// says that the file is longer than Text.
type Readme struct {
	File, Text string
	Cut        bool
}

// ReadReadme reads the README of the .crate in r, which [Read] took for want: the first of the paths at (About.Readme) that the package
// holds, at most limit bytes of it, cut on a character's boundary. The walk ends as soon as nothing better can follow. found is false for a
// package without one and for a file the untrusted reader refuses; a read that did not end in time is a refusal of the .crate, and the end
// of ctx and a failure of r pass through.
func ReadReadme(ctx context.Context, r io.Reader, l untrusted.Limits, want Want, at []string, limit int) (best Readme, found bool, err error) {
	if len(at) == 0 {
		return Readme{}, false, nil
	}
	l = l.Tighten(untrusted.Limits{ManifestEntryBytes: MaxManifestBytes})
	rctx, cancel := l.Context(ctx)
	defer cancel()
	tr := untrusted.NewTarGz(rctx, r, l, untrusted.PassBounds(MaxEntries, 0))
	defer tr.Close()
	rank := len(at)
	for rank > 0 {
		e, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return Readme{}, false, notRead(rctx, err)
		}
		name, below := strings.CutPrefix(e.Name, folder(want)+"/")
		i := slices.Index(at[:rank], name)
		if !below || e.Dir || i < 0 {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(tr, int64(limit)+1))
		if err != nil {
			return Readme{}, false, notRead(rctx, err)
		}
		head, longer := Cut(string(data), limit)
		text, grown := Cut(strings.ToValidUTF8(head, "\uFFFD"), limit) // the replacement is longer than the byte it stands for
		best, rank = Readme{File: name, Text: text, Cut: longer || grown}, i
	}
	return best, best.Text != "", nil
}

// notRead is nil for what the untrusted reader refuses: such a file is no README to show. A read whose time is up refuses the .crate, since
// it says nothing of the README.
func notRead(ctx context.Context, err error) error {
	if cerr := untrusted.Interrupted(ctx); cerr != nil {
		return cerr
	}
	if untrusted.IsTimeUp(err) {
		return refusal(ctx, err)
	}
	if untrusted.IsTooLarge(err) || untrusted.IsRefused(err) {
		return nil
	}
	return err
}

// Cut is s of at most limit bytes, cut on a character's boundary, and whether it was cut.
func Cut(s string, limit int) (string, bool) {
	if len(s) <= limit {
		return s, false
	}
	for limit > 0 && !utf8.RuneStart(s[limit]) {
		limit--
	}
	return s[:limit], true
}
