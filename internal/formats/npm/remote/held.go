package remote

import (
	"encoding/json"
	"sort"
)

// Held is a version the served document of a remote repository keeps although the upstream's document no longer lists it:
// the repository holds it, so it stays served and listed (formats/npm.md R-NPM-026, repositories-and-proxy.md Q-REPO-494).
// Manifest is the version's entry the stored document had (the row of npm_versions, R-NPM-050), Integrity and Shasum are the
// digests of the cached tarball, Published is the version's time as the document's time map writes it.
type Held struct {
	Version, Manifest, Integrity, Shasum, Published string
}

// WithHeld returns the full document with every held version it does not list: the entry is the manifest, with
// dist.integrity and dist.shasum of the cached tarball where the manifest has none (a manifest read from the tarball's
// package.json has no dist), and time[version] is Published where the time map has none. A version the document lists keeps
// the document's entry. A document that lists every held version is returned unchanged; one that gains versions is written
// again with its members in the order of a full document and every other value as it came.
func WithHeld(doc []byte, held []Held) ([]byte, error) {
	if len(held) == 0 {
		return doc, nil
	}
	p, err := Parse(doc)
	if err != nil {
		return nil, err
	}
	times := map[string]json.RawMessage{}
	if t, ok := p.Top["time"]; ok && json.Unmarshal(t, &times) != nil {
		times = map[string]json.RawMessage{}
	}
	added := false
	for _, h := range held {
		if _, ok := p.Versions[h.Version]; ok {
			continue
		}
		entry, ok := heldEntry(h)
		if !ok {
			continue
		}
		p.Versions[h.Version] = entry
		if _, ok := times[h.Version]; !ok && h.Published != "" {
			times[h.Version], _ = json.Marshal(h.Published)
		}
		added = true
	}
	if !added {
		return doc, nil
	}
	if len(times) > 0 {
		p.Top["time"] = objectOf(times)
	}
	return p.document(), nil
}

// heldEntry is the entry of a held version: its manifest with the cached tarball's digests in dist where it has none. A
// manifest that is no object is left out.
func heldEntry(h Held) (json.RawMessage, bool) {
	var m map[string]json.RawMessage
	if json.Unmarshal([]byte(h.Manifest), &m) != nil || m == nil {
		return nil, false
	}
	dist := map[string]json.RawMessage{}
	if d, ok := m["dist"]; ok && (json.Unmarshal(d, &dist) != nil || dist == nil) {
		dist = map[string]json.RawMessage{}
	}
	if _, ok := dist["integrity"]; !ok && h.Integrity != "" {
		dist["integrity"], _ = json.Marshal(h.Integrity)
	}
	if _, ok := dist["shasum"]; !ok && h.Shasum != "" {
		dist["shasum"], _ = json.Marshal(h.Shasum)
	}
	m["dist"] = objectOf(dist)
	return objectOf(m), true
}

// document writes the parsed document again: the leading members of a full document, the versions in SemVer order, the other
// members sorted; every value as it is held.
func (p *Parsed) document() []byte {
	var versions builder
	for _, v := range p.Ordered() {
		versions.raw(v, p.Versions[v])
	}
	var o builder
	written := map[string]bool{}
	for _, k := range leading() {
		if k == "versions" {
			o.raw(k, versions.bytes())
		} else if v, ok := p.Top[k]; ok {
			o.raw(k, v)
		}
		written[k] = true
	}
	rest := make([]string, 0, len(p.Top))
	for k := range p.Top {
		if !written[k] {
			rest = append(rest, k)
		}
	}
	sort.Strings(rest)
	for _, k := range rest {
		o.raw(k, p.Top[k])
	}
	return o.bytes()
}
