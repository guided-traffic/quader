package store

import (
	"bytes"
	"encoding/json"
	"maps"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/signatures/anchors"
)

// anchorNarrower is the comparator of R-HA-054's update rule for an anchor: after narrows current when it is switched off, or switched
// on with fingerprints all of which current has and current is switched on too. Material that does not parse proves nothing, on either
// side. It judges what the anchor trusts as it stands: an anchor that is off trusts nothing, whatever it stores, so [decideAnchor] looks
// at the stored material as well before it reports an entry in effect.
type anchorNarrower struct{ kind string }

func (n anchorNarrower) Narrows(current, after AnchorState) bool {
	c, a := readAnchor(n.kind, current.Material), readAnchor(n.kind, after.Material)
	switch {
	case c == nil || a == nil:
		return false
	case !after.Enabled:
		return true
	case !current.Enabled:
		return false
	}
	return subsetOf(fingerprintValues(a.parsed.Describes), fingerprintValues(c.parsed.Describes))
}

// decideAnchor replays an update of an anchor on its stored state with write, which stores the switch and the material (R-SIG-041,
// Q-HA-35020). The update rule of R-HA-054 decides, with one thing more: the entry is already in effect only when the material the anchor
// stores is within the after-state's, because switching the anchor on again brings back all of it. An anchor that is off and holds more
// only by pieces the change removed gets the after-state's material and stays off (applied); any other is suspended.
func decideAnchor(current AnchorState, e AnchorUpdatedEntry, write func(enabled bool, material json.RawMessage) error) (journal.Outcome, json.RawMessage, error) {
	cmp := anchorNarrower{kind: e.Kind}
	stored, after := readAnchor(e.Kind, current.Material), readAnchor(e.Kind, e.After.Material)
	same := current.Enabled == e.After.Enabled && sameMaterial(current.Material, normalized(e.After.Material))
	// Asked before the rule, which would write the after-state of an earlier entry over the narrower material of a later one. A change
	// that only added trust keeps its line skipped.
	if (e.After.Enabled || !current.Enabled) && stored.within(after) && (same || !cmp.Narrows(e.After, e.Before)) {
		return journal.AlreadyInEffect, nil, nil
	}
	suspend := func() (json.RawMessage, error) { return details(e.After), write(false, current.Material) }
	outcome, detail, err := journal.ApplyUpdate[AnchorState](cmp, current, e.Before, e.After, journal.UpdateActions{
		Apply:   func() error { return write(e.After.Enabled, normalized(e.After.Material)) },
		Suspend: suspend,
	})
	if outcome != journal.AlreadyInEffect {
		return outcome, detail, err
	}
	// The anchor trusts nothing beyond the after-state as it stands, but it stores more.
	if !current.Enabled && after.leftOf(stored) {
		return journal.Applied, nil, write(false, normalized(e.After.Material))
	}
	detail, err = suspend()
	return journal.Suspended, detail, err
}

// anchorContent is an anchor's material read for a comparison of all its members.
type anchorContent struct {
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
	return &anchorContent{material: m, parsed: p}
}

// within reports whether c trusts, switched on, nothing that o switched on does not: every piece of c is an unchanged piece of o, a public
// key also with an earlier end, and every restriction of o holds in c, compared as written. Material that did not parse is within nothing.
func (c *anchorContent) within(o *anchorContent) bool {
	if c == nil || o == nil {
		return false
	}
	for _, k := range c.parsed.Public {
		if !slices.ContainsFunc(o.parsed.Public, func(ok anchors.ParsedKey) bool {
			return k.SHA256 == ok.SHA256 && k.KeyID == ok.KeyID && (ok.Expires.IsZero() || !k.Expires.IsZero() && !k.Expires.After(ok.Expires))
		}) {
			return false
		}
	}
	if len(c.parsed.Public) == 0 && !subsetOf(c.pieces(), o.pieces()) {
		return false
	}
	if ca, oca := c.parsed.CA, o.parsed.CA; ca != nil {
		for attr, v := range oca.Subject {
			if ca.Subject[attr] != v {
				return false
			}
		}
		names, onames := c.material.CA.SubjectAltNames, o.material.CA.SubjectAltNames
		if ca.Use != oca.Use || len(onames) > 0 && (len(names) == 0 || !subsetOf(names, onames)) {
			return false
		}
	}
	return c.sameIdentity(o)
}

// leftOf reports whether c is o with pieces taken away and nothing else changed.
func (c *anchorContent) leftOf(o *anchorContent) bool {
	if c == nil || o == nil || !subsetOf(c.pieces(), o.pieces()) {
		return false
	}
	if ca, oca := c.parsed.CA, o.parsed.CA; ca != nil {
		names, onames := c.material.CA.SubjectAltNames, o.material.CA.SubjectAltNames
		if ca.Use != oca.Use || !maps.Equal(ca.Subject, oca.Subject) || !subsetOf(names, onames) || !subsetOf(onames, names) {
			return false
		}
	}
	return c.sameIdentity(o)
}

// pieces are the certificates and keys of the material, each with all that is stored of it.
func (c *anchorContent) pieces() []string {
	var out []string
	if c.parsed.CA != nil {
		for _, cert := range c.parsed.CA.Certificates {
			out = append(out, string(cert.Raw))
		}
	}
	for _, cert := range c.parsed.OpenPGP {
		out = append(out, string(cert.Armored))
	}
	for _, k := range c.parsed.Public {
		out = append(out, k.SHA256+" "+k.KeyID+" "+k.Expires.Format(time.RFC3339Nano))
	}
	return out
}

// sameIdentity reports whether two Sigstore identities are equal in every member, the trusted root as a JSON value: PostgreSQL's jsonb
// spells a stored document its own way. Material of another kind has none.
func (c *anchorContent) sameIdentity(o *anchorContent) bool {
	s, os := c.material.Sigstore, o.material.Sigstore
	if s == nil || os == nil {
		return s == nil && os == nil
	}
	return s.Issuer == os.Issuer && s.Identity == os.Identity && s.IdentityPattern == os.IdentityPattern && s.TrustRoot == os.TrustRoot &&
		sameJSON(s.TrustedRoot, os.TrustedRoot)
}

// sameJSON reports whether two documents are equal as JSON values; two absent ones are.
func sameJSON(a, b json.RawMessage) bool {
	value := func(raw json.RawMessage) (string, bool) {
		if len(raw) == 0 {
			return "", true
		}
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		var v any
		if err := dec.Decode(&v); err != nil {
			return "", false
		}
		out, err := json.Marshal(v)
		return string(out), err == nil
	}
	va, oka := value(a)
	vb, okb := value(b)
	return oka && okb && va == vb
}
