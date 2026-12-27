package files

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/malware"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// elsewhereSeam is a format's seam on a replica that contacts no upstream unless asks is set: a copy out of a remote would fetch a .prov
// beside each archive, and the shadowing check of "ui" is unasked; any other name is stored and clear.
type elsewhereSeam struct{ fetchSeam }

func (s *elsewhereSeam) CopyShadowCheck(_ context.Context, _ repository.Repository, _ *authz.Index, _ authz.Subject, name string, _ repository.NameOrigin) (ShadowResult, error) {
	if name == "ui" && s.asksNone {
		return ShadowResult{}, errs.UpstreamElsewhere()
	}
	return ShadowResult{Proceed: true}, nil
}

// boundedStore queues only what is handed over: its synchronous bound is above every request of these tests.
type boundedStore struct{ queueStore }

func (*boundedStore) MaxSyncItems() int { return 100 }

// elsewhere is a service of two repositories of the format whose source, of the class, holds ui 1.0.0 in two files.
func elsewhere(t *testing.T, class repository.Class, format string, asks bool) (*Service, *boundedStore, *elsewhereSeam) {
	t.Helper()
	st, seam := &boundedStore{}, &elsewhereSeam{fetchSeam{asksNone: !asks}}
	svc, src := heldSource(t, items.Item{ID: 1, Size: 1, Malware: malware.Verdict{Known: true, State: malware.StateClean}},
		func(r *repository.Repository) { r.Class, r.Format = class, format }, func(r *repository.Repository) { r.Format = format }, false,
		func(o *Options) { o.Items, o.Formats = st, seam })
	st.sourceStore = *src
	st.version = &items.CopyVersion{Package: "ui", Version: "1.0.0", TargetPackage: "ui", TargetVersion: "1.0.0"}
	return svc, st, seam
}

// TestR_STOR_019_ACopyThatHasToAskAnUpstreamElsewhereBecomesItsJob: on a replica that contacts no upstream a copy whose version lacks a
// file its format fetches, and a copy or a move of a name only an upstream can answer for, is queued as its job, a dry run too, with
// nothing stored, fetched or charged; a copy its decisions refuse whole (no deploy on the target, a wanted file the caller may not read)
// and one that needs no upstream are answered in the request, as is every copy on a replica that asks (R-ARCH-001, Q-ARCH-33160). Unit
// tier, a store of two rows, microseconds.
func TestR_STOR_019_ACopyThatHasToAskAnUpstreamElsewhereBecomesItsJob(t *testing.T) {
	path := CopyRequest{Source: qr("held"), SourcePath: "ui", Target: qr("open"), TargetPath: "ui"}
	version := CopyRequest{Source: qr("held"), Target: qr("open"), Version: &items.CopyVersion{Package: "ui", Version: "1.0.0"}}
	with := func(r CopyRequest, f func(*CopyRequest)) CopyRequest { f(&r); return r }
	dry := func(r *CopyRequest) { r.DryRun = true }
	for _, tc := range []struct {
		name   string
		class  repository.Class
		format string
		asks   bool
		req    CopyRequest
		denied []string
		job    string // the kind of the job, "" for an answer in the request
		code   string // the code of every message of that answer
	}{
		{name: "a version that lacks a file", class: repository.Remote, format: "copier", req: version, job: items.CopyJobKind},
		{name: "a path of such versions", class: repository.Remote, format: "copier", req: path, job: items.CopyJobKind},
		{name: "a dry run", class: repository.Remote, format: "copier", req: with(version, dry), job: items.CopyJobKind},
		{name: "a name to ask for", class: repository.Local, format: "claims", req: version, job: items.CopyJobKind},
		{name: "a move of it", class: repository.Local, format: "claims", req: with(path, func(r *CopyRequest) { r.Move = true }), job: items.MoveJobKind},
		{name: "a dry run of it", class: repository.Local, format: "claims", req: with(path, dry), job: items.CopyJobKind},
		{name: "no upstream needed", class: repository.Local, format: "copier", req: version},
		{name: "no deploy on the target", class: repository.Remote, format: "copier", req: version, denied: []string{"deploy open"}, code: errs.CodeForbidden},
		{name: "a wanted file kept from the caller", class: repository.Remote, format: "copier", req: version, denied: []string{"read held " + heldPath + ".prov"}, code: errs.CodeForbidden},
		{name: "a replica that asks, a file", class: repository.Remote, format: "copier", asks: true, req: version},
		{name: "a replica that asks, a name", class: repository.Local, format: "claims", asks: true, req: version},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, st, seam := elsewhere(t, tc.class, tc.format, tc.asks)
			charged := 0
			c := askerOf(anna, &rights{denied: tc.denied})
			c.Upstream = func(ctx context.Context, _ repository.Repository) (context.Context, func()) {
				charged++
				return ctx, func() {}
			}
			out, err := svc.Copy(t.Context(), c, tc.req)
			if err != nil {
				t.Fatal(err)
			}
			if !tc.asks && (charged != 0 || len(seam.fetched) != 0) {
				t.Errorf("%d charges, fetched %v", charged, seam.fetched)
			}
			if tc.job == "" {
				if len(st.queued) != 0 || len(st.ran) == 0 != (tc.code != "") || len(out.Result.Messages) == 0 != (tc.code == "") {
					t.Fatalf("%+v, %d jobs, ran %+v; want an answer in the request", out, len(st.queued), st.ran)
				}
				if slices.ContainsFunc(out.Result.Messages, func(m items.CopyMessage) bool { return m.Code != tc.code }) {
					t.Errorf("the messages: %+v, want %s", out.Result.Messages, tc.code)
				}
				return
			}
			if out.Job.JobID == "" || len(st.queued) != 1 || st.queued[0].Kind != tc.job || len(st.ran) != 0 {
				t.Fatalf("%+v, queued %+v, ran %+v; want one job %s and nothing stored", out, st.queued, st.ran, tc.job)
			}
			if a, ok := st.queued[0].Args.(CopyJobArgs); !ok || a.Request.DryRun != tc.req.DryRun {
				t.Errorf("the job's arguments: %+v", st.queued[0].Args)
			}
		})
	}
}

// TestR_STOR_023_ARestoreThatHasToAskAnUpstreamElsewhereBecomesItsJob: on a replica that contacts no upstream a restore of a name's first
// version that only an upstream can answer for is queued as its job with nothing restored, and on one that asks it is answered in the
// request (Q-ARCH-33160). Unit tier, one entry, microseconds.
func TestR_STOR_023_ARestoreThatHasToAskAnUpstreamElsewhereBecomesItsJob(t *testing.T) {
	for _, asks := range []bool{false, true} {
		st := &trashFake{sync: 100, units: []items.TrashUnit{{
			Key: "ui", Repo: items.RepoRef{ID: 2, Name: qr("open"), Class: "local"}, Operation: "op", Package: "ui",
			Files: []items.TrashFile{{ID: 1, Path: heldPath}},
		}}}
		svc, _ := heldSource(t, items.Item{ID: 1}, nil, func(r *repository.Repository) { r.Format = "claims" }, false,
			func(o *Options) { o.Items, o.Formats = st, &elsewhereSeam{fetchSeam{asksNone: !asks}} })
		out, err := svc.RestoreTrash(t.Context(), askerOf(anna, &rights{}), TrashRestoreRequest{Selection: items.TrashSelection{Operation: "op"}})
		if err != nil {
			t.Fatal(err)
		}
		if handed := out.Job.JobID != "" && len(st.queued) == 1 && st.queued[0].Kind == items.TrashJobKind && len(st.ran) == 0; handed == asks || asks && len(st.ran) != 1 {
			t.Errorf("a replica that asks %v: %+v, %d jobs, ran %+v", asks, out, len(st.queued), st.ran)
		}
	}
}

// TestR_STOR_019_AJobOnAReplicaThatAsksNoUpstreamIsTriedAgain: a copy's job whose process contacts no upstream either is a fault of the
// wiring: the attempt fails, nothing is copied, and the next one tries again. Unit tier, a store of two rows, microseconds.
func TestR_STOR_019_AJobOnAReplicaThatAsksNoUpstreamIsTriedAgain(t *testing.T) {
	svc, st, _ := elsewhere(t, repository.Remote, "copier", false)
	subject, err := json.Marshal(authz.JobSubject{Kind: principal.KindUser, ID: "u-1", Name: "anna"})
	if err != nil {
		t.Fatal(err)
	}
	args, err := json.Marshal(CopyJobArgs{Request: CopyRequest{Source: qr("held"), Target: qr("open"), Version: st.version}, SourceID: 1, TargetID: 2, Subject: subject})
	if err != nil {
		t.Fatal(err)
	}
	begin := func(context.Context, authz.Subject, ...qname.Repo) (Access, error) { return &access{allow: true}, nil }
	if err := svc.CopyJob(begin, &standings{}, nil)(t.Context(), &jobs.Run{Args: args}); !errs.IsUpstreamElsewhere(err) || jobs.IsPermanent(err) || len(st.ran) != 0 {
		t.Errorf("the attempt: %v, permanent %v, ran %+v", err, jobs.IsPermanent(err), st.ran)
	}
}
