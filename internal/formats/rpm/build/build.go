// Package build holds the rules of a local RPM repository's index build that need no database (formats/rpm.md R-RPM-002, R-RPM-005,
// R-RPM-011, R-RPM-012): the root of a package path at the folder depth, the files of one generation of a root from its packages' frames
// and its attached documents, which files a build gives up, and when a root that left the depth goes. It is a leaf: the format cuts an
// upload's root with it, the data port's job builds, moves and retires roots with it.
package build

import (
	"bytes"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats/indexbuild"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
)

// MaxDepth is the largest folder depth a local repository takes (R-RPM-002).
const MaxDepth = 8

// RootOf cuts a package path at the folder depth (R-RPM-002): the root is its first depth directories ("" for 0), href the rest of the
// path below it, as primary's location names it. ok is false for a path with fewer than depth directories.
func RootOf(path string, depth int) (root, href string, ok bool) {
	segs := strings.Split(path, "/")
	if len(segs)-1 < depth {
		return "", "", false
	}
	return strings.Join(segs[:depth], "/"), strings.Join(segs[depth:], "/"), true
}

// AtDepth reports whether root is a root of the folder depth: a directory of exactly depth levels, the top for 0.
func AtDepth(root string, depth int) bool {
	if root == "" {
		return depth == 0
	}
	return strings.Count(root, "/")+1 == depth
}

// Under is the path of a file below a root: the root's directory and the file's path relative to it.
func Under(root, rel string) string {
	if root == "" {
		return rel
	}
	return root + "/" + rel
}

// The fixed names of a root's repodata/ folder and their media types (R-RPM-005, R-RPM-006).
const (
	RepoMD    = "repodata/repomd.xml"
	RepoMDSig = "repodata/repomd.xml.asc"

	MediaRepoMD    = "text/xml; charset=utf-8"
	MediaSignature = "application/pgp-signature"
	MediaZstd      = "application/zstd"
	MediaXML       = "text/xml; charset=utf-8"
)

// Frames are one package's entries as its row stores them, one zstd frame each (Q-RPM-6).
type Frames = repodata.Frames

// Attached is an attached document of a root as uploaded (R-RPM-011): comps.xml, modules.yaml or updateinfo.xml.
type Attached struct {
	Name string
	Body []byte
}

// File is a file of a generation, its path relative to the root.
type File struct {
	Path  string
	Body  []byte
	Media string
}

// Generation is what one build writes for a root, unsigned: the content-addressed files, repomd.xml naming them, and the map of their
// paths to their SHA-256 that the retention rule keeps per generation.
type Generation struct {
	Files  []File
	RepoMD []byte
	Hashed map[string]string
}

// Render writes one generation of a root (R-RPM-005, R-RPM-011): primary, filelists and other of the packages' frames in their order,
// concatenated between a head and a tail frame without decompressing anything (Q-RPM-6), and each attached document, the group file
// plain and compressed, the others compressed; repomd.xml names them with revision and timestamps at the build's time (R-RPM-012). An
// empty root renders three files of no package.
func Render(pkgs []Frames, attached []Attached, at time.Time) (Generation, error) {
	return render(func(repodata.Kind) int { return len(pkgs) }, func(k repodata.Kind, w *repodata.Writer) error {
		for _, p := range pkgs {
			if err := w.Add(p.Of(k)); err != nil {
				return err
			}
		}
		return nil
	}, attached, at)
}

// Merged are a virtual repository's merged primary, filelists and other of one root (R-RPM-019): each the package elements its members
// chose, compressed in chunks.
type Merged [3]*repodata.Chunker

// RenderMerged writes one generation of a virtual repository's root as Render writes a local one's: the merged files' chunks between
// a head and a tail frame, and the merged advisories, groups and modules as its attached documents (R-RPM-020).
func RenderMerged(m Merged, attached []Attached, at time.Time) (Generation, error) {
	return render(func(k repodata.Kind) int { return m[k].Total }, func(k repodata.Kind, w *repodata.Writer) error {
		for i, f := range m[k].Frames {
			if err := w.AddChunk(f, m[k].Counts[i]); err != nil {
				return err
			}
		}
		return nil
	}, attached, at)
}

func render(count func(repodata.Kind) int, add func(repodata.Kind, *repodata.Writer) error, attached []Attached, at time.Time) (Generation, error) {
	ts := at.Unix()
	g := Generation{Hashed: map[string]string{}}
	var data []repodata.Data
	for _, k := range []repodata.Kind{repodata.Primary, repodata.Filelists, repodata.Other} {
		var buf bytes.Buffer
		w, err := repodata.NewWriter(&buf, k, count(k))
		if err != nil {
			return Generation{}, err
		}
		if err := add(k, w); err != nil {
			return Generation{}, err
		}
		d, err := w.Close(ts)
		if err != nil {
			return Generation{}, err
		}
		g.add(d, buf.Bytes(), MediaZstd)
		data = append(data, d)
	}
	for _, kind := range repodata.AttachedKinds() {
		i := slices.IndexFunc(attached, func(a Attached) bool { return a.Name == kind.Name })
		if i < 0 {
			continue
		}
		if kind.Plain != "" {
			body, d := repodata.Attached(kind.Plain, kind.Name, attached[i].Body, false, ts)
			g.add(d, body, MediaXML)
			data = append(data, d)
		}
		body, d := repodata.Attached(kind.Zst, kind.Name, attached[i].Body, true, ts)
		g.add(d, body, MediaZstd)
		data = append(data, d)
	}
	g.RepoMD = repodata.RepoMD(ts, data)
	return g, nil
}

func (g *Generation) add(d repodata.Data, body []byte, media string) {
	g.Files = append(g.Files, File{Path: d.Location, Body: body, Media: media})
	g.Hashed[d.Location] = d.Checksum
}

// GivenUp are the paths, relative to the root, that a build removes: those of the dropped generations that no kept generation (the new
// one included) names. A content-addressed path two generations name is one file.
func GivenUp(kept, dropped []indexbuild.Generation) []string {
	keep := map[string]bool{}
	for _, g := range kept {
		for p := range g.Files {
			keep[p] = true
		}
	}
	var out []string
	for _, g := range dropped {
		for p := range g.Files {
			if !keep[p] {
				out = append(out, p)
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// Retired says what becomes of a root that left the folder depth (Q-RPM-46): its files stay for keep after it left, so a client that
// read its repomd.xml before still fetches what it names, and go with its row once keep has passed; wait is the time left until then.
func Retired(since, now time.Time, keep time.Duration) (gone bool, wait time.Duration) {
	if left := since.Add(keep).Sub(now); left > 0 {
		return false, left
	}
	return true, 0
}

// AllFiles are every path of a root's generations, relative to the root, and its repomd.xml and signature: what the end of a retired
// root removes.
func AllFiles(gens []indexbuild.Generation) []string {
	out := []string{RepoMD, RepoMDSig}
	for _, g := range gens {
		for p := range g.Files {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
