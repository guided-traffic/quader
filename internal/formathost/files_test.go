package formathost

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/files"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/packages"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// namedFormat is a format with package names and a protocol of its own: the first
// segment of a path names the package, "loose.txt" names none.
type namedFormat struct{ formats.Base }

func (namedFormat) Descriptor() formats.Descriptor {
	return formats.Descriptor{
		Facts: catalog.Facts{
			ID: "named", DisplayName: "Named", Classes: []formats.Class{formats.Local, formats.Remote}, Layout: "named",
			ProtocolBasePath: "/api/named/{project}/{key}/", PatternSubject: formats.SubjectName, PackageNames: true,
		},
		ContractVersion: formats.ContractVersion,
	}
}
func (namedFormat) Routes() []formats.Route { return nil }
func (namedFormat) Match(m, p string) (*formats.Route, formats.Params, error) {
	return formats.MatchRoutes(nil, m, p)
}

func (namedFormat) Classify(p formats.Path) formats.PathInfo {
	name, _, _ := strings.Cut(p.Path, "/")
	if name == "" || name == "loose.txt" {
		return formats.PathInfo{Kind: formats.PathMetadata}
	}
	return formats.PathInfo{Kind: formats.Content, Package: name, Version: "1.0.0"}
}

func (namedFormat) PackageDocumentPath(n string) (formats.Path, bool) {
	return formats.Path{Path: n}, true
}

// rawFormat is a format whose protocol is /files/ itself, as the generic format's.
type rawFormat struct{ portFormat }

func (rawFormat) Descriptor() formats.Descriptor {
	return formats.Descriptor{
		Facts: catalog.Facts{
			ID: "raw", DisplayName: "Raw", Classes: []formats.Class{formats.Local}, Layout: "raw",
			ProtocolBasePath: "/files/{project}/{key}/", PatternSubject: formats.SubjectPath,
		},
		ContractVersion: formats.ContractVersion,
	}
}

func seamOf(own Ownership) *FilesSeam {
	lookup := func(id string) (formats.Format, bool) {
		switch id {
		case "named":
			return namedFormat{}, true
		case "raw":
			return rawFormat{}, true
		case "routed":
			return routedFormat{}, true
		}
		return nil, false
	}
	return NewFilesSeam(func() (formats.Host, error) { return nil, nil }, Deps{Formats: lookup, Ownership: own})
}

func TestR_EP_014_FilesSeamClassifiesForTheGenericLayer(t *testing.T) {
	s := seamOf(nil)
	got := s.Classify(repository.Repository{Format: "named"}, repository.Cleaned{Path: "left-pad/-/left-pad-1.0.0.tgz"})
	if got.Package != "left-pad" || got.Version != "1.0.0" || !got.ByName || got.Kind != authz.KindArtifact {
		t.Fatalf("class = %+v", got)
	}
	if got := s.Classify(repository.Repository{Format: "routed"}, repository.Cleaned{Path: "sym/acme.widgets/1"}); got.Package != "" || got.RoutingName != "acme.widgets" {
		t.Fatalf("a file of no package: %+v", got)
	}
	if got := s.Classify(repository.Repository{Format: "raw"}, repository.Cleaned{Path: "a/b"}); got.ByName || got.Package != "" {
		t.Fatalf("a path format: %+v", got)
	}
	if got := s.Classify(repository.Repository{Format: "ghost"}, repository.Cleaned{Path: "a/b"}); got != (files.PathClass{}) {
		t.Fatalf("an unknown format: %+v", got)
	}
}

func TestR_STOR_007_FilesSeamRefusesRawDeploysIntoAProtocolOfItsOwn(t *testing.T) {
	s := seamOf(nil)
	if err := s.RawDeploy(repository.Repository{Name: qr("raw-local"), Format: "raw"}); err != nil {
		t.Fatalf("a format whose protocol is /files/: %v", err)
	}
	err := s.RawDeploy(repository.Repository{Name: qr("named-local"), Format: "named"})
	e, ok := errs.As(err)
	if !ok || e.Kind != errs.Conflict || e.Code != errs.CodeConflict || !strings.Contains(e.Detail, "/api/named/it/named-local/") {
		t.Fatalf("err = %v", err)
	}
	if e, ok := errs.As(s.RawDeploy(repository.Repository{Name: qr("x"), Format: "ghost"})); !ok || e.Kind != errs.Conflict {
		t.Fatalf("an unknown format takes nothing: %v", e)
	}
}

// TestR_AUTHZ_018_FilesSeamCheckRemovalFailsClosed: the ownership question of a raw
// removal is asked where it applies, and a removal that needs it and cannot have it
// asked is refused (Q-AUTHZ-161). The question itself, under the package row lock,
// runs against PostgreSQL in the npm integration tests.
func TestR_AUTHZ_018_FilesSeamCheckRemovalFailsClosed(t *testing.T) {
	ctx := context.Background()
	local := repository.Repository{ID: "3", Name: qr("named-local"), Class: repository.Local, Format: "named"}
	remote := repository.Repository{ID: "4", Name: qr("named-remote"), Class: repository.Remote, Format: "named"}
	idx := new(authz.Index)
	for _, tc := range []struct {
		name string
		own  Ownership
		rm   files.Removal
		// ok says the removal passes; want is the kind of its refusal otherwise.
		ok   bool
		want errs.Kind
	}{
		{"a remote repository's cache asks nothing", nil, files.Removal{Repo: remote, Files: []string{"left-pad/x"}, Index: idx}, true, 0},
		{"a format without package names asks nothing", nil, files.Removal{Repo: repository.Repository{Class: repository.Local, Format: "raw"}, Files: []string{"a"}, Index: idx}, true, 0},
		{"files the format places in no package ask nothing", nil, files.Removal{Repo: local, Files: []string{"loose.txt"}, Index: idx}, true, 0},
		{"no ownership rule bound refuses", nil, files.Removal{Repo: local, Files: []string{"left-pad/-/left-pad-1.0.0.tgz"}, Index: idx}, false, errs.Internal},
		{"no index of a request refuses", &fakeOwnership{}, files.Removal{Repo: local, Files: []string{"left-pad/-/left-pad-1.0.0.tgz"}}, false, errs.Internal},
	} {
		t.Run("R-AUTHZ-018 "+tc.name, func(t *testing.T) {
			err := seamOf(tc.own).CheckRemoval(ctx, nil, tc.rm)
			got, rerr := seamOf(tc.own).CheckRestore(ctx, nil, tc.rm)
			for act, err := range map[string]error{"removal": err, "restore": rerr} {
				if tc.ok && err != nil || !tc.ok && errs.KindOf(err) != tc.want {
					t.Errorf("%s: err = %v, want %v", act, err, tc.want)
				}
			}
			if len(got.Refused) != 0 || got.Settle != nil {
				t.Errorf("a restore nobody was asked about answers %+v", got)
			}
		})
	}
}

// ownersOf refuses the packages it names, and fails on broken; log is shared with the rows lockedRows logs.
type ownersOf struct {
	refused []string
	log     *[]string
	got     []OwnershipCheck
}

func (o *ownersOf) Precheck(context.Context, OwnershipCheck) error { return nil }

func (o *ownersOf) EnforceTx(_ context.Context, _ meta.Tx, c OwnershipCheck) error {
	o.got = append(o.got, c)
	*o.log = append(*o.log, "ask "+c.Coordinate.Package)
	switch n := c.Coordinate.Package; {
	case n == "broken":
		return errs.E(errs.Unavailable, errs.CodeUnavailable, "the store is away")
	case slices.Contains(o.refused, n):
		return errs.E(errs.Forbidden, errs.CodePackageOwnedByOtherOwner, n+" is owned")
	}
	return nil
}

// lockedRows logs the package rows that are locked; it makes the row of a name that starts with new.
type lockedRows struct{ log *[]string }

func (l lockedRows) EnsureLocked(_ context.Context, repoID int64, name, _ string) (packages.Ref, bool, error) {
	*l.log = append(*l.log, "lock "+name)
	return packages.Ref{ID: 9, RepoID: repoID, Name: name}, strings.HasPrefix(name, "new"), nil
}

func (l lockedRows) DropUnused(_ context.Context, ids []int64) error {
	*l.log = append(*l.log, fmt.Sprint("drop ", ids))
	return nil
}

// TestR_AUTHZ_018_ARestoreAsksAsARemovalAndAnswersPerPackage: a restore and a removal ask for each package once, in name order and under
// its row, as a change that publishes nothing: the restore on deploy, the removal on delete. The removal ends with the first refusal; the
// restore answers it for the files of the package alone and goes on, and fails only on an error that is no refusal. The package rows a
// question made go: a restore's after its last unit, a removal's with the answer. Unit tier, a fake rule, microseconds, no data.
func TestR_AUTHZ_018_ARestoreAsksAsARemovalAndAnswersPerPackage(t *testing.T) {
	local := repository.Repository{ID: "3", Name: qr("named-local"), Class: repository.Local, Format: "named"}
	idx, sub := new(authz.Index), authz.Subject{Name: "ben"}
	start := func(paths ...string) (*FilesSeam, *ownersOf, files.Removal) {
		own := &ownersOf{refused: []string{"lead", "others"}, log: new([]string)}
		s := seamOf(own)
		s.lockers = func(meta.Tx, string) (packageLocker, error) { return lockedRows{own.log}, nil }
		return s, own, files.Removal{Repo: local, Files: paths, Index: idx, Subject: sub}
	}
	paths := []string{"others/1", "mine/1", "lead/2", "loose.txt", "lead/1", "mine/2"}

	s, own, rm := start(paths...)
	got, err := s.CheckRestore(t.Context(), nil, rm)
	if want := []string{"lock lead", "ask lead", "lock mine", "ask mine", "lock others", "ask others"}; err != nil || !slices.Equal(*own.log, want) {
		t.Fatalf("the restore: %v, %q, want %q", err, *own.log, want)
	}
	for _, c := range own.got {
		if co := c.Coordinate; c.Index != idx || c.Subject.Name != "ben" || c.Write != (OwnershipWrite{}) || co.Repository != local.Name || co.Path != "" ||
			co.Kind != authz.KindWrite || !slices.Equal(co.Actions, []authz.Action{authz.Deploy}) {
			t.Errorf("the restore asked %+v", c)
		}
	}
	if refused := slices.Sorted(maps.Keys(got.Refused)); !slices.Equal(refused, []string{"lead/1", "lead/2", "others/1"}) || got.Settle != nil ||
		got.Refused["lead/1"].Detail != "lead is owned" || got.Refused["others/1"].Code != errs.CodePackageOwnedByOtherOwner {
		t.Errorf("the restore is refused %+v", got)
	}

	s, own, rm = start(paths...)
	err = s.CheckRemoval(t.Context(), nil, rm)
	if e, ok := errs.As(err); !ok || e.Detail != "lead is owned" || !slices.Equal(*own.log, []string{"lock lead", "ask lead"}) ||
		!slices.Equal(own.got[0].Coordinate.Actions, []authz.Action{authz.Delete}) {
		t.Errorf("the removal: %v after %q", err, *own.log)
	}

	s, _, rm = start("broken/1", "lead/1")
	if got, err := s.CheckRestore(t.Context(), nil, rm); errs.KindOf(err) != errs.Unavailable || got.Refused != nil {
		t.Errorf("a question that fails: %+v, %v", got, err)
	}
	asked := []string{"lock mine", "ask mine", "lock newcomer", "ask newcomer"}
	s, own, rm = start("newcomer/1", "mine/1")
	if got, err := s.CheckRestore(t.Context(), nil, rm); err != nil || got.Settle == nil || !slices.Equal(*own.log, asked) {
		t.Errorf("the restore answers %+v, %v after %q", got, err, *own.log)
	} else if err := got.Settle(t.Context()); err != nil || !slices.Equal(*own.log, append(asked, "drop [9]")) {
		t.Errorf("the restore settles with %v after %q", err, *own.log)
	}
	s, own, rm = start("newcomer/1", "mine/1")
	if err := s.CheckRemoval(t.Context(), nil, rm); err != nil || !slices.Equal(*own.log, append(asked, "drop [9]")) {
		t.Errorf("the removal: %v after %q, want its made row dropped", err, *own.log)
	}
}

// recheckDecider hands out a new index at every Begin and, with revoke, refuses
// every write decided on an index other than the first, as a grant removed while a
// body was on the wire would.
type recheckDecider struct {
	fakeDecider
	first, fresh *authz.Index
	asked        []*authz.Index
	revoke       bool
	// grants, when set, are the groups whose members are allowed; every other subject is refused.
	grants []string
}

func (d *recheckDecider) Begin(context.Context, authz.Subject, ...qname.Repo) (*authz.Index, error) {
	d.fresh = new(authz.Index)
	return d.fresh, nil
}

func (d *recheckDecider) DecideOn(_ context.Context, idx *authz.Index, sub authz.Subject, c authz.Coordinate) authz.Decision {
	d.got = c
	d.asked = append(d.asked, idx)
	refused := authz.Decision{Outcome: authz.DenyVisible, Reason: authz.ReasonNoGrant, Missing: authz.Deploy}
	if d.revoke && idx != d.first {
		return refused
	}
	if d.grants != nil && !slices.ContainsFunc(sub.Groups, func(g principal.GroupRef) bool { return slices.Contains(d.grants, g.Name) }) {
		return refused
	}
	return authz.Decision{Outcome: authz.Allow}
}

// TestR_AUTHZ_015_AFormatsWriteIsDecidedAgainWhenItCommits: the write decisions a
// request was allowed are decided again on a new index before the transaction of the
// write opens, and the request decides on that index from then on (Q-ARCH-225).
func TestR_AUTHZ_015_AFormatsWriteIsDecidedAgainWhenItCommits(t *testing.T) {
	ctx := context.Background()
	start := func(revoke bool) (*Host, *recheckDecider, *formats.Request) {
		d := &recheckDecider{first: new(authz.Index), revoke: revoke}
		h := newTestHost(t, d)
		h.o.Formats = func(string) (formats.Format, bool) { return namedFormat{}, true }
		rq := testRequest(formats.Upload)
		rq.Index = d.first
		if err := h.Authorize(ctx, rq, formats.Target{Package: "left-pad", Actions: []formats.Action{formats.ActionDeploy}}); err != nil {
			t.Fatal(err)
		}
		return h, d, rq
	}
	t.Run("R-AUTHZ-015 a grant removed after the first decision stops the write before its transaction", func(t *testing.T) {
		h, d, rq := start(true)
		ran := false
		err := h.Write(ctx, rq, func(formats.Tx, formats.PackageWriter) error { ran = true; return nil })
		if errs.KindOf(err) != errs.Forbidden || ran {
			t.Fatalf("err = %v, the transaction ran: %v", err, ran)
		}
		if last := d.asked[len(d.asked)-1]; last != d.fresh {
			t.Fatal("the write was not decided on a new index")
		}
		commit := formats.Commit{Path: formats.Path{Path: "left-pad/-/left-pad-1.0.0.tgz"}}
		if _, err := h.Ingest().Commit(ctx, rq, &spooled{}, commit); errs.KindOf(err) != errs.Forbidden {
			t.Fatalf("the commit of an upload: %v", err)
		}
	})
	t.Run("R-AUTHZ-015 an allowed write goes on, on the new index, with the new decision recorded", func(t *testing.T) {
		h, d, rq := start(false)
		if err := h.recheck(ctx, rq); err != nil {
			t.Fatal(err)
		}
		if rq.Index != d.fresh || rq.Index == d.first {
			t.Fatal("the request still decides on the index it began with")
		}
		if got := stateOf(rq).allowed; len(got) != 1 || got[0].d.Outcome != authz.Allow || got[0].c.Package != "left-pad" {
			t.Fatalf("allowed = %+v", got)
		}
	})
	// Q-AUTH-612: the request's credential is authenticated again before the write is decided again.
	for _, tc := range []struct {
		name  string
		sub   authz.Subject
		code  string
		other authz.Subject
	}{
		{"a token revoked", authz.Subject{Name: "alice", ID: "p1", TokenID: "tok-1"}, errs.CodeInvalidToken, authz.Subject{Name: "alice", ID: "p1", TokenID: "tok-2"}},
		{"a session ended", authz.Subject{Name: "alice", ID: "p1", SessionID: "ses-1"}, errs.CodeSessionExpired, authz.Subject{Name: "alice", ID: "p1", SessionID: "ses-2"}},
	} {
		t.Run("R-AUTHZ-015 "+tc.name+" while the body arrived stops the write with a 401 before its transaction, on no new index", func(t *testing.T) {
			creds := &withdrawnCredential{sub: tc.sub, code: tc.code}
			h, d, rq := start(false)
			h.o.Credentials = creds
			rq.Subject = tc.sub
			ran := false
			err := h.Write(ctx, rq, func(formats.Tx, formats.PackageWriter) error { ran = true; return nil })
			if e, ok := errs.As(err); !ok || e.Kind != errs.Unauthenticated || e.Code != tc.code || ran {
				t.Fatalf("err = %v, the transaction ran: %v", err, ran)
			}
			commit := formats.Commit{Path: formats.Path{Path: "left-pad/-/left-pad-1.0.0.tgz"}}
			if _, err := h.Ingest().Commit(ctx, rq, &spooled{}, commit); errs.KindOf(err) != errs.Unauthenticated {
				t.Fatalf("the commit of an upload: %v", err)
			}
			if d.fresh != nil || rq.Index != d.first {
				t.Fatal("a write whose credential was withdrawn took a new index")
			}
			// The credential of another request of the same principal still stands: the host asks for the request's own.
			_, _, other := start(false)
			other.Subject = tc.other
			if err := h.recheck(ctx, other); err != nil {
				t.Fatalf("another credential of the principal: %v", err)
			}
			if len(creds.asked) != 3 {
				t.Fatalf("the credential was asked %d times, want once per write", len(creds.asked))
			}
		})
	}
	// R-AUTHZ-002: the write is decided on the groups the credential's read returns, and the request keeps them.
	writers, keepers := principal.GroupRef{ID: "g-w", Name: "writers"}, principal.GroupRef{ID: "g-k", Name: "keepers"}
	member := func(groups ...principal.GroupRef) (*Host, *recheckDecider, *formats.Request) {
		h, d, rq := start(false)
		d.grants = []string{"writers", "keepers"}
		h.o.Credentials = leftWriters{}
		rq.Subject = authz.Subject{Name: "member", ID: "p1", TokenID: "tok-1", Groups: groups}
		return h, d, rq
	}
	t.Run("R-AUTHZ-015 a member removed from the granting group while the body arrived is refused before the transaction", func(t *testing.T) {
		h, d, rq := member(writers)
		ran := false
		err := h.Write(ctx, rq, func(formats.Tx, formats.PackageWriter) error { ran = true; return nil })
		if errs.KindOf(err) != errs.Forbidden || ran {
			t.Fatalf("err = %v, the transaction ran: %v", err, ran)
		}
		if d.fresh == nil || len(rq.Subject.Groups) != 0 || rq.Subject.Narrowed == nil {
			t.Fatalf("the write was not decided on the groups of now: %+v", rq.Subject)
		}
	})
	t.Run("R-AUTHZ-015 a member whose remaining group still grants goes on, on the groups of now", func(t *testing.T) {
		h, d, rq := member(writers, keepers)
		if err := h.recheck(ctx, rq); err != nil {
			t.Fatal(err)
		}
		if rq.Index != d.fresh || len(rq.Subject.Groups) != 1 || rq.Subject.Groups[0] != keepers {
			t.Fatalf("the request decides on %+v", rq.Subject.Groups)
		}
	})
}

// withdrawnCredential answers the re-authentication of a write: the credential of sub was withdrawn, every other stands.
type withdrawnCredential struct {
	sub   authz.Subject
	code  string
	asked []authz.Subject
}

func (w *withdrawnCredential) Reauthenticate(_ context.Context, s authz.Subject) (authz.Subject, error) {
	w.asked = append(w.asked, s)
	if s.TokenID == w.sub.TokenID && s.SessionID == w.sub.SessionID {
		return s, errs.E(errs.Unauthenticated, w.code, "The credential that sent this write was withdrawn; nothing of it was stored.")
	}
	return s, nil
}

// leftWriters answers the re-authentication of a write whose principal was removed from the group writers while the body arrived.
type leftWriters struct{}

func (leftWriters) Reauthenticate(_ context.Context, s authz.Subject) (authz.Subject, error) {
	var now []principal.GroupRef
	for _, g := range s.Groups {
		if g.Name != "writers" {
			now = append(now, g)
		}
	}
	return s.Renewed(now, s.External), nil
}

// Signatures declares none: a format of this test (signatures.md R-SIG-022).
func (namedFormat) Signatures() formats.SignatureAdapter {
	return formats.NoSignatures("a format of this test", "a format of this test")
}
