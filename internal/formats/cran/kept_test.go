package cran

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cran/crantest"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// The lists of a repository as they are kept for the callers of one read set (Q-CRAN-21610), over the twin and a fake upstream: packages of
// a few hundred bytes. Milliseconds.

var keptLists = []string{
	dirSources + "/" + FilePackages, dirSources + "/" + FilePackagesGz, dirSources + "/" + FilePackagesRDS, archivePath,
}

// listedOf are the names among those given that a list of any form holds.
func listedOf(t *testing.T, body []byte, names ...string) []string {
	t.Helper()
	if zr, err := gzip.NewReader(bytes.NewReader(body)); err == nil {
		if body, err = io.ReadAll(zr); err != nil {
			t.Fatal(err)
		}
	}
	return slices.DeleteFunc(names, func(n string) bool { return !bytes.Contains(body, []byte(n)) })
}

func revalidate(etag string) func(*http.Request) {
	return func(r *http.Request) { r.Header.Set("If-None-Match", etag) }
}

// answered is a GET that must end with the status.
func answered(t *testing.T, h *formattest.Host, p string, want int, opts ...func(*http.Request)) *formattest.Response {
	t.Helper()
	r, err := h.Serve(t.Context(), http.MethodGet, p, nil, false, opts...)
	if err != nil || r.Code != want {
		t.Fatalf("GET %s: %v %v, want %d", p, r, err, want)
	}
	return r
}

// keptUpstream is the kit's upstream that a test makes refuse its documents.
type keptUpstream struct {
	*formattest.MemRemote
	refuse error
}

func (u *keptUpstream) Metadata(ctx context.Context, rq *formats.Request, p formats.Path, variant string) (*formats.RemoteDocument, error) {
	if u.refuse != nil {
		return nil, u.refuse
	}
	d, err := u.MemRemote.Metadata(ctx, rq, p, variant)
	if err != nil {
		return nil, err
	}
	out := *d
	out.FetchedAt = time.Date(2026, 1, 3, 3, 4, 5, 0, time.UTC)
	return &out, nil
}

// undated checks that a list made for one request states no time, and that the kept one, whose key names its sources' states, does.
func undated(t *testing.T, alone, kept *formattest.Response) {
	t.Helper()
	if a, k := alone.Header().Get("Last-Modified"), kept.Header().Get("Last-Modified"); a != "" || k == "" {
		t.Errorf("a list made for one request is dated %q, a kept one %q", a, k)
	}
}

// upstreamOf lists the packages in one version each, and an archived version of the first.
func upstreamOf(names ...string) *keptUpstream {
	m := &formattest.MemRemote{Docs: map[string][]byte{}, Artifacts: map[string][]byte{}}
	entries := make([]string, len(names))
	for i, n := range names {
		s := crantest.Source(n, "2.0")
		entries[i] = crantest.Entry(s, crantest.Build(s), "")
	}
	m.Docs[dirSources+"/"+FilePackagesGz] = crantest.Gzip(crantest.Index(entries...))
	m.Docs[archivePath] = crantest.ArchiveRDS(names[0], 100, time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), names[0]+"_1.0.tar.gz")
	return &keptUpstream{MemRemote: m}
}

// TestR_CRAN_008_AFilteredListIsKeptPerReadSet: a caller whose read depends on the name gets each list of a local and of a remote repository; with
// a read set it is rendered once, and a second caller of the set gets the same bytes, and a 304, without another read. Another read set has
// its own names and ETag. A list made for a caller without a read set has the same bytes, states no time and is kept for no
// one. What the repository stores anew shows at once, and a caller the engine refuses gets the refusal and no 304.
func TestR_CRAN_008_AFilteredListIsKeptPerReadSet(t *testing.T) {
	const one, two = "acmeone", "acmetwo"
	for _, class := range []formats.Class{formats.Local, formats.Remote} {
		for _, p := range keptLists {
			t.Run(string(class)+" "+p, func(t *testing.T) {
				asked := 0
				reader := func(name, set string) formattest.Reader {
					return formattest.Reader{Set: set, Reads: func(n string) bool { asked++; return n == name }}
				}
				who := formattest.Reader{}
				o, up := hostOptions(), upstreamOf(one, two)
				o.Reader = func() formattest.Reader { return who }
				if class == formats.Remote {
					o.Class, o.RemoteURL, o.Remote = class, kitUpstream, up
				}
				h := formattest.NewHost(New(), o)
				if class == formats.Local {
					for _, s := range [][2]string{{one, "1.0"}, {one, "2.0"}, {two, "1.0"}, {two, "2.0"}} {
						if err := source(s[0], s[1])(h); err != nil {
							t.Fatal(err)
						}
					}
				}
				lists := func(r *formattest.Response, want ...string) {
					t.Helper()
					if got := listedOf(t, r.Body.Bytes(), one, two); !slices.Equal(got, want) {
						t.Errorf("the list names %q, want %q", got, want)
					}
				}

				who = reader(one, "")
				alone := answered(t, h, p, http.StatusOK)
				lists(alone, one)
				who = reader(one, "one")
				asked = 0
				first := answered(t, h, p, http.StatusOK)
				undated(t, alone, first)
				etag := first.Header().Get("ETag")
				if asked == 0 || !bytes.Equal(first.Body.Bytes(), alone.Body.Bytes()) || etag == alone.Header().Get("ETag") {
					t.Errorf("a list of a read set beside the one made for a caller without: %d names asked, %v and %v", asked, first.Header(), alone.Header())
				}
				asked = 0
				if again := answered(t, h, p, http.StatusOK); !bytes.Equal(again.Body.Bytes(), first.Body.Bytes()) || again.Header().Get("ETag") != etag {
					t.Error("the second caller of the read set got another list")
				}
				h.ForgetRenditions()
				answered(t, h, p, http.StatusNotModified, revalidate(etag))
				h.Repo().Serving++ // R-ARCH-012: the lists are keyed by serving_version
				answered(t, h, p, http.StatusOK, revalidate(etag))
				h.Repo().Serving--
				asked = 0
				answered(t, h, p, http.StatusNotModified, revalidate(etag))
				if asked != 0 {
					t.Errorf("a kept list and a 304 asked the read of %d names", asked)
				}

				who = reader(two, "two")
				other := answered(t, h, p, http.StatusOK, revalidate(etag))
				if class == formats.Remote && p == archivePath {
					lists(other) // the upstream archives the first alone
				} else {
					lists(other, two)
				}
				who = formattest.Reader{}
				if whole := answered(t, h, p, http.StatusOK, revalidate(etag)); other.Header().Get("ETag") == etag || whole.Header().Get("ETag") == etag {
					t.Error("two reads have one ETag")
				}

				who = reader(one, "one")
				answered(t, h, p, http.StatusOK)
				if class == formats.Local {
					if err := source(one, "3.0")(h); err != nil {
						t.Fatal(err)
					}
				} else {
					up.Docs[dirSources+"/"+FilePackagesGz] = crantest.Gzip(crantest.Index(crantest.Entry(crantest.Source(one, "3.0"), nil, "")))
				}
				fresh := answered(t, h, p, http.StatusOK, revalidate(etag))
				lists(fresh, one)
				if strings.HasSuffix(p, FilePackages) && !strings.Contains(fresh.Body.String(), "Version: 3.0") {
					t.Errorf("the new version is missing:\n%s", fresh.Body)
				}
				if class == formats.Remote {
					// Who may not fill the remote is listed what it stores of the names it reads, not the list kept for who may.
					for i, s := range [][2]string{{one, "1.0"}, {one, "2.0"}, {two, "1.0"}, {two, "2.0"}} {
						r := heldRow(t, crantest.Source(s[0], s[1]))
						r.RepoID, r.ItemID = h.Ref().ID, int64(1<<41)+int64(i)
						if err := h.FormatData(ID).(*twin).PutFile(t.Context(), nil, *r); err != nil {
							t.Fatal(err)
						}
					}
					filled := answered(t, h, p, http.StatusOK)
					up.MayNotFill = true
					held := answered(t, h, p, http.StatusOK, revalidate(filled.Header().Get("ETag")))
					lists(held, one)
					if strings.HasSuffix(p, FilePackages) && strings.Contains(held.Body.String(), "Version: 3.0") {
						t.Errorf("who may not fill is listed what the upstream has:\n%s", held.Body)
					}
					up.MayNotFill = false
					up.refuse = errs.E(errs.Forbidden, errs.CodePopulateNotPermitted, "not this caller")
					answered(t, h, p, http.StatusForbidden, revalidate(fresh.Header().Get("ETag")))
				}
			})
		}
	}
}

// memberCaller is a caller of a virtual repository: its read of each member it reads by the name with the name of its read set, "" for none; a
// member not named it reads whole, nothing of one among none, and one it lacks is not in its plan.
type memberCaller struct {
	by          map[string]formattest.Reader
	lacks, none []string
	unsealed    bool // the host has no key for its marks
}

// callerPlan plans the members for the caller at the request; away names, per member, the package a claim keeps from it.
type callerPlan struct {
	proceedResolver
	who  *memberCaller
	away map[string]string
}

func (p callerPlan) Plan(_ context.Context, rq *formats.Request, _ formats.Path, info formats.PathInfo) (*formats.VirtualPlan, error) {
	out := &formats.VirtualPlan{Admitted: true}
	for i, m := range rq.Repo.Members() {
		if n := cmp.Or(info.Package, info.RoutingName); slices.Contains(p.who.lacks, m.Name.Key) || n != "" && n == p.away[m.Name.Key] {
			continue
		}
		mrq, err := rq.Member(&m)
		if err != nil {
			return nil, err
		}
		pm := formats.PlannedMember{Member: mrq.RepoRef(), Tier: formats.TierLocal, Position: i}
		if m.Class == formats.Remote {
			pm.Tier, pm.MayFill = formats.TierRemote, true
		}
		out.Members = append(out.Members, pm)
	}
	return out, nil
}

func (p callerPlan) KeepsAway(_ context.Context, _ *formats.Request, m formats.RepoRef, name string) (bool, error) {
	return name != "" && name == p.away[m.Name.Key], nil
}

func (p callerPlan) ReadScope(context.Context, *formats.Request, []qname.Repo) (formats.ReadScope, error) {
	return callerScope{who: *p.who}, nil
}

type callerScope struct {
	formats.NoCompiledRows
	who memberCaller
}

func (s callerScope) Shape(repo qname.Repo) formats.ReadShape {
	if slices.Contains(s.who.none, repo.Key) {
		return formats.ReadNone
	}
	if _, ok := s.who.by[repo.Key]; ok {
		return formats.ReadRows
	}
	return formats.ReadAll
}

func (s callerScope) MayRead(repo qname.Repo, pkg, _ string) bool {
	r, ok := s.who.by[repo.Key]
	return !slices.Contains(s.who.none, repo.Key) && (!ok || r.Reads(pkg))
}

func (s callerScope) ReadSet(repo qname.Repo) (formats.ReadSet, bool) {
	r := s.who.by[repo.Key]
	return callerSet{r}, r.Set != ""
}

func (s callerScope) Seal(text string) (string, bool) { return "sealed " + text, !s.who.unsealed }

type callerSet struct{ r formattest.Reader }

func (c callerSet) Fingerprint() string    { return c.r.Set }
func (c callerSet) Reads(name string) bool { return c.r.Reads(name) }

// threeMembersOf are the members of threeMembers, their artifacts at the level.
func threeMembersOf(artifacts string) []repository.Repository {
	var out []repository.Repository
	for _, m := range []struct {
		id, key string
		class   formats.Class
	}{{"8", "b", formats.Local}, {"7", "a", formats.Local}, {"9", "far", formats.Remote}} {
		r := repository.Repository{
			ID: m.id, Name: qname.Repo{Project: "it", Key: m.key}, Class: m.class, Format: string(ID), Lifecycle: repository.Active, Version: 1,
		}
		r.Visibility.Artifacts = artifacts
		out = append(out, r)
	}
	return out
}

// threeMembers is a virtual repository of the local members b, with acmeboot and acmehello, and a, with acmehello and acmetool, and of a remote
// that lists acmefar; every name archives a version.
func threeMembers(t *testing.T, who *memberCaller, away map[string]string) (*formattest.Host, *keptUpstream) {
	t.Helper()
	o, up := hostOptions(), upstreamOf("acmefar")
	o.Class, o.RepoID, o.Remote, o.Resolver = formats.Virtual, 30, up, callerPlan{who: who, away: away}
	o.Members = threeMembersOf("")
	h, item := formattest.NewHost(New(), o), int64(1<<41) // of no other file of the host
	for _, s := range []struct {
		repo int64
		name string
	}{{8, "acmeboot"}, {8, "acmehello"}, {7, "acmehello"}, {7, "acmetool"}} {
		for _, v := range []string{"1.0", "2.0"} {
			item++
			r := heldRow(t, crantest.Source(s.name, v))
			r.RepoID, r.ItemID = s.repo, item
			if err := h.FormatData(ID).(*twin).PutFile(t.Context(), nil, *r); err != nil {
				t.Fatal(err)
			}
		}
	}
	return h, up
}

// TestR_CRAN_020_AFilteredMergeIsKeptPerReadsOfTheMembers: a caller whose read of a member depends on the name gets a virtual repository's lists kept
// for the callers with the same reads of every member: the same bytes, and a 304, without a name's read asked again. Another caller has
// its own names and ETag, a name it may not read in the member that serves it left out also when a later member holds it. A claim made since
// shows in a kept list. Nothing is kept where a read has no read set, the host seals no mark or a member was left out; such a list states no
// time.
func TestR_CRAN_020_AFilteredMergeIsKeptPerReadsOfTheMembers(t *testing.T) {
	asked := 0
	named := func(set string, names ...string) formattest.Reader {
		return formattest.Reader{Set: set, Reads: func(n string) bool { asked++; return slices.Contains(names, n) }}
	}
	of := func(b, a formattest.Reader) memberCaller {
		return memberCaller{by: map[string]formattest.Reader{"b": b, "a": a}}
	}
	all := []string{"acmeboot", "acmefar", "acmehello", "acmetool"}
	for _, p := range keptLists {
		t.Run(p, func(t *testing.T) {
			first := of(named("hello", "acmehello"), named("tool", "acmetool"))
			who, away := first, map[string]string{}
			h, up := threeMembers(t, &who, away)
			lists := func(r *formattest.Response, want ...string) {
				t.Helper()
				if got := listedOf(t, r.Body.Bytes(), slices.Clone(all)...); !slices.Equal(got, want) {
					t.Errorf("the list names %q, want %q", got, want)
				}
			}
			unkept := func(why string, c memberCaller) *formattest.Response {
				t.Helper()
				who = c
				r := answered(t, h, p, http.StatusOK)
				asked = 0
				if again := answered(t, h, p, http.StatusOK); asked == 0 || !bytes.Equal(again.Body.Bytes(), r.Body.Bytes()) {
					t.Errorf("%s: the list was kept", why)
				}
				unchanged := answered(t, h, p, http.StatusNotModified, revalidate(r.Header().Get("ETag")))
				if of, on304 := r.Header().Get("Last-Modified"), unchanged.Header().Get("Last-Modified"); of != "" || on304 != "" {
					t.Errorf("%s: a list made for one request is dated %q, its 304 %q", why, of, on304)
				}
				return r
			}
			alone := unkept("a member's read without a read set", of(named("hello", "acmehello"), named("", "acmetool")))
			lists(alone, "acmefar", "acmehello", "acmetool")
			unsealed := first
			unsealed.unsealed = true
			unkept("a host that seals nothing", unsealed)

			who = first
			r := answered(t, h, p, http.StatusOK)
			undated(t, alone, r)
			etag := r.Header().Get("ETag")
			if !bytes.Equal(r.Body.Bytes(), alone.Body.Bytes()) || etag == alone.Header().Get("ETag") {
				t.Errorf("the kept list is not the one made for a request, or has its ETag: %v", r.Header())
			}
			asked = 0
			if again := answered(t, h, p, http.StatusOK); !bytes.Equal(again.Body.Bytes(), r.Body.Bytes()) || again.Header().Get("ETag") != etag {
				t.Error("a second caller of the reads got another list")
			}
			answered(t, h, p, http.StatusNotModified, revalidate(etag))
			if asked != 0 {
				t.Errorf("a kept list and a 304 asked the read of %d names", asked)
			}

			seen := map[string]bool{etag: true}
			for _, c := range []struct {
				who  memberCaller
				want []string
			}{
				{of(named("boot", "acmeboot"), named("tool", "acmetool")), []string{"acmeboot", "acmefar", "acmetool"}},
				{of(named("tool", "acmetool"), named("hello", "acmehello")), []string{"acmefar"}}, // the first caller's sets, each of the other member
				{memberCaller{by: map[string]formattest.Reader{"b": named("hello", "acmehello")}}, []string{"acmefar", "acmehello", "acmetool"}},
				{memberCaller{by: map[string]formattest.Reader{"b": named("hello", "acmehello")}, lacks: []string{"a"}}, []string{"acmefar", "acmehello"}},
				{memberCaller{by: map[string]formattest.Reader{"b": named("hello", "acmehello")}, none: []string{"a"}}, []string{"acmefar", "acmehello"}},
				{memberCaller{none: []string{"a", "b"}}, []string{"acmefar"}},
				{memberCaller{}, all},
			} {
				who = c.who
				r := answered(t, h, p, http.StatusOK, revalidate(etag))
				lists(r, c.want...)
				if seen[r.Header().Get("ETag")] {
					t.Errorf("the caller who is listed %q has another's ETag", c.want)
				}
				seen[r.Header().Get("ETag")] = true
			}

			who = first
			away["b"] = "acmehello" // served from a now, where the caller may not read it
			claimed := answered(t, h, p, http.StatusOK, revalidate(etag))
			lists(claimed, "acmefar", "acmetool")
			answered(t, h, p, http.StatusNotModified, revalidate(claimed.Header().Get("ETag")))
			delete(away, "b")

			up.refuse = errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed, "away")
			partial := unkept("a merge without a member", first)
			lists(partial, "acmehello", "acmetool")
			if partial.Header().Get("Cache-Status") != statusPartial {
				t.Errorf("a merge without a member: %v", partial.Header())
			}
			up.refuse = nil
			lists(answered(t, h, p, http.StatusOK), "acmefar", "acmehello", "acmetool")
		})
	}
}

// TestR_REPO_005_TheListsOfAVirtualRepositoryFollowItsPatterns: no list of a virtual repository names a package its own exclude pattern
// refuses or its include list leaves out, and a changed pattern ends the kept list. Unit, rows of a few hundred bytes.
func TestR_REPO_005_TheListsOfAVirtualRepositoryFollowItsPatterns(t *testing.T) {
	for _, p := range keptLists {
		h, _ := threeMembers(t, &memberCaller{}, nil)
		all := []string{"acmeboot", "acmefar", "acmehello", "acmetool"}
		for _, c := range []struct{ include, exclude, want []string }{
			{nil, nil, all},
			{nil, []string{"acmeh*"}, []string{"acmeboot", "acmefar", "acmetool"}},
			{[]string{"acmeh*"}, nil, []string{"acmehello"}},
		} {
			h.SetPatterns(t, c.include, c.exclude)
			if got := listedOf(t, answered(t, h, p, http.StatusOK).Body.Bytes(), slices.Clone(all)...); !slices.Equal(got, c.want) {
				t.Errorf("%s, include %q, exclude %q: the list names %q, want %q", p, c.include, c.exclude, got, c.want)
			}
		}
	}
}
