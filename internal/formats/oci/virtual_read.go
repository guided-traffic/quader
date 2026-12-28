package oci

import (
	"cmp"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"sort"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/oci/manifest"
	"github.com/guided-traffic/quader/internal/formats/oci/rows"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// What a client sees of a virtual repository when it reads (R-OCI-027). A request addressed to a virtual repository is decided on the
// virtual repository first (the grants, the endpoint's exposure, the repository's patterns) under the image's one name there
// (virtualName), then planned by the virtual engine for the image name as the client typed it: the plan holds the members that the
// repository's patterns, the pin rules and claims of R-REPO-023 and the caller's right to read admit, in member order, each with the
// right to fill its cache. The handlers below walk that plan and call the handlers of a direct request on a request derived for the
// member (formats.Request.Member), so that a member answers exactly as it does when addressed, and every decision about it still names
// the virtual repository as the addressed one (Q-EP-11, Q-AUTHZ-163).

// resolvedFromHeader names the member that answered (R-REPO-019); it is never sent on an endpoint with exposure rules, where members are
// not exposed (R-EP-018).
const resolvedFromHeader = "Quader-Resolved-From"

// maxLinkDepth bounds the nesting of image indexes the link step of a push follows (an index, its manifests, their blobs).
const maxLinkDepth = 4

// vmember is a member of a plan with the request derived for it.
type vmember struct {
	pm formats.PlannedMember
	rq *formats.Request
}

func (m vmember) key() string { return m.pm.Member.Name.Key }

// members plans the request for the path, as the client typed the name, and returns the members that take part: local members first, in
// member order, then remote members in member order (R-OCI-027), and the plan, whose Unknown words the walk's not-found answer (a
// placeholder's sentence, R-REPO-072). A path the repository's patterns or the claims keep from the repository has no member.
func (f *Format) members(ctx context.Context, rq *formats.Request, path string) (locals, remotes []vmember, plan *formats.VirtualPlan, err error) {
	p := formats.Path{Path: path}
	plan, err = rq.Host.Resolver().Plan(ctx, rq, p, f.Classify(p))
	if err != nil {
		return nil, nil, nil, err
	}
	if !plan.Admitted {
		return nil, nil, plan, nil
	}
	all := rq.Repo.Members()
	for _, pm := range plan.Members {
		for i := range all {
			if all[i].Name != pm.Member.Name {
				continue
			}
			mrq, err := rq.Member(&all[i])
			if err != nil {
				return nil, nil, nil, err
			}
			if pm.Tier == formats.TierLocal {
				locals = append(locals, vmember{pm, mrq})
			} else {
				remotes = append(remotes, vmember{pm, mrq})
			}
			break
		}
	}
	return locals, remotes, plan, nil
}

// virtualName is the one name the virtual repository decides an image under: with a Docker Hub member `library/nginx` for `nginx`, as that
// member decides it, so that a rule of either spelling holds and the answer belongs to one package (Q-OCI-279). The plan and the members
// take the name as the client typed it: a local member may hold `nginx` and `library/nginx` as two images.
func virtualName(rq *formats.Request, name string) string {
	canonical, _ := rq.Repo.Spellings(name)
	return canonical
}

// resolvedWriter puts Quader-Resolved-From on the answer of the member that serves it, when the status line goes out, so that a member
// that answers with an error leaves no header behind. wrote says the answer has started: a failure after that ends the request.
type resolvedWriter struct {
	http.ResponseWriter
	from  string
	wrote bool
}

func (w *resolvedWriter) start() {
	if w.wrote {
		return
	}
	w.wrote = true
	if w.from != "" {
		w.Header().Set(resolvedFromHeader, w.from)
	}
}

func (w *resolvedWriter) WriteHeader(code int) {
	w.start()
	w.ResponseWriter.WriteHeader(code)
}

func (w *resolvedWriter) Write(b []byte) (int, error) {
	w.start()
	return w.ResponseWriter.Write(b)
}

func (w *resolvedWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// isMemberMiss reports whether an error of a member is a miss the walk names, after which it goes on to the next member: the rule of
// every format's walk, errs.IsMemberMiss (a 404; 403 forbidden, R-AUTHZ-009 rules 2 and 8; 403 populate_not_permitted, R-AUTHZ-008).
// Every other refusal, a block and a refusal written later alike, ends the walk with the member's answer (R-OCI-027, Q-OCI-245).
func isMemberMiss(err error) bool { return errs.IsMemberMiss(err) }

// isMemberFailure reports whether an error is a failure the walk names: a member that is offline, or errs.IsMemberFailure (the upstream
// could not be used, the stored object is lost, R-REPO-019 step 7). The walk goes on, and the failure is the answer when no member
// serves the item, because "not found" would be a false statement about an item that may exist. Any other 503, a gate's pending answer
// included, ends the walk (Q-OCI-245).
func isMemberFailure(err error) bool {
	return errors.Is(err, formats.ErrOffline) || errs.IsMemberFailure(err)
}

// step is one attempt of a walk: serve the answer from a member.
type step struct {
	m   vmember
	run func(w http.ResponseWriter) error
}

// walk tries the steps in order and serves the first that answers. A miss goes on to the next step; a failure of a member goes on too and
// is the answer when nothing serves; any other error, or one after the answer has started, ends the request. unknown is the answer of a
// walk in which every member said "not found".
//
// A refusal of a member's delivery rules is a miss whose first one is the answer when nothing serves, after a failure and before "not
// found": "not found" would hide the act that changes the answer (remote-curation.md R-CUR-004, Q-CUR-8). Its text names that member.
//
// A pull's walk is a resolution of the virtual repository and is counted in quader_virtual_resolutions_total (R-REPO-047) by the tier
// that served it, or none when nothing served; a walk that a member's refusal ends counts nothing, as the engine's own walk does.
func walk(ctx context.Context, rq *formats.Request, w http.ResponseWriter, steps []step, unknown func() error) error {
	source, err := walkSteps(ctx, rq, w, steps, unknown)
	if source != "" && rq.Host != nil {
		rq.Host.Resolver().Resolved(rq, source)
	}
	return err
}

// walkSteps is the walk without the count, for the link step of a push, which reads what a member holds and is no resolution. source is
// the tier that served, ResolvedNone when nothing did, and "" when an error ended the walk.
func walkSteps(ctx context.Context, rq *formats.Request, w http.ResponseWriter, steps []step, unknown func() error) (formats.ResolutionSource, error) {
	var failure, refusal error
	for _, s := range steps {
		rw := &resolvedWriter{ResponseWriter: w}
		if !rq.Endpoint.Rules {
			rw.from = s.m.key()
		}
		err := s.run(rw)
		switch {
		case err == nil:
			return servedBy(s.m, w.Header().Get("Cache-Status")), nil
		case rw.wrote || ctx.Err() != nil:
			return "", err
		case isMemberMiss(err):
			if refusal == nil && errs.IsRuleRefusal(err) {
				refusal = err
			}
		case isMemberFailure(err):
			failure = cmp.Or(failure, err)
		default:
			return "", err
		}
	}
	if failure != nil {
		return formats.ResolvedNone, asAddressed(rq, failure)
	}
	if refusal != nil {
		return formats.ResolvedNone, refusal
	}
	return formats.ResolvedNone, unknown()
}

// servedBy is the tier of a member that served: a local member is local; a remote member is the upstream when its answer's Cache-Status
// says it was forwarded and the upstream sent it (fwd=uri-miss, or a stale entry refetched with fwd-status=200), otherwise its cache (a
// hit, a revalidated entry, or an answer of the cache tier, which sets no Cache-Status).
func servedBy(m vmember, cacheStatus string) formats.ResolutionSource {
	if m.pm.Tier == formats.TierLocal {
		return formats.ResolvedLocal
	}
	if strings.Contains(cacheStatus, "fwd=uri-miss") || strings.Contains(cacheStatus, "fwd=stale") && strings.Contains(cacheStatus, "fwd-status=2") {
		return formats.ResolvedUpstream
	}
	return formats.ResolvedCache
}

// asAddressed words a member's failure as the addressed repository's on an endpoint with exposure rules (R-EP-018): no answer there names a
// member. The kind, the code and Retry-After stay, so the client acts on it as before; the member's error stays the cause.
func asAddressed(rq *formats.Request, err error) error {
	if !rq.Endpoint.Rules {
		return err
	}
	e, ok := errs.As(err)
	if !ok {
		return err
	}
	return errs.E(e.Kind, e.Code, rq.Repo.Name.String()+" could not answer the request.", errs.WithCause(err), errs.WithRetryAfter(e.RetryAfter))
}

// virtualManifestGet is GET and HEAD of a manifest through a virtual repository.
func (f *Format) virtualManifestGet(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	name, ref := rq.Params.Get("name"), rq.Params.Get("reference")
	if strings.Contains(ref, ":") {
		if !ValidDigest(ref) {
			return errDigestInvalid("A digest is sha256: followed by 64 lower-case hexadecimal digits.")
		}
		return f.virtualByDigest(ctx, rq, w, name, ref, f.manifestLookup())
	}
	if !ValidTag(ref) {
		return errManifestUnknown()
	}
	image := virtualName(rq, name)
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: image, Version: tagVersion(ref), Path: TagPath(image, ref), Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return unexposedTag(ctx, rq, image, tagVersion(ref), err)
	}
	locals, remotes, plan, err := f.members(ctx, rq, TagPath(name, ref))
	if err != nil {
		return err
	}
	// Local members first, then every remote member through the remote request path in member order: a remote member's stored tag is not
	// preferred over an earlier member's upstream (R-OCI-027).
	var steps []step
	for _, m := range append(locals, remotes...) {
		steps = append(steps, step{m, func(w http.ResponseWriter) error { return f.handleManifestGet(ctx, m.rq, w) }})
	}
	return walk(ctx, rq, w, steps, func() error { return plan.Unknown(errManifestUnknown()) })
}

// virtualBlobGet is GET and HEAD of a blob through a virtual repository.
func (f *Format) virtualBlobGet(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	name, digest := rq.Params.Get("name"), rq.Params.Get("digest")
	if !ValidDigest(digest) {
		return errDigestInvalid("A digest is sha256: followed by 64 lower-case hexadecimal digits.")
	}
	return f.virtualByDigest(ctx, rq, w, name, digest, f.blobLookup())
}

// lookup is what differs between a manifest and a blob when they are taken by digest.
type lookup struct {
	pathOf      func(name, digest string) string
	get         func(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error
	contentType string
	unknown     func() error
}

func (f *Format) manifestLookup() lookup {
	return lookup{ManifestPath, f.handleManifestGet, "", errManifestUnknown}
}

func (f *Format) blobLookup() lookup {
	return lookup{BlobPath, f.handleBlobGet, blobContentType, errBlobUnknown}
}

// virtualByDigest serves a manifest or a blob by digest from the three tiers of R-REPO-019 step 6: the local members, in order; the caches
// of the remote members, without asking an upstream; then the upstreams of the remote members the caller may fill. The bytes are the
// same wherever they are found, so the first tier that has them serves them.
func (f *Format) virtualByDigest(ctx context.Context, rq *formats.Request, w http.ResponseWriter, name, digest string, l lookup) error {
	steps, plan, err := f.digestSteps(ctx, rq, name, digest, l, true)
	if err != nil {
		return err
	}
	return walk(ctx, rq, w, steps, func() error { return plan.Unknown(l.unknown()) })
}

// digestSteps are the steps of the three tiers and the plan they come from; withFetch false leaves the third out (the link step reads,
// it never fetches).
func (f *Format) digestSteps(ctx context.Context, rq *formats.Request, name, digest string, l lookup, withFetch bool) ([]step, *formats.VirtualPlan, error) {
	image := virtualName(rq, name)
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: image, Path: l.pathOf(image, digest), Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return nil, nil, err
	}
	locals, remotes, plan, err := f.members(ctx, rq, l.pathOf(name, digest))
	if err != nil {
		return nil, nil, err
	}
	get := func(m vmember) func(http.ResponseWriter) error {
		return func(w http.ResponseWriter) error { return l.get(ctx, m.rq, w) }
	}
	var steps []step
	for _, m := range locals {
		steps = append(steps, step{m, get(m)})
	}
	for _, m := range remotes {
		steps = append(steps, step{m, func(w http.ResponseWriter) error { return f.serveCached(ctx, m.rq, w, name, digest, l) }})
	}
	if withFetch {
		for _, m := range remotes {
			if m.pm.MayFill {
				steps = append(steps, step{m, get(m)})
			}
		}
	}
	return steps, plan, nil
}

// serveCached serves what the cache of a remote member holds at the path of the digest, without a request to the upstream. The caller's
// read of the item is decided on the canonical spelling of the name (Q-OCI-279). An item that is not cached is a miss.
func (f *Format) serveCached(ctx context.Context, mrq *formats.Request, w http.ResponseWriter, client, digest string, l lookup) error {
	allowed, err := readable(ctx, mrq, client, []string{digest}, l.pathOf)
	if err != nil {
		return err
	}
	if !allowed[0] {
		return l.unknown()
	}
	if hidden, err := viewOf(mrq).hiddenDigest(ctx, remoteName(mrq, client), digest); err != nil || hidden {
		return cmp.Or(err, l.unknown())
	}
	it, ok, err := mrq.Host.Remote().Cached(ctx, mrq, formats.Path{Path: l.pathOf(remoteName(mrq, client), digest)})
	if err != nil {
		return err
	}
	if !ok {
		return l.unknown()
	}
	if sum, ok := manifest.ParseDigest(digest); ok && l.contentType == "" {
		// A manifest about to be served from a member's cache is decided by the member's delivery rules (R-OCI-038) and refused and
		// gated like one served from the member itself (R-OCI-056, R-VULN-015).
		if err := manifestUndelivered(ctx, mrq, remoteName(mrq, client), digest, rules.KindArtifact); err != nil {
			return err
		}
		if err := refuseForeignImage(ctx, mrq, remoteName(mrq, client), sum); err != nil {
			return err
		}
		if err := refuseBlockedImage(ctx, mrq, remoteName(mrq, client), sum); err != nil {
			bringHeldDigest(ctx, mrq, remoteName(mrq, client), digest, err)
			return err
		}
	}
	vw := validatorWriter{ResponseWriter: w, digest: digest, contentType: l.contentType}
	return mrq.Host.Items().Serve(ctx, storedValidators(mrq), vw, it, formats.ServeStored)
}

// memberTags are the tags of an image name one member holds and the caller may read there; held says that the member holds anything of
// the name (a tags list, a manifest or a blob). cached are the tags whose manifest a remote member has stored, for a member the caller may
// not fill: the only tags the caller can pull from it (R-AUTHZ-008, Q-EP-97).
type memberTags struct {
	tags   []string
	held   bool
	cached map[string]bool
}

// localMemberTags reads every tag of the name a local member holds and the caller may read in it.
func (f *Format) localMemberTags(ctx context.Context, st Store, mrq *formats.Request, name string) (memberTags, error) {
	out := memberTags{}
	repo := mrq.RepoRef()
	cursor := ""
	for len(out.tags) < MaxTaglistEntries {
		page, err := st.Tags(ctx, repo.ID, name, cursor, MaxPage)
		if err != nil {
			return out, err
		}
		paths := make([]string, len(page.Tags))
		for i, t := range page.Tags {
			paths[i] = TagPath(name, t)
		}
		allowed, err := mrq.Host.PathsAllowed(ctx, mrq, formats.ActionRead, paths)
		if err != nil {
			return out, err
		}
		if err := viewOf(mrq).exposedMask(ctx, name, page.Tags, allowed); err != nil {
			return out, err
		}
		for i, t := range page.Tags {
			if allowed[i] {
				out.tags = append(out.tags, t)
			}
		}
		if page.Next == "" {
			break
		}
		cursor = page.Next
	}
	out.held = len(out.tags) > 0
	if !out.held {
		held, err := st.Holds(ctx, repo.ID, name)
		if err != nil {
			return out, err
		}
		out.held = held
	}
	return out, nil
}

// remoteMemberTags reads the stored tags list of the name from a remote member (what its cache holds or, for a caller who may fill it,
// what its upstream answers for the metadata period), without the upstream's further pages: a list the upstream cut is continued only
// when a client addresses the remote itself (H-701). A member that cannot be asked or has no such image holds nothing, unless the caller
// may not fill it (restricted): then the tags whose manifest it has stored are what it holds, with or without a stored list, and they are
// the tags it contributes (Q-EP-97).
func (f *Format) remoteMemberTags(ctx context.Context, mrq *formats.Request, client string, restricted bool) (memberTags, error) {
	gate, err := readable(ctx, mrq, client, []string{""}, func(n, _ string) string { return TaglistPath(n) })
	if err != nil {
		return memberTags{}, err
	}
	if !gate[0] {
		return memberTags{}, nil
	}
	name := remoteName(mrq, client)
	st, err := storeOf(mrq.Host)
	if err != nil {
		return memberTags{}, err
	}
	held, err := st.HeldTags(ctx, mrq.RepoRef().ID, name)
	if err != nil {
		return memberTags{}, err
	}
	held = slices.DeleteFunc(held, func(t string) bool { return !ValidTag(t) })
	listed, found, err := memberTaglist(ctx, mrq, name)
	if err != nil {
		return memberTags{}, err
	}
	if !found && (!restricted || len(held) == 0) {
		return memberTags{}, nil
	}
	tags := append(listed, held...)
	sort.Strings(tags)
	tags = slices.Compact(tags)
	allowed, err := readableMask(ctx, mrq, client, tags)
	if err != nil {
		return memberTags{}, err
	}
	out := memberTags{held: true}
	for i, t := range tags {
		if allowed[i] {
			out.tags = append(out.tags, t)
		}
	}
	if restricted {
		out.cached = make(map[string]bool, len(held))
		for _, t := range held {
			out.cached[t] = true
		}
	}
	return out, nil
}

// memberTaglist reads the tags of the stored tags list of a remote member's name; found is false when the member cannot be asked, has no
// such image or, for a caller who may not fill it, holds no list.
func memberTaglist(ctx context.Context, mrq *formats.Request, name string) (tags []string, found bool, err error) {
	d, err := mrq.Host.Remote().Metadata(ctx, mrq, formats.Path{Path: TaglistPath(name)}, "")
	if err != nil {
		if unreachable(err) || isMemberMiss(err) {
			return nil, false, nil
		}
		return nil, false, err
	}
	if d.Status.Negative {
		return nil, false, nil
	}
	raw, err := d.Bytes(ctx)
	if err != nil {
		return nil, false, err
	}
	stored, err := parseTaglist(raw)
	if err != nil {
		return nil, false, err
	}
	return stored.Tags, true, nil
}

// virtualTagsList is the tags list of an image name through a virtual repository (R-OCI-027): the union of the tags of the members the
// plan admits, each decided for the caller in its member and again on the virtual repository, sorted, without repeats, and paged as a
// direct list is (R-OCI-015).
func (f *Format) virtualTagsList(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	name := rq.Params.Get("name")
	image := virtualName(rq, name)
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: image, Path: TaglistPath(image), Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return err
	}
	query := rq.URL.Query()
	n, err := pageSize(query)
	if err != nil {
		return err
	}
	last := query.Get("last")
	if last != "" && !ValidTag(last) {
		return errs.E(errs.Invalid, errs.CodeOCITagInvalid, "The parameter last is not a tag.")
	}
	locals, remotes, plan, err := f.members(ctx, rq, TaglistPath(name))
	if err != nil {
		return err
	}
	st, err := storeOf(rq.Host)
	if err != nil {
		return err
	}
	var docs []formats.MemberDocument
	held := false
	var failure error
	for _, m := range append(locals, remotes...) {
		var mt memberTags
		var err error
		if m.pm.Tier == formats.TierLocal {
			mt, err = f.localMemberTags(ctx, st, m.rq, name)
		} else {
			mt, err = f.remoteMemberTags(ctx, m.rq, name, !m.pm.MayFill)
		}
		if err != nil {
			if !isMemberFailure(err) {
				return err
			}
			failure = cmp.Or(failure, err)
			continue
		}
		held = held || mt.held
		doc, err := json.Marshal(tagsDoc{Name: name, Tags: mt.tags})
		if err != nil {
			return errs.E(errs.Internal, errs.CodeInternal, "The registry could not encode its answer.", errs.WithCause(err))
		}
		docs = append(docs, formats.MemberDocument{
			Member: m.pm.Member, Tier: m.pm.Tier, Position: m.pm.Position, Doc: doc,
			CachedVersions: mt.cached, Restricted: m.pm.Tier != formats.TierLocal && !m.pm.MayFill,
		})
	}
	if !held && failure != nil {
		return asAddressed(rq, failure)
	}
	if !held {
		return plan.Unknown(errs.E(errs.NotFound, errs.CodeOCINameUnknown, "No member of the repository holds anything of the image name."))
	}
	merged, err := virtualAdapter{}.Merge(ctx, rq, formats.Path{Path: TaglistPath(name)}, docs)
	if err != nil {
		return err
	}
	var union mergedTaglist
	if err := json.Unmarshal(merged.Doc, &union); err != nil {
		return errs.E(errs.Internal, errs.CodeInternal, "The merged tags list is not a document the registry reads.", errs.WithCause(err))
	}
	tags := union.Tags[sort.SearchStrings(union.Tags, last+"\x00"):]
	doc := tagsDoc{Name: rq.Host.Links(rq).ClientName(name), Tags: []string{}}
	next := ""
	if n > 0 {
		doc.Tags, next, err = f.pageVisible(ctx, rq, tags, image, n)
		if err != nil {
			return err
		}
	}
	w.Header().Set("Cache-Control", "no-cache")
	if next != "" {
		w.Header().Set("Link", tagsListLink(rq, n, next))
	}
	return tagsReply(w, rq, doc)
}

// pageVisible takes the first n tags of the sorted union that the caller may read on the virtual repository itself (its exposure and the
// grants on the address the client typed), in chunks, and returns the tag a following page starts after: the last tag listed.
func (f *Format) pageVisible(ctx context.Context, rq *formats.Request, union []string, name string, n int) (tags []string, next string, err error) {
	tags = []string{}
	for start := 0; start < len(union); start += MaxPage {
		chunk := union[start:min(start+MaxPage, len(union))]
		paths := make([]string, len(chunk))
		for i, t := range chunk {
			paths[i] = TagPath(name, t)
		}
		allowed, err := rq.Host.PathsAllowed(ctx, rq, formats.ActionRead, paths)
		if err != nil {
			return nil, "", err
		}
		for i, t := range chunk {
			if !allowed[i] {
				continue
			}
			if len(tags) == n {
				return tags, tags[len(tags)-1], nil
			}
			tags = append(tags, t)
		}
	}
	return tags, "", nil
}

// unionDesc is a descriptor of a referrers answer with the digest it is deduplicated and ordered by.
type unionDesc struct {
	digest string
	raw    json.RawMessage
}

// localReferrers is the union of the local members' referrers of a virtual repository's referrers API (R-OCI-027), each page read with
// the member's listing decision, and whether a member has more or cut its page.
func localReferrers(ctx context.Context, st Store, locals []vmember, name string, subject [32]byte, artifactType string, after *[32]byte) (union []unionDesc, more, cut bool, err error) {
	for _, m := range locals {
		// A subject the endpoint does not expose in the member has no referrer there (R-OCI-057).
		if hidden, err := viewOf(m.rq).hiddenDigest(ctx, name, digestText(subject)); err != nil || hidden {
			if err != nil {
				return nil, false, false, err
			}
			continue
		}
		pg, err := readReferrers(ctx, st, m.rq.RepoRef().ID, name, subject, artifactType, after, func(ms []rows.Manifest) ([]bool, error) {
			paths := make([]string, len(ms))
			for i, x := range ms {
				paths[i] = ManifestPath(name, digestText(x.Digest))
			}
			return m.rq.Host.PathsAllowed(ctx, m.rq, formats.ActionRead, paths)
		})
		if err != nil {
			return nil, false, false, err
		}
		more, cut = more || pg.more, cut || pg.cut
		for _, d := range pg.descs {
			raw, err := json.Marshal(d)
			if err != nil {
				return nil, false, false, errs.E(errs.Internal, errs.CodeInternal, "The registry could not encode its answer.", errs.WithCause(err))
			}
			union = append(union, unionDesc{d.Digest, raw})
		}
	}
	return union, more, cut, nil
}

// virtualReferrers is the referrers API through a virtual repository (R-OCI-027): the union of the members' descriptors for the digest,
// deduplicated by digest, in digest order, filtered by artifactType and paged by R-OCI-016. A virtual repository without a local member
// whose remote members all have no referrers API answers 404, as the remote does, so that the client falls back to the tag schema.
func (f *Format) virtualReferrers(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	name := rq.Params.Get("name")
	subject, ok := digestFromText(rq.Params.Get("digest"))
	if !ok {
		return errs.E(errs.Invalid, errs.CodeOCIDigestInvalid, "The digest is not a sha256 digest.")
	}
	dgst := digestText(subject)
	image := virtualName(rq, name)
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: image, Path: ManifestPath(image, dgst), Actions: []formats.Action{formats.ActionRead}}); err != nil {
		return err
	}
	query := rq.URL.Query()
	artifactType := query.Get("artifactType")
	if len(artifactType) > maxArtifactTypeBytes {
		return errs.E(errs.Invalid, errs.CodeOCIUnsupported, "The parameter artifactType is longer than 255 bytes.")
	}
	var after *[32]byte
	last := query.Get("last")
	if last != "" {
		d, ok := digestFromText(last)
		if !ok {
			return errs.E(errs.Invalid, errs.CodeOCIDigestInvalid, "The parameter last is not a sha256 digest.")
		}
		after = &d
	}
	locals, remotes, plan, err := f.members(ctx, rq, ManifestPath(name, dgst))
	if err != nil {
		return err
	}
	st, err := storeOf(rq.Host)
	if err != nil {
		return err
	}
	union, more, cut, err := localReferrers(ctx, st, locals, name, subject, artifactType, after)
	if err != nil {
		return err
	}
	answered := len(locals) > 0
	var failure, refusal error
	for _, m := range remotes {
		// The referrers of a manifest a member's rules refuse are that member's refusal, a miss the answer names when no member
		// answers (R-OCI-038, Q-CUR-8).
		if err := manifestUndelivered(ctx, m.rq, remoteName(m.rq, name), dgst, rules.KindDocument); err != nil {
			if !errs.IsRuleRefusal(err) {
				return err
			}
			refusal = cmp.Or(refusal, err)
			continue
		}
		list, err := f.remoteReferrerList(ctx, m.rq, name, dgst, artifactType)
		switch {
		case err == nil:
		case isMemberMiss(err) || unreachable(err):
			continue
		case isMemberFailure(err):
			failure = cmp.Or(failure, err)
			continue
		default:
			return err
		}
		answered = true
		for _, raw := range list {
			var d struct {
				Digest string `json:"digest"`
			}
			if json.Unmarshal(raw, &d) == nil && (last == "" || d.Digest > last) {
				union = append(union, unionDesc{d.Digest, raw})
			}
		}
	}
	if !answered {
		if failure != nil {
			return asAddressed(rq, failure)
		}
		if refusal != nil {
			return refusal
		}
		return plan.Unknown(errs.E(errs.NotFound, errs.CodeOCINameUnknown, "No member of the repository serves referrers for this digest."))
	}
	slices.SortStableFunc(union, func(a, b unionDesc) int { return cmp.Compare(a.digest, b.digest) })
	union = slices.CompactFunc(union, func(a, b unionDesc) bool { return a.digest == b.digest })
	if union, err = withoutHidingAttestations(ctx, st, locals, append(slices.Clone(locals), remotes...), name, subject, union); err != nil {
		return err
	}
	page, cursor, cutOff, err := f.pageReferrers(ctx, rq, image, union)
	if err != nil {
		return err
	}
	h := w.Header()
	if artifactType != "" {
		h.Set("OCI-Filters-Applied", "artifactType")
	}
	if cut {
		h.Set("Quader-Annotations-Cut", "true")
	}
	if more || cutOff {
		h.Set("Link", referrersLink(rq, artifactType, cursor))
	}
	h.Set("Cache-Control", "no-cache")
	return jsonReply(w, http.StatusOK, mediaTypeImageIndex, struct {
		SchemaVersion int               `json:"schemaVersion"`
		MediaType     string            `json:"mediaType"`
		Manifests     []json.RawMessage `json:"manifests"`
	}{2, mediaTypeImageIndex, page})
}

// withoutHidingAttestations leaves Quader's attestation referrers out of the union when a member holds an older cosign signature tag of
// the subject (`sha256-<hex>.sig` or `.att`), as ReferrerPlacement keeps them out of the one repository (R-SIG-054, Q-SIG-66): cosign
// stops reading the older tag once it finds a bundle among the referrers. A remote member counts with the tags it has cached; one only its
// upstream holds is not seen. Quader writes its referrers into local repositories only, so the locals are asked which digests are its.
func withoutHidingAttestations(ctx context.Context, st Store, locals, members []vmember, name string, subject [32]byte, union []unionDesc) ([]unionDesc, error) {
	if len(union) == 0 || len(locals) == 0 {
		return union, nil
	}
	hidden, err := olderSignatureTag(ctx, members, name, subject)
	if err != nil || !hidden {
		return union, err
	}
	ids := make([]int64, len(locals))
	for i, m := range locals {
		ids[i] = m.rq.RepoRef().ID
	}
	digests := make([][32]byte, 0, len(union))
	for _, d := range union {
		if b, ok := digestFromText(d.digest); ok {
			digests = append(digests, b)
		}
	}
	ours, err := st.AttestationReferrers(ctx, ids, digests)
	if err != nil || len(ours) == 0 {
		return union, err
	}
	drop := make(map[string]bool, len(ours))
	for _, d := range ours {
		drop[digestText(d)] = true
	}
	return slices.DeleteFunc(union, func(d unionDesc) bool { return drop[d.digest] }), nil
}

// olderSignatureTag reports whether one of the members holds a tag of the older cosign layout for the subject, a remote under the name
// its upstream spells.
func olderSignatureTag(ctx context.Context, members []vmember, name string, subject [32]byte) (bool, error) {
	base := "sha256-" + hex.EncodeToString(subject[:])
	for _, m := range members {
		for _, suffix := range []string{".sig", ".att"} {
			_, found, err := m.rq.Host.Items().Stat(ctx, m.rq.RepoRef(), formats.Path{Path: TagPath(remoteName(m.rq, name), base+suffix)})
			if err != nil {
				return false, err
			}
			if found {
				return true, nil
			}
		}
	}
	return false, nil
}

// pageReferrers keeps the descriptors of the union the caller may read on the virtual repository itself, up to a page of MaxPage
// descriptors and MaxReferrersBytes. cursor is the digest of the last descriptor listed; cutOff says that descriptors follow it.
func (f *Format) pageReferrers(ctx context.Context, rq *formats.Request, name string, union []unionDesc) (page []json.RawMessage, cursor string, cutOff bool, err error) {
	page = []json.RawMessage{}
	paths := make([]string, len(union))
	for i, d := range union {
		paths[i] = ManifestPath(name, d.digest)
	}
	allowed := make([]bool, 0, len(union))
	for start := 0; start < len(paths); start += MaxPage {
		part, err := rq.Host.PathsAllowed(ctx, rq, formats.ActionRead, paths[start:min(start+MaxPage, len(paths))])
		if err != nil {
			return nil, "", false, err
		}
		allowed = append(allowed, part...)
	}
	total := 0
	for i, d := range union {
		if !allowed[i] {
			continue
		}
		if len(page) >= MaxPage || (len(page) > 0 && total+len(d.raw)+1 > MaxReferrersBytes) {
			return page, cursor, true, nil
		}
		total += len(d.raw) + 1
		page = append(page, d.raw)
		cursor = d.digest
	}
	return page, cursor, false, nil
}
