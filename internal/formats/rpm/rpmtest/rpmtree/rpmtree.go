// Package rpmtree builds a root of an upstream RPM tree for the tests of a remote (formats/rpm.md R-RPM-015 to R-RPM-017): the packages'
// files at their paths below the root, repodata/ with primary, filelists and other as the index build renders them, repomd.xml naming
// them by their SHA-256, and, with a signer, repomd.xml.asc. It is a test helper: nothing of the product imports it.
package rpmtree

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"time"

	"github.com/guided-traffic/quader/internal/formats/rpm/build"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmfile"
)

// Package is a package of a root: its bytes at Href, its path below the root.
type Package struct {
	Href string
	Body []byte
}

// Root is a built root: every file by its path below the root, repomd.xml and its signature among them.
type Root struct {
	Files map[string][]byte
	// Primary is the path of primary below the root.
	Primary string
}

// Build renders a root of the packages and the attached documents (an advisory, a group or a module file) at the time; sign, when set,
// signs repomd.xml (a detached, armoured OpenPGP signature). listed, when set, replaces the bytes a package's entry is rendered of: the
// tree then lists other bytes than it serves (a forged package).
func Build(pkgs []Package, attached []build.Attached, at time.Time, sign func(repomd []byte) ([]byte, error), listed func(href string) []byte) (Root, error) {
	out := Root{Files: map[string][]byte{}}
	frames := make([]build.Frames, 0, len(pkgs))
	for _, p := range pkgs {
		body := p.Body
		if listed != nil {
			if b := listed(p.Href); b != nil {
				body = b
			}
		}
		parsed, err := rpmfile.Read(context.Background(), bytes.NewReader(body))
		if err != nil {
			return Root{}, err
		}
		sum := sha256.Sum256(body)
		e, err := repodata.Render(parsed, repodata.Facts{PkgID: hex.EncodeToString(sum[:]), Size: int64(len(body)), FileTime: at.Unix(), Href: p.Href})
		if err != nil {
			return Root{}, err
		}
		frames = append(frames, e.Frames)
		out.Files[p.Href] = p.Body
	}
	g, err := Render(frames, attached, at)
	if err != nil {
		return Root{}, err
	}
	for _, f := range g.Files {
		out.Files[f.Path] = f.Body
		if bytes.Contains([]byte(f.Path), []byte("-primary.")) {
			out.Primary = f.Path
		}
	}
	out.Files["repodata/repomd.xml"] = g.RepoMD
	if sign != nil {
		sig, err := sign(g.RepoMD)
		if err != nil {
			return Root{}, err
		}
		out.Files["repodata/repomd.xml.asc"] = sig
	}
	return out, nil
}

// Render writes one generation of a root as a build does, its lists in memory: they are the first three of the generation's files. An
// empty root renders three lists of no package.
func Render(pkgs []build.Frames, attached []build.Attached, at time.Time) (build.Generation, error) {
	var lists build.Lists
	files := make([]build.File, len(lists))
	for i := range lists {
		k := repodata.Kind(i)
		var body bytes.Buffer
		w, err := repodata.NewWriter(&body, k, len(pkgs))
		if err != nil {
			return build.Generation{}, err
		}
		for _, p := range pkgs {
			if err := w.Add(p.Of(k)); err != nil {
				return build.Generation{}, err
			}
		}
		if lists[i], err = w.Close(); err != nil {
			return build.Generation{}, err
		}
		files[i] = build.File{Path: lists[i].Location, Body: body.Bytes(), Media: build.MediaZstd}
	}
	g := build.Assemble(lists, attached, at)
	g.Files = append(files, g.Files...)
	return g, nil
}
