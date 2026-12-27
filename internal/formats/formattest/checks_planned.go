package formattest

import (
	"context"
	"maps"
	"net/http"
	"slices"

	"github.com/guided-traffic/quader/internal/formats"
)

// PlannedFixture is what check 21 needs beside the content cases and the Remote fixture to serve every read of a virtual repository that
// plans its members itself (Resolver.Plan). A format whose own cases serve them all leaves it nil.
type PlannedFixture struct {
	// Seed prepares the virtual Host of every planned read after its member is seeded: a build the format's job makes, the generated
	// files the virtual repository itself holds. nil prepares nothing.
	Seed func(h *Host) error
	// Content are further reads through the virtual repository, for a route no content case serves there: Seed stores the state of the
	// member, whose name is it/main, and Remote makes it a remote repository.
	Content []ContentCase
	// Unserved lists the planned routes no read serves whole, with the reason. An entry for a route that is served fails.
	Unserved map[string]string
}

// plannedReads serves what check 21 serves of a repository once more through a virtual repository over it (virtualOf), whose handlers
// plan the members themselves (R-REPO-019), and compares it as a content case is. nil for a format without the virtual class.
type plannedReads struct {
	r  *run
	fx PlannedFixture
	// options are the fixture's options of the virtual Host: every read takes a copy.
	options HostOptions
	// served are the routes a read was served whole on.
	served map[string]bool
}

func (r *run) plannedReads() *plannedReads {
	if !r.supports(formats.Virtual) {
		return nil
	}
	p := &plannedReads{r: r, served: map[string]bool{}}
	if r.fx.Planned != nil {
		p.fx = *r.fx.Planned
	}
	if r.fx.Host != nil {
		p.options = r.fx.Host()
	}
	return p
}

// serve serves the case through a virtual repository over member. An answer of 400 or more compares nothing.
func (p *plannedReads) serve(kind string, c ContentCase, method string, member *Host) {
	if p == nil {
		return
	}
	h := p.r.virtualOf(p.options, member)
	if p.fx.Seed != nil {
		if err := p.fx.Seed(h); err != nil {
			p.r.failf("%s: the seed of the Planned fixture fails: %v", CheckPackageShape, err)
			return
		}
	}
	if ok, _ := p.r.comparePackageReader(kind+" through a virtual repository", c, method, h, nil, false); !ok {
		return
	}
	if rq, err := h.NewRequest(context.Background(), method, c.Path, nil); err == nil {
		p.served[rq.Route.Name] = true
	}
}

// plannedShapes is check 21 over the reads of the Planned fixture. Every kept GET route whose handler plans its members must have been
// served whole by one of them, a content case or a Remote document, or stand in PlannedFixture.Unserved.
func (r *run) plannedShapes(through *plannedReads) {
	if through == nil {
		return
	}
	for _, c := range through.fx.Content {
		if method, ok := readMethod(c); ok {
			if member := r.contentHost(c, false, nil); r.seedMember(c, member) {
				through.serve("planned read", c, method, member)
			}
		}
	}
	planned := r.plannedRoutes()
	for _, name := range planned {
		why, listed := through.fx.Unserved[name]
		switch {
		case !through.served[name] && why == "":
			r.failf("%s: the handler of route %q plans the members of a virtual repository and no read was served whole through one, so the "+
				"check compared nothing of it: give the fixture a read in Planned.Content, or the reason in Planned.Unserved", CheckPackageShape, name)
		case through.served[name] && listed:
			r.failf("%s: Planned.Unserved names route %q, which a read serves through a virtual repository: remove the entry", CheckPackageShape, name)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(through.fx.Unserved)) {
		if !slices.Contains(planned, name) {
			r.failf("%s: Planned.Unserved names %q, no route whose handler plans the members of a virtual repository", CheckPackageShape, name)
		}
	}
}

// readMethod is the method of a case check 21 serves: a GET or HEAD below 400.
func readMethod(c ContentCase) (string, bool) {
	method := c.Method
	if method == "" {
		method = http.MethodGet
	}
	return method, (method == http.MethodGet || method == http.MethodHead) && c.Status < http.StatusBadRequest
}

// seedMember stores the seed of a planned read and OtherPackage in the member of its virtual repository.
func (r *run) seedMember(c ContentCase, member *Host) bool {
	seeds := []func(*Host) error{c.Seed}
	if r.fx.OtherPackage != nil {
		seeds = append(seeds, r.fx.OtherPackage.Seed)
	}
	for _, seed := range seeds {
		if seed == nil {
			continue
		}
		if err := seed(member); err != nil {
			r.failf("planned read %q: the seed of its member fails: %v", c.Name, err)
			return false
		}
	}
	return true
}

// plannedRoutes are the kept GET routes whose handler plans the members of a virtual repository for one of the route's examples.
func (r *run) plannedRoutes() []string {
	var out []string
	res := &planCounter{}
	h := r.hostWith(formats.Virtual, func(o *HostOptions) { o.Resolver = res })
	for _, rt := range r.f.Routes() {
		if rt.Method != http.MethodGet || !keptKind(rt.Kind) || !rt.ServesClass(formats.Virtual) {
			continue
		}
		for _, ex := range rt.Examples {
			res.planned = false
			if _, err := h.Serve(context.Background(), http.MethodGet, ex, nil, false); err == nil && res.planned {
				out = append(out, rt.Name)
				break
			}
		}
	}
	return out
}

// planCounter is a resolver whose members hold nothing, which notes that a handler planned them.
type planCounter struct {
	recordingResolver
	planned bool
}

// Plan implements formats.Resolver.
func (p *planCounter) Plan(ctx context.Context, rq *formats.Request, path formats.Path, info formats.PathInfo) (*formats.VirtualPlan, error) {
	p.planned = true
	return p.recordingResolver.Plan(ctx, rq, path, info)
}
