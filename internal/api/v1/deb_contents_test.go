package v1

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_DEB_039_TheFilterIsBoundedInCharacters: the filter of a version's contents holds 256 characters however many bytes they take,
// counted after the control characters and the spaces around it are gone, and one more is refused in characters.
func TestR_DEB_039_TheFilterIsBoundedInCharacters(t *testing.T) {
	query := func(q string) (string, error) {
		needle, _, _, err := contentsQuery(gen.GetPackageVersionContentsParams{Q: &q})
		return needle, err
	}
	full := strings.Repeat("ü", contentsMaxQuery)
	if got, err := query(" \x00" + full + " "); err != nil || got != full {
		t.Errorf("256 umlauts: %d bytes, %v", len(got), err)
	}
	_, err := query(full + "ü")
	var e *errs.Error
	if !errors.As(err, &e) || len(e.Fields) != 1 || e.Fields[0].Pointer != "q" || !strings.Contains(e.Fields[0].Detail, "256 characters") {
		t.Errorf("257 umlauts: %v", err)
	}
}

// keptContents answers what the reader kept of one package file; textReads counts the reads of its texts.
type keptContents struct {
	DebContentsStore
	texts     rows.ContentsTexts
	files     []rows.ContentsFile
	textReads int
}

func (k *keptContents) ContentsTexts(context.Context, int64) (rows.ContentsTexts, error) {
	k.textReads++
	return k.texts, nil
}

func (k *keptContents) ContentsFiles(context.Context, int64, string, int, int) (rows.ContentsPage, error) {
	return rows.ContentsPage{Files: k.files, Kept: len(k.files), Matched: len(k.files)}, nil
}

// TestR_DEB_039_WhatChangesTheReadingDirectionIsLeftOut: the changelog and the copyright file of the answer hold no character that
// changes the reading direction and say how many were left out; a path, a link target and the name of the package the documentation is
// taken from hold none either, and an entry one was left out of says so. The filter's text loses them too. An answer without the texts
// reads none.
func TestR_DEB_039_WhatChangesTheReadingDirectionIsLeftOut(t *testing.T) {
	const mark = "\u202e"
	st := &keptContents{
		texts: rows.ContentsTexts{
			Changelog: "hello (1.0)\n\n  * One " + mark + "line.\n", ChangelogFile: "changelog.gz",
			Copyright: "License: " + mark + "MIT" + mark + "\n", Licenses: []string{"MIT"},
		},
		files: []rows.ContentsFile{{Path: "/usr/bin/" + mark + "hi", Kind: "link", Target: "hel" + mark + "lo"}, {Path: "/usr/bin/plain"}},
	}
	heads := []rows.ContentsHead{{Architecture: "amd64", State: rows.ContentsRead, DocLink: "hello" + mark + "-doc", FileCount: 2}}
	answer := func(texts bool) gen.PackageVersionContents {
		out, err := (&Server{}).contentsOf(t.Context(), st, repository.Repository{}, heads, gen.GetPackageVersionContentsParams{}, texts, "", 0, 10)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	out := answer(true)
	if c := out.Changelog; c == nil || c.Text != "hello (1.0)\n\n  * One line.\n" || c.Bidi != 1 {
		t.Errorf("the changelog %+v", c)
	}
	if c := out.Copyright; c == nil || c.Text != "License: MIT\n" || c.Bidi != 2 || !slices.Equal(c.Licenses, []string{"MIT"}) {
		t.Errorf("the copyright %+v", c)
	}
	if out.DocLink == nil || *out.DocLink != "hello-doc" {
		t.Errorf("the package of the documentation %v", out.DocLink)
	}
	if f := out.Files.Items[0]; f.Path != "/usr/bin/hi" || f.Target == nil || *f.Target != "hello" || f.Altered == nil || !*f.Altered {
		t.Errorf("the link %+v", f)
	}
	if f := out.Files.Items[1]; f.Altered != nil {
		t.Errorf("the file without such a character %+v", f)
	}
	if needle, _, _, err := contentsQuery(gen.GetPackageVersionContentsParams{Q: ptr("bin/" + mark + "hi")}); err != nil || needle != "bin/hi" {
		t.Errorf("the filter's text %q, %v", needle, err)
	}
	reads := st.textReads
	if out := answer(false); out.Changelog != nil || out.Copyright != nil || st.textReads != reads || len(out.Files.Items) != 2 {
		t.Errorf("without the texts: %+v, %d reads", out, st.textReads-reads)
	}
}
