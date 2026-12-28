package cargo

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cargo/names"
	"github.com/guided-traffic/quader/internal/upstreamurl"
)

// The shadowing check of a remote (repositories-and-proxy.md R-REPO-048; R-CARGO-018, Q-CARGO-52, Q-CARGO-28420). A canonical name stands
// for every spelling of its separators; a sparse index answers the published one alone.
//
//	<dir>/a_b_c, <dir>/a-b-c   ─▶ the index files of the two common spellings: the status decides
//	api/v1/crates/a_b_c        ─▶ for two or more separators, last: <api>/api/v1/crates/a_b_c, which answers every spelling
//	                              200 with the crate ─▶ served · 404, 410, 405, 501 ─▶ not served · anything else ─▶ undetermined
//	                              no api in config.json ─▶ no address, no request, not served (H-4123)

var (
	_ formats.DocumentSpeller = remoteAdapter{}
	_ formats.ShadowProber    = remoteAdapter{}
)

// maxLookupBytes bounds what the probe reads of the api's answer, which lists every version beside the crate.
const maxLookupBytes = 4 << 20

// DocumentSpellings implements [formats.DocumentSpeller]: a canonical name with _ names the index file of the name with every _ written
// -, where an upstream such as crates.io holds a crate published so; one with two or more can mix both, and names the crate at the api
// too. A name without _ has one spelling.
func (remoteAdapter) DocumentSpellings(doc formats.Path) []formats.Path {
	lname, ok := names.ParseIndexPath(doc.Path)
	if !ok || !strings.Contains(lname, "_") {
		return nil
	}
	out := []formats.Path{{Path: names.IndexPath(strings.ReplaceAll(lname, "_", "-"))}}
	if strings.Count(lname, "_") > 1 {
		out = append(out, formats.Path{Path: pathCrates + "/" + lname})
	}
	return out
}

// lookupName reads the path of a crate at the upstream's api, a canonical name below pathCrates, which only the shadowing check asks.
func lookupName(p formats.Path) (string, bool) {
	name, ok := strings.CutPrefix(p.Path, pathCrates+"/")
	return name, ok && !p.Folder && names.Valid(name) == nil && names.Canonical(name) == name
}

// lookupURL is the address of a crate at the upstream's api; an upstream whose config.json names none has no address for it.
func lookupURL(rc formats.RemoteContext, name string) (*url.URL, error) {
	c, err := configOf(rc)
	if err != nil {
		return nil, err
	}
	if c.api == nil {
		return nil, notUpstreamPath()
	}
	return upstreamurl.Path(c.api, pathCrates+"/"+name)
}

// ShadowProbe implements [formats.ShadowProber]: the crate at the api is asked at its own address and its answer read. An index file's
// status decides, and so does the missing address of an upstream without an api.
func (remoteAdapter) ShadowProbe(rc formats.RemoteContext, doc formats.Path) (formats.Path, int64, bool) {
	c, err := configOf(rc)
	if _, ok := lookupName(doc); !ok || err != nil || c.api == nil {
		return formats.Path{}, 0, false
	}
	return doc, maxLookupBytes, true
}

// ReadShadowProbe implements [formats.ShadowProber]. An api without the route answers 405 or 501, or a 404 as for a crate it does not
// have (H-4123). A 200 counts only with the crate asked for in it.
func (remoteAdapter) ReadShadowProbe(_ formats.RemoteContext, probe formats.Path, status int, body []byte, _ bool) formats.ShadowVerdict {
	name, ok := lookupName(probe)
	if !ok {
		return formats.ShadowUndetermined
	}
	switch status {
	case http.StatusNotFound, http.StatusGone, http.StatusMethodNotAllowed, http.StatusNotImplemented:
		return formats.ShadowNotServed
	case http.StatusOK:
		if crate, ok := lookedUp(body); ok && names.Canonical(crate) == name {
			return formats.ShadowServed
		}
	}
	return formats.ShadowUndetermined
}

// lookedUp is the name of the crate an answer of the api holds, crate.name or else crate.id. The members are read in turn up to crate, so
// an answer cut in a later one is read.
func lookedUp(body []byte) (string, bool) {
	d := json.NewDecoder(bytes.NewReader(body))
	if t, err := d.Token(); err != nil || t != json.Delim('{') {
		return "", false
	}
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return "", false
		}
		if key != "crate" {
			var skipped json.RawMessage
			if d.Decode(&skipped) != nil {
				return "", false
			}
			continue
		}
		var crate struct{ ID, Name string }
		if d.Decode(&crate) != nil {
			return "", false
		}
		if crate.Name == "" {
			crate.Name = crate.ID
		}
		return crate.Name, crate.Name != ""
	}
	return "", false
}
