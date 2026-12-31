package oci

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/oci/rows"
	"github.com/guided-traffic/quader/internal/formats/oci/tagorder"
)

// OCI on an endpoint with exposure rules (R-OCI-057, R-EP-018, Q-OCI-319). A tag is a version: the decision point decides a tag by the
// rules' globs and the range over the tag order (the adapter below), the pre-release by the view adapter (Q-OCI-270), and a tag that is
// no version (`latest`) by the globs alone (Q-OCI-331). A digest names no tag: a manifest by digest, a blob, a referrer and an attachment
// tag are exposed when an exposed tag reaches them in the repository that serves them (reach below), computed once per image name,
// package revision and exposure fingerprint and kept in the rendition cache. What is not exposed answers as what does not exist.

// maxRanges bounds the parsed ranges InRange keeps. A range is typed by an administrator and there are at most 1,000 rules per
// endpoint; the bound only keeps a replica's memory independent of how often rules were edited.
const maxRanges = 4096

// maxRangeBytes is the longest range a rule holds (R-EP-012).
const maxRangeBytes = 256

// comparator is one term of a range: an operator and a tag that is a version.
type comparator struct {
	op  string
	tag string
}

// exposure is the OCI ExposureAdapter. It keeps the ranges it parsed: the decision point asks InRange for every tag and rule. The memo
// is a field of the Format, never a package variable (R-ARCH-032).
type exposure struct {
	mu     sync.RWMutex
	ranges map[string][]comparator
}

var _ formats.ExposureAdapter = (*exposure)(nil)

func newExposure() *exposure { return &exposure{ranges: map[string][]comparator{}} }

// Exposure returns the format's exposure adapter (R-EP-018, R-OCI-057): OCI repositories can be served on an endpoint with exposure
// rules.
func (f *Format) Exposure() formats.ExposureAdapter { return f.exposure }

// Dimensions: OCI rules narrow image names and tags, the versions; a tag is a version, so there are no tags beside them (R-OCI-057).
func (*exposure) Dimensions() formats.ExposureDimensions {
	return formats.ExposureDimensions{Packages: true, Versions: true}
}

// ValidateRange checks the range of a rule: comparators `>`, `>=`, `<`, `<=` and `=`, each with a tag the tag order reads as a version,
// joined by spaces (`>=1.25 <1.27`), at most 256 bytes.
func (*exposure) ValidateRange(expr string) error {
	_, err := parseRange(expr)
	return err
}

// InRange reports whether a tag lies in a validated range by the tag order (Q-OCI-17): it is a version and every comparator holds. A
// tag that is no version lies in no range, and a range that does not parse admits nothing.
func (x *exposure) InRange(tag, expr string) bool {
	cs := x.rangeOf(expr)
	if cs == nil || !isVersion(tag) {
		return false
	}
	return inRange(tag, cs)
}

// inRange reports whether a tag that is a version satisfies every comparator.
func inRange(tag string, cs []comparator) bool {
	for _, c := range cs {
		d := tagorder.Compare(tag, c.tag)
		var ok bool
		switch c.op {
		case ">":
			ok = d > 0
		case ">=":
			ok = d >= 0
		case "<":
			ok = d < 0
		case "<=":
			ok = d <= 0
		default:
			ok = d == 0
		}
		if !ok {
			return false
		}
	}
	return true
}

// parseRange reads a range into its comparators.
func parseRange(expr string) ([]comparator, error) {
	fail := func(why string) error {
		return fmt.Errorf("%q is not an image tag range: %s; write comparators >, >=, <, <= or = with a version tag, joined by spaces, as >=1.25 <1.27, at most %d bytes", expr, why, maxRangeBytes)
	}
	if len(expr) > maxRangeBytes {
		return nil, fail("it is too long")
	}
	terms := strings.Split(expr, " ")
	if expr == "" {
		return nil, fail("it is empty")
	}
	out := make([]comparator, 0, len(terms))
	for _, t := range terms {
		var c comparator
		for _, op := range []string{">=", "<=", ">", "<", "="} {
			if rest, ok := strings.CutPrefix(t, op); ok {
				c = comparator{op: op, tag: rest}
				break
			}
		}
		switch {
		case t == "":
			return nil, fail("two spaces or a space at an end")
		case c.op == "":
			return nil, fail(fmt.Sprintf("%q has no comparator", t))
		case !isVersion(c.tag):
			return nil, fail(fmt.Sprintf("%q is no version of the tag order", c.tag))
		}
		out = append(out, c)
	}
	return out, nil
}

// rangeOf returns the parsed range of a rule's text, nil when it does not parse.
func (x *exposure) rangeOf(expr string) []comparator {
	x.mu.RLock()
	cs, ok := x.ranges[expr]
	x.mu.RUnlock()
	if ok {
		return cs
	}
	cs, err := parseRange(expr)
	if err != nil {
		cs = nil
	}
	x.mu.Lock()
	if len(x.ranges) >= maxRanges {
		clear(x.ranges)
	}
	x.ranges[expr] = cs
	x.mu.Unlock()
	return cs
}

// MaxExposureRows bounds each read of an image name's graph that reach is computed over: the manifests, the references and the tags
// (H-3341). A name with more is decided over the rows read, which exposes less, never more. The bound is set from the measurement in
// formats/oci.md H-3341.
const MaxExposureRows = 100_000

// reach is what the exposed tags of an image name reach in one repository: the digests of manifests and blobs, sorted. Cut says the
// graph it was computed over was cut at MaxExposureRows.
type reach struct {
	digests []byte
	cut     bool
}

// has reports whether the digest is reached.
func (r *reach) has(d [32]byte) bool {
	lo, hi := 0, len(r.digests)/32
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		switch c := bytes.Compare(r.digests[mid*32:mid*32+32], d[:]); {
		case c == 0:
			return true
		case c < 0:
			lo = mid + 1
		default:
			hi = mid
		}
	}
	return false
}

// tag reports whether a tag that the decision point admitted is exposed: an attachment tag (the referrers tag, cosign's .sig, .att and
// .sbom) when its subject is reached; every other tag the rules decided as a version.
func (r *reach) tag(t string) bool {
	if subject, _, ok := attachmentTag(t); ok {
		return r.has(subject)
	}
	return true
}

// encode is the rendition of the set: a byte that says whether it was cut, then the digests.
func (r *reach) encode() []byte {
	out := make([]byte, 1, 1+len(r.digests))
	if r.cut {
		out[0] = 1
	}
	return append(out, r.digests...)
}

func decodeReach(b []byte) (*reach, bool) {
	if len(b) == 0 || (len(b)-1)%32 != 0 {
		return nil, false
	}
	return &reach{digests: b[1:], cut: b[0] == 1}, true
}

// reachOf walks the graph from the tags exposed admits (attachment tags excepted: they follow their subject) as the retention does
// (R-OCI-018): a tag's manifest, the manifests an index of the set lists, every referrer whose subject is in the set and the manifests
// the attachment tags of a digest in the set name, each to any depth; and with every manifest of the set, the blobs it names. A target a
// reached manifest names counts whether it is recorded or not, so a remote fetches an index's child or a layer once the index is stored.
// Quader's own attestation of an image (GraphManifest.Receipt), whose signed statement names the repository that holds it, is reached only
// where receipts is set, and what it alone names with it (signatures.md R-SIG-054).
func reachOf(g rows.Graph, receipts bool, exposed func(tag string) bool) *reach {
	children := make(map[[32]byte][][32]byte, len(g.Manifests))
	for _, e := range g.Edges {
		children[e.From] = append(children[e.From], e.To)
	}
	referrers := map[[32]byte][][32]byte{}
	withheld := map[[32]byte]bool{}
	for _, m := range g.Manifests {
		if m.Receipt && !receipts {
			withheld[m.Digest] = true
			continue
		}
		if m.Subject != nil {
			referrers[*m.Subject] = append(referrers[*m.Subject], m.Digest)
		}
	}
	attached := map[[32]byte][][32]byte{}
	seen := make(map[[32]byte]struct{}, len(g.Manifests)+len(g.Edges))
	queue := make([][32]byte, 0, len(g.Manifests)+len(g.Edges))
	visit := func(d [32]byte) {
		if _, ok := seen[d]; !ok && !withheld[d] {
			seen[d] = struct{}{}
			queue = append(queue, d)
		}
	}
	for _, t := range g.Tags {
		if subject, _, ok := attachmentTag(t.Tag); ok {
			attached[subject] = append(attached[subject], t.Digest)
			continue
		}
		if exposed(t.Tag) {
			visit(t.Digest)
		}
	}
	for i := 0; i < len(queue); i++ {
		d := queue[i]
		for _, set := range [][][32]byte{children[d], referrers[d], attached[d]} {
			for _, x := range set {
				visit(x)
			}
		}
	}
	// The queue holds every digest reached, once.
	slices.SortFunc(queue, func(a, b [32]byte) int { return bytes.Compare(a[:], b[:]) })
	r := &reach{digests: make([]byte, 0, 32*len(queue)), cut: g.Cut}
	for _, d := range queue {
		r.digests = append(r.digests, d[:]...)
	}
	return r
}

// reachVariant is the rendition variant of the reach of the repository a request is made for; the addressed repository is part of it,
// because a member of a virtual repository is decided with the virtual repository's rules, and so is whether Quader's receipts are reached
// (receiptsVariant): a rule on the member changes that and not the fingerprint of the virtual repository's rules.
const (
	reachVariant    = "oci-exposure-reach/"
	receiptsVariant = "receipts/"
)

// endpointView is what is asked for the exposure of a repository's digests: the host the graph is read through and the question, which
// a request of the protocol (viewOf) and the raw view of the files (Unexposed) build alike, so both share a name's kept set.
type endpointView struct {
	h formats.Host
	q formats.ExposureQuery
}

// viewOf is the question of a request, for the repository it is made for: the addressed one, or a member of a virtual repository the
// walk asks.
func viewOf(rq *formats.Request) endpointView {
	return endpointView{h: rq.Host, q: formats.ExposureQuery{
		Repo: rq.RepoRef(), Addressed: rq.Addressed(), Endpoint: rq.Endpoint.Name, Fingerprint: rq.Endpoint.ExposureFingerprint,
		View: rq.Endpoint.Exposure,
	}}
}

// holderTeller is the part of the exposure view (authz.ExposureView) that says whether a rule of the endpoint is on the repository read.
type holderTeller interface{ TellsHolder() bool }

// tellsHolder reports whether the endpoint tells a reader of q.Addressed that q.Repo stores the image: where q.Repo is what the client
// named, on an endpoint without rules, and where a rule of the endpoint is on q.Repo. Quader's receipt, whose signed statement names the
// repository, is served only there (R-EP-018, signatures.md R-SIG-054). A view that does not say it tells none.
func tellsHolder(q formats.ExposureQuery) bool {
	if q.View == nil || q.Addressed == q.Repo.Name {
		return true
	}
	v, ok := q.View.(holderTeller)
	return ok && v.TellsHolder()
}

// reach returns what the endpoint exposes of an image name in the repository: nil when the endpoint does not restrict. The set is kept in
// the rendition cache under the name's revision and the endpoint's exposure fingerprint, so a push, a removal or a rule change computes it
// again. Quader's receipts are in it where the endpoint tells who holds the image (tellsHolder).
func (v endpointView) reach(ctx context.Context, name string) (*reach, error) {
	if v.q.View == nil {
		return nil, nil
	}
	if !v.q.View.Package(name) {
		return &reach{}, nil
	}
	revs, err := v.h.Packages().RevSeqs(ctx, []formats.RepoRef{v.q.Repo}, name)
	if err != nil {
		return nil, err
	}
	receipts, variant := tellsHolder(v.q), reachVariant
	if receipts {
		variant += receiptsVariant
	}
	key := formats.RenditionKey{
		Repo: v.q.Repo, Package: name, RevSeq: revs[v.q.Repo.ID], Variant: variant + v.q.Addressed.String(),
		Endpoint: v.q.Endpoint, Exposure: v.q.Fingerprint,
	}
	if b, ok := v.h.Renditions().Get(key); ok {
		if r, ok := decodeReach(b); ok {
			return r, nil
		}
	}
	st, err := storeOf(v.h)
	if err != nil {
		return nil, err
	}
	g, err := st.ExposureGraph(ctx, v.q.Repo.ID, name, v.q.Repo.Class == formats.Remote, MaxExposureRows)
	if err != nil {
		return nil, err
	}
	r := reachOf(g, receipts, func(tag string) bool { return v.q.View.Version(name, tag) })
	v.h.Renditions().Put(key, r.encode())
	return r, nil
}

// hiddenDigest reports whether the endpoint does not expose a manifest or a blob of the name by its digest: the 404 of what does not
// exist answers it. An endpoint without rules hides nothing.
func (v endpointView) hiddenDigest(ctx context.Context, name, digest string) (bool, error) {
	if v.q.View == nil {
		return false, nil
	}
	d, ok := digestFromText(digest)
	if !ok {
		return true, nil
	}
	r, err := v.reach(ctx, name)
	if err != nil || r == nil {
		return false, err
	}
	return !r.has(d), nil
}

// hiddenTag reports whether the endpoint does not expose a tag the decision point admitted: an attachment tag whose subject no exposed
// tag reaches. A tag that is a version was decided by the rules already.
func (v endpointView) hiddenTag(ctx context.Context, name, tag string) (bool, error) {
	if v.q.View == nil || !IsAttachmentTag(tag) {
		return false, nil
	}
	r, err := v.reach(ctx, name)
	if err != nil || r == nil {
		return false, err
	}
	return !r.tag(tag), nil
}

// exposedMask clears in mask, the decision point's answer for the tags of a name, the attachment tags the endpoint does not expose
// (hiddenTag). It reads nothing on an endpoint without rules or while no attachment tag is admitted.
func (v endpointView) exposedMask(ctx context.Context, name string, tags []string, mask []bool) error {
	if v.q.View == nil {
		return nil
	}
	var r *reach
	for i, t := range tags {
		if !mask[i] || !IsAttachmentTag(t) {
			continue
		}
		if r == nil {
			var err error
			if r, err = v.reach(ctx, name); err != nil || r == nil {
				return err
			}
		}
		mask[i] = r.tag(t)
	}
	return nil
}

// hiddenReference reports whether the endpoint does not expose the manifest a reference names: a digest no exposed tag reaches, an
// attachment tag whose subject none reaches. A tag that is a version was decided by the rules already.
func (v endpointView) hiddenReference(ctx context.Context, name, ref string) (bool, error) {
	if strings.Contains(ref, ":") {
		return v.hiddenDigest(ctx, name, ref)
	}
	return v.hiddenTag(ctx, name, ref)
}

// Unexposed implements formats.PathExposer (Q-EP-119): a manifest and a blob by digest and an attachment tag as the protocol answers them
// (reach), a tag that is a version as the decision point decided it. The tags list a remote stores names every tag of its upstream, which
// the protocol cuts before it serves it: as a file it is not exposed. Nor is a path outside the layout. Each image name's set is read once.
func (f *Format) Unexposed(ctx context.Context, h formats.Host, q formats.ExposureQuery, paths []string) ([]bool, error) {
	v := endpointView{h: h, q: q}
	sets := map[string]*reach{}
	out := make([]bool, len(paths))
	for i, p := range paths {
		name, kind, tail, ok := splitLayout(p)
		if ok && kind == dirTags && !IsAttachmentTag(tail) {
			continue
		}
		d, isDigest := digestFromText(tail)
		if !ok || kind == fileTaglist || kind != dirTags && !isDigest {
			out[i] = true
			continue
		}
		r, seen := sets[name]
		if !seen {
			var err error
			if r, err = v.reach(ctx, name); err != nil {
				return nil, err
			}
			sets[name] = r
		}
		switch {
		case r == nil: // the endpoint does not restrict
		case kind == dirTags:
			out[i] = !r.tag(tail)
		default:
			out[i] = !r.has(d)
		}
	}
	return out, nil
}

var _ formats.PathExposer = (*Format)(nil)

// tagVersion is the version a pull by the tag is decided as: the tag, and none for an attachment tag, which follows its subject.
func tagVersion(tag string) string {
	if IsAttachmentTag(tag) {
		return ""
	}
	return tag
}

// probeManifest is a manifest path of no image: unexposedTag asks with it whether the caller reads the manifests of a name, a question
// whose answer depends on the name and the caller's rights and never on a digest.
func probeManifest(name string) string { return ManifestPath(name, "sha256:"+strings.Repeat("0", 64)) }

// unexposedTag turns the decision point's refusal of a pull by tag into the answer for a tag that does not exist when the endpoint's rules
// refused the tag alone (a tag that is a version; a digest and an attachment tag are decided by reach): they expose the name, not the tag, and the caller reads the name's manifests (R-OCI-057, R-EP-013). Every other
// refusal stays the decision point's, so a repository the caller cannot read answers as it does on every endpoint.
func unexposedTag(ctx context.Context, rq *formats.Request, name, tag string, err error) error {
	view := rq.Endpoint.Exposure
	if err == nil || view == nil || errs.KindOf(err) != errs.NotFound || tagVersion(tag) == "" || !view.Package(name) ||
		view.Version(name, tag) {
		return err
	}
	reads, perr := rq.Host.PathsAllowed(ctx, rq, formats.ActionRead, []string{probeManifest(name)})
	if perr != nil {
		return perr
	}
	if len(reads) != 1 || !reads[0] {
		return err
	}
	return errManifestUnknown()
}
