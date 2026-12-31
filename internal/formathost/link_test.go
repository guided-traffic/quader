package formathost

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/packages"
	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
	sgate "github.com/guided-traffic/quader/internal/signatures/gate"
	"github.com/guided-traffic/quader/internal/vuln"
)

// linkItems is the item store of a link: it holds one live item and records the linked commit.
type linkItems struct {
	ItemOps
	live    map[string]items.Item
	spec    items.CommitSpec
	digests blob.Digests
	commits int
	err     error
	held    bool // the target holds the same content already
	served  []items.ServedEvent
}

func (l *linkItems) Live(_ context.Context, repo items.RepoRef, path string) (items.Item, bool, error) {
	it, ok := l.live[repo.Name.String()+"/"+path]
	return it, ok, nil
}

func (l *linkItems) CommitLinked(_ context.Context, spec items.CommitSpec, d blob.Digests) (items.CommitResult, error) {
	l.spec, l.digests = spec, d
	l.commits++
	return items.CommitResult{Created: !l.held, Item: items.Item{ID: 99}}, l.err
}

func (l *linkItems) Served(_ context.Context, e items.ServedEvent) { l.served = append(l.served, e) }

// mayDeploy gives the request the allowed deploy decision on a path that a format asks for before it links to it.
func mayDeploy(rq *formats.Request, path string) {
	stateOf(rq).allow(coordinateOf(rq, formats.Target{Path: path, Actions: []formats.Action{formats.ActionDeploy}}, nil), authz.Decision{Outcome: authz.Allow})
}

// linkRepos is the repository reader of a link: it knows the repositories by name.
type linkRepos struct {
	repository.Reader
	by map[qname.Repo]repository.Repository
}

func (l linkRepos) ByName(_ context.Context, n qname.Repo) (repository.Repository, error) {
	if r, ok := l.by[n]; ok {
		return r, nil
	}
	return repository.Repository{}, errs.E(errs.NotFound, errs.CodeRepositoryNotFound, "No repository has the requested name.")
}

// The link of R-STOR-008 for a format's request (ADR-161): the host resolves the source repository by name, finds the item (through
// the members of a virtual repository), decides the read on the named repository and commits without a body. A failure of any check
// is the answer for an item that does not exist.
func TestR_STOR_008_LinkResolvesTheSourceByNameAndChecksIt(t *testing.T) {
	other := repository.Repository{ID: "3", Name: qr("other"), Class: repository.Local, Format: "probe"}
	second := repository.Repository{ID: "4", Name: qr("second"), Class: repository.Local, Format: "probe"}
	virt := repository.Assemble(repository.Repository{ID: "5", Name: qr("both"), Class: repository.Virtual, Format: "probe"}, []repository.Repository{other, second}, nil, 60)
	const path = "base/_blobs/sha256:aa"
	src := items.Item{ID: 5, Path: path, Kind: items.KindFile, Size: 42, ContentStatus: "ok", SHA1: make([]byte, 20), MD5: make([]byte, 16), SHA512: make([]byte, 64)}
	src.Digest[0] = 0xaa
	repos := linkRepos{by: map[qname.Repo]repository.Repository{qr("other"): other, qr("second"): second, qr("both"): virt}}
	from := formats.SourceRef{Repo: qr("other"), Path: path}
	var unusable map[qname.Repo]bool
	var begin error
	router := linkRouter{members: virt.Members(), admitted: true}
	var dec *linkDecider
	repos.by[qr("alien")] = repository.Repository{ID: "6", Name: qr("alien"), Class: repository.Local, Format: "other-format"}
	run := func(mod func(*linkItems, *fakeDecider, *formats.SourceRef), c formats.Commit) (*linkItems, *fakeDecider, formats.Committed, error) {
		li := &linkItems{live: map[string]items.Item{"it/other/" + path: src}}
		d := &fakeDecider{}
		d.decision = authz.Decision{Outcome: authz.Allow}
		f := from
		unusable, begin, router = nil, nil, linkRouter{members: virt.Members(), admitted: true}
		if mod != nil {
			mod(li, d, &f)
		}
		dec = &linkDecider{fakeDecider: d, unusable: unusable, begin: begin}
		h, err := New(Options{Runner: nopRunner{}, Decider: dec, Items: li, Packages: mustPackages(t), Repos: repos, Deps: Deps{
			Formats: func(string) (formats.Format, bool) { return classFormat{portFormat{id: "probe"}}, true }, Refusal: router,
		}})
		if err != nil {
			t.Fatal(err)
		}
		rq := testRequest(formats.Upload)
		defer h.Begin(rq)()
		mayDeploy(rq, c.Path.Path)
		out, err := h.Ingest().Link(context.Background(), rq, f, c)
		return li, d, out, err
	}
	commit := formats.Commit{Path: formats.Path{Path: "app/_blobs/sha256:aa"}, MediaType: "application/octet-stream", CreateOnly: true}

	t.Run("a readable live source is linked with the digests and the size of its blob", func(t *testing.T) {
		li, d, out, err := run(nil, commit)
		if err != nil || li.commits != 1 || !out.Created || out.Item.ID != 99 {
			t.Fatalf("%+v %v", out, err)
		}
		if li.digests.SHA256[0] != 0xaa || li.digests.Size != 42 || len(li.spec.Path.Path) == 0 || !li.spec.CreateOnly || li.spec.Repo.Name != qr("key") {
			t.Errorf("spec %+v digests %+v", li.spec, li.digests)
		}
		if len(d.read.Actions) != 1 || d.read.Actions[0] != authz.Read || d.read.Repository != qr("other") || d.read.Path != path || d.read.Class != repository.Local {
			t.Errorf("the read was decided as %+v", d.read)
		}
	})
	t.Run("a virtual source is read through its members in order", func(t *testing.T) {
		li, d, _, err := run(func(l *linkItems, _ *fakeDecider, f *formats.SourceRef) {
			f.Repo = qr("both")
			delete(l.live, "it/other/"+path)
			l.live["it/second/"+path] = src
		}, commit)
		if err != nil || li.commits != 1 {
			t.Fatalf("%v", err)
		}
		if d.read.Repository != qr("both") || d.read.Class != repository.Virtual {
			t.Errorf("the read was decided on %+v: the caller reads the virtual repository", d.read)
		}
	})
	t.Run("a virtual source is linked from a member the caller may read, skipping one it may not", func(t *testing.T) {
		li, _, _, err := run(func(l *linkItems, _ *fakeDecider, f *formats.SourceRef) {
			f.Repo = qr("both")
			l.live["it/other/"+path] = src
			l.live["it/second/"+path] = src
			unusable = map[qname.Repo]bool{qr("other"): true}
		}, commit)
		if err != nil || li.commits != 1 || len(dec.asked) != 2 {
			t.Fatalf("err %v commits %d asked %v", err, li.commits, dec.asked)
		}
	})
	gone := map[string]func(*linkItems, *fakeDecider, *formats.SourceRef){
		"no such item":       func(l *linkItems, _ *fakeDecider, _ *formats.SourceRef) { l.live = nil },
		"no such repository": func(_ *linkItems, _ *fakeDecider, f *formats.SourceRef) { f.Repo = qr("ghost") },
		"a member holds none": func(l *linkItems, _ *fakeDecider, f *formats.SourceRef) {
			f.Repo = qr("both")
			l.live = nil
		},
		"a folder": func(l *linkItems, _ *fakeDecider, _ *formats.SourceRef) {
			it := src
			it.Kind = items.KindFolder
			l.live["it/other/"+path] = it
		},
		"a blob that is damaged": func(l *linkItems, _ *fakeDecider, _ *formats.SourceRef) {
			it := src
			it.ContentStatus = "corrupt"
			l.live["it/other/"+path] = it
		},
		"a version a finding blocks": func(l *linkItems, _ *fakeDecider, _ *formats.SourceRef) {
			it := src
			it.Block = vuln.BlockRow{FindingID: "f1"}
			l.live["it/other/"+path] = it
		},
		"a member the caller may not read holds the blob (M1: the 201 would confirm it)": func(l *linkItems, _ *fakeDecider, f *formats.SourceRef) {
			f.Repo = qr("both")
			delete(l.live, "it/other/"+path)
			l.live["it/second/"+path] = src
			unusable = map[qname.Repo]bool{qr("second"): true}
		},
		"a member the routing dropped holds the blob": func(l *linkItems, _ *fakeDecider, f *formats.SourceRef) {
			f.Repo = qr("both")
			delete(l.live, "it/other/"+path)
			l.live["it/second/"+path] = src
			router.members = []repository.Repository{other}
		},
		"a virtual source whose own patterns do not admit the name": func(l *linkItems, _ *fakeDecider, f *formats.SourceRef) {
			f.Repo = qr("both")
			router.admitted = false
		},
		"a remote member that a global claim refuses": func(l *linkItems, _ *fakeDecider, f *formats.SourceRef) {
			f.Repo = qr("both")
			delete(l.live, "it/other/"+path)
			l.live["it/second/"+path] = src
			router.members = []repository.Repository{{ID: "4", Name: qr("second"), Class: repository.Remote, Format: "probe"}}
			router.refused = map[qname.Repo]bool{qr("second"): true}
		},
		"a replica that has not learned the source repository (stale)": func(*linkItems, *fakeDecider, *formats.SourceRef) {
			begin = errs.E(errs.Unavailable, errs.CodeAuthzStale, "stale")
		},
		"an index whose epoch is unknown": func(*linkItems, *fakeDecider, *formats.SourceRef) {
			begin = errs.E(errs.PreconditionFailed, errs.CodeAuthzEpochUnknown, "unknown")
		},
		"a source of another format than the target's": func(l *linkItems, _ *fakeDecider, f *formats.SourceRef) {
			f.Repo = qr("alien")
			l.live["it/alien/"+path] = src
		},
		"a source the caller may not read": func(_ *linkItems, d *fakeDecider, _ *formats.SourceRef) {
			d.decision = authz.Decision{Outcome: authz.DenyHidden}
		},
	}
	for name, mod := range gone {
		t.Run(name+" is not found and commits nothing", func(t *testing.T) {
			li, _, _, err := run(mod, commit)
			if errs.KindOf(err) != errs.NotFound || li.commits != 0 {
				t.Fatalf("err %v, commits %d", err, li.commits)
			}
		})
	}
	t.Run("companions are refused", func(t *testing.T) {
		c := commit
		c.Companions = []formats.Companion{{}}
		if li, _, _, err := run(nil, c); errs.KindOf(err) != errs.Internal || li.commits != 0 {
			t.Fatalf("err %v", err)
		}
	})
}

// R-OCI-012, R-OPS-015, R-STOR-015: a mount that stores a blob of another repository is recorded at the source's item, a virtual
// source's at the member's, by the caller, with the delivery `mount` and counted in no statistics. A mount that stores nothing, one of the
// target's own repository, one that is refused and a link the format makes of its own record none. Unit, in memory, under a millisecond.
func TestR_OCI_012_AMountIsRecordedAtItsSource(t *testing.T) {
	const path = "base/_blobs/sha256:aa"
	repo := func(id, key string) repository.Repository {
		return repository.Repository{ID: id, Name: qr(key), Class: repository.Local, Format: "probe"}
	}
	target, other, second := repo("42", "key"), repo("3", "other"), repo("4", "second")
	virt := repository.Assemble(repository.Repository{ID: "5", Name: qr("both"), Class: repository.Virtual, Format: "probe"}, []repository.Repository{other, second}, nil, 60)
	item := func(id, repoID int64, key string) items.Item {
		return items.Item{ID: id, RepoID: repoID, Repository: qr(key), Path: path, Kind: items.KindFile, Size: 42, ContentStatus: "ok"}
	}
	for name, c := range map[string]struct {
		from  formats.SourceRef
		held  bool
		err   error
		wants int64 // the item the event is of, 0 for none
	}{
		"a mount from another repository":                 {from: formats.SourceRef{Repo: qr("other"), Path: path, Mount: true}, wants: 5},
		"a mount through a virtual repository":            {from: formats.SourceRef{Repo: qr("both"), Path: path, Mount: true}, wants: 6},
		"a mount of content the target holds":             {from: formats.SourceRef{Repo: qr("other"), Path: path, Mount: true}, held: true},
		"a mount inside one repository":                   {from: formats.SourceRef{Repo: qr("key"), Path: path, Mount: true}},
		"a mount of a source that is not there":           {from: formats.SourceRef{Repo: qr("ghost"), Path: path, Mount: true}},
		"a mount whose commit fails":                      {from: formats.SourceRef{Repo: qr("other"), Path: path, Mount: true}, err: errs.E(errs.Unavailable, errs.CodeInternal, "no")},
		"a link of the format's own from another storage": {from: formats.SourceRef{Repo: qr("other"), Path: path}},
	} {
		t.Run(name, func(t *testing.T) {
			li := &linkItems{held: c.held, err: c.err, live: map[string]items.Item{
				"it/other/" + path: item(5, 3, "other"), "it/key/" + path: item(7, 42, "key"),
			}}
			if c.from.Repo == qr("both") {
				li.live = map[string]items.Item{"it/second/" + path: item(6, 4, "second")}
			}
			h, err := New(Options{
				Runner: nopRunner{}, Decider: &linkDecider{fakeDecider: &fakeDecider{decision: authz.Decision{Outcome: authz.Allow}}},
				Items: li, Packages: mustPackages(t), Repos: linkRepos{by: map[qname.Repo]repository.Repository{qr("key"): target, qr("other"): other, qr("both"): virt}},
				Deps: Deps{
					Formats: func(string) (formats.Format, bool) { return classFormat{portFormat{id: "probe"}}, true },
					Refusal: linkRouter{members: virt.Members(), admitted: true},
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			rq := testRequest(formats.Upload)
			defer h.Begin(rq)()
			mayDeploy(rq, "app/_blobs/sha256:aa")
			_, _ = h.Ingest().Link(context.Background(), rq, c.from, formats.Commit{Path: formats.Path{Path: "app/_blobs/sha256:aa"}, CreateOnly: true})
			if c.wants == 0 {
				if len(li.served) != 0 {
					t.Fatalf("recorded %+v, want nothing", li.served)
				}
				return
			}
			if len(li.served) != 1 {
				t.Fatalf("%d downloads recorded (%d commits), want one", len(li.served), li.commits)
			}
			if e := li.served[0]; e.Item.ID != c.wants || e.CountStats || e.Delivery != items.DeliveryMount || !e.LinkExpiresAt.IsZero() || e.Endpoint != rq.Subject.Endpoint {
				t.Errorf("recorded %+v", e)
			}
		})
	}
}

// scopeDecider decides as the decision point does about a token's scope (R-AUTH-024): a subject without a scope reads every
// repository (the owner may), a subject whose scope names repositories reads only those. It records every subject it was asked about.
type scopeDecider struct {
	*fakeDecider
	subjects []authz.Subject
}

func (d *scopeDecider) Begin(_ context.Context, s authz.Subject, _ ...qname.Repo) (*authz.Index, error) {
	d.subjects = append(d.subjects, s)
	return nil, nil
}

func (d *scopeDecider) DecideOn(_ context.Context, _ *authz.Index, s authz.Subject, c authz.Coordinate) authz.Decision {
	d.subjects = append(d.subjects, s)
	if s.Scope == nil {
		return authz.Decision{Outcome: authz.Allow}
	}
	for _, g := range s.Scope.Repositories {
		if slices.Contains(g.Repositories, c.Repository.String()) {
			return authz.Decision{Outcome: authz.Allow}
		}
	}
	return authz.Decision{Outcome: authz.DenyHidden}
}

func (d *scopeDecider) PathsAllowedOn(_ context.Context, _ *authz.Index, _ authz.Subject, _ authz.Coordinate, _ authz.Action, paths []string, _ authz.Classifier) ([]bool, error) {
	return make([]bool, len(paths)), nil
}

// R-STOR-008, R-OCI-012: the read of a link's source is the caller's own, with the token's scope as its ceiling. The owner of a token
// may read the source, the token's scope names only the target: the mount is the answer of a missing source and links nothing; the same
// token with the source in its scope links. Every decision of the link is asked with the caller's subject, scope included. Unit, in
// memory, under a millisecond.
func TestR_STOR_008_ALinkReadsItsSourceWithinTheTokensScope(t *testing.T) {
	src := repository.Repository{ID: "3", Name: qr("other"), Class: repository.Local, Format: "probe"}
	const path = "base/_blobs/sha256:aa"
	it := items.Item{ID: 5, Path: path, Kind: items.KindFile, Size: 42, ContentStatus: "ok", SHA1: make([]byte, 20), MD5: make([]byte, 16), SHA512: make([]byte, 64)}
	repos := linkRepos{by: map[qname.Repo]repository.Repository{qr("other"): src}}
	link := func(sc *scope.Scope) (*linkItems, *scopeDecider, error) {
		li := &linkItems{live: map[string]items.Item{"it/other/" + path: it}}
		d := &scopeDecider{fakeDecider: &fakeDecider{}}
		h, err := New(Options{Runner: nopRunner{}, Decider: d, Items: li, Packages: mustPackages(t), Repos: repos, Deps: Deps{
			Formats: func(string) (formats.Format, bool) { return classFormat{portFormat{id: "probe"}}, true },
		}})
		if err != nil {
			t.Fatal(err)
		}
		rq := testRequest(formats.Upload)
		rq.Subject.Scope = sc
		defer h.Begin(rq)()
		mayDeploy(rq, "app/_blobs/sha256:aa")
		_, err = h.Ingest().Link(context.Background(), rq, formats.SourceRef{Repo: qr("other"), Path: path},
			formats.Commit{Path: formats.Path{Path: "app/_blobs/sha256:aa"}, MediaType: "application/octet-stream", CreateOnly: true})
		for _, s := range d.subjects {
			if s.Scope != sc {
				t.Errorf("a decision of the link was asked for a subject with the scope %v, the caller's is %v", s.Scope, sc)
			}
		}
		return li, d, err
	}
	narrow := &scope.Scope{Repositories: []scope.Grant{{Repositories: []string{"it/key"}, Actions: []string{"read", "deploy"}}}}
	li, d, err := link(narrow)
	if errs.KindOf(err) != errs.NotFound || li.commits != 0 {
		t.Fatalf("a token whose scope excludes the source: err %v, %d commits; want not found and nothing linked", err, li.commits)
	}
	if len(d.subjects) == 0 {
		t.Fatal("the source was never decided")
	}
	wide := &scope.Scope{Repositories: []scope.Grant{{Repositories: []string{"it/key", "it/other"}, Actions: []string{"read", "deploy"}}}}
	if li, _, err := link(wide); err != nil || li.commits != 1 {
		t.Fatalf("a token whose scope names the source: err %v, %d commits; want the link", err, li.commits)
	}
}

// gateStore is the signature gate's store of a link: no signature is attached anywhere and nothing is released, so a gated repository
// refuses every artifact. Nothing else is read by a decision without a wait.
type gateStore struct{ sgate.Store }

func (gateStore) GateRows(context.Context, string, []int64, [][32]byte) ([]sgate.Row, error) {
	return nil, nil
}

func (gateStore) GateSnapshot(context.Context) (*sgate.Snapshot, error) {
	return &sgate.Snapshot{}, nil
}

func (gateStore) GateReleased(context.Context, int64, [][32]byte) (map[[32]byte]bool, error) {
	return nil, nil
}

// hiddenFormat is a format whose serve-time check withholds every item, as OCI withholds a manifest the journal replay withheld.
type hiddenFormat struct{ classFormat }

func (hiddenFormat) ServeCheck(context.Context, formats.Host, formats.RepoRef, formats.ItemRef, formats.ServeMode) error {
	return errs.E(errs.NotFound, errs.CodeNotFound, "withheld")
}

// R-STOR-008, R-CUR-003, R-SIG-064: a link takes only what a download of the source by the same caller would serve at once. A remote
// source's delivery rules, directly and as a virtual repository's member, the source's signature gate and the format's serve-time check
// each make the item "not stored", and nothing is committed; the same item where they pass is linked. A link inside the target itself
// asks nothing of the serve point that serves the link anyway. Unit, microseconds, no data.
func TestR_STOR_008_ALinkTakesOnlyWhatADownloadOfTheSourceServes(t *testing.T) {
	const path = "app/_blobs/sha256:aa"
	src := items.Item{ID: 5, Path: path, Kind: items.KindFile, Size: 42, ContentStatus: "ok"}
	remote := func(allowed string) repository.Repository {
		r, err := repository.Build(3, 1, qr("hub"), repository.Remote, "probe", []byte(`{"remote":{"url":"https://upstream.example.org/"}}`), nil)
		if err != nil {
			t.Fatal(err)
		}
		if r, err = repository.WithRules(r, rc.OnlyAllowed, []rules.Rule{{Kind: rc.KindPackage, Name: allowed, Effect: rc.Allow}}, rules.Canon{}); err != nil {
			t.Fatal(err)
		}
		return r
	}
	gated := func(id int64, key string) repository.Repository {
		r, err := repository.Build(id, 1, qr(key), repository.Local, "probe", []byte(`{"signatures":{"onlyVerified":true}}`), nil)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	run := func(t *testing.T, source repository.Repository, members []repository.Repository, f formats.Format) (*linkItems, error) {
		t.Helper()
		holder := source
		if len(members) > 0 {
			holder = members[0]
		}
		repos := linkRepos{by: map[qname.Repo]repository.Repository{source.Name: source}}
		for _, m := range members {
			repos.by[m.Name] = m
		}
		li := &linkItems{live: map[string]items.Item{holder.Name.String() + "/" + path: src}}
		d := &fakeDecider{decision: authz.Decision{Outcome: authz.Allow}}
		h, err := New(Options{
			Runner: nopRunner{}, Decider: &linkDecider{fakeDecider: d}, Items: li, Packages: mustPackages(t), Repos: repos,
			SignatureGate: sgate.New(sgate.Options{Store: gateStore{}, Enabled: true}),
			Deps:          Deps{Formats: func(string) (formats.Format, bool) { return f, true }, Refusal: linkRouter{members: members, admitted: true}},
		})
		if err != nil {
			t.Fatal(err)
		}
		rq := testRequest(formats.Upload)
		defer h.Begin(rq)()
		mayDeploy(rq, path)
		_, err = h.Ingest().Link(context.Background(), rq, formats.SourceRef{Repo: source.Name, Path: path},
			formats.Commit{Path: formats.Path{Path: path}, CreateOnly: true})
		return li, err
	}
	plain := classFormat{portFormat{id: "probe"}}
	virtualOver := func(m repository.Repository) repository.Repository {
		return repository.Assemble(repository.Repository{ID: "5", Name: qr("both"), Class: repository.Virtual, Format: "probe"}, []repository.Repository{m}, nil, 60)
	}
	for _, tc := range []struct {
		name    string
		source  repository.Repository
		members []repository.Repository
		format  formats.Format
		linked  bool
	}{
		{"a remote whose rules deliver the package", remote("app"), nil, plain, true},
		{"a remote whose rules refuse the package", remote("other"), nil, plain, false},
		{"a virtual repository whose remote member's rules refuse the package", virtualOver(remote("other")), []repository.Repository{remote("other")}, plain, false},
		{"a repository whose signature gate refuses the unsigned artifact", gated(3, "signed-only"), nil, plain, false},
		{"the target itself, whose own serve point decides the link", gated(42, "key"), nil, plain, true},
		{"a format whose serve-time check withholds the item", remote("app"), nil, hiddenFormat{plain}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			li, err := run(t, tc.source, tc.members, tc.format)
			if tc.linked && (err != nil || li.commits != 1) {
				t.Fatalf("not linked: %v, %d commits", err, li.commits)
			}
			if !tc.linked && (errs.KindOf(err) != errs.NotFound || li.commits != 0) {
				t.Fatalf("linked what a download refuses: %v, %d commits", err, li.commits)
			}
		})
	}
}

// linkDecider adds the per-member read check of a virtual source to the fake decision point.
type linkDecider struct {
	*fakeDecider
	unusable map[qname.Repo]bool
	asked    []qname.Repo
	// begin, when set, is the error of the start of the source's decision.
	begin error
	// hidden are the paths the listing decision refuses.
	hidden map[string]bool
}

func (d *linkDecider) PathsAllowedOn(_ context.Context, _ *authz.Index, _ authz.Subject, _ authz.Coordinate, _ authz.Action, paths []string, _ authz.Classifier) ([]bool, error) {
	out := make([]bool, len(paths))
	for i, p := range paths {
		out[i] = !d.hidden[p]
	}
	return out, nil
}

// spellerFormat spells a one-component name of a remote on the Docker Hub address also as library/<name>, as OCI does (Q-OCI-129).
type spellerFormat struct{ classFormat }

func (spellerFormat) SourceSpellings(upstreamURL string, p formats.Path) []formats.Path {
	name, rest, _ := strings.Cut(p.Path, "/")
	if upstreamURL != "https://registry-1.docker.io" || strings.HasPrefix(p.Path, "library/") {
		return nil
	}
	return []formats.Path{{Path: "library/" + name + "/" + rest}}
}

// R-STOR-008, Q-OCI-129: a push through a virtual repository links a layer a Docker Hub remote member keeps under library/<name> for
// the one-component name the client typed, when the caller may read that spelling too.
func TestR_STOR_008_ALinkFindsARemoteMembersOtherSpelling(t *testing.T) {
	hub, err := repository.Build(4, 1, qr("hub"), repository.Remote, "probe", []byte(`{"remote":{"url":"https://registry-1.docker.io"}}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	virt := repository.Assemble(repository.Repository{ID: "5", Name: qr("both"), Class: repository.Virtual, Format: "probe"}, []repository.Repository{hub}, nil, 60)
	repos := linkRepos{by: map[qname.Repo]repository.Repository{qr("hub"): hub, qr("both"): virt}}
	const typed, cached = "nginx/_blobs/sha256:aa", "library/nginx/_blobs/sha256:aa"
	src := items.Item{ID: 5, Path: cached, Kind: items.KindFile, Size: 42, ContentStatus: "ok"}
	run := func(hidden map[string]bool) (*linkItems, error) {
		li := &linkItems{live: map[string]items.Item{"it/hub/" + cached: src}}
		d := &fakeDecider{decision: authz.Decision{Outcome: authz.Allow}}
		h, err := New(Options{Runner: nopRunner{}, Decider: &linkDecider{fakeDecider: d, hidden: hidden}, Items: li, Packages: mustPackages(t), Repos: repos, Deps: Deps{
			Formats: func(string) (formats.Format, bool) { return spellerFormat{classFormat{portFormat{id: "probe"}}}, true },
			Refusal: linkRouter{members: virt.Members(), admitted: true},
		}})
		if err != nil {
			t.Fatal(err)
		}
		rq := testRequest(formats.Upload)
		defer h.Begin(rq)()
		mayDeploy(rq, "nginx/_blobs/sha256:aa")
		_, err = h.Ingest().Link(context.Background(), rq, formats.SourceRef{Repo: qr("both"), Path: typed},
			formats.Commit{Path: formats.Path{Path: "nginx/_blobs/sha256:aa"}, CreateOnly: true})
		return li, err
	}
	if li, err := run(nil); err != nil || li.commits != 1 || li.digests.Size != 42 {
		t.Fatalf("the member's library/ spelling was not linked: %v, %d commits", err, li.commits)
	}
	if li, err := run(map[string]bool{cached: true}); errs.KindOf(err) != errs.NotFound || li.commits != 0 {
		t.Fatalf("a spelling the caller may not read was linked: %v, %d commits", err, li.commits)
	}
}

func (d *linkDecider) Begin(ctx context.Context, sub authz.Subject, names ...qname.Repo) (*authz.Index, error) {
	if d.begin != nil {
		return nil, d.begin
	}
	return d.fakeDecider.Begin(ctx, sub, names...)
}

func (d *linkDecider) MemberUsableOn(_ context.Context, _ *authz.Index, _ authz.Subject, m qname.Repo, _ authz.Coordinate) (bool, bool) {
	d.asked = append(d.asked, m)
	return !d.unusable[m], false
}

// linkRouter is the routing of the virtual source: it admits the members it is given, in order.
type linkRouter struct {
	members  []repository.Repository
	admitted bool
	refused  map[qname.Repo]bool
}

func (r linkRouter) Route(context.Context, repository.Repository, repository.RouteRequest) (repository.Route, error) {
	return repository.Route{Admitted: r.admitted, Members: r.members}, nil
}

func (r linkRouter) RemoteRefused(_ context.Context, m repository.Repository, _ string, _ *repository.Repository) (bool, error) {
	return r.refused[m.Name], nil
}

func (r linkRouter) RemoteRefusals(_ context.Context, m repository.Repository, _ *repository.Repository) (func(name string) bool, error) {
	return func(string) bool { return r.refused[m.Name] }, nil
}

func mustPackages(t *testing.T) *packages.Store {
	t.Helper()
	pk, err := packages.NewStore(nopRunner{})
	if err != nil {
		t.Fatal(err)
	}
	return pk
}
