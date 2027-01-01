package store

import (
	"bytes"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/signatures/anchors"
)

// One comparison decides what of an anchor's change is journaled, what the replay makes of it and what is in effect already: the cut
// ([anchorContent.cut], R-SIG-039, R-SIG-041, Q-SIG-8420).

// onlyAdds reports whether an anchor's change from before to after takes nothing away and tightens nothing, on or off: the state before is
// within the state after. Such a change is not journaled. Nor is one of neither the switch nor the material, whatever it holds.
func onlyAdds(kind string, before, after AnchorState) bool {
	if before.Enabled == after.Enabled && string(before.Material) == string(after.Material) {
		return true
	}
	return (after.Enabled || !before.Enabled) && readAnchor(kind, before.Material).within(readAnchor(kind, after.Material))
}

// addsAuthority reports whether a change, or the creation of an anchor from the zero row, brings a timestamping authority into force: the
// anchor is on after it and holds one it did not have in use before. Such an authority can prove an earlier time of a signature, at which
// its signer's certificate was not valid, and so end a trust row (R-SIG-007, Q-SIG-95510).
func addsAuthority(before, after anchorRow) bool {
	authorities := func(a anchorRow) []*x509.Certificate {
		c := readAnchor(a.Kind, a.Material)
		if !a.Enabled || c == nil || c.parsed.CA == nil || c.parsed.CA.Use != anchors.UseTimestamping {
			return nil
		}
		return c.parsed.CA.Certificates
	}
	had := authorities(before)
	return slices.ContainsFunc(authorities(after), func(c *x509.Certificate) bool { return !slices.ContainsFunc(had, c.Equal) })
}

// maxProjectKey is the length of the longest project key (qname.ValidProjectKey).
const maxProjectKey = 32

// entryFits refuses material whose journal entry audit would refuse with its transaction, so that every stored anchor can be switched off
// and narrowed (R-SIG-015): it measures the largest entry a change of such an anchor writes, a project's with the longest key a project
// can have, whatever the scope. Nil for material that fits.
func entryFits(key, kind string, material json.RawMessage) *errs.FieldError {
	entry := details(AnchorUpdatedEntry{
		ID: math.MaxInt64, Scope: anchors.ScopeProject, Key: key, ProjectID: uuid.Max.String(), ProjectKey: strings.Repeat("x", maxProjectKey),
		Kind: kind, After: AnchorState{Material: material},
	})
	over := len(entry) - audit.MaxDocument
	if over <= 0 {
		return nil
	}
	most := int64(len(material) - over)
	f := errs.AtMost("/"+anchors.MemberOf(kind), most, errs.UnitBytes).
		Saying(fmt.Sprintf("The material is at most %d bytes as Quader stores it, so that the journal of a restore can hold a change of the anchor.", most))
	return &f
}

// anchorReplay is what the replay makes of an anchor's update.
type anchorReplay struct {
	outcome journal.Outcome
	// write is the anchor's new state; nil when nothing is written.
	write *AnchorState
	// mark says that the two states have no cut: the anchor's page shows it until somebody decides about the anchor (Q-SIG-66850).
	mark bool
	// detail is the journaled state of an anchor without a cut ([suspendedDetail]), note what somebody has to look at.
	detail json.RawMessage
	note   string
}

// decideAnchor replays an update on the anchor's stored state (R-SIG-041): the anchor gets the cut of its material with the journaled one
// and is on only when both states are. It is built from the anchor's own pieces, so a replay adds nothing. Where there is no cut the anchor
// is switched off and keeps its material (suspended); one that is off already is in effect with a note (Q-HA-77310).
func decideAnchor(kind string, current, after AnchorState) anchorReplay {
	journaled := readAnchor(kind, after.Material)
	cut := readAnchor(kind, current.Material).cut(journaled)
	switch {
	case cut == nil && !current.Enabled:
		return anchorReplay{
			outcome: journal.AlreadyInEffect, mark: true, detail: suspendedDetail(journaled, after.Enabled), note: journal.NoteKeepsMore,
		}
	case cut == nil:
		return anchorReplay{
			outcome: journal.Suspended, write: &AnchorState{Material: current.Material}, mark: true, detail: suspendedDetail(journaled, after.Enabled),
		}
	case !cut.narrower && (after.Enabled || !current.Enabled):
		return anchorReplay{outcome: journal.AlreadyInEffect}
	}
	r := anchorReplay{outcome: journal.Applied, write: &AnchorState{Enabled: current.Enabled && after.Enabled, Material: cut.material}}
	if len(cut.changed) > 0 {
		r.note = "The anchor lost " + strings.Join(cut.changed, ", ") +
			": the journaled state holds it under the same fingerprint with other content or another key ID. Compare the two and add it again if it belongs there."
	}
	return r
}

// anchorSubject names the anchor of an entry in the replay's line: a key is unique in a scope and a project alone, and an ID says nothing to
// who reads the report.
func anchorSubject(scope, projectKey, key string) string {
	if scope == anchors.ScopeProject {
		return "signature anchor " + projectKey + "/" + key
	}
	return "signature anchor " + key + " (" + scope + ")"
}

// The bounds of a suspended anchor's detail: one line that is read beside the anchor's page. The journal keeps the whole state.
const (
	maxDetailBytes        = 2 << 10
	maxDetailFingerprints = 8
)

// suspendedAnchor is a journaled state as the replay prints it: what the anchor's page and the audit log show of one, without a certificate
// and without a key.
type suspendedAnchor struct {
	Enabled          bool              `json:"enabled"`
	Unreadable       bool              `json:"unreadable,omitempty"`
	Kind             string            `json:"kind,omitempty"`
	Fingerprints     []suspendedPiece  `json:"fingerprints,omitempty"`
	FingerprintCount int               `json:"fingerprintCount,omitempty"`
	Use              string            `json:"use,omitempty"`
	Subject          map[string]string `json:"subject,omitempty"`
	SubjectAltNames  []string          `json:"subjectAltNames,omitempty"`
	Issuer           string            `json:"issuer,omitempty"`
	Identity         string            `json:"identity,omitempty"`
	IdentityPattern  string            `json:"identityPattern,omitempty"`
}

// suspendedPiece is a fingerprint, for a public key with the members that restrict it.
type suspendedPiece struct {
	Kind    string    `json:"kind"`
	Value   string    `json:"value"`
	KeyID   string    `json:"keyid,omitempty"`
	Expires time.Time `json:"expires,omitzero"`
}

// suspendedDetail is the detail of a journaled state the anchor cannot be cut to, at most maxDetailBytes: its switch, the first
// fingerprints with their count, and its restrictions, of which a longer one is cut and ends in "…". c is nil for material that does not
// read.
func suspendedDetail(c *anchorContent, enabled bool) json.RawMessage {
	if c == nil {
		return details(suspendedAnchor{Enabled: enabled, Unreadable: true})
	}
	for limit := maxDetailBytes; ; limit /= 2 {
		if d := details(c.suspended(enabled, limit)); len(d) <= maxDetailBytes || limit == 0 {
			return d
		}
	}
}

// suspended is suspendedDetail with each restriction cut to limit bytes.
func (c *anchorContent) suspended(enabled bool, limit int) suspendedAnchor {
	short := func(s string) string {
		if len(s) <= limit {
			return s
		}
		return strings.ToValidUTF8(s[:limit], "") + "…"
	}
	out := suspendedAnchor{Enabled: enabled, Kind: c.kind, FingerprintCount: len(c.parsed.Describes)}
	for i, f := range c.parsed.Describes[:min(len(c.parsed.Describes), maxDetailFingerprints)] {
		p := suspendedPiece{Kind: f.Kind, Value: f.Value}
		if c.kind == anchors.KindPublicKey {
			p.KeyID, p.Expires = c.parsed.Public[i].KeyID, c.parsed.Public[i].Expires
		}
		out.Fingerprints = append(out.Fingerprints, p)
	}
	if ca := c.parsed.CA; ca != nil {
		out.Use, out.Subject = ca.Use, maps.Clone(ca.Subject)
		for attr, v := range out.Subject {
			out.Subject[attr] = short(v)
		}
		for _, p := range c.material.CA.SubjectAltNames {
			out.SubjectAltNames = append(out.SubjectAltNames, short(p))
		}
	}
	if s := c.material.Sigstore; s != nil {
		out.Issuer, out.Identity, out.IdentityPattern = short(s.Issuer), short(s.Identity), short(s.IdentityPattern)
	}
	return out
}

// anchorContent is an anchor's material read for a comparison of all its members.
type anchorContent struct {
	kind     string
	raw      json.RawMessage
	material anchors.Material
	parsed   *anchors.Parsed
}

// readAnchor reads material strictly: nil for what does not parse as material of the kind or holds a member that is not known, which
// could be a restriction.
func readAnchor(kind string, raw json.RawMessage) *anchorContent {
	var m anchors.Material
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil || dec.More() {
		return nil
	}
	p, err := anchors.Parse(kind, m)
	if err != nil || p == nil {
		return nil
	}
	return &anchorContent{kind: kind, raw: raw, material: m, parsed: p}
}

// anchorCut is what an anchor keeps of its material beside another state.
type anchorCut struct {
	material json.RawMessage
	// narrower is false when nothing was taken away or tightened; the material is then the anchor's as it is stored.
	narrower bool
	// changed are the fingerprints of the pieces taken away that the other state shows too, with other content or another key ID.
	changed []string
}

// cut is what c and o both hold, written from c's own pieces: the certificates and keys of c that o holds unchanged, a public key with the
// earlier of the two ends, and the restrictions of both. Nil where no such material can be written: no common piece, restrictions that
// do not order, a use or a Sigstore identity that differs, or a side that did not read.
func (c *anchorContent) cut(o *anchorContent) *anchorCut {
	if c == nil || o == nil || c.kind != o.kind {
		return nil
	}
	m := c.material
	var narrower, ok bool
	switch c.kind {
	case anchors.KindCA:
		m.CA, narrower, ok = c.cutCA(o)
	case anchors.KindOpenPGP:
		m.OpenPGP, narrower, ok = c.cutOpenPGP(o)
	case anchors.KindPublicKey:
		m.PublicKey, narrower, ok = c.cutPublicKeys(o)
	case anchors.KindSigstore:
		ok = c.sameIdentity(o)
	}
	switch {
	case !ok:
		return nil
	case !narrower:
		return &anchorCut{material: c.raw}
	}
	raw, err := encodeMaterial(m)
	if err != nil {
		return nil
	}
	left := readAnchor(c.kind, raw)
	if left == nil {
		return nil
	}
	return &anchorCut{material: raw, narrower: true, changed: c.changed(left, o)}
}

// within reports whether c holds nothing beyond o: every piece of c is in o and every restriction of o is in c. Material that did not
// read is within nothing.
func (c *anchorContent) within(o *anchorContent) bool {
	cut := c.cut(o)
	return cut != nil && !cut.narrower
}

func (c *anchorContent) cutCA(o *anchorContent) (*anchors.CAMaterial, bool, bool) {
	if c.parsed.CA.Use != o.parsed.CA.Use {
		return nil, false, false
	}
	out := *c.material.CA
	var kept strings.Builder
	dropped := false
	for _, cert := range c.parsed.CA.Certificates {
		if !slices.ContainsFunc(o.parsed.CA.Certificates, cert.Equal) {
			dropped = true
			continue
		}
		kept.Write(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw}))
	}
	subject, moreSubject, ok := bothSubjects(c.parsed.CA.Subject, o.parsed.CA.Subject)
	if !ok || kept.Len() == 0 {
		return nil, false, false
	}
	names, fewerNames, ok := bothNames(out.SubjectAltNames, o.material.CA.SubjectAltNames)
	if !ok {
		return nil, false, false
	}
	if dropped {
		out.Certificates = kept.String()
	}
	out.Subject, out.SubjectAltNames = subject, names
	return &out, dropped || moreSubject || fewerNames, true
}

// bothSubjects are the attributes of two subject restrictions together, and whether that is more than a; false for an attribute with two
// values, which no subject meets.
func bothSubjects(a, b map[string]string) (both map[string]string, more, ok bool) {
	both = maps.Clone(a)
	for attr, v := range b {
		have, named := a[attr]
		switch {
		case named && have != v:
			return nil, false, false
		case !named:
			if both == nil {
				both = map[string]string{}
			}
			both[attr], more = v, true
		}
	}
	return both, more, true
}

// bothNames are the name patterns two restrictions share, compared as written, and whether that is tighter than a: no pattern restricts
// nothing, so the other side's then stand. False for restrictions without a common pattern, whose empty list would lift both.
func bothNames(a, b []string) (both []string, tighter, ok bool) {
	switch {
	case len(b) == 0:
		return a, false, true
	case len(a) == 0:
		return slices.Clone(b), true, true
	}
	for _, p := range a {
		if slices.Contains(b, p) {
			both = append(both, p)
		}
	}
	return both, len(both) < len(a), len(both) > 0
}

func (c *anchorContent) cutOpenPGP(o *anchorContent) (*anchors.OpenPGPMaterial, bool, bool) {
	var kept bytes.Buffer
	dropped := false
	for _, cert := range c.parsed.OpenPGP {
		if !slices.ContainsFunc(o.parsed.OpenPGP, func(oc anchors.OpenPGPCertificate) bool { return bytes.Equal(cert.Armored, oc.Armored) }) {
			dropped = true
			continue
		}
		kept.Write(cert.Armored)
	}
	return &anchors.OpenPGPMaterial{Keys: kept.String()}, dropped, kept.Len() > 0
}

func (c *anchorContent) cutPublicKeys(o *anchorContent) (*anchors.PublicKeyMaterial, bool, bool) {
	out := &anchors.PublicKeyMaterial{}
	narrower := false
	for i, k := range c.parsed.Public {
		end, held := latestEnd(o.parsed.Public, k)
		if !held {
			narrower = true
			continue
		}
		entry := c.material.PublicKey.Keys[i]
		if endsBefore(end, k.Expires) {
			entry.Expires, narrower = &end, true
		}
		out.Keys = append(out.Keys, entry)
	}
	return out, narrower, len(out.Keys) > 0
}

// latestEnd is the latest expiry under which keys hold k by its SHA-256 and key ID, the zero time for none; false when they do not hold it.
func latestEnd(keys []anchors.ParsedKey, k anchors.ParsedKey) (end time.Time, held bool) {
	for _, ok := range keys {
		if ok.SHA256 != k.SHA256 || ok.KeyID != k.KeyID {
			continue
		}
		if !held || endsBefore(end, ok.Expires) {
			end = ok.Expires
		}
		held = true
	}
	return end, held
}

// endsBefore compares two expiries; the zero time is none, the latest.
func endsBefore(a, b time.Time) bool { return !a.IsZero() && (b.IsZero() || a.Before(b)) }

// changed are the fingerprints c and o show and left, which was cut from c, does not.
func (c *anchorContent) changed(left, o *anchorContent) []string {
	kept, other := fingerprintValues(left.parsed.Describes), fingerprintValues(o.parsed.Describes)
	var out []string
	for _, f := range fingerprintValues(c.parsed.Describes) {
		if slices.Contains(other, f) && !slices.Contains(kept, f) && !slices.Contains(out, f) {
			out = append(out, f)
		}
	}
	return out
}

// sameIdentity reports whether two Sigstore identities are equal in every member, the trusted root as a JSON value: PostgreSQL's jsonb
// spells a stored document its own way.
func (c *anchorContent) sameIdentity(o *anchorContent) bool {
	s, os := c.material.Sigstore, o.material.Sigstore
	return s.Issuer == os.Issuer && s.Identity == os.Identity && s.IdentityPattern == os.IdentityPattern && s.TrustRoot == os.TrustRoot &&
		sameJSON(s.TrustedRoot, os.TrustedRoot)
}

// sameJSON reports whether two documents are equal as JSON values; two absent ones are.
func sameJSON(a, b json.RawMessage) bool {
	if len(a) == 0 || len(b) == 0 {
		return len(a) == len(b)
	}
	va, erra := anchors.OneSpelling(a)
	vb, errb := anchors.OneSpelling(b)
	return erra == nil && errb == nil && bytes.Equal(va, vb)
}
