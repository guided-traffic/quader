package formattest

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/servefacts"
)

// CheckDelivery is check 23 (remote-curation.md R-CUR-003, R-CUR-004, R-CUR-022), for a format with the class remote: against a remote
// repository whose rules refuse one version of the fixture's package, no document of the format lists that version and the version's file
// answers 403 with Cache-Control: no-store in the format's shape; against one whose rules refuse the package whole, every document of the
// package and its file answer that refusal, and a listing of the whole repository answers without the package; in mode onlyAllowed with an
// allow of Kept alone, the documents list Kept and not Refused, Kept's file is served and Refused's refused, and with no rule every document
// answers the refusal (R-CUR-001); against one whose package's allow carries a range of versions that holds Kept and not Refused
// (R-CUR-026), no document lists Refused and its file answers the refusal with the reason outsideRange. No request the rules refuse asks the
// fake upstream anything (MemRemote.Asked): the in-memory remote refuses a document or a file of the package before the upstream as
// formathost's step 5a does, so what the check finds is a format that asks past it (an exchange, a query, a path of no package) before the
// rules decide. A request that sends the package's name upstream in a query (Queries) sends none under a rule that refuses the package
// whole, and none in mode onlyAllowed with no rule for it (R-CUR-002). Checks 21 and 22 of R-ARCH-010 were taken (the package shapes, the
// upstream catalogue), so the delivery rules are the next free number (R-ARCH-010).
//
// A format without package names runs the path variant instead (formats/generic.md R-GENERIC-024, repositories-and-proxy.md Q-REPO-545):
// its rules are path sections, and the check serves files of its own (deliveryPaths).
const CheckDelivery Check = 23

// DeliveryFixture is the fixture of check 23: a remote repository's upstream as an in-memory fake, a package with at least two
// versions in it, and the requests that read the package's documents and the refused version's file. The path variant of a format
// without package names reads Upstream and Seed alone; the other members are the other checks' that read this fixture (24, 28).
type DeliveryFixture struct {
	// Remote returns the fake upstream: the package's documents and the files of both versions, by canonical path. A new one is made
	// for every request the check sends.
	Remote func() *MemRemote
	// Upstream is the remote repository's remote.url, for a format whose handlers read it (a Terraform remote answers only for its
	// upstream's host); empty builds a remote without a remote section.
	Upstream string
	// Package is the normalized name of the package; Refused the version the check's rule refuses, Kept one it keeps. The check reads
	// a document's body for Refused as text, so it is chosen not to occur in the documents otherwise (no other version or digest
	// contains it). Both are versions the format ranks (its view adapter's sort key of the class Version): the range of a package's
	// allow is built between them (R-CUR-026), and a tag such as latest lies outside every range.
	Package, Refused, Kept string
	// Documents are the escaped request paths of every document of the format that lists the package's versions (a package document, a
	// version list, a tag list, a registration): each answers 200 without Refused under the version rule, and the refusal under the
	// package rule.
	Documents []string
	// Listings are the escaped request paths of documents that list the versions of every package of the repository at once (a chart
	// repository's index.yaml, formats/helm.md R-HELM-013): each answers 200 without Refused under the version rule, and 200 without the
	// package under the package rule and in mode onlyAllowed with no rule for it, as the rules leave the other packages listed. The
	// check reads the body for Package as text, so the package's name is chosen not to occur in such a document otherwise.
	Listings []string
	// Passthrough are the escaped request paths of documents the remote passes unchanged because the upstream signs them (a Debian
	// remote's InRelease and Packages, Q-CUR-9): each answers 200 with exactly the fake upstream's bytes under both rules, and the
	// filtered view of such a format is a virtual repository over the remote. A fixture names Documents, Listings, Passthrough or more
	// of them, or NoLists.
	Passthrough []string
	// NoLists is the reason the format has no document that lists a package's versions (an Ollama registry answers no tags list:
	// a version is a tag, and its document is the version's file, Artifact and KeptArtifact). The checks then hold the files alone, and
	// check 24's held case, which needs a list, does not apply.
	NoLists string
	// Queries are the escaped request paths of the requests that send the package's exact name to the upstream in a query
	// (RemoteAdapter.UpstreamQuery): a search for it, a branch's document, a list's further page. Each asks the fake upstream a query
	// without rules, and none under a rule that refuses the package whole or in mode onlyAllowed with no rule for it, whatever it answers
	// (R-CUR-002). A format whose adapter builds queries names them, or in NoQueries the reason no query of it names a package.
	Queries   []string
	NoQueries string
	// Named are the canonical paths of the stored documents that belong to no package and whose upstream request carries a package's name
	// all the same, in the document's variant (Ansible's role lookup): a fetch of one counts as a query of Queries.
	Named []string
	// NoRange is the reason the format ranks no version (a model's tag, Q-OLL-17): a range of a package's allow holds none, and the
	// range case of check 23 does not apply.
	NoRange string
	// Artifact is the escaped request path of a file of the refused version; KeptArtifact the escaped request path of a file of the kept
	// one, which mode onlyAllowed with an allow of Kept delivers.
	Artifact, KeptArtifact string
	// PassArtifact is the escaped request path of the file check 32 passes through when Artifact is not one: a tag's manifest, which a
	// remote keeps as metadata (Q-OCI-352). Empty, check 32 passes Artifact through.
	PassArtifact string
	// PassSeed stores what check 32's remote holds before the file is asked for, in place of Seed, whose files and contents a remote that
	// passes through would not hold: documents and the rows their fills wrote. nil runs Seed.
	PassSeed func(h *Host) error
	// Seed stores what the format reads besides the fake upstream (a remote's parsed rows), in a Host built for the request; nil
	// stores nothing.
	Seed func(h *Host) error
	// Held is the case of check 24 where the upstream stopped listing Refused while the remote holds it (repositories-and-proxy.md
	// Q-REPO-494): every version list of the format still lists it. A format whose lists cannot keep a held version names the reason
	// in NoHeld instead.
	Held   *HeldFixture
	NoHeld string
	// Bind prepares check 43's Host in place of Seed, for a format whose seed also binds what its handlers need (a data port's Host, a
	// job's builder): it writes no row of a document and stores no file. nil prepares nothing.
	Bind func(h *Host) error
	// NeverStored lists, by escaped request path, what check 43 finds answered in other words than the object store's while nothing of a
	// document could be stored, each with the documented gap by its H-<n>: an entry whose path is answered as the check wants fails.
	NeverStored map[string]string
}

// HeldFixture is the held case of check 24.
type HeldFixture struct {
	// Dropped returns the fake upstream after it dropped Refused from its version lists; its files stay as they were.
	Dropped func() *MemRemote
	// Hold stores what the remote holds of Refused once its file was cached (the format's rows of a cached version), in a Host
	// built for the request, after the fixture's Seed.
	Hold func(h *Host) error
	// Lists are the escaped request paths of the documents that list the package's versions; each lists Refused under Hold, and
	// none does without it (which shows that Dropped dropped it).
	Lists []string
	// Gone is the escaped request path of a document of Refused alone that Dropped answers with 404, for a format whose version list is
	// a query and no stored document (Conan's recipe search): the remote learns from that 404 that the version is gone
	// (formats.VersionLister.DeletedVersions, R-REPO-079), which the version case of check 24 holds it to in place of a whole list.
	Gone string
}

// namesDocuments reports whether the fixture names the format's documents, or why it has none.
func (fx *DeliveryFixture) namesDocuments() bool {
	return len(fx.Documents)+len(fx.Listings)+len(fx.Passthrough) > 0 || strings.TrimSpace(fx.NoLists) != ""
}

// DeliveryRules are the delivery mode and rules of the kit's remote repository (HostOptions.Delivery); the rules are in their
// canonical forms.
type DeliveryRules struct {
	Mode  rc.Mode
	Rules []rules.Rule
}

// withDelivery compiles the options' rules into the Host's repository, with the format's name rule and version canon, and makes the
// in-memory remote answer step 5a of the remote engine (R-REPO-025): a document or a file that the rules do not deliver is refused
// before the fake upstream is read, as formathost refuses it before the engine asks the upstream.
func (h *Host) withDelivery(o HostOptions) {
	if o.Delivery == nil || o.Class != formats.Remote {
		return
	}
	d := h.f.Descriptor()
	canon := rules.Canon{Paths: !d.PackageNames}
	if d.Names != nil {
		canon.Name = d.Names.Normalize
	}
	if d.VersionCanon != nil {
		canon.Version = d.VersionCanon.Canonical
	}
	if v := h.f.View(); v != nil {
		canon.Order = v
	}
	repo, err := repository.WithRules(*h.repo, o.Delivery.Mode, o.Delivery.Rules, canon)
	if err != nil {
		panic("formattest: the delivery rules do not compile: " + err.Error())
	}
	h.repo = &repo
	if o.Remote != nil {
		h.opts.Remote = rulesRemote{RemoteFetcher: o.Remote, f: h.f}
	}
}

// rulesRemote is step 5a over a remote fetcher of the kit.
type rulesRemote struct {
	formats.RemoteFetcher
	f formats.Format
}

func (r rulesRemote) refusal(rq *formats.Request, p formats.Path, kind rules.RefusalKind) error {
	return r.decide(rq, p, formats.ServeFacts{}, false, kind)
}

// key is the facts key of a path, as the item lookup reads it.
func (r rulesRemote) key(rq *formats.Request, p formats.Path) formats.ServeKey {
	if k := formats.CapabilitiesOf(r.f).ServeFacts; k != nil {
		return k.ServeFactsKey(rq.RepoRef(), p)
	}
	return formats.ServeKey{}
}

// decide is formathost's decision of a file by its subject (R-CUR-003, R-DEB-036), and for a format without package names by the path
// (Q-REPO-545).
func (r rulesRemote) decide(rq *formats.Request, p formats.Path, facts formats.ServeFacts, final bool, kind rules.RefusalKind) error {
	info := r.f.Classify(p)
	set := formats.Delivery(rq)
	if set.ByPath() {
		if d := set.Path(p.Path); !d.Delivered {
			return formats.RefusalOf(rq, set, "", "", d.Reason, kind)
		}
		return nil
	}
	f := servefacts.FileSubject(r.key(rq, p), info.Package, info.Version, info.Unnamed, info.VersionInRow, facts)
	version, d, unknown := set.DecideFile(f, final)
	switch {
	case unknown:
		return rules.FileUnknown(rq.Repo.Name, f, p.Path)
	case d.Delivered:
		return nil
	}
	return formats.RefusalOf(rq, set, f.Package, version, d.Reason, kind)
}

// fileRefusal is step 5a once more for a file whose name does not carry the version its rules compare, with the facts the format's
// gate reads, as formathost decides it before it asks the upstream (R-DEB-036).
func (r rulesRemote) fileRefusal(ctx context.Context, rq *formats.Request, p formats.Path) error {
	g := formats.CapabilitiesOf(r.f).Remote.Gate
	if !r.key(rq, p).Kind.VersionInFacts() || g == nil {
		return nil
	}
	_, facts, err := g.BeforeArtifactWith(ctx, rq.Host, rq, p, formats.ServeFacts{})
	if err != nil {
		return err
	}
	if err := r.decide(rq, p, facts, true, rules.KindArtifact); !rules.IsPackageUnknown(err) {
		return err
	}
	return nil // formathost stores the file first and decides it at the serve point by its own control data, which the kit does not keep
}

// GateWith asks the format's gate for the facts of a file whose name does not carry what its rules compare, as formathost does.
func (r rulesRemote) GateWith(ctx context.Context, rq *formats.Request, p formats.Path, have formats.ServeFacts) (formats.ServeFacts, error) {
	if g := formats.CapabilitiesOf(r.f).Remote.Gate; g != nil && r.key(rq, p).Kind.VersionInFacts() {
		_, facts, err := g.BeforeArtifactWith(ctx, rq.Host, rq, p, have)
		return facts, err
	}
	return r.RemoteFetcher.GateWith(ctx, rq, p, have)
}

func (r rulesRemote) Metadata(ctx context.Context, rq *formats.Request, p formats.Path, variant string) (*formats.RemoteDocument, error) {
	if err := r.refusal(rq, p, rules.KindDocument); err != nil {
		return nil, err
	}
	return r.RemoteFetcher.Metadata(ctx, rq, p, variant)
}

func (r rulesRemote) MetadataSince(ctx context.Context, rq *formats.Request, p formats.Path, variant string, since time.Time) (*formats.RemoteDocument, error) {
	if err := r.refusal(rq, p, rules.KindDocument); err != nil {
		return nil, err
	}
	return r.RemoteFetcher.MetadataSince(ctx, rq, p, variant, since)
}

func (r rulesRemote) EnsureCurrent(ctx context.Context, rq *formats.Request, p formats.Path, variant string) (*formats.RemoteDocument, formats.Currency, error) {
	if err := r.refusal(rq, p, rules.KindDocument); err != nil {
		return nil, formats.Unknown, err
	}
	return r.RemoteFetcher.EnsureCurrent(ctx, rq, p, variant)
}

// Query withholds a query about a package the rules do not deliver, as formathost's Query does before the engine (R-CUR-002).
func (r rulesRemote) Query(ctx context.Context, rq *formats.Request, q formats.Query) (*formats.QueryResult, error) {
	pkg := r.f.Classify(q.Path).Package
	if pkg == "" {
		pkg = q.Package
	}
	if set := formats.Delivery(rq); set != nil && pkg != "" && !set.Package(pkg).Delivered {
		return nil, formats.ErrOffline
	}
	return r.RemoteFetcher.Query(ctx, rq, q)
}

func (r rulesRemote) Artifact(ctx context.Context, rq *formats.Request, p formats.Path, d formats.Digests, w http.ResponseWriter) error {
	if err := r.refusal(rq, p, rules.KindArtifact); err != nil {
		return err
	}
	if err := r.fileRefusal(ctx, rq, p); err != nil {
		return err
	}
	return r.RemoteFetcher.Artifact(ctx, rq, p, d, w)
}

// FetchOwn is held to the rules as Artifact is.
func (r rulesRemote) FetchOwn(ctx context.Context, rq *formats.Request, p formats.Path, d formats.Digests, keep int64) ([]byte, error) {
	if err := r.refusal(rq, p, rules.KindArtifact); err != nil {
		return nil, err
	}
	if err := r.fileRefusal(ctx, rq, p); err != nil {
		return nil, err
	}
	return r.RemoteFetcher.FetchOwn(ctx, rq, p, d, keep)
}

// delivery is check 23.
func (r *run) delivery() {
	fx := r.fx.Delivery
	if fx == nil {
		r.failf("the format has the class remote and no Delivery fixture: check 23 cannot hold its documents to the delivery rules")
		return
	}
	if !r.d.PackageNames {
		r.deliveryPaths(fx)
		return
	}
	if fx.Remote == nil || fx.Package == "" || fx.Refused == "" || fx.Kept == "" || !fx.namesDocuments() || fx.Artifact == "" ||
		fx.KeptArtifact == "" {
		r.failf("the Delivery fixture needs Remote, Package, Refused, Kept, Documents, Listings or Passthrough (or the reason NoLists), Artifact and KeptArtifact")
		return
	}
	if fx.NoLists != "" && len(fx.Documents)+len(fx.Listings)+len(fx.Passthrough) > 0 {
		r.failf("the Delivery fixture names documents that list versions and the reason NoLists the format has none")
		return
	}
	version := &DeliveryRules{Mode: rc.AllExceptBlocked, Rules: []rules.Rule{{Kind: rc.KindVersion, Name: fx.Package, Version: r.canonical(fx.Refused), Effect: rc.Block}}}
	whole := &DeliveryRules{Mode: rc.AllExceptBlocked, Rules: []rules.Rule{{Kind: rc.KindPackage, Name: fx.Package, Effect: rc.Block}}}
	// In mode onlyAllowed a version's allow delivers the package with that version alone, and a package no rule names is refused whole
	// (R-CUR-001, R-CUR-003).
	onlyKept := &DeliveryRules{Mode: rc.OnlyAllowed, Rules: []rules.Rule{{Kind: rc.KindVersion, Name: fx.Package, Version: r.canonical(fx.Kept), Effect: rc.Allow}}}
	onlyNone := &DeliveryRules{Mode: rc.OnlyAllowed}
	for _, p := range fx.Documents {
		r.listsKeptOnly(fx, version, p, "a rule that refuses "+fx.Refused+" alone")
		r.listsKeptOnly(fx, onlyKept, p, "mode onlyAllowed with an allow of "+fx.Kept+" alone")
		r.refusedUnasked(fx, whole, p, "document "+p+" of a package the rules refuse whole")
		r.refusedUnasked(fx, onlyNone, p, "document "+p+" of a package no rule allows in mode onlyAllowed")
	}
	for _, p := range fx.Listings {
		r.listsKeptOnly(fx, version, p, "a rule that refuses "+fx.Refused+" alone")
		r.listsKeptOnly(fx, onlyKept, p, "mode onlyAllowed with an allow of "+fx.Kept+" alone")
		r.listsWithout(fx, whole, p, "a rule that refuses "+fx.Package+" whole")
		r.listsWithout(fx, onlyNone, p, "mode onlyAllowed with no rule for "+fx.Package)
	}
	for _, p := range fx.Passthrough {
		var o HostOptions
		if r.fx.Host != nil {
			o = r.fx.Host()
		}
		o.Class, o.RemoteURL = formats.Remote, fx.Upstream
		rq, err := NewHost(r.f, o).NewRequest(context.Background(), http.MethodGet, p, nil)
		if err != nil {
			r.failf("the Delivery fixture's path %s matches no route: %v", p, err)
			continue
		}
		want, stored := fx.Remote().Docs[rq.Path.Path]
		for _, d := range []*DeliveryRules{version, whole, onlyKept, onlyNone} {
			resp, _, ok := r.deliveryRequest(fx, d, p)
			switch {
			case !ok:
			case !stored:
				r.failf("passthrough document %s is not in the fixture's upstream (Docs[%q])", p, rq.Path.Path)
			case resp.Code != http.StatusOK || resp.Body.String() != string(want):
				r.failf("passthrough document %s answered %d and not the upstream's bytes under the rules: a signed document passes unchanged", p, resp.Code)
			}
		}
	}
	r.refusedUnasked(fx, version, fx.Artifact, "the file "+fx.Artifact+" of the refused version")
	r.refusedUnasked(fx, whole, fx.Artifact, "the file "+fx.Artifact+" of a package the rules refuse whole")
	r.refusedUnasked(fx, onlyKept, fx.Artifact, "the file "+fx.Artifact+" of a version no rule allows in mode onlyAllowed")
	r.servedOnce(fx, onlyKept, fx.KeptArtifact, "as the version mode onlyAllowed's allow delivers")
	r.deliveryQueries(fx, whole, onlyNone)
	r.deliveryRange(fx)
}

// deliveryQueries is the query case of check 23 (R-CUR-002): a request of Queries asks the fake upstream a query without rules, and none
// under each of the rules, which deliver nothing of the package. What else it asks (the upstream's discovery document) names no package.
func (r *run) deliveryQueries(fx *DeliveryFixture, refusing ...*DeliveryRules) {
	switch reason := strings.TrimSpace(fx.NoQueries); {
	case len(fx.Queries) > 0 && reason != "":
		r.failf("the Delivery fixture names Queries and the reason NoQueries there are none")
	case len(fx.Queries) == 0 && reason == "" && buildsQueries(r.f.Remote()):
		r.failf("the format's remote adapter builds queries and the Delivery fixture names neither Queries nor the reason NoQueries")
	}
	queries := func(d *DeliveryRules, p string) []string {
		_, asked, _ := r.deliveryRequest(fx, d, p)
		return slices.DeleteFunc(asked, func(a string) bool {
			doc, stored := strings.CutPrefix(a, "metadata ")
			return !strings.HasPrefix(a, "query ") && (!stored || !slices.Contains(fx.Named, doc))
		})
	}
	for _, p := range fx.Queries {
		if len(queries(nil, p)) == 0 {
			r.failf("%s asks the upstream no query without rules: the fixture's Queries name the requests that do", p)
		}
		for _, d := range refusing {
			if asked := queries(d, p); len(asked) > 0 {
				r.failf("%s told the upstream the name of a package the rules do not deliver, in mode %s (%s)", p, d.Mode, strings.Join(asked, ", "))
			}
		}
	}
}

// buildsQueries reports whether a remote adapter builds queries itself, not with [formats.RemoteBase], whose refusal it is told by.
func buildsQueries(a formats.RemoteAdapter) (own bool) {
	defer func() { own = recover() != nil || own }() // an adapter that reads the empty request it is asked with builds queries
	_, base := formats.RemoteBase{}.UpstreamQuery(context.Background(), formats.RemoteContext{}, formats.Query{})
	_, err := a.UpstreamQuery(context.Background(), formats.RemoteContext{}, formats.Query{})
	return err == nil || err.Error() != base.Error()
}

// The files of the path variant of check 23, each the request path of a file and its canonical path, as for every format whose
// protocol is /files/ (catalog.FilesBasePath).
const (
	pathBlocked = "blocked/x.bin"
	pathKept    = "ok/x.bin"
	pathOther   = "other/x.bin"
)

// deliveryPaths is the path variant of check 23 for a format without package names (R-CUR-001, R-GENERIC-024, Q-REPO-545): with the
// section blocked/** blocked, blocked/x.bin answers the refusal and asks the upstream nothing while ok/x.bin is served; in mode
// onlyAllowed with the section ok/** allowed, ok/x.bin is served and other/x.bin refused unasked. The fake upstream holds the three
// files, a few bytes each.
func (r *run) deliveryPaths(fx *DeliveryFixture) {
	px := *fx
	px.Remote = func() *MemRemote {
		return &MemRemote{Artifacts: map[string][]byte{pathBlocked: []byte("blocked"), pathKept: []byte("kept"), pathOther: []byte("other")}}
	}
	blocked := &DeliveryRules{Mode: rc.AllExceptBlocked, Rules: []rules.Rule{{Kind: rc.KindSection, Pattern: "blocked/**", Effect: rc.Block}}}
	onlyOK := &DeliveryRules{Mode: rc.OnlyAllowed, Rules: []rules.Rule{{Kind: rc.KindSection, Pattern: "ok/**", Effect: rc.Allow}}}
	r.refusedUnasked(&px, blocked, pathBlocked, "the file "+pathBlocked+" below the section blocked/** that a rule blocks")
	r.servedOnce(&px, blocked, pathKept, "beside the section blocked/** that a rule blocks")
	r.servedOnce(&px, onlyOK, pathKept, "in mode onlyAllowed with the section ok/** allowed")
	r.refusedUnasked(&px, onlyOK, pathOther, "the file "+pathOther+" in mode onlyAllowed with the section ok/** allowed alone")
}

// servedOnce holds the GET of a file the rules d deliver to 200, with the upstream asked at most once for one thing.
func (r *run) servedOnce(fx *DeliveryFixture, d *DeliveryRules, path, under string) {
	resp, asked, ok := r.deliveryRequest(fx, d, path)
	switch {
	case !ok:
	case resp.Code != http.StatusOK:
		r.failf("the file %s the rules deliver answered %d %s, want 200: %s", path, resp.Code, under, snippet(resp.Body.String()))
	case len(slices.Compact(slices.Sorted(slices.Values(asked)))) < len(asked):
		r.failf("the file %s asked the upstream more than once for one thing (%s)", path, strings.Join(asked, ", "))
	}
}

// deliveryRange is the range case of check 23 (R-CUR-026): under a package's allow whose range holds Kept and not Refused, no document
// lists Refused, a passthrough document stays the upstream's bytes, and Refused's file answers the refusal with the reason
// outsideRange. A format without a view adapter has no order of versions, and the store refuses a range there (not_applicable): the
// case does not apply, nor does it for a format that ranks no version (NoRange).
func (r *run) deliveryRange(fx *DeliveryFixture) {
	view := r.f.View()
	if view == nil || strings.TrimSpace(fx.NoRange) != "" {
		return
	}
	// The range is compared by the view adapter's order, which check 11 holds: an order that does not order Kept and Refused one way
	// (equal, or each above the other) is check 11's finding, not this one's.
	kept, refused := r.canonical(fx.Kept), r.canonical(fx.Refused)
	if d := view.Compare(kept, refused); d == 0 || (d < 0) == (view.Compare(refused, kept) < 0) {
		return
	}
	ranged, ok := r.rangeRules(fx)
	if !ok {
		return
	}
	for _, p := range append(slices.Clone(fx.Documents), fx.Listings...) {
		r.listsKeptOnly(fx, ranged, p, "a range of the package's allow that holds "+fx.Kept+" and not "+fx.Refused)
	}
	for _, p := range fx.Passthrough {
		resp, _, ok := r.deliveryRequest(fx, ranged, p)
		if ok && resp.Code != http.StatusOK {
			r.failf("passthrough document %s answered %d under a range of the package's allow: a signed document passes unchanged", p, resp.Code)
		}
	}
	if resp, ok := r.refusedUnasked(fx, ranged, fx.Artifact, "the file "+fx.Artifact+" of a version outside the range"); ok {
		if body := documentText(resp); resp.Code == http.StatusForbidden && !strings.Contains(body, "outside the versions a rule of the repository allows") {
			r.failf("the file %s of a version outside the range answered 403 without the reason outsideRange: %s", fx.Artifact, snippet(body))
		}
	}
}

// documentText is the text of an answered document the checks look for versions in: a body that is a gzip file (a Hex repository's signed
// resource, formats/hex.md R-HEX-004) decompressed, any other as it came.
func documentText(resp *Response) string {
	body := resp.Body.Bytes()
	if zr, err := gzip.NewReader(bytes.NewReader(body)); err == nil {
		if text, err := io.ReadAll(io.LimitReader(zr, 16<<20)); err == nil {
			return string(text)
		}
	}
	return string(body)
}

// listsKeptOnly holds a document under the rules d to 200, listing Kept and not Refused.
func (r *run) listsKeptOnly(fx *DeliveryFixture, d *DeliveryRules, p, under string) {
	resp, _, ok := r.deliveryRequest(fx, d, p)
	if !ok {
		return
	}
	switch body := documentText(resp); {
	case resp.Code != http.StatusOK:
		r.failf("document %s answered %d under %s, want 200", p, resp.Code, under)
	case strings.Contains(body, fx.Refused):
		r.failf("document %s lists %s under %s, which refuses it", p, fx.Refused, under)
	case !strings.Contains(body, fx.Kept):
		r.failf("document %s does not list %s under %s, which delivers it", p, fx.Kept, under)
	}
}

// listsWithout holds a listing of the whole repository under the rules d, which deliver nothing of the package, to 200 without the
// package.
func (r *run) listsWithout(fx *DeliveryFixture, d *DeliveryRules, p, under string) {
	resp, _, ok := r.deliveryRequest(fx, d, p)
	if !ok {
		return
	}
	switch body := documentText(resp); {
	case resp.Code != http.StatusOK:
		r.failf("listing %s answered %d under %s, want 200 without the package", p, resp.Code, under)
	case strings.Contains(body, fx.Package):
		r.failf("listing %s lists %s under %s, which delivers nothing of it", p, fx.Package, under)
	}
}

// rangeRules are the rules of the range case (R-CUR-026): the package's allow with a range that holds Kept and not Refused, in the
// format's order: below Refused where Kept is older, else from Kept.
func (r *run) rangeRules(fx *DeliveryFixture) (*DeliveryRules, bool) {
	view := r.f.View()
	o := rc.Order{View: view}
	kept, refused := r.canonical(fx.Kept), r.canonical(fx.Refused)
	_, keptRanked := o.Rank(kept)
	_, refusedRanked := o.Rank(refused)
	if !keptRanked || !refusedRanked {
		r.failf("the Delivery fixture's Kept %q and Refused %q are not both versions the format ranks: the range case needs two", fx.Kept, fx.Refused)
		return nil, false
	}
	rng := rc.Range{From: kept}
	if view.Compare(kept, refused) < 0 {
		rng = rc.Range{To: refused}
	}
	return &DeliveryRules{Mode: rc.AllExceptBlocked, Rules: []rules.Rule{{Kind: rc.KindPackage, Name: fx.Package, Effect: rc.Allow, Range: rng}}}, true
}

// canonical is the version in the format's canon, as the store keeps a rule's version.
func (r *run) canonical(v string) string {
	if c := r.d.VersionCanon; c != nil {
		if out, ok := c.Canonical(v); ok {
			return out
		}
	}
	return v
}

// deliveryRequest sends a GET of the path to a remote repository with the rules, and returns the answer and the requests the fake
// upstream answered for it.
func (r *run) deliveryRequest(fx *DeliveryFixture, d *DeliveryRules, path string) (*Response, []string, bool) {
	var o HostOptions
	if r.fx.Host != nil {
		o = r.fx.Host()
	}
	up := fx.Remote()
	o.Class, o.RemoteURL, o.Remote, o.Delivery = formats.Remote, fx.Upstream, up, d
	h := NewHost(r.f, o)
	if fx.Seed != nil {
		if err := fx.Seed(h); err != nil {
			r.failf("the Delivery fixture's seed fails: %v", err)
			return nil, nil, false
		}
	}
	rq, err := h.NewRequest(context.Background(), http.MethodGet, path, nil)
	if err != nil {
		r.failf("the Delivery fixture's path %s matches no route: %v", path, err)
		return nil, nil, false
	}
	resp := h.ServeRequest(rq, false)
	return resp, up.Asked(), true
}

// refusedUnasked sends a GET of the path under the rules d and holds the answer to the refusal of R-CUR-004, which reaches no upstream:
// the fake upstream answered no request for it (a document, a file, an exchange or a query), as the rules decide before the upstream is
// asked (R-CUR-003).
func (r *run) refusedUnasked(fx *DeliveryFixture, d *DeliveryRules, path, what string) (*Response, bool) {
	resp, asked, ok := r.deliveryRequest(fx, d, path)
	if !ok {
		return nil, false
	}
	r.refused(resp, what)
	if len(asked) > 0 {
		r.failf("%s asked the upstream before it was refused (%s): a request the rules refuse reaches no upstream", what, strings.Join(asked, ", "))
	}
	return resp, true
}

// refused holds an answer to the refusal of R-CUR-004: 403, Cache-Control: no-store, and the code or the refusal's text in the body.
func (r *run) refused(resp *Response, what string) {
	body := documentText(resp)
	switch {
	case resp.Code != http.StatusForbidden:
		r.failf("%s answered %d, want 403 %s", what, resp.Code, errs.CodeNotAllowedInRepository)
	case !strings.Contains(resp.Header().Get("Cache-Control"), "no-store"):
		r.failf("%s answered 403 without Cache-Control: no-store (%q)", what, resp.Header().Get("Cache-Control"))
	case !strings.Contains(body, errs.CodeNotAllowedInRepository) && !strings.Contains(body, "is not allowed in"):
		r.failf("%s answered 403 without the code or the refusal's text: %s", what, snippet(body))
	}
}
