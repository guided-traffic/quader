package cran

import (
	"context"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/repository"
)

// cutPlan is callerPlan for a caller who may fill no remote member.
type cutPlan struct{ callerPlan }

func (p cutPlan) Plan(ctx context.Context, rq *formats.Request, path formats.Path, info formats.PathInfo) (*formats.VirtualPlan, error) {
	out, err := p.callerPlan.Plan(ctx, rq, path, info)
	if err == nil {
		for i := range out.Members {
			out.Members[i].MayFill = false
		}
	}
	return out, err
}

// TestR_CRAN_008_ASharedCacheKeepsTheListOfEveryCallerWithoutACredential: every list of a repository that is readable without a credential
// says public to the caller who sent none, and its 304 says the same; the list of a caller with a credential, the one of a caller who may not
// fill the remote or a remote member, which names what is stored alone, and the one of a merge a member is missing from say no-cache.
// Unit, lists of a few hundred bytes, milliseconds.
func TestR_CRAN_008_ASharedCacheKeepsTheListOfEveryCallerWithoutACredential(t *testing.T) {
	anonymous := authz.Subject{Anonymous: true}
	remote := func(mayNotFill bool) func(*testing.T, authz.Subject) *formattest.Host {
		return func(t *testing.T, sub authz.Subject) *formattest.Host {
			o, up := hostOptions(), upstreamOf("acmefar")
			up.MayNotFill = mayNotFill
			o.Class, o.RemoteURL, o.Remote, o.Subject = formats.Remote, kitUpstream, up, sub
			return formattest.NewHost(New(), o)
		}
	}
	virtual := func(mayFill, away bool) func(*testing.T, authz.Subject) *formattest.Host {
		return func(t *testing.T, sub authz.Subject) *formattest.Host {
			o, up := hostOptions(), upstreamOf("acmefar")
			if away {
				up.refuse = errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed, "away")
			}
			o.Class, o.RepoID, o.Remote, o.Subject = formats.Virtual, 30, up, sub
			o.Resolver = callerPlan{who: &memberCaller{}}
			if !mayFill {
				o.Resolver = cutPlan{callerPlan{who: &memberCaller{}}}
			}
			o.Members = threeMembersOf(repository.LevelPublic)
			return formattest.NewHost(New(), o)
		}
	}
	for _, c := range []struct {
		name string
		host func(*testing.T, authz.Subject) *formattest.Host
		sub  authz.Subject
		want string
	}{
		{"a remote, no credential", remote(false), anonymous, listPublic},
		{"a remote, a credential", remote(false), authz.Subject{}, listPrivate},
		{"a remote the caller may not fill", remote(true), anonymous, listPrivate},
		{"a virtual, no credential", virtual(true, false), anonymous, listPublic},
		{"a virtual, a credential", virtual(true, false), authz.Subject{}, listPrivate},
		{"a virtual whose remote member the caller may not fill", virtual(false, false), anonymous, listPrivate},
		{"a virtual a member is missing from", virtual(true, true), anonymous, listPrivate},
	} {
		for _, p := range keptLists {
			h := c.host(t, c.sub)
			h.Repo().Visibility.Artifacts = repository.LevelPublic
			r := answered(t, h, p, http.StatusOK)
			again := answered(t, h, p, http.StatusNotModified, revalidate(r.Header().Get("ETag")))
			if got, kept := r.Header().Get("Cache-Control"), again.Header().Get("Cache-Control"); got != c.want || kept != c.want {
				t.Errorf("%s, %s: Cache-Control %q and of the 304 %q, want %q", c.name, p, got, kept, c.want)
			}
		}
	}
}
