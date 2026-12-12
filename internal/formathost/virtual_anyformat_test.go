package formathost

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/virtual"
	vt "github.com/guided-traffic/quader/internal/virtual/virtualtest"
)

// filesFmt is a format whose protocol is /files/: a virtual repository of it takes members of every format (Q-REPO-543). Its paths
// name no package.
type filesFmt struct {
	formats.Base
	// refuse is the answer of ServeCheck per repository key.
	refuse map[string]error
}

func (f filesFmt) ServeCheck(_ context.Context, _ formats.Host, _ formats.RepoRef, it formats.ItemRef, _ formats.ServeMode) error {
	return f.refuse[it.Repo.Name.Key]
}

func (filesFmt) Descriptor() formats.Descriptor {
	return formats.Descriptor{
		Facts: catalog.Facts{
			ID: "filesfmt", Classes: []formats.Class{formats.Local, formats.Remote, formats.Virtual}, Layout: "filesfmt",
			ProtocolBasePath: qname.FilesProtocol, PatternSubject: formats.SubjectPath,
		},
		ContractVersion: formats.ContractVersion,
	}
}

func (filesFmt) Routes() []formats.Route { return nil }

func (filesFmt) Match(m, p string) (*formats.Route, formats.Params, error) {
	return formats.MatchRoutes(nil, m, p)
}

func (filesFmt) Classify(formats.Path) formats.PathInfo {
	return formats.PathInfo{Kind: formats.Content}
}

func (filesFmt) PackageDocumentPath(string) (formats.Path, bool) { return formats.Path{}, false }

// anyFormatBridge is the bridge over a virtual repository "all" of filesfmt whose members are npm-local (virtfmt), files-local
// (filesfmt) and odd-local of a format the replica does not know.
func anyFormatBridge(t *testing.T) (*bridge, filesFmt, func(id string) (formats.Format, bool)) {
	t.Helper()
	b := newBridge(t)
	ff := filesFmt{refuse: map[string]error{}}
	find := func(id string) (formats.Format, bool) {
		switch id {
		case "virtfmt":
			return b.format, true
		case "filesfmt":
			return ff, true
		}
		return nil, false
	}
	r, err := NewResolver(b.eng, nil, find)
	if err != nil {
		t.Fatal(err)
	}
	npmLocal, filesLocal, oddLocal := vt.LocalRepo(1, "npm-local"), vt.LocalRepo(2, "files-local"), vt.LocalRepo(3, "odd-local")
	npmLocal.Format, filesLocal.Format, oddLocal.Format = "virtfmt", "filesfmt", "odd"
	v := vt.VirtualRepo(9, "all", 0, nil, npmLocal, filesLocal, oddLocal)
	v.Format = "filesfmt"
	b.r = r
	b.rq = &formats.Request{
		Request: httptest.NewRequest(http.MethodGet, "/files/it/all/left-pad/-/1.0.0.tgz", nil), Repo: &v,
		Subject: authz.Subject{Name: "alice"}, Host: b.host,
	}
	return b, ff, find
}

func TestR_REPO_017_TheBridgeDecidesEachMemberOfAFilesVirtualRepositoryByItsOwnFormat(t *testing.T) {
	b, ff, find := anyFormatBridge(t)
	p := formats.Path{Path: "left-pad/-/1.0.0.tgz"}
	if err := b.r.Artifact(t.Context(), b.rq, p, ff.Classify(p), httptest.NewRecorder()); err != nil {
		t.Fatal(err)
	}
	d := b.eng.plan

	t.Run("R-REPO-017 the descriptor names each member format's own description of the path", func(t *testing.T) {
		npm, files := d.Members["virtfmt"], d.Members["filesfmt"]
		if npm.Format != "virtfmt" || npm.Package != "left-pad" || npm.Version != "1.0.0" || npm.Kind != catalog.KindArtifact || !npm.StoredOnly {
			t.Errorf("virtfmt: %+v", npm)
		}
		if files.Format != "filesfmt" || files.Package != "" || files.Path != p.Path || files.StoredOnly {
			t.Errorf("filesfmt: %+v", files)
		}
		if _, ok := d.Members["odd"]; ok || len(d.Members) != 2 {
			t.Errorf("members = %v", d.Members)
		}
	})

	t.Run("R-GENERIC-027 a member's stored item is checked by its own format and served with a request made for it", func(t *testing.T) {
		npm := virtual.Member{Repo: *virtualMember(b.rq.Repo, "npm-local"), ID: 1}
		b.format.refuse["npm-local"] = errs.E(errs.NotFound, errs.CodeNotFound, "The version was unpublished.")
		if _, ok, err := b.eng.tiers.Local(t.Context(), npm, d.Members["virtfmt"]); ok || err != nil {
			t.Fatalf("a version its own format withholds: ok %v err %v, want a miss", ok, err)
		}
		delete(b.format.refuse, "npm-local")
		hit, ok, err := b.eng.tiers.Local(t.Context(), npm, d.Members["virtfmt"])
		if !ok || err != nil {
			t.Fatalf("ok %v err %v", ok, err)
		}
		if err := hit(httptest.NewRecorder()); err != nil || b.host.items.servedFor != "it/npm-local" {
			t.Fatalf("served for %q err %v", b.host.items.servedFor, err)
		}
	})

	t.Run("R-REPO-019 a member of the virtual repository's own format is served with the virtual repository's request", func(t *testing.T) {
		files := virtual.Member{Repo: *virtualMember(b.rq.Repo, "files-local"), ID: 2}
		ff.refuse["files-local"] = errs.E(errs.Internal, errs.CodeInternal, "The marks cannot be read.")
		if _, _, err := b.eng.tiers.Local(t.Context(), files, d.Members["filesfmt"]); err == nil {
			t.Fatal("the format's refusal did not end the walk")
		}
		delete(ff.refuse, "files-local")
		hit, ok, err := b.eng.tiers.Local(t.Context(), files, d.Members["filesfmt"])
		if !ok || err != nil {
			t.Fatalf("ok %v err %v", ok, err)
		}
		if err := hit(httptest.NewRecorder()); err != nil || b.host.items.servedFor != "it/all" {
			t.Fatalf("served for %q err %v", b.host.items.servedFor, err)
		}
	})

	t.Run("R-REPO-017 a virtual repository of a format with a protocol of its own is described as before", func(t *testing.T) {
		nb := newBridge(t)
		d0 := virtual.Descriptor{Format: "virtfmt", Path: p.Path}
		if got := MemberDescriptors(find, *nb.rq.Repo, p, d0); got.Members != nil {
			t.Fatalf("members = %v", got.Members)
		}
	})
}

// virtualMember is the member of a virtual repository with the key.
func virtualMember(v *repository.Repository, key string) *repository.Repository {
	for _, m := range v.Members() {
		if m.Name.Key == key {
			return &m
		}
	}
	return nil
}
