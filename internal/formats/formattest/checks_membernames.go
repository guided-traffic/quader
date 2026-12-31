package formattest

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/qname"
)

// CheckMemberNames is check 41 (endpoints.md R-EP-018, bastion.md R-BAS-114): an answer of a virtual repository names no member. A
// format whose answer must tell its members apart writes the tag of formats.MemberTag. The check serves, each on a virtual repository
// whose members have keys of the kit's own that no fixture's document holds:
//
//   - every GET of the content cases and of the Planned fixture below 400, as check 21 serves it through a virtual repository;
//   - the merged documents of the Merge fixture's cases, as check 35 serves them, on an endpoint without rules and, for a format that
//     takes them, on one whose rule exposes everything;
//   - the documents of the Exposure fixture's own virtual case, on both. Its members keep their keys, which its documents must hold for no
//     other reason.
//
// Every 2xx is held to naming no member's key in its body, in what a client reads by following it (ExposureFixture.Reach) and in its
// headers, Quader-Resolved-From apart on the endpoint without rules: naming the member is what that header is for (R-REPO-019). What the
// kit's host does not serve is held by the format's own tests: the metadata a job builds (Debian, RPM) and Ansible's role ids. In process,
// bytes, milliseconds.
const CheckMemberNames Check = 41

// resolvedFrom is the header that names the member an answer came from, where the endpoint has no rules.
const resolvedFrom = "Quader-Resolved-From"

// kitMember is the key of the kit's first member; the next ones count on.
const kitMember = "kitmember-0"

// memberNames is check 41.
func (r *run) memberNames() {
	va := r.f.Virtual()
	if va == nil || !r.supports(formats.Virtual) {
		r.res.Skipped = "the format has no virtual repositories"
		return
	}
	held := r.contentNamesNoMember()
	if fx := r.fx.Merge; fx != nil {
		for _, c := range fx.Cases {
			parts := kitNamed(c.Parts)
			edit := func(o *HostOptions) {
				o.Resolver, o.Members = plannedMerge{mergeResolver{va: va, parts: parts}}, nil
				r.withMembers(o, parts)
			}
			for _, p := range append([]string{cmp.Or(c.Request, c.Path)}, c.Documents...) {
				held += r.documentNamesNoMember(fmt.Sprintf("merge case %q", c.Name), p, edit, c.Seed)
			}
		}
	}
	if x := r.fx.Exposure; x != nil && x.Virtual != nil {
		for _, p := range x.Virtual.Documents {
			held += r.documentNamesNoMember("the Exposure fixture's virtual case", p, x.Virtual.Edit, x.Virtual.Seed)
		}
	}
	if held == 0 && len(r.f.Routes()) > 0 {
		r.failf("%s: no case was answered with a 2xx through a virtual repository, so the check held nothing: give the fixture a content case",
			CheckMemberNames)
	}
}

// kitNamed are the parts of a merge case with members of the kit's own keys and with IDs, in their order.
func kitNamed(parts []formats.MemberDocument) []formats.MemberDocument {
	out := slices.Clone(parts)
	for i := range out {
		m := &out[i].Member
		m.Name = qname.Repo{Project: "kitmembers", Key: strings.TrimSuffix(kitMember, "0") + strconv.Itoa(i)}
		m.ID = cmp.Or(m.ID, int64(9200+i))
		if m.Class = formats.Remote; out[i].Tier == formats.TierLocal {
			m.Class = formats.Local
		}
	}
	return out
}

// contentNamesNoMember serves the GETs of the content cases and of the Planned fixture through a virtual repository over a member of the
// kit's own key, and returns how many answers it held.
func (r *run) contentNamesNoMember() (held int) {
	through := r.plannedReads()
	for _, c := range slices.Concat(r.fx.Content, through.fx.Content) {
		if method, ok := readMethod(c); !ok || method != http.MethodGet {
			continue
		}
		member := r.contentHost(c, false, func(o *HostOptions) { o.RepoKey = kitMember })
		if !r.seedMember(c, member) {
			continue
		}
		h := r.virtualOf(through.options, member)
		if through.fx.Seed != nil {
			if err := through.fx.Seed(h); err != nil {
				r.failf("%s: the seed of the Planned fixture fails: %v", CheckMemberNames, err)
				return held
			}
		}
		held += r.holdNames(h, fmt.Sprintf("content case %q", c.Name), c.Path, false, false)
	}
	return held
}

// documentNamesNoMember serves a GET of a document on a virtual repository of its own, seeded, without rules and, where the format takes
// them, with a rule that exposes everything, and returns how many answers it held.
func (r *run) documentNamesNoMember(what, p string, edit func(*HostOptions), seed func(*Host) error) (held int) {
	for _, rules := range []bool{false, true} {
		if rules && r.f.Exposure() == nil {
			continue // the format is served on no endpoint with rules (Q-EP-57)
		}
		h := r.hostWith(formats.Virtual, edit)
		if len(h.repo.Members()) == 0 {
			r.failf("%s: %s has no members, so the check would look for no key: give its Edit the members", CheckMemberNames, what)
			return held
		}
		if seed != nil {
			if err := seed(h); err != nil {
				r.failf("%s: the seed of %s fails: %v", CheckMemberNames, what, err)
				return held
			}
		}
		if rules {
			e := h.opts.Endpoint
			e.Name, e.Rules, e.ExposureFingerprint = exposedEndpoint, true, exposedEndpoint
			everything := authz.ExposureRuleInput{Name: "everything", Enabled: true, Prereleases: r.f.Exposure().Dimensions().Versions}
			if err := h.SetEndpoint(e, everything); err != nil {
				r.failf("%s: %s: the endpoint takes no rule that exposes everything: %v", CheckMemberNames, what, err)
				return held
			}
		}
		held += r.holdNames(h, what, p, true, rules)
	}
	return held
}

// holdNames serves a GET of p on h, a document check 35 serves or a content case's path, and holds a 2xx to naming none of h's members; it
// returns 1 for an answer it held, else 0.
func (r *run) holdNames(h *Host, what, p string, document, rules bool) int {
	get := func(path string) (*Response, error) {
		return h.Serve(context.Background(), http.MethodGet, path, nil, false)
	}
	resp, err := get(p)
	if err != nil || resp.Code < 200 || resp.Code > 299 {
		return 0 // a case the kit's virtual repository cannot serve is another check's finding
	}
	on := "an endpoint without rules"
	if rules {
		on = "an endpoint with rules"
	}
	what = fmt.Sprintf("%s: %s of %s on %s", CheckMemberNames, p, what, on)
	text := documentText(resp)
	if x := r.fx.Exposure; document && x != nil && x.Reach != nil {
		reached, err := x.Reach(p, resp.Body.Bytes(), get)
		if err != nil {
			r.failf("%s answered %d and a client cannot read what it names (Reach): %v", what, resp.Code, err)
			return 1
		}
		text += "\n" + reached
	}
	for _, m := range h.repo.Members() {
		if at := strings.Index(text, m.Name.Key); at >= 0 {
			r.failf("%s names the member %s; an answer that must tell its members apart carries formats.MemberTag (R-EP-018, R-BAS-114): %s",
				what, m.Name.Key, snippet(text[max(0, at-60):]))
		}
		for name, values := range resp.Header() {
			if v := strings.Join(values, ", "); strings.Contains(v, m.Name.Key) && (rules || name != resolvedFrom) {
				r.failf("%s names the member %s in the header %s (R-EP-018, R-BAS-114): %s", what, m.Name.Key, name, snippet(v))
			}
		}
	}
	return 1
}
