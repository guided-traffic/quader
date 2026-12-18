package formathost

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/repository"
)

// populateDecider records the coordinates the populate check is asked and recorded on.
type populateDecider struct {
	authz.Decider
	asked, denied, recorded authz.Coordinate
}

func (d *populateDecider) MayPopulateOn(_ context.Context, _ *authz.Index, _ authz.Subject, c authz.Coordinate) authz.Decision {
	d.asked = c
	return authz.Decision{Outcome: authz.Allow}
}

func (d *populateDecider) PopulateOn(_ context.Context, _ *authz.Index, _ authz.Subject, c authz.Coordinate) authz.Decision {
	d.denied = c
	return authz.Decision{Outcome: authz.DenyVisible, Reason: authz.ReasonPopulate}
}

func (d *populateDecider) RecordAllowed(_ context.Context, _ meta.Tx, _ authz.Subject, c authz.Coordinate, _ authz.Decision) error {
	d.recorded = c
	return nil
}

// TestR_AUTHZ_008_AFillForACallerWhoseReadDependsOnTheNameIsDecidedAnywhereInTheRepository: a request made by
// formats.Request.WithRepositoryFill decides the populate check of a path in no package (a Conda subdir's index) on the repository-level
// coordinate, as a question and as the refusal, and records the fill at the path; a path in a package stays decided on its package and
// path, and a request without it at the path (formats/conda.md R-CONDA-015, Q-CONDA-68). Microseconds, no I/O.
func TestR_AUTHZ_008_AFillForACallerWhoseReadDependsOnTheNameIsDecidedAnywhereInTheRepository(t *testing.T) {
	d := &populateDecider{}
	h := newTestHost(t, d)
	rq := &formats.Request{
		Request: httptest.NewRequest(http.MethodGet, "/api/conda/it/conda-forge/noarch/repodata_shards.msgpack.zst", nil),
		Repo:    &repository.Repository{ID: "7", Name: qr("conda-forge"), Class: repository.Remote, Format: "conda"},
		Route:   &formats.Route{Name: "conda.shardindex.get", Kind: formats.Download},
		Subject: authz.Subject{Name: "bob"},
	}
	index := formats.Path{Path: "noarch/repodata_shards.msgpack.zst"}
	file := formats.Path{Path: "noarch/acme-hello-1.0-py_0.conda"}
	fileInfo := formats.PathInfo{Kind: formats.Content, Package: "acme-hello", Version: "1.0"}
	check := func(rq *formats.Request, info formats.PathInfo, p formats.Path) *populate {
		return &populate{h: h, rq: rq, coord: populateCoordinate(rq, info, p)}
	}

	if rq.RepositoryFill() {
		t.Fatal("a request the dispatcher built fills anywhere")
	}
	check(rq, formats.PathInfo{}, index).May(t.Context())
	if d.asked.Path != index.Path {
		t.Errorf("a request without WithRepositoryFill is decided at %q, want the index's path", d.asked.Path)
	}

	wide := rq.WithRepositoryFill()
	if rq.RepositoryFill() || !wide.RepositoryFill() {
		t.Fatal("WithRepositoryFill changed the request it copies, or not the copy")
	}
	p := check(wide, formats.PathInfo{}, index)
	if !p.May(t.Context()) || d.asked.Path != "" || d.asked.Package != "" || d.asked.Repository != qr("conda-forge") {
		t.Errorf("the index is decided on %+v, want the repository level", d.asked)
	}
	if err := p.Deny(t.Context()); err == nil || d.denied.Path != "" || d.denied.Package != "" {
		t.Errorf("the refusal is decided on %+v (err %v), want the repository level", d.denied, err)
	}
	if err := p.Record(t.Context(), nil); err != nil || d.recorded.Path != index.Path || d.recorded.Kind != authz.KindWrite {
		t.Errorf("the fill is recorded as %+v (err %v), want a write at the index's path", d.recorded, err)
	}

	check(wide, fileInfo, file).May(t.Context())
	if d.asked.Path != file.Path || d.asked.Package != "acme-hello" {
		t.Errorf("a file is decided on %+v, want its package and path", d.asked)
	}
}
