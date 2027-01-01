package formattest

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
)

// CheckSignatures is check 18 (signatures.md R-SIG-022): the format declares its signatures, every kind it declares has a signed
// sample that Detect names with its subject and locator, committing a sample raises no version row that names the signature, and a
// format that declares none detects nothing over every content case.
const CheckSignatures Check = 18

// SignatureCase is a signed sample of one kind a format declares (check 18). The sample is stored at Path: by Commit, through the
// in-memory host the way a client or a remote's fill stores it (an upload route, Ingest().Commit); or, for a document a remote's fill
// stores and no item holds, as Body. The kit builds the event from what was stored and asks Detect.
type SignatureCase struct {
	// Kind is the Name of the declared kind the sample is of.
	Kind string
	// Path is the canonical path of the stored sample.
	Path string
	// Commit stores the sample; nil for a remote's document, which Body holds.
	Commit func(h *Host) error
	// Body is the stored document of a remote (Commit nil), and MediaType its type.
	Body      []byte
	MediaType string
	// Class is the class of the repository the sample is stored in; "" is local for Commit and remote for Body.
	Class formats.Class
	// Want are the candidates Detect must name, each matched by one candidate with the same source, location, part, role, subject
	// (Subject, SubjectPath, SubjectName) and object (Path, Blob, Locator, SHA256 when set, Raw when set); SchemeHint is compared
	// when set.
	Want []formats.SignatureCandidate
	// RemoveSubject, for a format whose signature follows its subject (OCI's referrers and attachment tags, signatures.md R-SIG-025),
	// removes the subject of a committed sample the way a client does; the kit then holds that nothing is stored at Path any more.
	// nil for a signature that stays when its subject goes (a generic file's sibling, a document's entry).
	RemoveSubject func(h *Host) error
}

// GateCase is a stored item and what the format's Gate names of it (check 18, signatures.md R-SIG-063).
type GateCase struct {
	// Name says which row of the format's classification the case is.
	Name string
	// Seed stores the item and whatever the format's Gate reads of its data port; Path is the item the kit asks about.
	Seed func(h *Host) error
	Path string
	// Class is the class of the repository; "" is local.
	Class formats.Class
	// Want is the kind Gate must name, and Covering the stored items whose digests a GateArtifact's Covering must hold (it may hold
	// more); empty for none.
	Want     formats.GateKind
	Covering []string
	// Attested is whether AttestationSubjects must name the item a subject of Quader's receipt attestation (signatures.md R-SIG-044),
	// under a non-empty name; false: it must not. A format whose declaration attests something has at least one case that is.
	Attested bool
}

// ContentOf serves bytes as the content of a [formats.SignatureEvent], for the kit and a format's own tests of its detector.
func ContentOf(b []byte) formats.SignatureContent { return byteContent(b) }

type byteContent []byte

func (b byteContent) Size() int64 { return int64(len(b)) }

func (b byteContent) Bytes(max int64) ([]byte, error) {
	if int64(len(b)) > max {
		return nil, fmt.Errorf("the content is %d bytes, more than %d", len(b), max)
	}
	return b, nil
}

func (b byteContent) ReaderAt() (io.ReaderAt, error) { return bytes.NewReader(b), nil }

// StoredVersion is a live version of the in-memory host with the path of its lead item, its attributes and its stored pre-release flag,
// which the lists read (Q-ARCH-1507). Unlisted says that it was stored as one its upstream's document leaves out (formats.NewVersion).
type StoredVersion struct {
	ID                         formats.VersionID
	Package, Version, LeadPath string
	Attributes                 json.RawMessage
	Prerelease, Unlisted       bool
}

// StoredVersions returns the live versions of the host's packages, for check 18, a format's own tests and a twin of a data port that
// reads the version rows; it is no read of the package store.
func (h *Host) StoredVersions() []StoredVersion {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []StoredVersion
	for _, v := range h.vers {
		if v.trashed || v.deleted {
			continue
		}
		sv := StoredVersion{ID: v.id, Version: v.version, Attributes: v.attrs, Prerelease: v.pre, Unlisted: v.unlisted}
		if p, ok := h.pkgByID[v.pkg]; ok {
			sv.Package = p.name
		}
		if it, ok := h.byID[v.lead]; ok {
			sv.LeadPath = it.ref.Path
		}
		out = append(out, sv)
	}
	return out
}

// LiveItems returns the live files below a path prefix with the SHA-256 of their content: what a format's data port twin reads where
// the PostgreSQL port reads the items table (OCI's tags that point at a manifest).
func (h *Host) LiveItems(prefix string) map[string][32]byte {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := map[string][32]byte{}
	for p, rec := range h.items {
		if rec.removed || !strings.HasPrefix(p, prefix) {
			continue
		}
		var d [32]byte
		copy(d[:], rec.digests.SHA256)
		out[p] = d
	}
	return out
}

// SignatureEventOf builds the event the core hands a detector for the item stored at p, or false when nothing is stored there.
func (h *Host) SignatureEventOf(p string, origin formats.Origin) (formats.SignatureEvent, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	rec, ok := h.items[p]
	if !ok || rec.removed {
		return formats.SignatureEvent{}, false
	}
	return formats.SignatureEvent{
		Origin: origin, Repo: h.ref, Item: rec.ref, Path: formats.Path{Path: p}, MediaType: rec.media, Digests: rec.digests,
		Content: ContentOf(rec.data),
	}, true
}

// signatures is check 18.
func (r *run) signatures() {
	sa := r.f.Signatures()
	if sa == nil {
		r.failf("Signatures() returns nil: every format declares its signatures or why it has none (R-SIG-022)")
		return
	}
	decl := sa.Declaration()
	if decl.None != "" {
		r.signaturesNone(sa)
		if decl.Attests != "" {
			// A format without signatures whose artifacts Quader attests (Go's module zips) names them as one with signatures does.
			r.gateCases(sa, "the format attests artifacts")
		}
		return
	}
	cases := map[string]int{}
	for _, c := range r.fx.Signatures {
		cases[c.Kind]++
	}
	for _, k := range decl.Kinds {
		if cases[k.Name] == 0 {
			r.failf("the declared signature kind %q has no case in Fixture.Signatures", k.Name)
		}
	}
	known := map[string]bool{}
	for _, k := range decl.Kinds {
		known[k.Name] = true
	}
	for _, c := range r.fx.Signatures {
		if !known[c.Kind] {
			r.failf("signature case %q names no declared kind", c.Kind)
			continue
		}
		r.signatureCase(sa, c)
	}
	r.gateCases(sa, "the format declares signature kinds")
}

// gateCases asks Gate and AttestationSubjects about every GateCase of the fixture (R-SIG-063, R-SIG-044) and holds a format that attests
// something to at least one attested case; why says why the fixture needs cases.
func (r *run) gateCases(sa formats.SignatureAdapter, why string) {
	if len(r.fx.GateCases) == 0 {
		r.failf("%s and its fixture has no GateCases: every such format names what the gate of a repository judges and what Quader attests (R-SIG-063, R-SIG-044)", why)
	}
	attested := false
	for _, c := range r.fx.GateCases {
		r.gateCase(sa, c)
		attested = attested || c.Attested
	}
	if sa.Declaration().Attests != "" && !attested {
		r.failf("the format declares what Quader attests (%q) and no GateCase is Attested: every format names what its receipt attestation is about (R-SIG-044)",
			sa.Declaration().Attests)
	}
}

// gateCase stores one item and asks Gate about it (R-SIG-063): the kind, and the covering items' digests for an artifact.
func (r *run) gateCase(sa formats.SignatureAdapter, c GateCase) {
	h := r.host(c.Class)
	if c.Seed != nil {
		if err := c.Seed(h); err != nil {
			r.failf("gate case %q: the seed fails: %v", c.Name, err)
			return
		}
	}
	blob, ok := h.storedDigest(c.Path)
	if !ok {
		r.failf("gate case %q: nothing is stored at %q after the seed", c.Name, c.Path)
		return
	}
	got, err := sa.Gate(context.Background(), h, h.Ref(), []formats.GateItem{{Path: c.Path, Blob: blob}})
	if err != nil {
		r.failf("gate case %q: Gate fails: %v", c.Name, err)
		return
	}
	if len(got) != 1 {
		r.failf("gate case %q: Gate answers %d subjects for one item", c.Name, len(got))
		return
	}
	if got[0].Kind != c.Want {
		r.failf("gate case %q: Gate names %s at %q, want %s (R-SIG-063)", c.Name, got[0].Kind, c.Path, c.Want)
	}
	r.attestationCase(sa, h, c, blob)
	for _, p := range c.Covering {
		d, ok := h.storedDigest(p)
		if !ok {
			r.failf("gate case %q: nothing is stored at the covering %q", c.Name, p)
			continue
		}
		if !slices.Contains(got[0].Covering, d) {
			r.failf("gate case %q: Gate does not name %q as covering %q", c.Name, p, c.Path)
		}
	}
}

// attestationCase asks AttestationSubjects about the item of a gate case (R-SIG-044): attested exactly as the case says, an attested one
// under a name.
func (r *run) attestationCase(sa formats.SignatureAdapter, h *Host, c GateCase, blob [32]byte) {
	got, err := sa.AttestationSubjects(context.Background(), h, h.Ref(), []formats.AttestationItem{{Path: c.Path, Blob: blob}})
	switch {
	case err != nil:
		r.failf("gate case %q: AttestationSubjects fails: %v", c.Name, err)
	case len(got) != 1:
		r.failf("gate case %q: AttestationSubjects answers %d subjects for one item", c.Name, len(got))
	case got[0].Attested != c.Attested:
		r.failf("gate case %q: AttestationSubjects names %q attested %v, want %v (R-SIG-044: Quader attests the artifacts a client fetches, never a carrier of a signature)",
			c.Name, c.Path, got[0].Attested, c.Attested)
	case got[0].Attested && got[0].Name == "":
		r.failf("gate case %q: AttestationSubjects attests %q under no name (R-SIG-051)", c.Name, c.Path)
	}
}

// storedDigest is the SHA-256 of the live item at p.
func (h *Host) storedDigest(p string) ([32]byte, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	rec, ok := h.items[p]
	if !ok || rec.removed || len(rec.digests.SHA256) != 32 {
		return [32]byte{}, false
	}
	return [32]byte(rec.digests.SHA256), true
}

// signatureCase stores one sample, asks Detect and compares what it names with the case; then holds that no version names it.
func (r *run) signatureCase(sa formats.SignatureAdapter, c SignatureCase) {
	class := c.Class
	if class == "" {
		class = formats.Local
		if c.Commit == nil {
			class = formats.Remote
		}
	}
	h := r.host(class)
	var ev formats.SignatureEvent
	if c.Commit != nil {
		if err := c.Commit(h); err != nil {
			r.failf("signature case %q: storing the sample fails: %v", c.Kind, err)
			return
		}
		var ok bool
		if ev, ok = h.SignatureEventOf(c.Path, formats.OriginUpload); !ok {
			r.failf("signature case %q: nothing is stored at %q after the sample was committed", c.Kind, c.Path)
			return
		}
		if class == formats.Remote {
			ev.Origin = formats.OriginFill
		}
		// A signature embedded in its subject (NuGet's .signature.p7s) is carried by the version's own file, which is a version for that.
		for _, v := range h.StoredVersions() {
			for _, w := range c.Want {
				if w.Source == formats.SignatureSourceEmbedded {
					continue
				}
				if loc, _, _ := strings.Cut(w.Location, "#"); v.LeadPath == loc || v.LeadPath == c.Path {
					r.failf("signature case %q: committing the sample made the version %s %s of the signature at %q (R-SIG-022: a signature is never a version)",
						c.Kind, v.Package, v.Version, v.LeadPath)
				}
			}
		}
	} else {
		ev = formats.SignatureEvent{
			Origin: formats.OriginFill, Repo: h.Ref(), Path: formats.Path{Path: c.Path}, MediaType: c.MediaType,
			Digests: digests(c.Body), Content: ContentOf(c.Body),
		}
	}
	got, err := sa.Detect(context.Background(), ev)
	if err != nil {
		r.failf("signature case %q: Detect fails: %v", c.Kind, err)
		return
	}
	r.signatureFollows(h, c)
	if len(c.Want) == 0 {
		r.failf("signature case %q wants no candidate", c.Kind)
	}
	for _, w := range c.Want {
		if !anyCandidate(got, w) {
			r.failf("signature case %q: Detect names no candidate like %s; it named %s", c.Kind, describeCandidate(w), describeCandidates(got))
		}
	}
	for _, g := range got {
		switch {
		case !formats.SignatureRoleValid(g.Role):
			r.failf("signature case %q: a candidate has the role %q", c.Kind, g.Role)
		case !formats.SignatureSourceValid(g.Source):
			r.failf("signature case %q: a candidate has the source %q", c.Kind, g.Source)
		case g.SchemeHint != "" && !formats.SignatureSchemeValid(g.SchemeHint):
			r.failf("signature case %q: a candidate has the scheme %q", c.Kind, g.SchemeHint)
		case g.Location == "":
			r.failf("signature case %q: a candidate has no location", c.Kind)
		case g.Subject == [32]byte{} && g.SubjectPath == "":
			r.failf("signature case %q: a candidate names no subject", c.Kind)
		case len(g.Object.Raw) > formats.MaxSignatureRaw:
			r.failf("signature case %q: a candidate keeps %d bytes, more than %d", c.Kind, len(g.Object.Raw), formats.MaxSignatureRaw)
		}
	}
}

// signatureFollows removes the subject of a committed sample whose case says the signature follows it, and holds that its carrier went
// with it (R-SIG-025).
func (r *run) signatureFollows(h *Host, c SignatureCase) {
	if c.RemoveSubject == nil || c.Commit == nil {
		return
	}
	if err := c.RemoveSubject(h); err != nil {
		r.failf("signature case %q: removing the subject fails: %v", c.Kind, err)
		return
	}
	if _, ok := h.SignatureEventOf(c.Path, formats.OriginUpload); ok {
		r.failf("signature case %q: the subject was removed and the signature at %q stayed (R-SIG-025: a signature follows its subject)", c.Kind, c.Path)
	}
}

// signaturesNone holds a format without signatures to detecting nothing over every content case it serves.
func (r *run) signaturesNone(sa formats.SignatureAdapter) {
	if len(r.fx.Signatures) > 0 {
		r.failf("the format declares no signatures (%s) and its fixture has signature cases", sa.Declaration().None)
	}
	for _, c := range r.fx.Content {
		h := r.contentHost(c, false, nil)
		if c.Seed != nil {
			if err := c.Seed(h); err != nil {
				continue
			}
		}
		h.mu.Lock()
		paths := make([]string, 0, len(h.items))
		for p := range h.items {
			paths = append(paths, p)
		}
		h.mu.Unlock()
		for _, p := range paths {
			ev, ok := h.SignatureEventOf(p, formats.OriginUpload)
			if !ok {
				continue
			}
			if got, _ := sa.Detect(context.Background(), ev); len(got) > 0 {
				r.failf("the format declares no signatures and Detect names %d at %q", len(got), p)
			}
			blob, _ := h.storedDigest(p)
			got, err := sa.Gate(context.Background(), h, h.Ref(), []formats.GateItem{{Path: p, Blob: blob}})
			if err != nil || len(got) != 1 || got[0].Kind != formats.GateNone {
				r.failf("the format declares no signatures and Gate does not answer GateNone at %q (R-SIG-063): %v %v", p, got, err)
			}
			if sa.Declaration().AttestsNone == "" {
				continue
			}
			subs, err := sa.AttestationSubjects(context.Background(), h, h.Ref(), []formats.AttestationItem{{Path: p, Blob: blob}})
			if err != nil || len(subs) != 1 || subs[0].Attested {
				r.failf("the format attests nothing (%s) and AttestationSubjects names %q attested (R-SIG-044): %v %v", sa.Declaration().AttestsNone, p, subs, err)
			}
		}
	}
}

func anyCandidate(got []formats.SignatureCandidate, w formats.SignatureCandidate) bool {
	for _, g := range got {
		if sameCandidate(g, w) {
			return true
		}
	}
	return false
}

func sameCandidate(g, w formats.SignatureCandidate) bool {
	return g.Source == w.Source && g.Location == w.Location && g.Part == w.Part && g.Role == w.Role && g.Subject == w.Subject &&
		g.SubjectPath == w.SubjectPath && g.SubjectName == w.SubjectName && (w.SchemeHint == "" || g.SchemeHint == w.SchemeHint) &&
		sameLocator(g.Object, w.Object) && sameLocator(g.SignedContent, w.SignedContent)
}

func sameLocator(g, w formats.SignatureLocator) bool {
	return g.Path == w.Path && g.Blob == w.Blob && g.Locator == w.Locator && (w.SHA256 == [32]byte{} || g.SHA256 == w.SHA256) &&
		(w.Raw == nil || bytes.Equal(g.Raw, w.Raw))
}

func describeCandidate(c formats.SignatureCandidate) string {
	return fmt.Sprintf("{%s %s part %d %s subject %x%s%s object %s}", c.Source, c.Location, c.Part, c.Role, c.Subject[:4], pathOr(" path ", c.SubjectPath),
		pathOr(" name ", c.SubjectName), describeLocator(c.Object))
}

func describeLocator(l formats.SignatureLocator) string {
	switch {
	case l.Path != "":
		return "path " + l.Path
	case l.Raw != nil:
		return fmt.Sprintf("%d raw bytes", len(l.Raw))
	}
	return fmt.Sprintf("blob %x %s", l.Blob[:4], l.Locator)
}

func describeCandidates(cs []formats.SignatureCandidate) string {
	if len(cs) == 0 {
		return "none"
	}
	parts := make([]string, len(cs))
	for i, c := range cs {
		parts[i] = describeCandidate(c)
	}
	return strings.Join(parts, ", ")
}

func pathOr(prefix, s string) string {
	if s == "" {
		return ""
	}
	return prefix + s
}
