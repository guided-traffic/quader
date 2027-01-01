// Package rubygems is the format of RubyGems repositories (formats/rubygems.md R-GEMS-001 to R-GEMS-028): a repository is one gem source,
// the compact index Bundler and gem read (versions, info/<name>, names), the classic index gem install still needs (the three specs
// files and a version's .rz), the .gem files, and the push and yank of rubygems.org's API.
//
//	bundle install  ─▶ GET  <repo>/versions                              ─▶ one line per gem, rendered from the rows (R-GEMS-005)
//	                   GET  <repo>/info/<name>                           ─▶ one line per file of the gem (R-GEMS-005)
//	                   GET  <repo>/gems/<full>.gem                       ─▶ the stored item
//	gem install     ─▶ GET  <repo>/quick/Marshal.4.8/<full>.gemspec.rz   ─▶ Marshal of the kept specification (R-GEMS-006)
//	gem sources -a  ─▶ GET  <repo>/specs.4.8.gz (and two siblings)       ─▶ Marshal of the tuples, gzipped (R-GEMS-006)
//	gem push        ─▶ POST <repo>/api/v1/gems                           ─▶ the .gem read, checked and committed (R-GEMS-009)
//	gem yank        ─▶ DELETE <repo>/api/v1/gems/yank                    ─▶ the version leaves the index (R-GEMS-012)
//	gem signin, gem owner                                                ─▶ 403: the page to go to (R-GEMS-014)
//
// The leaves names, gemver, gemfile, marshal and index hold the rules of a name, a version, the .gem, the Marshal writer and the lines of
// the compact index. This package holds the routes, the push (push.go, deploy.go), the commit hook (hooks.go), the documents of a local
// repository (versions.go, info.go, specs.go, spec.go), every list's filter (filter.go) and the yank over the data port (store.go) that
// internal/formatdata/rubygems implements.
package rubygems

import (
	"context"
	"reflect"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemfile"
	"github.com/guided-traffic/quader/internal/formats/rubygems/names"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// ID is the format name (Q-GEMS-1).
const ID formats.ID = "rubygems"

// Layout is the name of the format's one layout: `gems/<full>.gem` beside the documents of the compact and the classic index (R-GEMS-002).
const Layout = "rubygems"

// mediaGem is the media type of a stored .gem, as rubygems.org serves it.
const mediaGem = "application/octet-stream"

// Format implements formats.Format for RubyGems repositories.
type Format struct {
	formats.Base
	routes []formats.Route
	// keptIndex is what the replica's rendition cache keeps at most of one document, 0 for nothing ([Format.SetKeptIndex]).
	keptIndex int
}

var _ formats.Format = (*Format)(nil)

// New creates the format.
func New() *Format {
	f := &Format{keptIndex: maxHeldBytes}
	f.routes = f.buildRoutes()
	return f
}

// SetKeptIndex tells the format, before it serves, how large a document the replica's rendition cache keeps, 0 for none. Replicas of one
// process share the format, so the value it has is not written again.
func (f *Format) SetKeptIndex(n int) {
	if f.keptIndex != n {
		f.keptIndex = n
	}
}

// KeptIndex is the value of [Format.SetKeptIndex].
func (f *Format) KeptIndex() int { return f.keptIndex }

// heldFiltered is what a request holds at most of a filtered versions or names with its checksum: no more than the cache keeps of it, so that
// no file is made to be held at every request (Q-GEMS-28260).
func (f *Format) heldFiltered() int { return min(maxHeldBytes, f.keptIndex) }

// Descriptor returns the catalog entry of R-GEMS-001 for the classes local, remote (remoteFacts) and virtual (virtualFacts).
func (f *Format) Descriptor() formats.Descriptor {
	d := formats.Descriptor{
		Facts: catalog.Facts{
			Bastion:          bastionFacts(),
			ID:               ID,
			DisplayName:      "RubyGems",
			Classes:          []formats.Class{formats.Local},
			Layout:           Layout,
			ProtocolBasePath: "/api/rubygems/{project}/{key}/",
			// Patterns, claims and rules act on the gem's name as written (R-GEMS-003, Q-GEMS-6).
			PatternSubject:  formats.SubjectName,
			PackageNames:    true,
			PriorityMembers: true,
			PinsAndClaims:   true,
			// A local gem keeps remotes away from its name: a push passes the ownership check with the name as the package (R-GEMS-019).
			OwnershipDefault: catalog.OwnershipEnforce,
		},
		ContractVersion: formats.ContractVersion,
		Names:           gemNames{},
		Fold:            &catalog.NameFold{Key: names.Fold}, // one spelling ignoring case (Q-GEMS-6)
		PropertyPrefix:  "gem.",
		MarksUnread:     true,
		Clients:         clients(), // Bundler installs a project's gems, gem installs, pushes and yanks (setup.go, R-GEMS-022)
		// Each platform's .gem is the whole version for its platform; the index documents, the .rz and the attestations kept beside a
		// .gem are no fetch (Q-GEMS-37).
		VersionFetch: formats.FetchAnyFile,
		DataPort:     reflect.TypeFor[Store](),
	}
	remoteFacts(&d)
	virtualFacts(&d)
	return d
}

// Routes returns the endpoint map of R-GEMS-002.
func (f *Format) Routes() []formats.Route { return f.routes }

// Match resolves a method and the escaped repository-relative path to one route (R-GEMS-002): a path outside the layout is 404, a method
// a route does not take 405 with Allow.
func (f *Format) Match(method, escapedPath string) (*formats.Route, formats.Params, error) {
	return formats.MatchRoutes(f.routes, method, escapedPath)
}

// IngestOptions gives a stored .gem its media type.
func (f *Format) IngestOptions(*formats.Request) formats.IngestOptions {
	return formats.IngestOptions{MediaType: mediaGem}
}

// limits are the bounds of an untrusted input of the format (R-ARCH-028).
func (f *Format) limits() untrusted.Limits {
	return untrusted.DefaultLimits().Tighten(f.Descriptor().Limits)
}

// Inspect reads the identity of a .gem that reached the repository by its path (R-GEMS-004): the gem must read, its path must be the one
// a push gives it (pushedName), and that path must read as the gem (names.ReadsBack). No route of the format reaches it: the
// push and the deploy through /files/ read the .gem themselves (push.go, deploy.go). A refusal is 422 content_refused.
func (f *Format) Inspect(ctx context.Context, in formats.InspectInput) (*formats.Inspection, error) {
	if !isGem(in.Path.Path) {
		return nil, errs.E(errs.Unprocessable, errs.CodeContentRefused, "The path "+in.Path.Path+" is no .gem of the layout gems/<full>.gem.")
	}
	body, err := in.Body.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = body.Close() }()
	g, err := gemfile.Read(ctx, body, in.Limits)
	if err != nil {
		return nil, contentRefused(err)
	}
	full := pushedName(g.Spec, g.SHA256, nil)
	if err := names.ReadsBack(full); err != nil {
		return nil, contentRefused(err)
	}
	// An address may be longer than the one a file is given first (pushedName).
	at, _ := names.ParseGemPath(in.Path.Path)
	longer := names.Address(full.Platform) && addresses(at.Platform, g.SHA256[:])
	if longer {
		full.Platform = at.Platform
	}
	if want := names.GemPath(full); want != in.Path.Path {
		return nil, errs.E(errs.Unprocessable, errs.CodeContentRefused, "The gem "+full.String()+" belongs at "+want+".")
	}
	return &formats.Inspection{Package: g.Spec.Name, Version: g.Spec.Version.String(), Properties: properties(g.Spec)}, nil
}

// contentRefused is the 422 content_refused of a refusal of the .gem's own; any other error passes through.
func contentRefused(err error) error {
	if e, ok := errs.As(err); ok && e.Kind == errs.Unprocessable {
		return errs.E(errs.Unprocessable, errs.CodeContentRefused, e.Detail, errs.WithCause(err))
	}
	return err
}

// The properties of every stored .gem, one a remote did not read included (hooks_remote.go).
const (
	propName    = "gem.name"
	propVersion = "gem.version"
)

// properties are a .gem's properties (R-GEMS-001) as its specification names them.
func properties(s gemfile.Spec) map[string]string {
	p := map[string]string{propName: s.Name, propVersion: s.Version.String(), "gem.platform": s.Platform}
	if !s.RequiredRuby.IsDefault() {
		p["gem.requiredRuby"] = s.RequiredRuby.Join(", ")
	}
	if len(s.Licenses) > 0 {
		p["gem.licenses"] = strings.Join(s.Licenses, ", ")
	}
	return p
}

// gemNames is the format's name rule (R-GEMS-003, Q-GEMS-6): a name is its own identity as written; a string that is no gem name is
// refused unless it holds a pattern character, which passes through.
type gemNames struct{}

func (gemNames) Normalize(name string) (string, bool) {
	if names.Valid(name) == nil || strings.ContainsAny(name, `*?[]{},!\`) {
		return name, true
	}
	return "", false
}
