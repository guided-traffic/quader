package view

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/qname"
)

// TestR_OCI_040_ContentGoesOnlyWhereItsDownloadWouldBeServed: the members a format read from a file's content (an image's configuration
// and its labels) go to a caller who may read every such file and to whom a download of each would be served now; when the serve point
// would refuse one or make it wait, the members are dropped and contentHeld names the code the download would answer; a question that
// fails holds them as unavailable. The rest of the metadata stays. Unit, microseconds.
func TestR_OCI_040_ContentGoesOnlyWhereItsDownloadWouldBeServed(t *testing.T) {
	repo := qname.Repo{Project: "web", Key: "images"}
	data := Data{
		Metadata:        map[string]any{"kind": "image", "configs": map[string]any{"sha256:a": "env"}, "labeled": map[string]string{"x": "y"}},
		ContentMetadata: []string{"configs", "labeled"},
		ContentPaths:    []string{"app/_blobs/sha256:c1", "app/_blobs/sha256:c2"},
	}
	readAll := func(qname.Repo, string, string, string) bool { return true }
	for name, c := range map[string]struct {
		hold     Hold
		wantHeld string
	}{
		"served":            {func(context.Context, qname.Repo, string) (string, error) { return "", nil }, ""},
		"no question asked": {nil, ""},
		"the second refused": {func(_ context.Context, _ qname.Repo, p string) (string, error) {
			if p == "app/_blobs/sha256:c2" {
				return errs.CodeMalwareFound, nil
			}
			return "", nil
		}, errs.CodeMalwareFound},
		"a check pending": {func(context.Context, qname.Repo, string) (string, error) { return errs.CodeSignatureCheckPending, nil }, errs.CodeSignatureCheckPending},
		"the question fails": {func(context.Context, qname.Repo, string) (string, error) {
			return "", errors.New("the store did not answer")
		}, errs.CodeUnavailable},
	} {
		sc := Scope{path: readAll}.WithHold(c.hold)
		md := readableMetadata(context.Background(), sc, repo, "app", "1.0", data, true)
		_, configs := md["configs"]
		held, _ := md[MemberContentHeld].(map[string]any)
		if md["kind"] != "image" {
			t.Errorf("%s: the rest of the metadata: %v", name, md)
		}
		switch {
		case c.wantHeld == "" && (!configs || held != nil):
			t.Errorf("%s: the configuration is held: %v", name, md)
		case c.wantHeld != "" && (configs || md["labeled"] != nil || held["code"] != c.wantHeld):
			t.Errorf("%s: %v, want the content held with %s", name, md, c.wantHeld)
		}
	}
}

// TestR_API_058_AMemberThatNamesWhoUploadedIsReplacedForAnOutsideCaller: the format's other form of a member stands for a caller who is not
// told who uploaded, which the scope that says nothing is, and a member without another form is left out; the other members stay, and the format's own map is not changed. Unit,
// microseconds.
func TestR_API_058_AMemberThatNamesWhoUploadedIsReplacedForAnOutsideCaller(t *testing.T) {
	data := Data{
		Metadata:        map[string]any{"kind": "maven-artifact", "earlierBuilds": "by priya", "publisher": "priya"},
		OutsideMetadata: map[string]any{"earlierBuilds": "by nobody", "publisher": nil},
	}
	for uploaders, want := range map[bool]string{false: "by nobody", true: "by priya"} {
		md := readableMetadata(context.Background(), Scope{uploaders: uploaders}, qname.Repo{Project: "web", Key: "libs"}, "org.acme:lib", "1.0-SNAPSHOT", data, true)
		if md["earlierBuilds"] != want || md["kind"] != "maven-artifact" {
			t.Errorf("told who uploaded: %v: %v, want earlierBuilds %q", uploaders, md, want)
		}
		if _, named := md["publisher"]; named != uploaders {
			t.Errorf("told who uploaded: %v: %v, a member without a form for an outside caller is left out, not null", uploaders, md)
		}
	}
	if data.Metadata["earlierBuilds"] != "by priya" {
		t.Errorf("the format's metadata was changed: %v", data.Metadata)
	}
}

// TestR_API_029_TheNamedAndTheCommitImagesArePartsOfOneList: a batch's leads are parted by the names of their contents: every lead is in
// one part, in the order it had; one without a content counts as a name; of the named ones the names stand behind the versions that hold
// the text of the list. Unit, microseconds.
func TestR_API_029_TheNamedAndTheCommitImagesArePartsOfOneList(t *testing.T) {
	leads := []imageCandidate{
		{key: pageKey{version: "1.0"}, digest: []byte("a"), holding: []string{"sha-0000001"}},
		{key: pageKey{version: "9c1e4a7b0d"}, digest: []byte("b")},
		{key: pageKey{version: "main"}, digest: []byte("c")},
		{key: pageKey{version: "gone"}},
	}
	names := map[string][]string{"a": {"1.0", "latest"}, "c": {"main"}}
	for part, want := range map[TagsPart][]string{TagsNamed: {"1.0", "main", "gone"}, TagsCommit: {"9c1e4a7b0d"}} {
		var got []string
		for _, c := range ofPart(leads, names, part) {
			got = append(got, c.key.version)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", part, got, want)
		}
	}
	if h := ofPart(leads, names, TagsNamed)[0].holding; !slices.Equal(h, []string{"sha-0000001", "1.0", "latest"}) {
		t.Errorf("the entry names %v first", h)
	}
	if len(leads[0].holding) != 1 {
		t.Errorf("the batch's lead was changed: %v", leads[0].holding)
	}
}

// TestR_API_058_WhatAVersionRunsGoesOnlyWhereTheContentItWasReadFromGoes: what a version runs, where the format read it from a file's content,
// goes to a caller who may read the file and to whom it would be served now; what it reads from the version's document goes to every caller of
// the page. A copy's answer follows the copy's own file, and none is taken while the described one's is held. Unit, microseconds.
func TestR_API_058_WhatAVersionRunsGoesOnlyWhereTheContentItWasReadFromGoes(t *testing.T) {
	repo, runs := qname.Repo{Project: "web", Key: "libs"}, []Run{{Kind: "annotation-processor", Names: []string{"org.acme.A"}}}
	may := func(ok bool) Scope { return Scope{path: func(qname.Repo, string, string, string) bool { return ok }} }
	held := may(true).WithHold(func(context.Context, qname.Repo, string) (string, error) { return errs.CodeMalwareFound, nil })
	content := Data{Runs: runs, ContentMetadata: []string{"java", MemberRuns}, ContentPaths: []string{"org/acme/lib/1.0/lib-1.0.jar"}}
	document := Data{Runs: runs, ContentMetadata: []string{"java"}, ContentPaths: content.ContentPaths}
	for name, c := range map[string]struct {
		sc    Scope
		data  Data
		shown bool
	}{
		"a reader of the file": {may(true), content, true}, "no reader of it": {may(false), content, false}, "held": {held, content, false},
		"of the document": {may(false), document, true},
	} {
		if got := readableRuns(context.Background(), c.sc, repo, "org.acme:lib", "1.0", c.data); (len(got) == 1) != c.shown {
			t.Errorf("%s: %+v, shown %t", name, got, c.shown)
		}
	}
	for name, c := range map[string]struct {
		described map[string]any
		lender    Data
		taken     bool
	}{
		"of a copy": {nil, content, true}, "of the document, the content held": {map[string]any{MemberContentHeld: "x"}, document, true},
		"of a copy, the content held": {map[string]any{MemberContentHeld: "x"}, content, false},
	} {
		d := VersionDetail{Metadata: c.described}
		if fillFromCopy(&d, true, c.lender, nil); (len(d.Runs) == 1) != c.taken {
			t.Errorf("%s: %+v, taken %t", name, d.Runs, c.taken)
		}
	}
}
