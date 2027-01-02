package catalogue

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/cataloguebounds"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/textfold"
)

// CodeBaseURLUnknown is why the builder stops for a registration whose reported base URL is no entry of
// server.additional_base_urls, or that reported none (R-BAS-104): the documents would name another host than the Bastion's.
const CodeBaseURLUnknown = "bastion_base_url_unknown"

// CodeAnonymousRefused is why the builder builds nothing for any registration while the main installation's default endpoint admits
// no request without a credential (its auth.anonymous is false, R-EP-010): the catalogue shows what an anonymous visitor reads through
// that endpoint, which is nothing then (R-BAS-104). The registration's catalogue is emptied and the reason kept for its card.
const CodeAnonymousRefused = "anonymous_requests_refused"

// revision is the builder's own part of every fingerprint: a change of what the builder makes of an answer (the strip, the paths)
// raises it, and every registration's catalogue is rendered again at its next run.
const revision = "catalogue/17"

// indexPage is the number of packages of one page of the index (index/<n>).
const indexPage = 100

// listPage is the page size the builder reads the management API's lists with.
const listPage = 100

// contentsPage is the page size the builder reads the files of a Debian package with, the largest of the main installation's operation.
const contentsPage = 1000

// scriptsMember is the member of a version's contents that holds its scripts, and the name of the scripts among what the version's state
// says was left out.
const scriptsMember = "scripts"

// unreadMember is the member of a version's state that names the documents that could not be read, beside omitted (Q-BAS-182335).
const unreadMember = "unread"

// statesFor is how long the versions' states take the times of newer checks for vulnerabilities before a run that waits ends it: a
// change that hides something waits that long and for the packages in hand, and a catalogue that changes all the time still gets every
// time (Q-BAS-44950).
const statesFor = 5 * time.Second

// Registration is one registration as the builder builds it.
type Registration struct {
	ID, Name string
	// GUI and Docs are the registration's switches (R-BAS-102).
	GUI, Docs bool
	// HideRepositories is the switch Hide repositories (R-BAS-131): while it is on the builder builds no repository's index and keeps
	// no remote's upstream, not even a well-known public registry's.
	HideRepositories bool
	// BaseURL is the response base URL the documents are rendered on: one base URL of the Bastion's deployments, an entry of
	// server.additional_base_urls (StableBaseURL). Empty stops the builder for the registration with CodeBaseURLUnknown.
	BaseURL string
}

// ListedBaseURLs are the base URLs a registration's deployments reported that are entries of additional (server.additional_base_urls),
// each in the listed spelling without a trailing slash, once, in lexical order (R-BAS-104, R-BAS-007, R-BAS-135): the addresses of a
// Bastion that client-setup, a repository's Bastions and the builder offer. A reported base URL no entry names is left out: a page
// or a command on it would name a host the installation does not know as its own.
func ListedBaseURLs(reported, additional []string) []string {
	out := []string{}
	for _, rep := range reported {
		trimmed := strings.TrimSuffix(rep, "/")
		if trimmed == "" {
			continue
		}
		for _, listed := range additional {
			l := strings.TrimSuffix(listed, "/")
			if strings.EqualFold(l, trimmed) {
				if !slices.Contains(out, l) {
					out = append(out, l)
				}
				break
			}
		}
	}
	slices.Sort(out)
	return out
}

// StableBaseURL is the base URL a registration's catalogue is built on (R-BAS-135, Q-BAS-524): the lexically first of
// ListedBaseURLs, "" for none. It is the same whichever deployment of a pair made contact last, so the documents are rendered once,
// not again at every contact of the other deployment; each Bastion replaces it with its own base URL in what it serves.
func StableBaseURL(reported, additional []string) string {
	if l := ListedBaseURLs(reported, additional); len(l) > 0 {
		return l[0]
	}
	return ""
}

// Options configure [New].
type Options struct {
	Store    Store
	Renderer Renderer
	// Main are the main installation's own origins (Rewrite.Main), in any order.
	Main []string
	// PolicyHash is the README renderer's policy (readme.PolicyHash): a tightened sanitizer renders every document again.
	PolicyHash string
	// DocsPolicy names what else decides the HTML of the documentation the catalogue keeps: the README renderer's version and the
	// version of the Ansible markup's converter (R-BAS-124). A change renders every document again, as PolicyHash does (D1).
	DocsPolicy string
	// AnonymousRefused is set while the default endpoint admits no request without a credential (its auth.anonymous is false): every
	// registration's catalogue is then empty, with CodeAnonymousRefused (R-BAS-104).
	AnonymousRefused bool
	// Ecosystems are the OSV ecosystems whose advisory data matches the packages of a format by their name, by the format: the last sync of
	// them is the time of the check of every version of the format (R-BAS-105, vulnerability-scanning.md R-VULN-039). A format without one
	// has no such time; an image's is its scan's (Facts.Scans).
	Ecosystems map[string][]string
	// Workers render packages in parallel (R-BAS-105); at least one.
	Workers int
	// DocumentBytes is the largest document built, raw; cataloguebounds.DocumentMaxBytes, the largest a Bastion reads, without one.
	DocumentBytes int
	// PieceBytes is how many raw bytes of a unit's documents are written at a time; pieceBytes without one.
	PieceBytes int
	// Losses takes, for every registration a run builds and by its name, how many units were not rendered whole, by every one of LossReasons,
	// and how many lists were left out at the bound of a document since the last call (R-BAS-105); nil: nobody counts them.
	Losses func(bastion string, failedUnits map[string]int, listsLeftOut int)
	// Waiting reports whether another run waits for the end of this one, a change that came meanwhile; nil: none ever does. The part of a
	// run that brings the versions' states up to the newest check for vulnerabilities then ends early (statesFor), and the next run goes on.
	Waiting func(context.Context) bool
	Now     func() time.Time
	Log     *slog.Logger
}

// Builder builds the public catalogues (R-BAS-104 to R-BAS-108).
type Builder struct {
	o Options
}

// New returns a builder.
func New(o Options) *Builder {
	if o.Workers < 1 {
		o.Workers = 1
	}
	if o.DocumentBytes < 1 {
		o.DocumentBytes = cataloguebounds.DocumentMaxBytes
	}
	if o.PieceBytes < 1 {
		o.PieceBytes = pieceBytes
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	o.Main = distinctOrigins(o.Main)
	return &Builder{o: o}
}

// distinctOrigins are the origins each once in an order of their own, so that their order in the configuration renders nothing again.
func distinctOrigins(origins []string) []string {
	return slices.Compact(slices.Sorted(slices.Values(origins)))
}

// Report is what one run did.
type Report struct {
	// Built are the registrations built, Dropped those whose catalogue was deleted, Stopped those the builder stopped for.
	Built, Dropped, Stopped []string
	// Rendered counts the units rendered whole, Listed those of which only what carries a malware check was rendered again (only their
	// checks changed, Q-MAL-133), Checked those of which only the versions' states took the time of a newer check for vulnerabilities
	// (Q-BAS-44950), Unchecked those left to the next run, which waited, Documents the documents written, Deleted the paths deleted, Failed
	// the units whose rendering failed.
	Rendered, Listed, Checked, Unchecked, Documents, Deleted, Failed int
	// Reduced counts the units this run left without a part it could not read, Withheld those of Failed it left without a document, Waiting
	// the failing units it did not try, since none of them was due nor changed (Q-BAS-182335).
	Reduced, Withheld, Waiting int
	// Next is when the first of the failing units is to be tried again, the zero time without one.
	Next time.Time
	// ListsLeftOut counts the lists above the bound of a document, which the catalogue does not hold.
	ListsLeftOut int
	// Swept counts the documents no row names any more.
	Swept int64
}

// Run builds the catalogue of every registration whose web interface is on and drops the catalogue of every other one that holds
// one. A registration whose build fails is reported in the error and does not stop the others. cp is where an attempt of the run leaves the
// units it has in hand to the next one (hand); nil for a run that has one attempt alone.
func (b *Builder) Run(ctx context.Context, regs []Registration, cp Checkpoint) (Report, error) {
	var rep Report
	h := takeUp(cp, b.o.Log)
	held, err := b.o.Store.Held(ctx)
	if err != nil {
		return rep, err
	}
	on := map[string]bool{}
	var errs []error
	var checks []statesLeft
	for _, reg := range regs {
		if !reg.GUI {
			continue
		}
		on[reg.ID] = true
		if reason := b.stopReason(reg); reason != "" {
			if err := b.stop(ctx, reg.ID, reason); err != nil {
				errs = append(errs, err)
			}
			rep.Stopped = append(rep.Stopped, reg.Name)
			continue
		}
		later, err := b.build(ctx, reg, h, &rep)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		checks = append(checks, later)
		rep.Built = append(rep.Built, reg.Name)
	}
	for _, id := range held {
		if on[id] {
			continue
		}
		// The web interface is off, or the registration is gone: its catalogue goes (R-BAS-102).
		if err := b.o.Store.Drop(ctx, id); err != nil {
			errs = append(errs, err)
			continue
		}
		rep.Dropped = append(rep.Dropped, id)
	}
	// The times of newer checks come last, after every registration's documents, public set and drop: there are many of them, and what a
	// visitor may no longer read waits for none (Q-BAS-44950).
	if err := b.checkStates(ctx, checks, &rep); err != nil {
		errs = append(errs, err)
	}
	n, err := b.o.Store.Sweep(ctx)
	if err != nil {
		errs = append(errs, err)
	}
	rep.Swept = n
	return rep, errors.Join(errs...)
}

// statesLeft are the packages of a registration whose versions' states only take the time of a newer check for vulnerabilities
// (renderStates): run renders some of them.
type statesLeft struct {
	tasks []task
	run   func(context.Context, []task) error
}

// checkStates renders what is left of every registration, one package per worker at a time, until a run that waits ends it after
// statesFor. A package not reached keeps its fingerprint, so the next run takes it.
func (b *Builder) checkStates(ctx context.Context, left []statesLeft, rep *Report) error {
	began, ended := b.o.Now(), false
	var errs []error
	for _, l := range left {
		for len(l.tasks) > 0 && !ended && ctx.Err() == nil {
			n := min(len(l.tasks), b.o.Workers)
			if err := l.run(ctx, l.tasks[:n]); err != nil {
				errs = append(errs, err)
			}
			l.tasks = l.tasks[n:]
			ended = b.o.Waiting != nil && b.o.Now().Sub(began) >= statesFor && b.o.Waiting(ctx)
		}
		rep.Unchecked += len(l.tasks)
	}
	return errors.Join(errs...)
}

// stopReason is why the builder builds nothing for a registration whose web interface is on, empty when it builds: the default
// endpoint refusing anonymous requests first, since nothing is public then whatever the base URL, then a base URL it does not know.
func (b *Builder) stopReason(reg Registration) string {
	switch {
	case b.o.AnonymousRefused:
		return CodeAnonymousRefused
	case reg.BaseURL == "":
		return CodeBaseURLUnknown
	}
	return ""
}

// stop records why the builder stopped for a registration. A base URL it does not know keeps what was built before; the default
// endpoint refusing anonymous requests empties the catalogue first, once: the state recorded after the drop starts its numbers above
// every number of the catalogue before, so a Bastion's cursor answers reset and its copy empties too (R-BAS-108).
func (b *Builder) stop(ctx context.Context, id, reason string) error {
	if reason == CodeAnonymousRefused {
		st, ok, err := b.o.Store.State(ctx, id)
		if err != nil {
			return err
		}
		if ok && st.Stopped == reason {
			return nil
		}
		if ok {
			if err := b.o.Store.Drop(ctx, id); err != nil {
				return err
			}
		}
	}
	return b.o.Store.Stop(ctx, id, reason, b.o.Now().UnixMicro())
}

// Drift reports whether a run would change what the store holds for some registration: a catalogue to build or to drop, a stop
// reason that no longer holds or newly does, a base URL that moved. The trigger asks it when its replica starts, so that a change of
// the configuration a run reads (the default endpoint's auth.anonymous, server.additional_base_urls), which only a restart applies,
// starts a run without waiting for the hourly one (R-BAS-105).
func (b *Builder) Drift(ctx context.Context, regs []Registration) (bool, error) {
	held, err := b.o.Store.Held(ctx)
	if err != nil {
		return false, err
	}
	on := map[string]bool{}
	for _, reg := range regs {
		if !reg.GUI {
			continue
		}
		on[reg.ID] = true
		st, ok, err := b.o.Store.State(ctx, reg.ID)
		if err != nil {
			return false, err
		}
		want := b.stopReason(reg)
		if !ok || st.Stopped != want || (want == "" && st.BaseURL != reg.BaseURL) {
			return true, nil
		}
	}
	for _, id := range held {
		if !on[id] {
			return true, nil
		}
	}
	return false, nil
}

// format is what the builder reads of GET /api/v1/formats.
type format struct {
	Name             string                `json:"name"`
	ProtocolBasePath string                `json:"protocolBasePath"`
	PatternSubject   string                `json:"patternSubject"`
	Clients          []struct{ ID string } `json:"clients"`
	UpstreamPresets  []struct {
		URL string `json:"url"`
	} `json:"upstreamPresets"`
}

// run is one registration's build.
type run struct {
	b       *Builder
	reg     Registration
	rd      reader
	rw      Rewrite
	formats map[string]format
	// formatsDoc is the document of the formats (FormatsDocument), one of the registration as a whole.
	formatsDoc []byte
	salt       []byte
	rep        *Report
	hand       *hand
	mu         sync.Mutex
	changed    bool
	// failed and leftOut are the units not rendered whole, by reason, and the lists left out at the bound of a document since the last call
	// of tell.
	failed  map[string]int
	leftOut int
	// still is how the last probe ended, alike how many in a row ended so (spent).
	still string
	alike int
	// ownUnread is set once a document of the registration as a whole could not be read, missing are the failures of those the catalogue
	// holds none of before either (unread).
	ownUnread bool
	missing   error
}

// tell hands the losses since the last call to who counts them (Options.Losses), also none.
func (r *run) tell() {
	r.mu.Lock()
	failed, leftOut := r.failed, r.leftOut
	r.failed, r.leftOut = nil, 0
	r.mu.Unlock()
	if r.b.o.Losses != nil {
		by := map[string]int{}
		for _, reason := range LossReasons() {
			by[reason] = failed[reason]
		}
		r.b.o.Losses(r.reg.Name, by, leftOut)
	}
}

// build renders what changed of a registration's catalogue and keeps its state. It answers what is left to do after it: the versions'
// states that only take the time of a newer check for vulnerabilities (renderStates), which is no change of the catalogue's own time.
func (b *Builder) build(ctx context.Context, reg Registration, h *hand, rep *Report) (statesLeft, error) {
	st, ok, err := b.o.Store.State(ctx, reg.ID)
	if err != nil {
		return statesLeft{}, err
	}
	if !ok {
		if err := b.o.Store.Begin(ctx, reg.ID, b.o.Now().UnixMicro()); err != nil {
			return statesLeft{}, err
		}
	}
	r := &run{b: b, reg: reg, rd: reader{r: b.o.Renderer, bastion: reg.ID, base: reg.BaseURL}, rep: rep, hand: h}
	defer r.tell()
	r.rw = Rewrite{Base: reg.BaseURL, Main: b.o.Main, PublicRegistries: map[string]bool{}}
	var fl struct {
		Formats []format `json:"formats"`
	}
	answer, ok, err := r.rd.json(ctx, "/api/v1/formats", &fl)
	if err != nil {
		return statesLeft{}, err
	}
	if !ok {
		answer.Body = nil
	}
	if r.formatsDoc, err = FormatsDocument(answer.Body); err != nil {
		return statesLeft{}, err
	}
	r.formats = map[string]format{}
	for _, f := range fl.Formats {
		r.formats[f.Name] = f
		if reg.HideRepositories {
			// No upstream is kept while the repositories are hidden (R-BAS-131): a remote's upstream names where a repository
			// fetches from, which is a fact of the repository.
			continue
		}
		for _, p := range f.UpstreamPresets {
			if u, err := url.Parse(p.URL); err == nil && u.Hostname() != "" {
				r.rw.PublicRegistries[strings.ToLower(u.Hostname())] = true
			}
		}
	}
	public, repos, err := r.publicSet(ctx)
	if err != nil {
		return statesLeft{}, err
	}
	pub, err := json.Marshal(public)
	if err != nil {
		return statesLeft{}, err
	}
	formatFacts, err := json.Marshal(fl)
	if err != nil {
		return statesLeft{}, err
	}
	r.salt = digest(revision, string(pub), boolText(reg.Docs), boolText(reg.HideRepositories), reg.BaseURL, b.o.PolicyHash, b.o.DocsPolicy,
		string(formatFacts), strings.Join(b.o.Main, "\n"))
	if !bytes.Equal(st.Salt, r.salt) {
		b.o.Log.Info("the public catalogue of a Bastion is rendered whole", "bastion", reg.Name)
	}
	// What is public no longer leaves the stored set before the run renders, which may end early; what came joins it at the end. The salt
	// stays the one of the catalogue as it stands, so the run after one that ended early is a whole render still.
	if set := narrowed(st.Public, public); !slices.Equal(set.Projects, st.Public.Projects) || !slices.Equal(set.Repositories, st.Public.Repositories) {
		if err := b.o.Store.Finish(ctx, reg.ID, st.Salt, st.BaseURL, set, false); err != nil {
			return statesLeft{}, err
		}
	}
	later, err := r.units(ctx, repos)
	if err != nil {
		return statesLeft{}, err
	}
	return later, b.o.Store.Finish(ctx, reg.ID, r.salt, reg.BaseURL, public, r.changed)
}

// narrowed is what the new public set has of the old one: its projects and repositories that stood there, as they read now, a wiki only
// where it was public too.
func narrowed(old, now iface.CataloguePublic) iface.CataloguePublic {
	var out iface.CataloguePublic
	keys, wiki := old.ProjectKeys(), map[string]bool{}
	for _, x := range old.Repositories {
		wiki[x.Name] = x.Wiki
	}
	for _, p := range now.Projects {
		if slices.Contains(keys, p.Key) {
			out.Projects = append(out.Projects, p)
		}
	}
	for _, x := range now.Repositories {
		if open, ok := wiki[x.Name]; ok {
			x.Wiki = x.Wiki && open
			out.Repositories = append(out.Repositories, x)
		}
	}
	return out
}

// repo is a public repository as the builder reads it.
type repo struct {
	project, key, format, class string
	wiki                        bool
}

func (p repo) name() string { return p.project + "/" + p.key }

// publicSet reads the projects and the repositories the anonymous caller reads (R-BAS-101's public set), each repository with the
// description the anonymous caller reads of it, its links rewritten as a document's text is (R-BAS-107, R-BAS-130).
func (r *run) publicSet(ctx context.Context) (iface.CataloguePublic, []repo, error) {
	pub := iface.CataloguePublic{Projects: []iface.CatalogueProject{}, Repositories: []iface.CatalogueRepository{}}
	var repos []repo
	_, err := r.rd.list(ctx, "/api/v1/projects", listPage, func(rows []json.RawMessage) error {
		for _, raw := range rows {
			// The project as the anonymous caller reads it: its key, and the display name and the description it reads of it (R-BAS-128).
			// Their links are rewritten as a document's text is (R-BAS-107): an origin of the main installation in a description becomes
			// the Bastion's.
			var p iface.CatalogueProject
			if json.Unmarshal(raw, &p) != nil || p.Key == "" {
				continue
			}
			if p.DisplayName == "" {
				p.DisplayName = p.Key
			}
			p.DisplayName, p.Description = r.rw.text(p.DisplayName), r.rw.text(p.Description)
			if err := r.publicRepositories(ctx, p, &pub, &repos); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return pub, nil, err
	}
	sort.Slice(pub.Projects, func(i, j int) bool { return pub.Projects[i].Key < pub.Projects[j].Key })
	sort.Slice(pub.Repositories, func(i, j int) bool { return pub.Repositories[i].Name < pub.Repositories[j].Name })
	sort.Slice(repos, func(i, j int) bool { return repos[i].name() < repos[j].name() })
	return pub, repos, nil
}

// publicRepositories adds a project's public repositories to the public set, and the project where it has one.
func (r *run) publicRepositories(ctx context.Context, p iface.CatalogueProject, pub *iface.CataloguePublic, repos *[]repo) error {
	named := false
	_, err := r.rd.list(ctx, "/api/v1/projects/"+esc(p.Key)+"/repositories", listPage, func(rows []json.RawMessage) error {
		if !named && len(rows) > 0 {
			named, pub.Projects = true, append(pub.Projects, p)
		}
		for _, raw := range rows {
			var rr struct {
				Key         string `json:"key"`
				Format      string `json:"format"`
				Class       string `json:"class"`
				Description string `json:"description"`
				Disabled    bool   `json:"disabled"`
				Visibility  *struct {
					Wiki string `json:"wiki"`
				} `json:"visibility"`
			}
			if json.Unmarshal(raw, &rr) != nil || rr.Key == "" || rr.Disabled {
				// A disabled repository serves no client (R-REPO-004), and the Bastion refuses it from the feed's grants entry
				// on: the public set leaves it out, so the round that entry runs hides its page, its set-up, its files and every
				// package that only it holds (R-BAS-112).
				continue
			}
			x := repo{project: p.Key, key: rr.Key, format: rr.Format, class: rr.Class}
			if listed, err := r.listed(ctx, x); err != nil {
				return err
			} else if !listed {
				// The anonymous caller reads files of the repository by their paths and lists none (unlisted, formats/generic.md
				// R-GENERIC-018): no page, no sitemap entry and no listing names it.
				continue
			}
			x.wiki = rr.Visibility != nil && rr.Visibility.Wiki == "public"
			*repos = append(*repos, x)
			pub.Repositories = append(pub.Repositories, iface.CatalogueRepository{
				Name: x.name(), Format: x.format, Class: x.class, Description: r.rw.text(rr.Description), Wiki: x.wiki,
			})
		}
		return nil
	})
	return err
}

// listed reports whether the anonymous caller may list the files of a repository whose format the catalogue shows as files (a pattern
// subject of paths): the decision point's answer to the listing of its root, one page of one entry. A repository it may not list is
// unlisted (R-GENERIC-018), and the public set leaves it out; a repository of a format with packages is listed by its packages.
func (r *run) listed(ctx context.Context, x repo) (bool, error) {
	if f, ok := r.formats[x.format]; !ok || f.PatternSubject != "path" {
		return true, nil
	}
	at := "/api/v1/projects/" + esc(x.project) + "/repositories/" + esc(x.key) + "/children"
	var p page
	_, ok, err := r.rd.json(ctx, withQuery(withQuery(at, "path", ""), "limit", "1"), &p)
	return ok, err
}

// entry is a package of the index.
type entry struct {
	ID     string `json:"id"`
	Format string `json:"format"`
	Name   string `json:"name"`
	// Key is the normalized name, which the store knows the package by: it differs from Name where a format shows another one.
	Key string `json:"key"`
	// Repositories are the public repositories that hold it, `<project>/<key>`.
	Repositories []string `json:"repositories"`
	summary      string   // the SHA-256 of the stripped row, part of the package's fingerprint
}

// stored is the name the store keeps the package's facts under.
func (e entry) stored() string { return cmp.Or(e.Key, e.Name) }

// subject names the package, or a version's documentation, for who reads its failure.
func (e entry) subject(kind, version string) Subject {
	s := Subject{Kind: kind, Format: e.Format, Name: e.Name, Key: e.stored(), Version: version}
	if len(e.Repositories) > 0 {
		s.Repository = e.Repositories[0]
	}
	return s
}

// units deletes the units that are gone, renders every unit whose fingerprint changed, and the documents of the registration as a whole. It answers what is left of the run: the versions' states that take the time of a newer check alone (renderStates).
func (r *run) units(ctx context.Context, repos []repo) (statesLeft, error) {
	store := r.b.o.Store
	id := r.reg.ID
	facts, err := store.PackageFacts(ctx)
	if err != nil {
		return statesLeft{}, err
	}
	var pathFormats []string
	for name, f := range r.formats {
		if f.PatternSubject == "path" {
			pathFormats = append(pathFormats, name)
		}
	}
	sort.Strings(pathFormats)
	repoFacts, err := store.RepositoryFacts(ctx, pathFormats)
	if err != nil {
		return statesLeft{}, err
	}
	syncs, err := store.AdvisorySyncs(ctx)
	if err != nil {
		return statesLeft{}, err
	}
	tfDocs, err := store.TerraformDocFacts(ctx)
	if err != nil {
		return statesLeft{}, err
	}
	kept, err := store.Units(ctx, id)
	if err != nil {
		return statesLeft{}, err
	}
	global, err := r.open(ctx, "", false, nil)
	if err != nil {
		return statesLeft{}, err
	}
	entries, err := r.index(ctx, global)
	if err != nil {
		return statesLeft{}, err
	}
	want := map[string]bool{"": true}
	var tasks, docTasks, stateTasks []task
	for _, e := range entries {
		want[e.ID] = true
		f := facts[PackageKey{Format: e.Format, Name: e.stored()}]
		fp := r.unitPrint(digest(hex.EncodeToString(r.salt), f.Content, e.summary), f.Checks, r.b.checked(e.Format, f, syncs))
		what, retry := r.planned(kept, e.ID, fp)
		subject := e.subject(SubjectPackage, "")
		switch what {
		case renderLists:
			kinds := []iface.CatalogueKind{iface.CatalogueVersion}
			if !samePart(kept[e.ID].Fingerprint, fp, partTimes) {
				kinds = append(kinds, iface.CatalogueVulnerabilities)
			}
			tasks = append(tasks, task{unit: e.ID, fp: fp, what: renderLists, subject: subject, do: func(ctx context.Context, w *pieces) error { return r.lists(ctx, w, e, kinds) }})
		case renderStates:
			stateTasks = append(stateTasks, task{unit: e.ID, fp: fp, what: renderStates, subject: subject, do: func(ctx context.Context, w *pieces) error { return r.checkTimes(ctx, w, e) }})
		case renderAll:
			tasks = append(tasks, task{unit: e.ID, fp: fp, what: renderAll, subject: subject, retry: retry, do: func(ctx context.Context, w *pieces) error { return r.pkg(ctx, w, e, repos) }})
		}
		// A Terraform version's documentation is a unit of its own (Q-BAS-586): its set is rendered when its fingerprint changes, and
		// the package's render reads nothing of it. Only while docs is on; a wiki that is not public renders it empty.
		if e.Format != "terraform" || !r.reg.Docs {
			continue
		}
		for version, content := range tfDocs[e.stored()] {
			unit := "tfdocs/" + e.ID + "/" + version
			want[unit] = true
			fp := r.unitPrint(digest(hex.EncodeToString(r.salt), e.summary, content), "", "")
			if what, retry := r.planned(kept, unit, fp); what != renderNone {
				subject := e.subject(SubjectDocumentation, version)
				docTasks = append(docTasks, task{unit: unit, fp: fp, what: renderAll, subject: subject, retry: retry, do: func(ctx context.Context, w *pieces) error {
					return r.versionDocs(ctx, w, e, version, repos)
				}})
			}
		}
	}
	for _, rp := range repos {
		if !slices.Contains(pathFormats, rp.format) {
			continue
		}
		unit := "files/" + rp.name()
		want[unit] = true
		f := repoFacts[rp.name()]
		fp := r.unitPrint(digest(hex.EncodeToString(r.salt), f.Content), f.Checks, "")
		what, retry := r.planned(kept, unit, fp)
		subject := Subject{Kind: SubjectFiles, Format: rp.format, Repository: rp.name()}
		switch what {
		case renderLists:
			tasks = append(tasks, task{unit: unit, fp: fp, what: renderLists, subject: subject, do: func(ctx context.Context, w *pieces) error { return r.files(ctx, w, rp, false) }})
		case renderAll:
			tasks = append(tasks, task{unit: unit, fp: fp, what: renderAll, subject: subject, retry: retry, do: func(ctx context.Context, w *pieces) error { return r.files(ctx, w, rp, true) }})
		}
	}

	refs := map[string][]string{}
	for u, k := range kept {
		refs[u] = k.Refs
	}

	if err := global.drop(ctx, leftTheSet(global.old, repos)); err != nil {
		return statesLeft{}, err
	}
	if err := r.deleteGone(ctx, kept, want, refs); err != nil {
		return statesLeft{}, err
	}

	tasks, alone, ended := r.apart(tasks)
	docTasks, aloneDocs, endedDocs := r.apart(docTasks)
	stateTasks, _, endedStates := r.apart(stateTasks) // the next attempt on a unit that ended a worker is a whole render (turn)
	if err := r.leftBehind(ctx, slices.Concat(ended, endedDocs, endedStates), kept, refs); err != nil {
		return statesLeft{}, err
	}

	// The units, in parallel: the documentation of Terraform versions after the packages, so that a page a package held before
	// catalogue/8 is the documentation unit's before that unit writes it, and the package's render deletes none of its rows. Those that
	// ended a worker come after them, one at a time.
	for _, batch := range []struct {
		tasks   []task
		workers int
	}{{tasks, r.b.o.Workers}, {docTasks, r.b.o.Workers}, {slices.Concat(alone, aloneDocs), 1}} {
		if err := r.runUnits(ctx, batch.tasks, batch.workers, kept, refs); err != nil {
			return statesLeft{}, err
		}
	}

	// The documents of the registration as a whole: the index, the set-up of every repository, the anchors, the signature objects
	// the units name, and the state.
	if err := r.wholeRegistration(ctx, global, repos, refs); err != nil {
		return statesLeft{}, err
	}
	return statesLeft{tasks: stateTasks, run: func(ctx context.Context, some []task) error {
		defer r.tell()
		return r.runUnits(ctx, some, r.b.o.Workers, kept, refs)
	}}, r.writeGlobal(ctx, global)
}

// leftTheSet are the live paths of the registration's own documents that belong to a project or a repository the public set no longer has:
// its set-ups and the pages of its index.
func leftTheSet(held map[string]string, repos []repo) []string {
	public := map[string]bool{}
	for _, x := range repos {
		public[x.project], public[x.name()] = true, true
	}
	var out []string
	for path, sha := range held {
		p, err := iface.ParseCataloguePath(path)
		if err != nil || sha == "" {
			continue
		}
		switch p.Kind {
		case iface.CatalogueProjectIndex:
			if public[p.Project] {
				continue
			}
		case iface.CatalogueRepositoryIndex, iface.CatalogueSetup:
			if public[p.Project+"/"+p.Repository] {
				continue
			}
		default:
			continue
		}
		out = append(out, path)
	}
	slices.Sort(out)
	return out
}

// deleteGone deletes every row of the units the build no longer has, and their signature objects from refs. It runs before any render: what
// a visitor may no longer read waits for none.
func (r *run) deleteGone(ctx context.Context, kept map[string]Unit, want map[string]bool, refs map[string][]string) error {
	live, err := r.b.o.Store.LiveUnits(ctx, r.reg.ID)
	if err != nil {
		return err
	}
	for u := range kept {
		if !slices.Contains(live, u) {
			live = append(live, u)
		}
	}
	for _, u := range live {
		if want[u] {
			continue
		}
		w, err := r.open(ctx, u, false, nil)
		if err != nil {
			return err
		}
		if _, err := w.finish(ctx, nil); err != nil {
			return err
		}
		delete(refs, u)
	}
	return nil
}

// task is a unit to render at a run.
type task struct {
	unit string
	fp   []byte
	// what the unit needs: of renderLists and renderStates do writes some of its documents, and the rest of what it holds is kept.
	what render
	// subject names the unit in its failure; retry is the failure this render is another attempt on, whose read it starts with (probe).
	subject Subject
	retry   *Failure
	do      func(context.Context, *pieces) error
}

// tried is when the unit was tried last, zero for one that is no attempt on a failure.
func (t task) tried() time.Time {
	if t.retry == nil {
		return time.Time{}
	}
	return t.retry.TriedAt
}

// unit renders a task and answers the signature objects its unit names then, and its failure where it stands without a part.
func (r *run) unit(ctx context.Context, t task, kept map[string]Unit) ([]string, *Failure, error) {
	if err := r.probe(ctx, t.retry); err != nil {
		return nil, nil, err
	}
	u := kept[t.unit]
	var refs []string
	if t.what != renderAll {
		refs = u.Refs
	}
	w, err := r.open(ctx, t.unit, t.what != renderAll, refs)
	if err != nil {
		return nil, nil, err
	}
	if t.what != renderAll {
		// What the unit lacks it lacks still: only a whole render makes a reduced unit whole.
		w.failure = u.Failure
	}
	if err := t.do(ctx, w); err != nil {
		return nil, nil, err
	}
	if w.lost != nil {
		f := r.failureOf(t, u, w.lost)
		f.stands(StandsReduced, u.Failure)
		w.failure = &f
	}
	refs, err = w.finish(ctx, t.fp)
	return refs, w.failure, err
}

// runUnits renders the tasks with so many workers and records each unit's signature objects in refs. A unit that fails stands as fail
// leaves it; the error of a run whose context ended is answered.
func (r *run) runUnits(ctx context.Context, tasks []task, workers int, kept map[string]Unit, refs map[string][]string) error {
	var (
		wg   sync.WaitGroup
		next = make(chan task)
		errM sync.Mutex
		errs []error
	)
	for range min(workers, len(tasks)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for t := range next {
				u := unitRef{r.reg.ID, t.unit}
				r.hand.take(ctx, u)
				err := r.work(ctx, t, kept, refs)
				r.hand.put(u)
				if err != nil {
					errM.Lock()
					errs = append(errs, err)
					errM.Unlock()
				}
			}
		}()
	}
	// The attempts on units that failed come last, the one untried longest first: the run may leave the later ones to the next (spent).
	slices.SortStableFunc(tasks, func(a, b task) int { return a.tried().Compare(b.tried()) })
	for _, t := range tasks {
		select {
		case next <- t:
		case <-ctx.Done():
		}
	}
	close(next)
	wg.Wait()
	if len(tasks) > 0 {
		r.hand.rest(ctx)
	}
	return errors.Join(errs...)
}

// work renders one task, keeps what came of it in refs and in the run's report, and answers the error of a run that ended.
func (r *run) work(ctx context.Context, t task, kept map[string]Unit, refs map[string][]string) error {
	if r.spent(t) {
		r.leave(ctx, t, kept, refs)
		return nil
	}
	own, f, err := r.unit(ctx, t, kept)
	if err != nil {
		return r.notRendered(ctx, t, kept, refs, err)
	}
	tried := f != nil && f != kept[t.unit].Failure
	if tried {
		r.warn(t, f, "a unit of a Bastion's public catalogue stands without a part that could not be read; it is tried again")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	refs[t.unit] = own
	switch t.what {
	case renderLists:
		r.rep.Listed++
	case renderStates:
		r.rep.Checked++
	default:
		r.rep.Rendered++
	}
	if f != nil {
		r.reduces(f, tried)
	}
	return nil
}

// notRendered counts a unit whose render ended with err and keeps its failure (fail). The end of the run is no failure of the unit, and
// one another run wrote at the same time stands without a fingerprint: the next run renders both.
func (r *run) notRendered(ctx context.Context, t task, kept map[string]Unit, refs map[string][]string, err error) error {
	reason := reasonOf(err)
	if ctx.Err() != nil || reason == reasonOvertaken {
		r.b.o.Log.Warn("a unit of a Bastion's public catalogue was not rendered; the next run renders it again",
			"bastion", r.reg.Name, "unit", t.unit, "error", err)
		r.mu.Lock()
		defer r.mu.Unlock()
		r.rep.Failed++
		if ctx.Err() != nil {
			r.lose(reasonRunEnded)
			return err
		}
		r.lose(reason)
		r.due(r.b.o.Now().Add(retryAfter(1)))
		return nil
	}
	own, f, ferr := r.fail(ctx, t, kept, err)
	r.warn(t, f, "a unit of a Bastion's public catalogue was not rendered; it is tried again", "error", err)
	if ferr != nil {
		r.notKept(t, ferr)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if ferr != nil {
		// The unit stands as its row says, which this attempt is not in.
		r.rep.Failed++
		r.lose(reason)
		r.due(r.b.o.Now().Add(retryAfter(1)))
		return nil
	}
	refs[t.unit] = own
	if f.State == StandsReduced {
		r.reduces(f, true)
		return nil
	}
	r.rep.Failed++
	if f.State == StandsWithheld {
		r.rep.Withheld++
	}
	r.lose(reason)
	r.due(f.Next())
	return nil
}

// notKept logs that what came of a failed attempt could not be written.
func (r *run) notKept(t task, err error) {
	r.b.o.Log.Warn("the failure of a unit of a Bastion's public catalogue was not kept", "bastion", r.reg.Name, "unit", t.unit, "error", err)
}

// warn logs how a unit stands after a failed attempt.
func (r *run) warn(t task, f *Failure, msg string, more ...any) {
	r.b.o.Log.Warn(msg, append([]any{
		"bastion", r.reg.Name, "unit", t.unit, "stands", string(f.State), "since", f.Since, "attempts", f.Attempts, "next", f.Next(),
		"reason", f.Reason, "target", f.Target, "status", f.Status, "code", f.Code,
	}, more...)...)
}

// rendered is one document before it is kept.
type rendered struct {
	path string
	body []byte
	refs []string
}

// unitPrint is a unit's fingerprint (R-BAS-105), three digests: what changes its documents and is no time (content), the malware checks of
// its files, which its lists, its versions' states and a generic file's description carry (checks, malware-scanning.md Q-MAL-133), and
// when its versions were checked for vulnerabilities, which only its versions' states carry (times, Q-BAS-44950).
func (r *run) unitPrint(content []byte, checks, times string) []byte {
	salt := hex.EncodeToString(r.salt)
	return slices.Concat(content, digest(salt, checks), digest(salt, times))
}

// The parts of a unit's fingerprint (unitPrint).
const (
	partContent = iota
	partChecks
	partTimes
)

// samePart reports whether a part of two fingerprints of one length is the same.
func samePart(a, b []byte, part int) bool {
	from, to := part*sha256.Size, (part+1)*sha256.Size
	return len(a) == len(b) && len(a) >= to && bytes.Equal(a[from:to], b[from:to])
}

// checked is when a package's versions were checked for vulnerabilities last, as text for its fingerprint: the scans of an image's
// manifests, and the last sync of the ecosystems that match its format by name, by the hour. The sync runs every few minutes and moves the
// time of every version of the format, so the states follow it once an hour, not at every sync (Q-BAS-44950).
func (b *Builder) checked(format string, f Facts, syncs map[string]time.Time) string {
	parts := []string{f.Scans}
	for _, e := range b.o.Ecosystems[format] {
		if at, ok := syncs[e]; ok {
			parts = append(parts, e+" "+at.UTC().Truncate(time.Hour).Format(time.RFC3339))
		}
	}
	return strings.Join(parts, "\n")
}

// render is what a unit needs at a run.
type render int

const (
	// renderNone: its fingerprint is the one it was rendered at.
	renderNone render = iota
	// renderStates: only the check of its versions for vulnerabilities is newer, so its versions' states take its time and its database.
	renderStates
	// renderLists: its malware checks changed, so what carries them is rendered again (a package's versions, an image's list by
	// content and every version's state; a generic repository's folders and the description of each file whose check moved); its other
	// documents stay as they are.
	renderLists
	// renderAll: it is new, or what its documents hold changed.
	renderAll
)

// renderOf answers what the unit needs, by the fingerprint it was rendered at (kept) and its fingerprint now (unitPrint).
func renderOf(kept map[string]Unit, unit string, fp []byte) render {
	u, ok := kept[unit]
	switch {
	case !ok || !samePart(u.Fingerprint, fp, partContent):
		return renderAll
	case !samePart(u.Fingerprint, fp, partChecks):
		return renderLists
	case !samePart(u.Fingerprint, fp, partTimes):
		return renderStates
	}
	return renderNone
}

// entryOf reads a row of the index; ok is false for one that names no package.
func entryOf(raw json.RawMessage) (e entry, ok bool) {
	ok = json.Unmarshal(raw, &e) == nil && e.ID != ""
	return e, ok
}

// index reads the index of public packages in pages of indexPage (index/<n>), which global holds, and answers the packages they list.
func (r *run) index(ctx context.Context, global *pieces) ([]entry, error) {
	var entries []entry
	err := r.indexPages(ctx, global, "/api/v1/packages?include=vulnerabilities", func(i int) iface.CataloguePath {
		return iface.CataloguePath{Kind: iface.CatalogueIndex, Index: i}
	}, func(raw json.RawMessage) error {
		e, ok := entryOf(raw)
		if !ok {
			return nil
		}
		sp, err := Prepare(raw, "application/json", r.rw)
		if err != nil {
			return err
		}
		e.summary = hex.EncodeToString(digest(string(sp.Body)))
		entries = append(entries, e)
		return nil
	})
	return entries, err
}

// indexPages reads a list of packages and renders it in pages of at most indexPage rows at the paths at names, page 0 also for an empty
// list (`"items":[]`); global holds them, and each, where it is set, takes every row. A page above the bound of a document is halved, so
// that a Bastion, which reads the pages up to the first it does not hold, reads them all; a row above it alone is left out and counted.
func (r *run) indexPages(ctx context.Context, global *pieces, target string, at func(int) iface.CataloguePath, each func(json.RawMessage) error) error {
	n := 0
	var hold func(rows []json.RawMessage) error
	hold = func(rows []json.RawMessage) error {
		doc, err := json.Marshal(page{Items: rows})
		if err != nil {
			return err
		}
		// A row keeps its newest version's check facts (PrepareList); the fingerprint's summary (index) does not, and a rescan renders
		// no package whole.
		p, err := PrepareList(doc, r.rw)
		switch {
		case err != nil:
			return err
		case len(p.Body) <= r.b.o.DocumentBytes:
			n++
			return global.hold(&rendered{path: at(n - 1).String(), body: p.Body})
		case len(rows) <= 1:
			r.leaveOut(global, at(n), len(rows), len(p.Body))
			return nil
		}
		half := len(rows) / 2
		if err := hold(rows[:half]); err != nil {
			return err
		}
		return hold(rows[half:])
	}
	rest := []json.RawMessage{} // less than a page of the index
	_, err := r.rd.list(ctx, target, indexPage, func(rows []json.RawMessage) error {
		for _, raw := range rows {
			if each != nil {
				if err := each(raw); err != nil {
					return err
				}
			}
			if rest = append(rest, raw); len(rest) == indexPage {
				if err := hold(rest); err != nil {
					return err
				}
				rest = rest[:0]
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if len(rest) > 0 || n == 0 {
		return hold(rest)
	}
	return nil
}

// leaveOut logs and counts a list above the bound of a document, which no Bastion reads, or the row of an index that is above it alone.
func (r *run) leaveOut(w *pieces, path iface.CataloguePath, rows, size int) {
	r.b.o.Log.Warn("a list of a Bastion's public catalogue is above the bound of a document and is left out",
		"bastion", r.reg.Name, "unit", w.unit, "path", path.String(), "rows", rows, "bytes", size)
	r.mu.Lock()
	r.rep.ListsLeftOut++
	r.leftOut++
	r.mu.Unlock()
}

// scopedIndexes renders the index of every project and, while the repositories are shown, of every repository of the public set
// (R-BAS-130, Q-BAS-500): the main installation's answers with the scope, so that a scope's counts and latest version are its own, as
// the main installation's lists of a project and of a repository count them. A repository of a format whose items are paths has one
// too: ClamAV's lists its databases, which are packages, and a generic one's is an empty page of a few bytes.
func (r *run) scopedIndexes(ctx context.Context, global *pieces, repos []repo) error {
	var projects []string
	for _, rp := range repos {
		if !slices.Contains(projects, rp.project) {
			projects = append(projects, rp.project)
		}
	}
	global.inARow = 0
	index := func(scope, name string, at iface.CataloguePath) error {
		stay := func() {
			global.stay(func(p iface.CataloguePath) bool { p.Index = 0; return p == at })
		}
		if global.spent() {
			r.stays(global, errUntried{}, at.String(), stay)
			return nil
		}
		if err := r.indexPages(ctx, global, withQuery("/api/v1/packages?include=vulnerabilities", scope, name), func(i int) iface.CataloguePath {
			page := at
			page.Index = i
			return page
		}, nil); err != nil {
			return r.unread(ctx, global, err, at.String(), stay)
		}
		global.inARow = 0
		return nil
	}
	for _, p := range projects {
		if err := index("project", p, iface.CataloguePath{Kind: iface.CatalogueProjectIndex, Project: p}); err != nil {
			return err
		}
	}
	if r.reg.HideRepositories {
		return nil
	}
	for _, rp := range repos {
		if err := index("repository", rp.name(), iface.CataloguePath{Kind: iface.CatalogueRepositoryIndex, Project: rp.project, Repository: rp.key}); err != nil {
			return err
		}
	}
	return nil
}

// doc reads one document of a package's version, or none for a 404; it records the times taken out of it in times under kind.
func (r *run) doc(ctx context.Context, path iface.CataloguePath, target string, times map[string]any, omitted *[]string) (*rendered, error) {
	return r.docKeeping(ctx, path, target, times, omitted, nil)
}

// docKeeping is doc; a time member whose pointer keep matches stays in the document (prepare).
func (r *run) docKeeping(ctx context.Context, path iface.CataloguePath, target string, times map[string]any, omitted *[]string,
	keep func(string) bool,
) (*rendered, error) {
	return r.docWith(ctx, r.rw, path, target, times, omitted, keep)
}

// docWith is docKeeping with the links rewritten by rw. A signature object is kept as its bytes are, whatever media type it was stored with
// (R-BAS-107): what is signed is its bytes.
func (r *run) docWith(ctx context.Context, rw Rewrite, path iface.CataloguePath, target string, times map[string]any, omitted *[]string,
	keep func(string) bool,
) (*rendered, error) {
	a, ok, err := r.rd.get(ctx, target)
	if err != nil || !ok {
		return nil, err
	}
	return r.docOf(a, rw, path, target, times, omitted, keep)
}

// docOf is docWith of the answer a the main installation gave to target.
func (r *run) docOf(a Answer, rw Rewrite, path iface.CataloguePath, target string, times map[string]any, omitted *[]string,
	keep func(string) bool,
) (*rendered, error) {
	p := Prepared{Body: a.Body}
	if path.Kind != iface.CatalogueSignatureObject {
		var err error
		if p, err = prepare(a.Body, a.ContentType, rw, keep); err != nil {
			return nil, unreadable(target, a, err)
		}
	}
	if len(p.Body) > r.b.o.DocumentBytes {
		// A document above the bound is left out and named in its version's state (R-BAS-103's bound, the measurement's proposal 6).
		*omitted = append(*omitted, string(path.Kind))
		return nil, nil
	}
	if times != nil && len(p.Times) > 0 {
		times[string(path.Kind)] = p.Times
	}
	return &rendered{path: path.String(), body: p.Body, refs: p.Refs}, nil
}

// pkg renders the documents of one package: the package, its versions, and per version the version, its README (docs on), its open
// findings, its signatures, its contents, its documentation tree with its entries and files (docs on), its set-up per client and its
// state (R-BAS-104, the plan's section C). The package's own documents, which name the versions, are held until every version is written.
func (r *run) pkg(ctx context.Context, w *pieces, e entry, repos []repo) error {
	base := "/api/v1/packages/" + esc(e.ID)
	var none []string
	pkgDoc, err := r.doc(ctx, iface.CataloguePath{Kind: iface.CataloguePackage, Package: e.ID}, base, nil, &none)
	if err != nil || pkgDoc == nil {
		return err
	}
	if err := w.hold(pkgDoc); err != nil {
		return err
	}
	versions, ok, err := r.versions(ctx, w, e)
	if err != nil || !ok {
		return err
	}
	// The open findings per version, the grade column of the versions' table (R-BAS-128): the anonymous answer counts the open statuses
	// alone (W-35's B.4b), and the strip takes each grade's checkedAt out without a state to keep it in, since the column does not show
	// it; the version's own report keeps its time in the version's state.
	gradesAt := iface.CataloguePath{Kind: iface.CataloguePackageVulnerabilities, Package: e.ID}
	pv, err := r.doc(ctx, gradesAt, base+"/vulnerabilities", nil, &none)
	if lost, err := w.lose(ctx, gradesAt, err); err != nil {
		return err
	} else if lost {
		if err := w.packageState(e.ID, iface.CataloguePackageStateDocument{Unread: []iface.CatalogueKind{gradesAt.Kind}}); err != nil {
			return err
		}
	}
	if err := w.hold(pv); err != nil {
		return err
	}
	f := r.formats[e.Format]
	if listsByContent(f) {
		if err := r.images(ctx, w, e); err != nil {
			return err
		}
	}
	var holders []repo
	for _, v := range versions {
		held, err := r.version(ctx, w, e, f, v, repos)
		if err != nil {
			return err
		}
		for _, h := range held {
			if !slices.ContainsFunc(holders, func(x repo) bool { return x.name() == h.name() }) {
				holders = append(holders, h)
			}
		}
	}
	if listsByContent(f) {
		// A package's set-up without a version in every public holder (R-BAS-130, Q-BAS-503): the pull by digest starts from the image's
		// name, as the main installation answers a client set-up that names the package and no version.
		sort.Slice(holders, func(i, j int) bool { return holders[i].name() < holders[j].name() })
		for _, h := range holders {
			if err := r.setups(ctx, w, h, f, e, "", command{name: e.Name}); err != nil {
				return err
			}
		}
	}
	return nil
}

// versions renders a package's list of versions, every row with its check's time and set (PrepareList), which w holds, and answers the
// versions it names; false when the main installation answers none. The list carries what the main installation's own lists ask for: a model's
// commits their refs, their date and their declared size (formats/huggingface.md R-HF-014, Q-HF-91), a gem's versions their platforms
// (formats/rubygems.md R-GEMS-024), which a format without them answers as none.
func (r *run) versions(ctx context.Context, w *pieces, e entry) ([]string, bool, error) {
	var names []string
	doc := r.listDoc(w, iface.CataloguePath{Kind: iface.CatalogueVersions, Package: e.ID})
	target := "/api/v1/packages/" + esc(e.ID) + "/versions?include=digest&include=kind&include=state&include=refs&include=declaredSize&include=platforms"
	ok, err := r.rd.list(ctx, target, listPage, func(rows []json.RawMessage) error {
		for _, raw := range rows {
			var v struct {
				Version string `json:"version"`
			}
			if json.Unmarshal(raw, &v) == nil && v.Version != "" {
				names = append(names, v.Version)
			}
		}
		return doc.add(rows)
	})
	if err != nil || !ok {
		return nil, false, err
	}
	return names, true, doc.close()
}

// lists renders what of a package carries its files' checks (renderLists): its versions, for an image its list by content, and every
// version's state with the times its documents of kinds have now, so that a version's page says the check its row says. Only the states
// whose times moved are written (pieces).
func (r *run) lists(ctx context.Context, w *pieces, e entry, kinds []iface.CatalogueKind) error {
	names, ok, err := r.versions(ctx, w, e)
	if err != nil || !ok {
		return err
	}
	if listsByContent(r.formats[e.Format]) {
		if err := r.images(ctx, w, e); err != nil {
			return err
		}
	}
	return r.versionStates(ctx, w, e, names, kinds)
}

// checkTimes renders the states of a package's versions with the time and the database of their newest check for vulnerabilities
// (renderStates, Q-BAS-44950). The versions are those the catalogue keeps a state of.
func (r *run) checkTimes(ctx context.Context, w *pieces, e entry) error {
	var versions []string
	for path, sha := range w.old {
		if sha == "" {
			continue
		}
		if p, err := iface.ParseCataloguePath(path); err == nil && p.Kind == iface.CatalogueVersionState {
			versions = append(versions, p.Version)
		}
	}
	sort.Strings(versions)
	return r.versionStates(ctx, w, e, versions, []iface.CatalogueKind{iface.CatalogueVulnerabilities})
}

// versionStates renders the state of each of the versions that holds one: the kept state with the times of the version's documents of
// kinds read again (retime), the other kinds' times as kept. A version without a kept state has no document kept either.
func (r *run) versionStates(ctx context.Context, w *pieces, e entry, versions []string, kinds []iface.CatalogueKind) error {
	for some := range slices.Chunk(versions, listPage) {
		paths := make([]string, 0, len(some))
		for _, v := range some {
			paths = append(paths, iface.CataloguePath{Kind: iface.CatalogueVersionState, Package: e.ID, Version: v}.String())
		}
		kept, err := r.kept(ctx, paths)
		if err != nil {
			return err
		}
		for i, version := range some {
			d, err := r.versionState(ctx, w, e, version, paths[i], kept[paths[i]], kinds)
			if err != nil {
				return err
			}
			if err := w.add(ctx, d); err != nil {
				return err
			}
		}
	}
	return nil
}

// versionState is one of versionStates from the state kept; nil where none is kept, or none that reads: the version's next whole render
// writes it.
func (r *run) versionState(ctx context.Context, w *pieces, e entry, version, path string, kept []byte, kinds []iface.CatalogueKind) (*rendered, error) {
	var state map[string]any
	dec := json.NewDecoder(bytes.NewReader(kept))
	dec.UseNumber()
	if dec.Decode(&state) != nil || state == nil {
		return nil, nil //nolint:nilerr // as above
	}
	times, _ := state["times"].(map[string]any)
	if times == nil {
		times = map[string]any{}
	}
	for _, k := range kinds {
		unread, err := r.retime(ctx, w, e, version, k, times)
		if err != nil {
			return nil, err
		}
		if unread {
			delete(times, string(k))
			state[unreadMember] = []iface.CatalogueKind{k}
		}
	}
	state["times"] = times
	b, err := json.Marshal(state)
	if err != nil {
		return nil, err
	}
	return &rendered{path: path, body: b}, nil
}

// retime reads a version's document of a kind, the version itself (iface.CatalogueVersion) or its open findings
// (iface.CatalogueVulnerabilities), and puts the times it has now into times, the times of the version's state. The findings are read
// only where the state has times of them: without any the catalogue keeps no such document or one that was never checked, and the version's
// whole render writes both. An answer without the document leaves the times as they are, and so do findings no longer asked for after
// several that could not be read (pieces.spent): their document is current, its time alone is not. unread is true for findings that could
// not be read, whose document goes (pieces.lose).
func (r *run) retime(ctx context.Context, w *pieces, e entry, version string, kind iface.CatalogueKind, times map[string]any) (unread bool, _ error) {
	target := "/api/v1/packages/" + esc(e.ID) + "/versions/" + esc(version)
	part := kind == iface.CatalogueVulnerabilities
	if part {
		if _, ok := times[string(kind)]; !ok || w.spent() {
			return false, nil
		}
		target += "/vulnerabilities"
	}
	p, ok, err := r.prepared(ctx, target)
	if part {
		if lost, err := w.lose(ctx, iface.CataloguePath{Kind: kind, Package: e.ID, Version: version}, err); err != nil || lost {
			return lost, err
		}
	}
	if err != nil || !ok {
		return false, err
	}
	if len(p.Times) > 0 {
		times[string(kind)] = p.Times
	} else {
		delete(times, string(kind))
	}
	return false, nil
}

// prepared reads target and prepares its answer; false for none.
func (r *run) prepared(ctx context.Context, target string) (Prepared, bool, error) {
	a, ok, err := r.rd.get(ctx, target)
	if err != nil || !ok {
		return Prepared{}, false, err
	}
	p, err := Prepare(a.Body, a.ContentType, r.rw)
	if err != nil {
		return Prepared{}, false, unreadable(target, a, err)
	}
	return p, true, nil
}

// kept reads the documents of paths as the catalogue keeps them, raw; a path it holds none of, or none that reads, is absent.
func (r *run) kept(ctx context.Context, paths []string) (map[string][]byte, error) {
	out := map[string][]byte{}
	if len(paths) == 0 {
		return out, nil
	}
	docs, err := r.b.o.Store.Documents(ctx, r.reg.ID, paths)
	if err != nil {
		return nil, err
	}
	for p, d := range docs {
		zr, err := gzip.NewReader(bytes.NewReader(d.Gzip))
		if err != nil {
			continue
		}
		b, err := io.ReadAll(io.LimitReader(zr, cataloguebounds.DocumentMaxBytes+1))
		if err != nil || len(b) > cataloguebounds.DocumentMaxBytes {
			continue
		}
		out[p] = b
	}
	return out, nil
}

// listsByContent reports whether a format's lists of versions are lists by content (api-and-ui.md Q-API-432): OCI's, whose versions
// name an image's manifest. The web interface's rule is the same (listsByContent of views/packages/image-tags.ts).
func listsByContent(f format) bool { return f.Name == "oci" }

// images renders an image's list by content (R-BAS-130, Q-BAS-501): the main installation's anonymous answer of the package's versions
// with group=content, one entry per manifest led by its highest tag, the leading tag and the order the server's (Q-UI-1130, Q-API-432).
func (r *run) images(ctx context.Context, w *pieces, e entry) error {
	doc := r.listDoc(w, iface.CataloguePath{Kind: iface.CataloguePackageImages, Package: e.ID})
	ok, err := r.rd.list(ctx, "/api/v1/packages/"+esc(e.ID)+"/versions?group=content&include=kind", listPage, doc.add)
	if err != nil || !ok {
		return err
	}
	return doc.close()
}

// version renders the documents of one version, the version's own after those it announces, and answers the public repositories that hold it.
func (r *run) version(ctx context.Context, w *pieces, e entry, f format, version string, repos []repo) ([]repo, error) {
	at := func(k iface.CatalogueKind) iface.CataloguePath {
		return iface.CataloguePath{Kind: k, Package: e.ID, Version: version}
	}
	vt := "/api/v1/packages/" + esc(e.ID) + "/versions/" + esc(version)
	times := map[string]any{}
	var omitted []string
	addWith := func(rw Rewrite, p iface.CataloguePath, target string) error {
		d, err := r.docWith(ctx, rw, p, target, times, &omitted, nil)
		if err != nil {
			return err
		}
		return w.add(ctx, d)
	}
	add := func(p iface.CataloguePath, target string) error { return addWith(r.rw, p, target) }
	vd, err := r.doc(ctx, at(iface.CatalogueVersion), vt, times, &omitted)
	if err != nil || vd == nil {
		return nil, err
	}
	// The documentation of a version travels only while docs is on and a repository that holds it has a public wiki (R-BAS-124):
	// the main installation's anonymous answer already holds none for a wiki that is not public, and the builder asks the public set
	// again, so a level the answers have not caught up with yet builds none either.
	wiki := r.reg.Docs && r.publicWiki(vd.body, repos)
	if !wiki {
		vd.body = withoutWiki(vd.body)
	}
	if wiki {
		rw := r.rw
		if f.Name == "huggingface" {
			rw.ModelCards = f.ProtocolBasePath // a model card's images are files of its commit (Q-BAS-568)
		}
		if err := addWith(rw, at(iface.CatalogueReadme), vt+"/readme"); err != nil {
			return nil, err
		}
	}
	unread, err := r.findings(ctx, w, at(iface.CatalogueVulnerabilities), vt+"/vulnerabilities", times, &omitted)
	if err != nil {
		return nil, err
	}
	if err := add(at(iface.CatalogueSignatures), vt+"/signatures"); err != nil {
		return nil, err
	}
	if f.Name == "deb" || slices.Contains([]string{"rpm", "apk", "conda"}, f.Name) && mayRunScripts(vd.body) {
		left, err := r.contents(ctx, w, f.Name, at(iface.CatalogueContents), vt, times, &omitted)
		if err != nil {
			return nil, err
		}
		if left && runsScripts(vd.body) {
			omitted = append(omitted, scriptsMember)
		}
	}
	// The tree is asked for only where the version announces it (Q-BAS-574): metadata.docs is the main installation's answer of the
	// same resolution the tree's operation runs, so a version without it would answer 404 (npm, NuGet, Hugging Face, an Ansible role without entry points).
	if wiki && announcesDocs(vd.body) {
		if err := r.docs(ctx, w, e, version, vt, times, &omitted); err != nil {
			return nil, err
		}
	}
	holders, asked := r.holders(vd.body, repos), commandOf(e, vd.body)
	for _, h := range holders {
		if err := r.setups(ctx, w, h, f, e, version, asked); err != nil {
			return nil, err
		}
	}
	state := map[string]any{"times": times}
	if len(omitted) > 0 {
		state["omitted"] = omitted
	}
	if unread {
		state[unreadMember] = []iface.CatalogueKind{iface.CatalogueVulnerabilities}
	}
	sb, err := json.Marshal(state)
	if err != nil {
		return nil, err
	}
	if err := w.add(ctx, &rendered{path: at(iface.CatalogueVersionState).String(), body: sb}); err != nil {
		return nil, err
	}
	return holders, w.add(ctx, vd)
}

// findings renders a version's open findings, a part of its page (pieces.lose): unread is true where they could not be read, or where the
// ones of the versions before could not so that they are not asked for (pieces.spent). Another failure than the read's is answered.
func (r *run) findings(ctx context.Context, w *pieces, path iface.CataloguePath, target string, times map[string]any, omitted *[]string) (unread bool, _ error) {
	if w.spent() {
		w.without = append(w.without, path.String())
		return true, nil
	}
	d, err := r.doc(ctx, path, target, times, omitted)
	if lost, err := w.lose(ctx, path, err); err != nil || lost {
		return lost, err
	}
	return false, w.add(ctx, d)
}

// contents renders a package's contents: of a Debian package the whole kept file list and the scripts of its package file always, the changelog and the
// copyright only while the documentation is on (the plan's section C); of an RPM, an Alpine or a Conda package, whose contents the main
// installation does not read, the scripts alone. The scripts are the member scripts, the main installation's answer of the first package file (api-and-ui.md
// R-UI-221); above the bound of a document, alone, with the file list or with one that does not fit itself, they are left out, which
// left reports.
func (r *run) contents(ctx context.Context, w *pieces, format string, p iface.CataloguePath, vt string, times map[string]any, omitted *[]string) (left bool, err error) {
	d := &rendered{path: p.String(), body: []byte("{}")}
	if format == "deb" {
		before := len(*omitted)
		if d, err = r.debContents(ctx, p, vt+"/contents", times, omitted); err != nil || d == nil {
			return len(*omitted) > before, err
		}
	}
	rw := r.rw
	rw.At = "/" + scriptsMember
	var above []string
	scripts, err := r.docWith(ctx, rw, p, vt+"/scripts", nil, &above, nil)
	left = len(above) > 0
	if err != nil || scripts == nil && format != "deb" {
		return left, err
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(d.body, &m) == nil {
		if !r.reg.Docs {
			for _, k := range []string{"changelog", "changelogFile", "changelogTruncated", "copyright", "copyrightTruncated"} {
				delete(m, k)
			}
		}
		if scripts != nil && len(d.body)+len(scripts.body)+len(`,"scripts":`) > r.b.o.DocumentBytes {
			left, scripts = true, nil
		}
		if scripts != nil {
			m[scriptsMember] = scripts.body
		}
		if b, err := json.Marshal(m); err == nil {
			d.body = b
		}
	}
	return left, w.add(ctx, d)
}

// debContents renders the contents of a Debian package file with every file the main installation keeps of its list, which the Bastion's
// page filters and continues in the browser (Q-BAS-151330). The operation answers at most contentsPage files a read: a longer list is read
// in pages and joined, the changelog and the copyright file with the first page alone. Where the pages are not of one reading of one
// package file the reading starts once more; after that the package's render fails.
func (r *run) debContents(ctx context.Context, p iface.CataloguePath, target string, times map[string]any, omitted *[]string) (*rendered, error) {
	for range 2 {
		a, ok, err := r.rd.get(ctx, withQuery(target, "limit", strconv.Itoa(contentsPage)))
		if err != nil || !ok {
			return nil, err
		}
		whole, err := r.joinFiles(ctx, target, &a)
		if err != nil {
			return nil, err
		}
		if whole {
			return r.docOf(a, r.rw, p, target, times, omitted, nil)
		}
	}
	return nil, errRender{target: target, status: http.StatusOK, unreadable: true, detail: "the package file was read again between the pages of its files"}
}

// fileHead is what two pages of one reading of a package file have in common.
type fileHead struct {
	Repository   string `json:"repository"`
	Architecture string `json:"architecture"`
	ReadAt       string `json:"readAt"`
}

// filePage is a page of a package file's list as the main installation answers it.
type filePage struct {
	fileHead
	Files *struct {
		Total int               `json:"total"`
		Kept  int               `json:"kept"`
		Items []json.RawMessage `json:"items"`
	} `json:"files"`
}

// joinFiles puts the pages after the first into a, the first page of a package file's contents; false when one is not of a's reading. An
// answer without a list (a file not read yet) stays as it is.
func (r *run) joinFiles(ctx context.Context, target string, a *Answer) (bool, error) {
	var first filePage
	if err := json.Unmarshal(a.Body, &first); err != nil {
		return false, unreadable(target, *a, err)
	}
	if first.Files == nil || len(first.Files.Items) >= first.Files.Kept {
		return true, nil
	}
	items := first.Files.Items
	for len(items) < first.Files.Kept {
		var next filePage
		at := withQuery(withQuery(target, "limit", strconv.Itoa(contentsPage)), "offset", strconv.Itoa(len(items)))
		_, ok, err := r.rd.json(ctx, withQuery(at, "texts", "false"), &next)
		if err != nil {
			return false, err
		}
		if !ok || next.fileHead != first.fileHead || next.Files == nil || next.Files.Total != first.Files.Total || len(next.Files.Items) == 0 {
			return false, nil
		}
		items = append(items, next.Files.Items...)
	}
	var doc, files map[string]json.RawMessage
	if err := json.Unmarshal(a.Body, &doc); err != nil {
		return false, err
	}
	if err := json.Unmarshal(doc["files"], &files); err != nil {
		return false, err
	}
	var err error
	if files["items"], err = json.Marshal(items); err != nil {
		return false, err
	}
	if doc["files"], err = json.Marshal(files); err != nil {
		return false, err
	}
	a.Body, err = json.Marshal(doc)
	return err == nil, err
}

// mayRunScripts reports whether a version's document says that it runs something, or that this is not known: a page asks for no script of
// a version that runs nothing.
func mayRunScripts(version []byte) bool {
	var v struct {
		Runs []json.RawMessage `json:"runs"`
	}
	return json.Unmarshal(version, &v) != nil || v.Runs == nil || len(v.Runs) > 0
}

// runsScripts reports whether a version's document says that it runs something: only then are its scripts named as left out.
func runsScripts(version []byte) bool {
	var v struct {
		Runs []json.RawMessage `json:"runs"`
	}
	return json.Unmarshal(version, &v) == nil && len(v.Runs) > 0
}

// docs renders a version's documentation tree after every entry that has documentation and every file of it (the README and the
// Markdown files of docs/, and the changelog).
func (r *run) docs(ctx context.Context, w *pieces, e entry, version, vt string, times map[string]any, omitted *[]string) error {
	tp := iface.CataloguePath{Kind: iface.CatalogueDocs, Package: e.ID, Version: version}
	d, err := r.doc(ctx, tp, vt+"/docs", times, omitted)
	if err != nil || d == nil {
		return err
	}
	if err := r.searchWords(ctx, e, version, d); err != nil {
		return err
	}
	var tree struct {
		Groups []struct {
			Types []struct {
				Entries []struct {
					Type    string `json:"type"`
					Name    string `json:"name"`
					HasDocs bool   `json:"hasDocs"`
				} `json:"entries"`
			} `json:"types"`
		} `json:"groups"`
		Files []struct {
			Name string `json:"name"`
		} `json:"files"`
		Changelog json.RawMessage `json:"changelog"`
	}
	if json.Unmarshal(d.body, &tree) != nil {
		return w.add(ctx, d) // a tree of another shape names no entry and no file: the tree alone is kept
	}
	for _, g := range tree.Groups {
		for _, t := range g.Types {
			for _, en := range t.Entries {
				if !en.HasDocs {
					continue
				}
				p := iface.CataloguePath{Kind: iface.CatalogueDocEntry, Package: e.ID, Version: version, EntryType: en.Type, EntryName: en.Name}
				if _, err := iface.ParseCataloguePath(p.String()); err != nil {
					continue // a name the grammar does not admit has no path
				}
				x, err := r.doc(ctx, p, vt+"/docs/entries/"+esc(en.Type)+"/"+esc(en.Name), times, omitted)
				if err != nil {
					return err
				}
				if err := w.add(ctx, x); err != nil {
					return err
				}
			}
		}
	}
	files := make([]string, 0, len(tree.Files)+1)
	for _, f := range tree.Files {
		files = append(files, f.Name)
	}
	if len(tree.Changelog) > 0 && string(tree.Changelog) != "null" {
		files = append(files, "changelog")
	}
	for _, name := range files {
		p := iface.CataloguePath{Kind: iface.CatalogueDocFile, Package: e.ID, Version: version, File: name}
		if _, err := iface.ParseCataloguePath(p.String()); err != nil {
			continue
		}
		x, err := r.doc(ctx, p, vt+"/docs/files/"+esc(name), times, omitted)
		if err != nil {
			return err
		}
		if err := w.add(ctx, x); err != nil {
			return err
		}
	}
	return w.add(ctx, d)
}

// versionDocs renders the unit of a Terraform version's documentation (Q-BAS-586): the version's document is read for what it announces
// and which repositories hold it, and nothing else of the package. None for a version the anonymous caller does not read, and none while
// no repository of the public set that holds it has a public wiki (R-BAS-124), the rule of the version's README.
func (r *run) versionDocs(ctx context.Context, w *pieces, e entry, version string, repos []repo) error {
	vt := "/api/v1/packages/" + esc(e.ID) + "/versions/" + esc(version)
	a, ok, err := r.rd.get(ctx, vt)
	if err != nil || !ok || !r.publicWiki(a.Body, repos) {
		return err
	}
	var omitted []string
	if err := r.terraformDocs(ctx, w, e, version, vt, a.Body, &omitted); err != nil {
		return err
	}
	if len(omitted) > 0 {
		r.b.o.Log.Warn("a page of a Terraform version's documentation is above the catalogue's bound and is left out", "bastion", r.reg.Name,
			"package", e.ID, "version", version, "kinds", omitted)
	}
	return nil
}

// terraformDocs renders a Terraform version's documentation (Q-BAS-584): the provider's index (formats/terraform.md R-TF-023) and every
// page it lists, before it, where the version announces metadata.providerDocs, and every submodule and example metadata.moduleDocs names (R-TF-022).
// The index keeps its builtAt, which moves only with the set and so with the unit's fingerprint: the unit has no state of its own. A
// name the grammar does not admit has no path.
func (r *run) terraformDocs(ctx context.Context, w *pieces, e entry, version, vt string, versionDoc []byte, omitted *[]string) error {
	var vd struct {
		Metadata struct {
			ProviderDocs json.RawMessage `json:"providerDocs"`
			ModuleDocs   struct {
				Views []struct {
					Path string `json:"path"`
				} `json:"views"`
			} `json:"moduleDocs"`
		} `json:"metadata"`
	}
	if json.Unmarshal(versionDoc, &vd) != nil {
		return nil //nolint:nilerr // a version of another shape announces no documentation
	}
	read := func(p iface.CataloguePath, target string) (*rendered, error) {
		if _, err := iface.ParseCataloguePath(p.String()); err != nil {
			return nil, nil //nolint:nilerr // a name the grammar does not admit has no path
		}
		return r.docKeeping(ctx, p, target, nil, omitted, func(ptr string) bool { return ptr == "/builtAt" })
	}
	add := func(p iface.CataloguePath, target string) error {
		d, err := read(p, target)
		if err != nil {
			return err
		}
		return w.add(ctx, d)
	}
	for _, v := range vd.Metadata.ModuleDocs.Views {
		kind, name, _ := strings.Cut(v.Path, "/")
		p := iface.CataloguePath{Kind: iface.CatalogueModuleView, Package: e.ID, Version: version, EntryType: kind, EntryName: name}
		if err := add(p, vt+"/module-views/"+esc(kind)+"/"+esc(name)); err != nil {
			return err
		}
	}
	if len(vd.Metadata.ProviderDocs) == 0 || vd.Metadata.ProviderDocs[0] != '{' {
		return nil
	}
	idx, err := read(iface.CataloguePath{Kind: iface.CatalogueProviderDocs, Package: e.ID, Version: version}, vt+"/provider-docs")
	if err != nil || idx == nil {
		return err
	}
	var index struct {
		Groups []struct {
			Kind          string `json:"kind"`
			Subcategories []struct {
				Entries []struct {
					Slug string `json:"slug"`
				} `json:"entries"`
			} `json:"subcategories"`
		} `json:"groups"`
	}
	if json.Unmarshal(idx.body, &index) != nil {
		return w.add(ctx, idx) // an index of another shape names no page: the index alone is kept
	}
	for _, g := range index.Groups {
		for _, sub := range g.Subcategories {
			for _, en := range sub.Entries {
				p := iface.CataloguePath{Kind: iface.CatalogueProviderDocPage, Package: e.ID, Version: version, EntryType: g.Kind, EntryName: en.Slug}
				if err := add(p, vt+"/provider-docs/"+esc(g.Kind)+"/"+esc(en.Slug)); err != nil {
					return err
				}
			}
		}
	}
	return w.add(ctx, idx)
}

// publicWiki reports whether a repository of the public set that holds the version (the version's repositories) has a public wiki
// (R-BAS-124, R-AUTHZ-034).
func (r *run) publicWiki(versionDoc []byte, repos []repo) bool {
	var vd struct {
		Repositories []struct {
			Key string `json:"key"`
		} `json:"repositories"`
	}
	if json.Unmarshal(versionDoc, &vd) != nil {
		return false
	}
	for _, h := range vd.Repositories {
		for _, rp := range repos {
			if rp.wiki && (rp.name() == h.Key || rp.key == h.Key) {
				return true
			}
		}
	}
	return false
}

// announcesDocs reports whether a version's document announces its documentation tree: metadata.docs, which the main installation
// gives a version whose GET …/docs answers (R-ANS-036, Q-API-263) and the views choose their Documentation tab by.
func announcesDocs(versionDoc []byte) bool {
	var vd struct {
		Metadata struct {
			Docs json.RawMessage `json:"docs"`
		} `json:"metadata"`
	}
	return json.Unmarshal(versionDoc, &vd) == nil && len(vd.Metadata.Docs) > 0 && vd.Metadata.Docs[0] == '{'
}

// withoutWiki takes the wiki members out of a version's document (R-AUTHZ-034's answer to a caller who may not read the wiki):
// hasReadme is false, and metadata.docs (the announcement of an Ansible collection's documentation), metadata.providerDocs (a Terraform
// provider's) and metadata.moduleDocs (what a Terraform module documents beside its README) are absent. A document of another shape is
// kept as it is.
func withoutWiki(body []byte) []byte {
	var m map[string]any
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	if dec.Decode(&m) != nil {
		return body
	}
	if _, ok := m["hasReadme"]; ok {
		m["hasReadme"] = false
	}
	if md, ok := m["metadata"].(map[string]any); ok {
		for _, k := range []string{"docs", "providerDocs", "moduleDocs"} {
			delete(md, k)
		}
	}
	b, err := json.Marshal(m)
	if err != nil {
		return body
	}
	return b
}

// searchWords gives every entry of a documentation tree the words of its search vector at the main installation (R-BAS-124,
// TreeWithSearchWords). A tree the words would take above the bound of a document is kept without them, and its search finds by the
// names alone.
func (r *run) searchWords(ctx context.Context, e entry, version string, d *rendered) error {
	var head struct {
		Repository string `json:"repository"`
	}
	if err := json.Unmarshal(d.body, &head); err != nil || head.Repository == "" {
		return nil //nolint:nilerr // a tree of another shape names no repository: it is kept without words
	}
	words, err := r.b.o.Store.DocSearchWords(ctx, head.Repository, e.stored(), version)
	if err != nil || len(words) == 0 {
		return err
	}
	b, err := TreeWithSearchWords(d.body, words)
	if err != nil {
		return err
	}
	if len(b) > r.b.o.DocumentBytes {
		r.b.o.Log.Warn("a documentation tree is above the bound of a document with its search words; it is kept without them",
			"bastion", r.reg.Name, "package", e.ID, "version", version)
		return nil
	}
	d.body = b
	return nil
}

// TreeWithSearchWords gives every entry of a documentation tree (formats/ansible.md R-ANS-036's answer) the member searchWords: the
// lexemes of its search vector at the main installation, by "<type>/<name>", which the main installation's search matches the prefix
// of a term against, as SearchWords writes them (R-BAS-124). The member is the catalogue's alone: the main installation's answer has
// none. A tree of another shape is answered as it is.
func TreeWithSearchWords(tree []byte, words map[string][]string) ([]byte, error) {
	var m map[string]any
	dec := json.NewDecoder(bytes.NewReader(tree))
	dec.UseNumber()
	if err := dec.Decode(&m); err != nil {
		return tree, nil //nolint:nilerr // a tree of another shape is kept as it is
	}
	groups, _ := m["groups"].([]any)
	for _, g := range groups {
		gm, _ := g.(map[string]any)
		types, _ := gm["types"].([]any)
		for _, t := range types {
			tm, _ := t.(map[string]any)
			entries, _ := tm["entries"].([]any)
			for _, x := range entries {
				en, ok := x.(map[string]any)
				if !ok {
					continue
				}
				typ, _ := en["type"].(string)
				name, _ := en["name"].(string)
				en["searchWords"] = SearchWords(words[typ+"/"+name])
			}
		}
	}
	return json.Marshal(m)
}

// SearchWords are the words of an entry's search vector as the catalogue keeps them (R-BAS-124): folded (textfold.Fold, ha-and-helm.md
// Q-HA-511), each once, without a word that begins another, sorted, joined by a space.
func SearchWords(lexemes []string) string {
	seen := map[string]bool{}
	var list []string
	for _, w := range lexemes {
		w = textfold.Fold(strings.TrimSpace(w))
		if w == "" || seen[w] {
			continue
		}
		seen[w] = true
		list = append(list, w)
	}
	sort.Strings(list)
	out := list[:0]
	for i, w := range list {
		// Sorted, a word that begins another stands right before the first of the words it begins.
		if i+1 < len(list) && strings.HasPrefix(list[i+1], w) {
			continue
		}
		out = append(out, w)
	}
	return strings.Join(out, " ")
}

// holders are the repositories of the public set that hold a version, in the version's order: every repository its document names
// that the public set holds, each once.
func (r *run) holders(versionDoc []byte, repos []repo) []repo {
	var vd struct {
		Repositories []struct {
			Key string `json:"key"`
		} `json:"repositories"`
	}
	if json.Unmarshal(versionDoc, &vd) != nil {
		return nil // a version of another shape names no repository: it has no set-up
	}
	var out []repo
	for _, h := range vd.Repositories {
		for _, rp := range repos {
			if (rp.name() == h.Key || rp.key == h.Key) && !slices.ContainsFunc(out, func(x repo) bool { return x.name() == rp.name() }) {
				out = append(out, rp)
				break
			}
		}
	}
	return out
}

// command is how a version's page asks for its client set-up: the name the clients install the package by and the kind of package.
type command struct{ name, kind string }

// datasetPrefix begins the package name of a Hugging Face dataset, whose clients know it by its Hub ID with the kind dataset
// (formats/huggingface.md Q-HF-152).
const datasetPrefix = "datasets/"

// commandOf reads a version's command from its document, as the web application's versionCommandFacts does
// (web/src/app/views/packages/version-command.ts): an Ansible role by its package, a dataset by its Hub ID, every other package by its
// name, with the kind its metadata names (formats.SetupTemplate.Kind).
func commandOf(e entry, versionDoc []byte) command {
	out := command{name: e.Name}
	var v struct {
		Metadata map[string]json.RawMessage `json:"metadata"`
	}
	if json.Unmarshal(versionDoc, &v) == nil {
		if json.Unmarshal(v.Metadata["kind"], &out.kind) != nil {
			out.kind = "" // no kind, or one that is no text
		}
		var role struct {
			PackageName string `json:"packageName"`
		}
		if e.Format == "ansible" && json.Unmarshal(v.Metadata["role"], &role) == nil && role.PackageName != "" {
			out.name = role.PackageName
		}
	}
	if id, ok := strings.CutPrefix(e.Name, datasetPrefix); ok && e.Format == "huggingface" {
		out.name, out.kind = id, cmp.Or(out.kind, "dataset")
	}
	return out
}

// setups renders the set-up of every client of the format for a package in one repository that holds it: for its version, or without
// one for an empty version (the pull by digest, R-BAS-130). Every public holder has its set-up (Q-BAS-502), so the command through any
// repository a page offers finds its document; a repository the main installation answers no set-up for has none. asked is the package as the
// page's command names it.
func (r *run) setups(ctx context.Context, w *pieces, holder repo, f format, e entry, version string, asked command) error {
	for _, c := range f.Clients {
		p := iface.CataloguePath{Kind: iface.CatalogueSetup, Project: holder.project, Repository: holder.key, Client: c.ID, SetupPackage: e.ID, SetupVersion: version}
		target := "/api/v1/projects/" + esc(holder.project) + "/repositories/" + esc(holder.key) + "/client-setup?credentials=none&bastion=" +
			url.QueryEscape(r.reg.Name) + "&client=" + url.QueryEscape(c.ID) + "&package=" + url.QueryEscape(asked.name)
		if version != "" {
			target += "&version=" + url.QueryEscape(version)
		}
		if asked.kind != "" {
			target += "&kind=" + url.QueryEscape(asked.kind)
		}
		var none []string
		d, err := r.doc(ctx, p, target, nil, &none)
		if err != nil {
			return err
		}
		if err := w.add(ctx, d); err != nil {
			return err
		}
	}
	return nil
}

// files renders a generic repository: every folder's listing, each row with its check's time and set (PrepareList), and with whole
// every file's description, a signed file's report of its signatures and its set-up per client; without it (renderLists) the
// listings and the description of each file whose check moved against its row in its folder's kept listing. A file whose path the grammar does not admit (a control character,
// invalid UTF-8) has no path and is left out (R-BAS-103).
func (r *run) files(ctx context.Context, w *pieces, rp repo, whole bool) error {
	at := "/api/v1/projects/" + esc(rp.project) + "/repositories/" + esc(rp.key)
	f := r.formats[rp.format]
	folders := []string{""}
	for len(folders) > 0 {
		folder := folders[0]
		folders = folders[1:]
		fp := iface.CataloguePath{Kind: iface.CatalogueFolder, Project: rp.project, Repository: rp.key, File: folder}
		if _, err := iface.ParseCataloguePath(fp.String()); err != nil {
			continue
		}
		doc := r.listDoc(w, fp)
		var files, below []string
		checks := map[string]string{} // without whole: each file's check as its row has it now
		ok, err := r.rd.list(ctx, withQuery(at+"/children", "path", folder), listPage, func(rows []json.RawMessage) error {
			for _, raw := range rows {
				it, ok := folderRow(raw)
				switch path := childPath(folder, it.Path); {
				case !ok:
				case it.Kind == "folder":
					below = append(below, path)
				case whole:
					files = append(files, path)
				default:
					checks[path] = it.check()
				}
			}
			return doc.add(rows)
		})
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		if err := doc.close(); err != nil {
			return err
		}
		folders = append(folders, below...)
		if !whole {
			if files, err = r.movedFiles(ctx, fp.String(), folder, checks); err != nil {
				return err
			}
		}
		for _, path := range files {
			if whole {
				err = r.file(ctx, w, rp, f, at, path)
			} else {
				err = r.movedFile(ctx, w, rp, at, path)
			}
			if err != nil {
				return err
			}
		}
	}
	return nil
}

// movedFile renders the description of a file whose check moved.
func (r *run) movedFile(ctx context.Context, w *pieces, rp repo, at, path string) error {
	d, err := r.fileDescription(ctx, rp, at, path)
	if err != nil {
		return err
	}
	return w.add(ctx, d)
}

// row is an entry of a generic folder's listing as the builder reads it, as answered or as kept.
type row struct {
	Path    string `json:"path"`
	Kind    string `json:"kind"`
	Malware *struct {
		ScannedAt       *string `json:"scannedAt"`
		Database        *string `json:"database"`
		DatabaseBuiltAt *string `json:"databaseBuiltAt"`
	} `json:"malware"`
}

// folderRow reads one entry of a listing; false for one without a path.
func folderRow(raw []byte) (row, bool) {
	var it row
	return it, json.Unmarshal(raw, &it) == nil && it.Path != ""
}

// check is a row's malware check as one text, when, under which set and its date; "" without one.
func (it row) check() string {
	if it.Malware == nil {
		return ""
	}
	s := func(p *string) string {
		if p == nil {
			return "-"
		}
		return *p
	}
	return s(it.Malware.ScannedAt) + " " + s(it.Malware.Database) + " " + s(it.Malware.DatabaseBuiltAt)
}

// childPath is the path of a folder's entry below the repository's root, whether the listing names it whole or by its name.
func childPath(folder, p string) string {
	path := strings.Trim(p, "/")
	if folder != "" && !strings.HasPrefix(path, folder+"/") {
		path = folder + "/" + path
	}
	return path
}

// movedFiles are the files of checks, in path order, whose check is not the one their folder's kept listing, at path listing, has; a file that
// listing does not name, or one of a listing not kept, counts as moved.
func (r *run) movedFiles(ctx context.Context, listing, folder string, checks map[string]string) ([]string, error) {
	kept, err := r.kept(ctx, []string{listing})
	if err != nil {
		return nil, err
	}
	was := map[string]string{}
	var pg struct {
		Items []json.RawMessage `json:"items"`
	}
	if b, ok := kept[listing]; ok && json.Unmarshal(b, &pg) == nil {
		for _, raw := range pg.Items {
			if it, ok := folderRow(raw); ok && it.Kind != "folder" {
				was[childPath(folder, it.Path)] = it.check()
			}
		}
	}
	var moved []string
	for path, c := range checks {
		if w, ok := was[path]; !ok || w != c {
			moved = append(moved, path)
		}
	}
	sort.Strings(moved)
	return moved, nil
}

// fileCheckRE names the facts of a generic file's malware check in its description, which keeps them as its folder's row does: a file
// has no version and no state to put them back from (malware-scanning.md Q-MAL-133).
var fileCheckRE = regexp.MustCompile(`^/malware/(scannedAt|database|databaseBuiltAt)$`)

// fileDescription renders one generic file's description with its check's time and set; nil for a path the grammar does not admit
// (R-BAS-103) and for a file the main installation answers none for.
func (r *run) fileDescription(ctx context.Context, rp repo, at, path string) (*rendered, error) {
	p := iface.CataloguePath{Kind: iface.CatalogueFile, Project: rp.project, Repository: rp.key, File: path}
	if _, err := iface.ParseCataloguePath(p.String()); err != nil {
		return nil, nil //nolint:nilerr // a path the grammar does not admit has no document (R-BAS-103)
	}
	var none []string
	return r.docKeeping(ctx, p, withQuery(at+"/items", "path", path), nil, &none, fileCheckRE.MatchString)
}

// signed reports whether a badge state names a signature: every state but none (and the empty one of an answer without it), the
// verified ones, a signer no anchor knows, an invalid one, one not checked yet and one Quader does not read alike (R-SIG-009).
func signed(state string) bool { return state != "" && state != "none" }

// fileSignatures renders a signed generic file's report of its signatures (R-BAS-103): the main installation's anonymous answer of the
// file's signatures, its signers, the anchors that know them, what proves their time and where the file came from, through the strip
// (R-BAS-106), which takes out who uploaded it, an internal anchor's title and the time of every check. nil for a file the main
// installation answers none for.
func (r *run) fileSignatures(ctx context.Context, rp repo, at, path string) (*rendered, error) {
	var none []string
	p := iface.CataloguePath{Kind: iface.CatalogueFileSignatures, Project: rp.project, Repository: rp.key, File: path}
	return r.doc(ctx, p, withQuery(at+"/signatures", "path", path), nil, &none)
}

// file renders one generic file's description after its report of its signatures, while it is signed, and its set-up per client.
func (r *run) file(ctx context.Context, w *pieces, rp repo, f format, at, path string) error {
	d, err := r.fileDescription(ctx, rp, at, path)
	if err != nil || d == nil {
		return err
	}
	var item struct {
		Digests struct {
			SHA256 string `json:"sha256"`
		} `json:"digests"`
		Signatures *struct {
			State string `json:"state"`
		} `json:"signatures"`
	}
	_ = json.Unmarshal(d.body, &item)
	if item.Signatures != nil && signed(item.Signatures.State) {
		s, err := r.fileSignatures(ctx, rp, at, path)
		if err != nil {
			return err
		}
		if err := w.add(ctx, s); err != nil {
			return err
		}
	}
	var none []string
	for _, c := range f.Clients {
		sp := iface.CataloguePath{Kind: iface.CatalogueFileSetup, Project: rp.project, Repository: rp.key, Client: c.ID, File: path}
		target := at + "/client-setup?credentials=none&bastion=" + url.QueryEscape(r.reg.Name) + "&client=" + url.QueryEscape(c.ID) +
			"&path=" + url.QueryEscape(path)
		if item.Digests.SHA256 != "" {
			target += "&sha256=" + url.QueryEscape(item.Digests.SHA256)
		}
		x, err := r.doc(ctx, sp, target, nil, &none)
		if err != nil {
			return err
		}
		if err := w.add(ctx, x); err != nil {
			return err
		}
	}
	return w.add(ctx, d)
}

// wholeRegistration renders the documents that belong to no package: the signature objects the units name, the set-up of every public
// repository per client of its format, the formats (FormatsDocument), the anchors to verify signatures offline, and the index of every
// project and repository (R-BAS-130), which global holds as it holds the index of all packages. One that cannot be read holds back no other
// (unread).
func (r *run) wholeRegistration(ctx context.Context, global *pieces, repos []repo, refs map[string][]string) error {
	var none []string
	add := func(p iface.CataloguePath, target string) error {
		at := p.String()
		stay := func() { global.seen[at] = true }
		if global.spent() {
			r.stays(global, errUntried{}, at, stay)
			return nil
		}
		d, err := r.doc(ctx, p, target, nil, &none)
		if err != nil {
			return r.unread(ctx, global, err, at, stay)
		}
		global.inARow = 0
		return global.add(ctx, d)
	}
	objects := map[string]bool{}
	for _, list := range refs {
		for _, o := range list {
			objects[o] = true
		}
	}
	for _, o := range slices.Sorted(maps.Keys(objects)) {
		if err := add(iface.CataloguePath{Kind: iface.CatalogueSignatureObject, SHA256: o}, "/api/v1/signatures/objects/"+o); err != nil {
			return err
		}
	}
	for _, rp := range repos {
		for _, c := range r.formats[rp.format].Clients {
			target := "/api/v1/projects/" + esc(rp.project) + "/repositories/" + esc(rp.key) + "/client-setup?credentials=none&bastion=" +
				url.QueryEscape(r.reg.Name) + "&client=" + url.QueryEscape(c.ID)
			if err := add(iface.CataloguePath{Kind: iface.CatalogueSetup, Project: rp.project, Repository: rp.key, Client: c.ID}, target); err != nil {
				return err
			}
		}
	}
	if err := global.add(ctx, &rendered{path: iface.CataloguePath{Kind: iface.CatalogueFormats}.String(), body: r.formatsDoc}); err != nil {
		return err
	}
	if err := add(iface.CataloguePath{Kind: iface.CatalogueTrustedRoot}, "/api/v1/signing/trusted-root.json"); err != nil {
		return err
	}
	if err := add(iface.CataloguePath{Kind: iface.CatalogueChain}, "/api/v1/signing/chain.pem"); err != nil {
		return err
	}
	return r.scopedIndexes(ctx, global, repos)
}

// ownStep is when a document of the registration as a whole that could not be read is read again: no attempt is kept of it.
const ownStep = 15 * time.Minute

// stays leaves a document of the registration as a whole as the catalogue holds it, and notes err where it holds none.
func (r *run) stays(global *pieces, err error, at string, stay func()) {
	stay()
	if global.old[at] == "" {
		r.missing = errors.Join(r.missing, err)
	}
}

// unread takes the failure of a read of a document of the registration as a whole, the one at the path at: stay keeps what the catalogue
// holds of it, the run goes on, so that what is public no longer leaves the index, and the next one reads it again after ownStep. Where it
// holds none, the run fails once everything else is written, so that the public set does not name what has no document (Q-BAS-167280). The
// registration counts as one unit not rendered whole. Reads that pass the database's bound one after the other end the reads of their kind
// (pieces.spent). Any other failure is the run's and is answered.
func (r *run) unread(ctx context.Context, global *pieces, err error, at string, stay func()) error {
	var e errRender
	if ctx.Err() != nil || !errors.As(err, &e) {
		return err
	}
	r.stays(global, err, at, stay)
	reason := reasonOf(err)
	if global.inARow++; reason != ReasonDatabaseTimeout {
		global.inARow = 0
	}
	r.b.o.Log.Warn("a document of a Bastion's public catalogue that belongs to no package could not be read; the one of before stays",
		"bastion", r.reg.Name, "reason", reason, "target", e.target, "status", e.status, "code", e.code)
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.ownUnread {
		r.ownUnread = true
		r.rep.Failed++
		r.lose(reason)
	}
	r.due(r.b.o.Now().Add(ownStep))
	return nil
}

// writeGlobal keeps the documents of the registration as a whole, and the catalogue's state document (iface.CatalogueStateDocument)
// with the time of the last run that changed a document (R-BAS-103: the documents carry no time; the state does) and today's
// signatures of the malware scan (R-MAL-042, Q-BAS-490), and the base URL the documents were rendered on (R-BAS-135), which each
// Bastion replaces with its own. A run that changed no document keeps the state's time, so a run that changed neither a document nor
// the signatures writes nothing. Of a read that failed the state keeps what it said.
func (r *run) writeGlobal(ctx context.Context, global *pieces) error {
	statePath := iface.CataloguePath{Kind: iface.CatalogueState}.String()
	r.mu.Lock()
	changed := r.changed
	r.mu.Unlock()
	// The state's own row is no change of the catalogue.
	gone := slices.DeleteFunc(global.gone(), func(p string) bool { return p == statePath })
	changed = changed || len(global.piece)+len(global.held)+len(gone) > 0
	malware, malwareErr := r.malware(ctx)
	vulns, vulnsErr := r.vulnerabilityDatabase(ctx)
	for _, err := range []error{malwareErr, vulnsErr} {
		if err != nil {
			if err := r.unread(ctx, global, err, statePath, func() {}); err != nil {
				return err
			}
		}
	}
	state := iface.CatalogueStateDocument{
		BuiltAt: r.b.o.Now().UTC().Format(time.RFC3339), BaseURL: r.reg.BaseURL, Malware: malware, Vulnerabilities: vulns,
	}
	if (!changed || malwareErr != nil || vulnsErr != nil) && global.old[statePath] != "" {
		prev, err := r.state(ctx, statePath)
		if err != nil {
			return err
		}
		if prev == nil {
			prev = &iface.CatalogueStateDocument{}
		}
		if !changed && prev.BuiltAt != "" {
			state.BuiltAt = prev.BuiltAt
		}
		if malwareErr != nil {
			state.Malware = prev.Malware
		}
		if vulnsErr != nil {
			state.Vulnerabilities = prev.Vulnerabilities
		}
	}
	sb, err := json.Marshal(state)
	if err != nil {
		return err
	}
	// A document whose bytes are the kept ones is not written: a state that is the same is no change of the list.
	if err := global.hold(&rendered{path: statePath, body: sb}); err != nil {
		return err
	}
	if _, err := global.finish(ctx, []byte{}); err != nil {
		return err
	}
	return r.missing
}

// state reads the catalogue's state document as it is kept; nil when none is or it does not read, and it is written anew.
func (r *run) state(ctx context.Context, statePath string) (*iface.CatalogueStateDocument, error) {
	kept, err := r.kept(ctx, []string{statePath})
	if err != nil {
		return nil, err
	}
	var st iface.CatalogueStateDocument
	if b, ok := kept[statePath]; ok && json.Unmarshal(b, &st) == nil {
		return &st, nil
	}
	// A state that does not read is written anew.
	return nil, nil
}

// malwareSignatures is what the builder reads of GET /api/v1/malware/signatures (R-MAL-040): the members a Bastion shows. The
// answer's engine, the time of the set's import and whether it is stale stay at the main installation (W-36's B.15, Q-BAS-490).
type malwareSignatures struct {
	Version          *string `json:"version"`
	Daily            *int64  `json:"daily"`
	BuiltAt          *string `json:"builtAt"`
	Scanner          string  `json:"scanner"`
	CycleDays        float64 `json:"cycleDays"`
	OverdueAfterDays float64 `json:"overdueAfterDays"`
}

// malware reads today's signatures as the anonymous caller reads them (R-MAL-040, Q-MAL-132) for the catalogue's state (R-MAL-042):
// nil while the main installation answers none, a 503 while its scanning is off or a 401 where the anonymous caller is not admitted.
func (r *run) malware(ctx context.Context) (*iface.CatalogueMalware, error) {
	var s malwareSignatures
	ok, err := r.today(ctx, "/api/v1/malware/signatures", &s)
	if err != nil || !ok {
		return nil, err
	}
	m := iface.CatalogueMalware(s)
	return &m, nil
}

// vulnerabilityDatabase is what the builder reads of GET /api/v1/vulnerabilities/database (R-VULN-052): the members a Bastion shows.
// When the main installation last confirmed it and whether that is stale stay there (Q-BAS-490).
type vulnerabilityDatabase struct {
	Scanner string  `json:"scanner"`
	Digest  *string `json:"digest"`
	BuiltAt *string `json:"builtAt"`
}

// vulnerabilityDatabase reads today's vulnerability database of the image scanning as the anonymous caller reads it (R-VULN-052) for
// the catalogue's state: nil while the main installation answers none (a 503 while its image scanning is off).
func (r *run) vulnerabilityDatabase(ctx context.Context) (*iface.CatalogueVulnerabilityDatabase, error) {
	var d vulnerabilityDatabase
	ok, err := r.today(ctx, "/api/v1/vulnerabilities/database", &d)
	if err != nil || !ok {
		return nil, err
	}
	v := iface.CatalogueVulnerabilityDatabase(d)
	return &v, nil
}

// today reads one of the public answers of what the main installation checks with today into v; false for none: the 503 unavailable of a
// scanning that is off, a 404 or a 401 where the anonymous caller is not admitted. Another 503 is a read that failed.
func (r *run) today(ctx context.Context, target string, v any) (bool, error) {
	_, ok, err := r.rd.json(ctx, target, v)
	var e errRender
	if errors.As(err, &e) && e.status == http.StatusServiceUnavailable && e.code == errs.CodeUnavailable {
		return false, nil
	}
	return ok, err
}

// digest is the SHA-256 of the parts, each prefixed with its length.
func digest(parts ...string) []byte {
	h := sha256.New()
	for _, p := range parts {
		var n [8]byte
		binary.LittleEndian.PutUint64(n[:], uint64(len(p)))
		h.Write(n[:])
		h.Write([]byte(p))
	}
	return h.Sum(nil)
}

func boolText(b bool) string {
	if b {
		return "true"
	}
	return "false"
}
