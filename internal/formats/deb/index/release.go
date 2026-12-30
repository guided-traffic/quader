package index

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats/deb/control"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
)

// MaxArchitectures is the bound on the architectures of a suite (R-DEB-009).
const MaxArchitectures = 32

// DefaultArchitectures are the architectures of a repository whose settings name none (R-DEB-008).
func DefaultArchitectures() []string { return []string{"amd64", "arm64"} }

// All is the architecture of the files that every architecture lists.
const All = "all"

// Settings are what a suite's Release and indexes take from the repository (R-DEB-008).
type Settings struct {
	// Origin and Label are the Release fields of the same name; Description is the Description field.
	Origin, Label, Description string
	// Architectures are the architectures the repository lists besides those of its files (deb.architectures).
	Architectures []string
	// XZ asks for Packages.xz besides Packages.gz (deb.compression lists xz).
	XZ bool
}

// File is one index file of a suite as its Release lists it: its path relative to dists/<suite>/, its size and digests. Its bytes are
// where the writer sent them.
type File struct {
	Path   string
	Size   int64
	SHA256 string
	MD5    string
}

// Suite is the rendered content of a suite's generation, before it is signed: the index files and the text of the Release.
type Suite struct {
	Files []File
	// Listed are the entries of the Release's hash lists: the files and, for each Packages, the checksums of its uncompressed content
	// (Q-DEB-56). The uncompressed file itself is not stored or served.
	Listed  []File
	Release []byte
	// Architectures and Components are the lists the Release carries.
	Architectures []string
	Components    []string
}

// ReleaseDate formats a Release Date the way APT reads it.
func ReleaseDate(t time.Time) string { return t.UTC().Format("Mon, 02 Jan 2006 15:04:05 UTC") }

// Assemble is the Release of a suite whose index files were written as streams (PackagesWriter): archs and comps are the lists it carries,
// files the compressed index files and listed the uncompressed ones that APT checks the decompressed content against (Q-DEB-56). A
// validUntil is the earliest Valid-Until of the member releases merged (R-DEB-025); a local repository's Release has none.
func Assemble(suite string, archs, comps []string, listed, files []File, s Settings, date time.Time, validUntil *time.Time) (*Suite, error) {
	if err := architecturesFit(suite, archs); err != nil {
		return nil, err
	}
	out := &Suite{Architectures: slices.Clone(archs), Components: slices.Clone(comps), Files: slices.Clone(files), Listed: slices.Clone(listed)}
	slices.Sort(out.Architectures)
	slices.Sort(out.Components)
	byPath := func(a, b File) int { return strings.Compare(a.Path, b.Path) }
	slices.SortFunc(out.Files, byPath)
	out.Listed = append(out.Listed, out.Files...)
	slices.SortFunc(out.Listed, byPath)
	rel, err := releaseText(suite, out, s, date, validUntil)
	if err != nil {
		return nil, err
	}
	out.Release = rel
	return out, nil
}

// Lists are the architectures (the settings' and those of the files, without all) and the components of a local suite, sorted. The
// components are those of the files and the extra ones, the components of the previous generation: a suite whose last file of a component
// went keeps the component's empty indexes until a reindex drops them (R-DEB-014).
func Lists(suite string, keys []rows.IndexKey, extraComponents []string, s Settings) (archs, comps []string, err error) {
	for _, a := range s.Architectures {
		if a != All && !slices.Contains(archs, a) {
			archs = append(archs, a)
		}
	}
	comps = slices.Clone(extraComponents)
	for _, k := range keys {
		if k.Architecture != All && !slices.Contains(archs, k.Architecture) {
			archs = append(archs, k.Architecture)
		}
		if !slices.Contains(comps, k.Component) {
			comps = append(comps, k.Component)
		}
	}
	if err := architecturesFit(suite, archs); err != nil {
		return nil, nil, err
	}
	slices.Sort(archs)
	slices.Sort(comps)
	return archs, slices.Compact(comps), nil
}

func architecturesFit(suite string, archs []string) error {
	if len(archs) > MaxArchitectures {
		return fmt.Errorf("index: the suite %s lists %d architectures, at most %d", suite, len(archs), MaxArchitectures)
	}
	return nil
}

func releaseText(suite string, st *Suite, s Settings, date time.Time, validUntil *time.Time) ([]byte, error) {
	md5s, sha256s := make([]string, 0, len(st.Listed)), make([]string, 0, len(st.Listed))
	for _, f := range st.Listed {
		md5s = append(md5s, fmt.Sprintf("%s %d %s", f.MD5, f.Size, f.Path))
		sha256s = append(sha256s, fmt.Sprintf("%s %d %s", f.SHA256, f.Size, f.Path))
	}
	p := control.Paragraph{Fields: []control.Field{
		{Name: "Origin", Value: s.Origin},
		{Name: "Label", Value: s.Label},
		{Name: "Suite", Value: suite},
		{Name: "Codename", Value: suite},
		{Name: "Date", Value: ReleaseDate(date)},
		{Name: "Architectures", Value: strings.Join(st.Architectures, " ")},
		{Name: "Components", Value: strings.Join(st.Components, " ")},
		{Name: "Acquire-By-Hash", Value: "yes"},
		{Name: "Description", Value: s.Description},
	}}
	if validUntil != nil {
		// Valid-Until follows the Date, where APT's own repositories put it.
		fields := p.Fields
		p.Fields = append([]control.Field{}, fields[:5]...)
		p.Fields = append(p.Fields, control.Field{Name: "Valid-Until", Value: ReleaseDate(*validUntil)})
		p.Fields = append(p.Fields, fields[5:]...)
	}
	if len(st.Listed) > 0 {
		p.Fields = append(p.Fields,
			control.Field{Name: "MD5Sum", Value: "\n" + strings.Join(md5s, "\n")},
			control.Field{Name: "SHA256", Value: "\n" + strings.Join(sha256s, "\n")})
	}
	b, err := p.Bytes()
	if err != nil {
		return nil, errors.Join(errors.New("index: the Release does not validate"), err)
	}
	return b, nil
}
