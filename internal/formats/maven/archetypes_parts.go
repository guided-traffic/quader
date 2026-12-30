package maven

import (
	"cmp"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/maven/archetypes"
	"github.com/guided-traffic/quader/internal/formats/maven2/layout"
	"github.com/guided-traffic/quader/internal/formats/searchguard"
	"github.com/guided-traffic/quader/internal/workmem"
)

// Where a catalogue's entries come from (R-MVN-4900): one part per repository, in the resolution order.
//
//	local   ─▶ the archetypes it holds
//	remote  ─▶ its upstream's catalogue (a document of the metadata period), where it can be had and the caller may fill the remote
//	           ─▶ else the archetypes it holds
//	virtual ─▶ a part per member of the plan, each version from the first member that lists it
//
// Every entry of every part passes fetchable: an entry stands for a POM and a JAR the same caller gets from the same address.

// archetypeSeenCost is what a version costs in the set of those listed: 16 bytes of its digest and the map around them, an estimate.
const archetypeSeenCost = 48

// errUpstreamPartLost says that an upstream's catalogue could not be read to its end in pass 1: its part now hands what its repository
// holds, and the pass starts again.
var errUpstreamPartLost = errors.New("maven: a stored catalogue could not be read")

// errArchetypesFull ends a pass at the most entries a merged catalogue lists.
var errArchetypesFull = errors.New("maven: the merged catalogue is full")

// archetypeParts are the parts of a repository's catalogue. failure is that of the first part whose upstream could not be asked; cut is
// true when the parts have more archetypes than a catalogue lists.
type archetypeParts struct {
	st      Store
	limits  archetypes.Limits
	parts   []*archetypePart
	plan    *formats.VirtualPlan // nil for a repository addressed directly
	failure error
	cut     bool
}

// archetypePart is what one repository contributes.
type archetypePart struct {
	// rq is the request made for the repository.
	rq *formats.Request
	// asked is the client's request, whose claims, pin rules and patterns may keep a name from the repository; nil for a local repository
	// addressed directly, whose own patterns PathsAllowed applies.
	asked *formats.Request
	// doc is the upstream's catalogue; nil for what the repository holds.
	doc *formats.RemoteDocument
	// all is true for a caller who reads everything in the repository on an endpoint without rules.
	all bool

	name string // the last name asked for, and whether it is kept away: a catalogue names an artifact's versions together
	away bool
}

// localArchetypes is the one part of a local repository.
func (f *Format) localArchetypes(ctx context.Context, rq *formats.Request) (*archetypeParts, error) {
	if _, err := archetypeReader(ctx, rq); err != nil {
		return nil, err
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return nil, err
	}
	return &archetypeParts{st: st, limits: f.archetypeLimits, parts: []*archetypePart{{rq: rq}}}, nil
}

// remoteArchetypes is the one part of a remote repository.
func (f *Format) remoteArchetypes(ctx context.Context, rq *formats.Request) (*archetypeParts, error) {
	all, err := archetypeReader(ctx, rq)
	if err != nil {
		return nil, err
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return nil, err
	}
	ps := &archetypeParts{st: st, limits: f.archetypeLimits}
	return ps, ps.addRemote(ctx, &archetypePart{rq: rq, asked: rq, all: all && !rq.Endpoint.Rules}, true)
}

// virtualArchetypes are the parts of a virtual repository. The read is decided on the repository, since the catalogue belongs to no package
// (archetypeReader), and each entry in the member it comes from.
func (f *Format) virtualArchetypes(ctx context.Context, rq *formats.Request) (*archetypeParts, error) {
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return nil, err
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return nil, err
	}
	ms, plan, err := f.planMembers(ctx, rq, archetypes.Name)
	if err != nil {
		return nil, err
	}
	ps := &archetypeParts{st: st, limits: f.archetypeLimits, plan: plan}
	for _, m := range ms {
		p := &archetypePart{rq: m.rq, asked: rq}
		if m.pm.Tier == formats.TierLocal {
			ps.parts = append(ps.parts, p)
			continue
		}
		if err := ps.addRemote(ctx, p, m.pm.MayFill); err != nil {
			return nil, err
		}
	}
	return ps, nil
}

// addRemote adds a remote repository's part: its upstream's catalogue, else what it holds. A caller who may not fill the remote gets what
// it holds even beside a stored catalogue, which names archetypes that caller is refused (R-AUTHZ-008).
func (ps *archetypeParts) addRemote(ctx context.Context, p *archetypePart, mayFill bool) error {
	ps.parts = append(ps.parts, p)
	rq, path := p.rq.WithRepositoryFill(), formats.Path{Path: archetypes.Name}
	if !mayFill || !rq.Host.Remote().MayAsk(ctx, rq, path) {
		return nil
	}
	doc, err := rq.Host.Remote().Metadata(ctx, rq, path, "")
	switch {
	case err == nil && !doc.Status.Negative:
		p.doc = doc
	case err == nil:
	case ctx.Err() != nil:
		return err
	case errs.IsMemberMiss(err) || isOffline(err):
	case errs.IsMemberFailure(err):
		ps.failure = cmp.Or(ps.failure, err)
	default:
		return err
	}
	return nil
}

// status is the answer's Cache-Status: the partial mark where something is left out (R-REPO-020), else that of a remote's document.
func (ps *archetypeParts) status() string {
	switch {
	case ps.failure != nil || ps.cut:
		return statusPartial
	case ps.plan == nil && ps.parts[0].doc != nil:
		return ps.parts[0].doc.Status.Header
	}
	return ""
}

// read is the catalogue's [archetypeSource]: the parts in order, each version from the first part that lists it, up to the most entries a
// catalogue has.
func (ps *archetypeParts) read(ctx context.Context, emit func(archetypes.Entry) error) error {
	m := workmem.NewMeter(ctx, archetypeStep)
	defer m.Release()
	seen := map[[16]byte]struct{}{}
	entries := 0
	for i, p := range ps.parts {
		var stop error // an error of this side of the read, which is no failure of the part
		take := func(e archetypes.Entry) error {
			if len(ps.parts) > 1 {
				sum := sha256.Sum256([]byte(e.GroupID + "\x00" + e.ArtifactID + "\x00" + e.Version))
				key := [16]byte(sum[:16])
				if _, ok := seen[key]; ok {
					return nil
				}
				if i < len(ps.parts)-1 { // nothing is compared with the last part
					if stop = m.Add(archetypeSeenCost); stop != nil {
						return stop
					}
					seen[key] = struct{}{}
				}
			}
			if entries >= ps.maxEntries() {
				stop = errArchetypesFull
				return stop
			}
			entries++
			stop = emit(e)
			return stop
		}
		var err error
		if p.doc == nil {
			err = p.held(ctx, ps.st, take)
		} else {
			err = p.upstream(ctx, ps.limits, take)
		}
		switch {
		case errors.Is(stop, errArchetypesFull):
			ps.cut = true
			return nil
		case err == nil:
		case stop == nil && ctx.Err() == nil && p.doc != nil && errs.IsMemberFailure(err):
			p.doc, ps.failure = nil, cmp.Or(ps.failure, err)
			return errUpstreamPartLost
		default:
			return err
		}
	}
	return nil
}

func (ps *archetypeParts) maxEntries() int { return cmp.Or(ps.limits.Entries, archetypes.MaxEntries) }

// upstream hands the entries of the upstream's catalogue that the caller can fetch to emit, in the upstream's order. An entry is its
// coordinates and its description, whatever else the upstream's carries; one whose coordinates name no file of the layout is left out.
func (p *archetypePart) upstream(ctx context.Context, l archetypes.Limits, emit func(archetypes.Entry) error) error {
	r, err := p.doc.Open(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }()
	batch := make([]archetype, 0, archetypePage)
	flush := func() error {
		as, err := p.fetchable(ctx, batch)
		if err != nil {
			return err
		}
		for _, a := range as {
			if err := emit(a.Entry); err != nil {
				return err
			}
		}
		batch = batch[:0]
		return nil
	}
	err = archetypes.Read(ctx, r, l, func(e archetypes.Entry) error {
		jar, pom, ok := archetypePaths(e)
		if !ok {
			return nil
		}
		e.Description = archetypeDescription(e.Description)
		if batch = append(batch, archetype{Entry: e, jar: jar, pom: pom}); len(batch) == archetypePage {
			return flush()
		}
		return nil
	})
	if err != nil {
		return err
	}
	return flush()
}

// archetypePaths are the paths of an entry's JAR and POM; ok is false for coordinates that name no file of the layout.
func archetypePaths(e archetypes.Entry) (jar, pom string, ok bool) {
	f := layout.File{Coordinates: layout.Coordinates{GroupID: e.GroupID, ArtifactID: e.ArtifactID, Version: e.Version}}
	pom = leadPOM(f)
	lp, err := layout.Parse(pom)
	f.Extension = "jar"
	return f.Path(), pom, err == nil && lp.Kind != layout.KindDocument && lp.File.Coordinates == f.Coordinates
}

// fetchable keeps the archetypes whose POM and JAR the client gets from the address it asked: of a kind of version a remote takes
// (R-MVN-005), of a name the claims, the pin rules, the patterns and the delivery rules leave to the repository (R-REPO-023), of a version
// the request's view lets through (formats.DocumentView: an endpoint's exposure, the delivery rules), and both files readable by the
// caller. It reuses as.
func (p *archetypePart) fetchable(ctx context.Context, as []archetype) ([]archetype, error) {
	view := formats.DocumentView(p.rq)
	out := as[:0]
	for _, a := range as {
		if p.rq.RepoRef().Class == formats.Remote && !settingsOf(p.rq.Repo.Config).takes(a.Version) {
			continue
		}
		away, err := p.keptAway(ctx, a.pkg())
		if err != nil {
			return nil, err
		}
		if away || view != nil && (!view.Package(a.pkg()) || !view.Version(a.pkg(), a.Version)) {
			continue
		}
		out = append(out, a)
	}
	if len(out) == 0 || p.doc != nil && p.all {
		return out, nil
	}
	paths := make([]string, 0, 2*len(out))
	for _, a := range out {
		paths = append(paths, a.jar, a.pom)
	}
	allowed, err := p.rq.Host.PathsAllowed(ctx, p.rq, formats.ActionRead, paths)
	if err != nil {
		return nil, err
	}
	i := -1
	return slices.DeleteFunc(out, func(archetype) bool { i++; return !allowed[2*i] || !allowed[2*i+1] }), nil
}

// keptAway reports whether the configuration in effect for the client's request keeps the package from the repository.
func (p *archetypePart) keptAway(ctx context.Context, pkg string) (bool, error) {
	if p.asked == nil || pkg == p.name {
		return p.away, nil
	}
	away, err := searchguard.KeepsPackage(ctx, p.asked, p.rq.RepoRef(), pkg)
	if err != nil {
		return false, err
	}
	p.name, p.away = pkg, away
	return away, nil
}

// checkArchetypes reads an upstream's catalogue before it is stored: one that does not read is refused and the stored one stays.
func (f *Format) checkArchetypes(ctx context.Context, r io.Reader) error {
	err := archetypes.Read(ctx, r, f.archetypeLimits, func(archetypes.Entry) error { return nil })
	if err == nil || ctx.Err() != nil {
		return err
	}
	detail := err.Error()
	e, ok := errs.As(err)
	if ok {
		detail = strings.TrimSuffix(e.Detail, ".")
	}
	if ok && e.Kind == errs.TooLarge {
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge, "Quader refused the upstream's "+archetypes.Name+": "+detail+".",
			errs.WithCause(err))
	}
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream's "+archetypes.Name+" is no archetype catalogue: "+detail+".", errs.WithCause(err))
}
