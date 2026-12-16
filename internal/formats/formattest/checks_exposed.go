package formattest

import (
	"context"
	"net/http"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
)

// CheckExposedDocuments is check 35 (endpoints.md R-EP-018, H-295): a format whose exposure adapter narrows versions filters every
// document a client reads to learn a package's versions by the endpoint's view, on the local and on the remote class. The core calls no
// filter (Q-ARCH-257): a document handler that forgets the format's own filter names a version the endpoint hides. The check serves each
// document on an endpoint whose one rule hides one version of the package (HostOptions.Endpoint), whose view the Host also applies as the
// decision point's ceiling (Host.ceiling), and once on an endpoint without rules: with the rule, the answer is 200 and names no hidden
// version, and every other version it named without the rule it still names. The virtual class is not held here (H-295). The
// local documents are the Exposure fixture's (ExposureFixture.Documents) over the View fixture's seed, the remote ones the Delivery
// fixture's documents and listings over its upstream, the version Refused hidden. A format whose adapter narrows no versions passes with
// no documents, as check 29 passes it with no fixture. In process, bytes, milliseconds.
const CheckExposedDocuments Check = 35

// exposedEndpoint is the name of the kit's endpoint with rules, and its fingerprint.
const exposedEndpoint = "kit-exposure"

// hidingView is the view of an endpoint whose one rule hides the versions of a package: every package, and every version of them but
// those. It answers a tag as the decision point's view does (authz.ExposureView.Tag): a tag stays when the version it points to is
// exposed, for a format that reads tags from the view through an interface of its own (npm's dist-tags).
type hidingView struct {
	pkg    string
	hidden []string
}

func (v hidingView) Package(string) bool { return true }

func (v hidingView) Tag(name, _, version string) bool { return v.Version(name, version) }

func (v hidingView) Version(name, version string) bool {
	if name != v.pkg {
		return true
	}
	for _, h := range v.hidden {
		if version == h {
			return false
		}
	}
	return true
}

// exposedDocuments is check 35.
func (r *run) exposedDocuments() {
	x := r.f.Exposure()
	if x == nil || !x.Dimensions().Versions {
		if fx := r.fx.Exposure; fx != nil && (len(fx.Documents) > 0 || fx.Hidden != "") {
			r.failf("the Exposure fixture names documents and the format's exposure adapter narrows no versions: drop them, or declare Versions")
		}
		return
	}
	r.exposedLocal()
	r.exposedRemote()
}

// exposedLocal is check 35 over the local class: the View fixture's package seeded, the Exposure fixture's documents served with the
// version Hidden hidden.
func (r *run) exposedLocal() {
	if !r.supports(formats.Local) {
		return
	}
	fx, v := r.fx.Exposure, r.fx.View
	switch {
	case fx == nil || len(fx.Documents) == 0 || fx.Hidden == "":
		r.failf("the format's exposure rules narrow versions and the Exposure fixture names no Documents and no Hidden version: check 35 " +
			"cannot hold the local class's documents to the endpoint's view")
		return
	case v == nil || v.Seed == nil:
		r.failf("check 35 seeds the View fixture's package and the fixture has no View with a Seed")
		return
	}
	others := make([]string, 0, len(v.Versions))
	for _, ver := range v.Versions {
		if ver != fx.Hidden {
			others = append(others, ver)
		}
		if ver != fx.Hidden && strings.Contains(ver, fx.Hidden) {
			r.failf("the Exposure fixture's Hidden %q is part of the version %q: the check reads a document's body for it as text", fx.Hidden, ver)
			return
		}
	}
	if len(others) == len(v.Versions) {
		r.failf("the Exposure fixture's Hidden %q is no version of the View fixture's %v", fx.Hidden, v.Versions)
		return
	}
	set := exposedSet{class: formats.Local, pkg: v.Package, hidden: fx.Hidden, others: others, seed: v.Seed}
	r.exposedSet(set, fx.Documents)
}

// exposedRemote is check 35 over the remote class: the Delivery fixture's upstream, its documents and listings served with the version
// Refused hidden. A format whose documents the fixture says it has none of (NoLists) has nothing to hold.
func (r *run) exposedRemote() {
	fx := r.fx.Delivery
	if r.f.Remote() == nil || fx == nil || fx.Remote == nil || fx.Package == "" || fx.Refused == "" {
		return // a format with the class remote and no such fixture fails check 23
	}
	docs := append(append([]string(nil), fx.Documents...), fx.Listings...)
	if len(docs) == 0 {
		return
	}
	set := exposedSet{
		class: formats.Remote, pkg: fx.Package, hidden: fx.Refused, others: []string{fx.Kept}, seed: fx.Seed,
		edit: func(o *HostOptions) { o.RemoteURL, o.Remote = fx.Upstream, fx.Remote() },
	}
	r.exposedSet(set, docs)
}

// exposedSet is one class of check 35: its package, the version the endpoint hides and the others, and how a Host of the class is made.
type exposedSet struct {
	class  formats.Class
	pkg    string
	hidden string
	others []string
	seed   func(h *Host) error
	edit   func(o *HostOptions)
}

// exposedSet serves each document of the set without and with the endpoint's rule. At least one document must name the hidden version
// without the rule, so that the check holds a filter to something.
func (r *run) exposedSet(s exposedSet, docs []string) {
	held := false
	for _, p := range docs {
		open, ok := r.exposedServe(s, p, false)
		if !ok {
			continue
		}
		if open.Code != http.StatusOK {
			r.failf("the %s document %s answered %d on an endpoint without rules, want 200: %s", s.class, p, open.Code, snippet(open.Body.String()))
			continue
		}
		ruled, ok := r.exposedServe(s, p, true)
		if !ok {
			continue
		}
		body, before := ruled.Body.String(), open.Body.String()
		held = held || strings.Contains(before, s.hidden)
		switch {
		case ruled.Code != http.StatusOK:
			r.failf("the %s document %s answered %d on an endpoint whose rule hides %s %s, want 200 with the other versions: %s", s.class, p,
				ruled.Code, s.pkg, s.hidden, snippet(body))
			continue
		case strings.Contains(body, s.hidden):
			r.failf("the %s document %s names %s on an endpoint whose rule hides %s %s: its handler serves the document without the "+
				"format's filter over the endpoint's view (R-EP-018, H-295)", s.class, p, s.hidden, s.pkg, s.hidden)
		}
		for _, v := range s.others {
			if strings.Contains(before, v) && !strings.Contains(body, v) {
				r.failf("the %s document %s names %s without rules and not on an endpoint whose rule hides only %s: the filter hides more "+
					"than the rule", s.class, p, v, s.hidden)
			}
		}
	}
	if !held {
		r.failf("no %s document of the fixture (%s) names %s %s on an endpoint without rules, so check 35 held no filter to anything: name "+
			"a document that lists the package's versions", s.class, strings.Join(docs, ", "), s.pkg, s.hidden)
	}
}

// exposedServe serves a GET of the document on a fresh Host of the set's class, seeded, on the kit's endpoint with the rule or on the
// fixture's own.
func (r *run) exposedServe(s exposedSet, p string, rule bool) (*Response, bool) {
	h := r.hostWith(s.class, s.edit)
	if s.seed != nil {
		if err := s.seed(h); err != nil {
			r.failf("check 35: the seed of the %s repository fails: %v", s.class, err)
			return nil, false
		}
	}
	if rule { // after the seed, whose writes are no reads of the endpoint
		e := h.opts.Endpoint
		e.Name, e.Rules, e.ExposureFingerprint = exposedEndpoint, true, exposedEndpoint
		e.Exposure = hidingView{pkg: s.pkg, hidden: []string{s.hidden, r.canonical(s.hidden)}}
		h.opts.Endpoint = e
	}
	resp, err := h.Serve(context.Background(), http.MethodGet, p, nil, false)
	if err != nil {
		r.failf("the %s document %s matches no route: %v", s.class, p, err)
		return nil, false
	}
	return resp, true
}
