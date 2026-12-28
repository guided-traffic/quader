package conda

import (
	"context"
	"io"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/conda/rows"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// What a client reads of a built classic index (R-CONDA-018, Q-CONDA-57): the build of the request's members, as stored, the `.json`
// decompressed while it is sent; a caller whose read depends on the name gets it filtered while it is sent, as the member each name is
// taken from shows it. A request whose members are not the build's (a caller who may not read one of them, or members changed since the
// build) is served by the merge of the request (handlers_virtual.go, H-4130).

// buildRetry is the Retry-After of a request that found no build in time, or one whose build failed.
const buildRetry = 10 * time.Second

// built finds the build a request of a subdir is served from: the stored build of the same members, asked for again when the members'
// state moved on since (the old one is served meanwhile, Q-CONDA-15); without one, the build is asked for and the request waits for it up to
// buildWait, then answers 503. ok is false when the stored build is of other members than the request's.
func built(ctx context.Context, st Store, ref formats.RepoRef, serving int64, rs *rules.Set, ms []BuildMember, subdir string) (rows.Build, bool, error) {
	claims, err := st.ClaimsFingerprint(ctx)
	if err != nil {
		return rows.Build{}, false, err
	}
	states, err := readStates(ctx, st, ms, subdir)
	if err != nil {
		return rows.Build{}, false, err
	}
	fp, ids := fingerprint(ref, serving, rs, claims, subdir, states), memberIDs(ms)
	asked := false
	ask := func() error {
		if asked {
			return nil
		}
		asked = true
		return st.RequestBuild(ctx, ref.ID, subdir)
	}
	deadline := time.Now().Add(buildWait)
	for {
		b, found, err := st.Build(ctx, ref.ID, subdir)
		switch {
		case err != nil:
			return rows.Build{}, false, err
		case found && b.Built() && slices.Equal(b.Members, ids):
			if b.Fingerprint != fp {
				err = ask()
			}
			return b, err == nil, err
		case found && b.Built():
			// A caller who may not read every member reads a part of the build's members: its own merge, and nothing to build.
			if !subsequence(ids, b.Members) {
				err = ask()
			}
			return rows.Build{}, false, err
		case found && b.Failed == fp:
			return rows.Build{}, false, errs.E(errs.Unavailable, errs.CodeUnavailable,
				"The classic index of "+subdir+" could not be built: "+b.Failure+" Clients that read shards are not affected.",
				errs.WithRetryAfter(buildRetry))
		}
		if err := ask(); err != nil {
			return rows.Build{}, false, err
		}
		if !time.Now().Before(deadline) {
			return rows.Build{}, false, errs.E(errs.Unavailable, errs.CodeUnavailable,
				"The classic index of "+subdir+" is being built; retry after "+strconv.Itoa(int(buildRetry.Seconds()))+" seconds.",
				errs.WithRetryAfter(buildRetry))
		}
		t := time.NewTimer(buildPoll)
		select {
		case <-ctx.Done():
			t.Stop()
			return rows.Build{}, false, ctx.Err()
		case <-t.C:
		}
	}
}

// subsequence reports whether a holds some of b's elements in b's order.
func subsequence(a, b []int64) bool {
	j := 0
	for _, x := range a {
		for j < len(b) && b[j] != x {
			j++
		}
		if j == len(b) {
			return false
		}
		j++
	}
	return true
}

// serveBuild answers a request of a subdir's classic index from its build: the .zst as it is stored and repodata.json decompressed while
// it is sent, with a validator of the build; through keep, for a caller whose read depends on the name, filtered while it is sent and
// without a validator.
func serveBuild(ctx context.Context, rq *formats.Request, w http.ResponseWriter, b rows.Build, cp condaPath, keep func(condapkg.FileName) bool) error {
	st, err := hostPort(rq.Host)
	if err != nil {
		return err
	}
	wantZst := cp.kind == kindRepodataZst
	etag := ""
	if keep == nil {
		form := "-built-json"
		if wantZst {
			form = "-built-zst"
		}
		etag = docETag(b.Doc.SHA256, form)
		if ifNoneMatch(rq.Header.Get("If-None-Match"), etag) {
			return notModified(w, etag, b.BuiltAt)
		}
	}
	release, err := streamRoom(ctx, rq.Method, wantZst && keep != nil)
	if err != nil {
		return err
	}
	defer release()
	indexHeaders(w, etag, b.BuiltAt)
	h := w.Header()
	h.Set("Content-Type", mediaRepodata)
	if wantZst {
		h.Set("Content-Type", mediaRepodataZst)
		if keep == nil {
			h.Set("Content-Length", strconv.FormatInt(b.Doc.Size, 10))
		}
	}
	if rq.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return nil
	}
	open := storedOpener(st, b.Doc, true)
	if keep != nil {
		w.WriteHeader(http.StatusOK)
		_, err = writeMerged(ctx, w, cp.subdir, []repodata.Member{{Open: open, Keep: keep}}, wantZst)
		return err
	}
	var rc io.ReadCloser
	if wantZst {
		rc, err = st.OpenDocument(ctx, b.Doc)
	} else {
		rc, err = open(ctx)
	}
	if err != nil {
		h.Del("Content-Length")
		return err
	}
	defer rc.Close()
	w.WriteHeader(http.StatusOK)
	_, err = io.Copy(w, rc)
	return err
}

// virtualBuilt is the build a request of a virtual repository's classic index is served from (Q-CONDA-57): not for a view a member was
// left out of, nor for a read of Quader's own, which no delivery rule refuses. The remote members' classic indexes of the subdir (and of
// noarch, whose names their rules decide from it) are read through their engines first, so that the state the build is asked for is
// current.
func (f *Format) virtualBuilt(ctx context.Context, rq *formats.Request, v *vview) (rows.Build, bool, error) {
	if v.partial || formats.SystemRead(rq) {
		return rows.Build{}, false, nil
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return rows.Build{}, false, err
	}
	ms := make([]BuildMember, len(v.ms))
	for i, m := range v.ms {
		ms[i] = BuildMember{Ref: m.pm.Member, Serving: m.mrq.Repo.Serving, Rules: m.set}
		if m.local() {
			continue
		}
		subs := []string{v.subdir}
		if m.set != nil && v.subdir != noarch {
			subs = append(subs, noarch)
		}
		for _, s := range subs {
			if _, _, err := classicDoc(ctx, m.mrq, s, false); noFill(err) != nil && !errs.IsMemberFailure(err) {
				return rows.Build{}, false, err
			}
		}
	}
	return built(ctx, st, rq.RepoRef(), rq.Repo.Serving, nil, ms, v.subdir)
}

// remoteBuilt is the build a request of a remote's classic index under delivery rules is served from (R-CONDA-015): the remote is its
// build's one member, so a stored build is always the request's.
func remoteBuilt(ctx context.Context, rq *formats.Request, set *rules.Set, subdir string) (rows.Build, error) {
	st, err := hostPort(rq.Host)
	if err != nil {
		return rows.Build{}, err
	}
	ref := rq.RepoRef()
	b, _, err := built(ctx, st, ref, rq.Repo.Serving, set, []BuildMember{{Ref: ref, Serving: rq.Repo.Serving, Rules: set}}, subdir)
	return b, err
}
