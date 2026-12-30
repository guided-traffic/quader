// Package build holds the rules of a local RPM repository's index build that need no database (formats/rpm.md R-RPM-002, R-RPM-005,
// R-RPM-011, R-RPM-012): the root of a package path at the folder depth, the files of one generation of a root beside its lists and the
// repomd.xml that names them all, which files a build gives up, and when a root that left the depth goes. It is a leaf: the format cuts an
// upload's root with it, the data port's job builds, moves and retires roots with it.
package build

import (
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

// Lists are the entries of a generation's primary, filelists and other in repomd.xml, by their kind, without the build's time. Their
// files grow with the root: a build writes them to the replica's spool and never holds one (R-RPM-012).
type Lists [3]repodata.Data

// Generation is what one build writes for a root beside its lists, unsigned: the content-addressed files of its attached documents,
// repomd.xml naming every file, and the map of all their paths to their SHA-256 that the retention rule keeps per generation.
type Generation struct {
	Files  []File
	RepoMD []byte
	Hashed map[string]string
}

// Assemble completes one generation of a root whose lists are written (R-RPM-005, R-RPM-011): each attached document, the group file
// plain and compressed, the others compressed, and repomd.xml, which names them and the lists with revision and timestamps at the
// build's time (R-RPM-012).
func Assemble(lists Lists, attached []Attached, at time.Time) Generation {
	ts := at.Unix()
	g := Generation{Hashed: map[string]string{}}
	data := make([]repodata.Data, 0, len(lists)+len(attached)+1)
	for _, d := range lists {
		d.Timestamp = ts
		data = append(data, d)
		g.Hashed[d.Location] = d.Checksum
	}
	add := func(body []byte, d repodata.Data, media string) {
		data = append(data, d)
		g.Files = append(g.Files, File{Path: d.Location, Body: body, Media: media})
		g.Hashed[d.Location] = d.Checksum
	}
	for _, kind := range repodata.AttachedKinds() {
		i := slices.IndexFunc(attached, func(a Attached) bool { return a.Name == kind.Name })
		if i < 0 {
			continue
		}
		if kind.Plain != "" {
			body, d := repodata.Attached(kind.Plain, kind.Name, attached[i].Body, false, ts)
			add(body, d, MediaXML)
		}
		body, d := repodata.Attached(kind.Zst, kind.Name, attached[i].Body, true, ts)
		add(body, d, MediaZstd)
	}
	g.RepoMD = repodata.RepoMD(ts, data)
	return g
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
