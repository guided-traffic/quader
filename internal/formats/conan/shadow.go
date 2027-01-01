package conan

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The shadowing check of a remote (repositories-and-proxy.md R-REPO-048 step 5; formats/conan.md R-CONAN-020, Q-CONAN-62): the document
// that stands for a package is its recipe search, v2/conans/search/<name>, which the remote asks as the client asks a name,
// v2/conans/search?q=<name>/*. A remote answers 200 for a name it does not have, with no result [V-live: ConanCenter], so the answer's
// status does not decide and the format reads the body.
//
//	v2/conans/search/<name> ─▶ UpstreamRequest ─▶ GET <url>v2/conans/search?q=<name>/*
//	200 with a reference of the name ─▶ served · 200 without one, 404, 410 ─▶ not served · anything else ─▶ undetermined

var _ formats.ShadowProber = remoteAdapter{}

// packageSearch reads the path of the document that stands for a package (Format.PackageDocumentPath): the name it asks the search for.
func packageSearch(p formats.Path) (string, bool) {
	name, ok := strings.CutPrefix(p.Path, pathSearch+"/")
	return name, ok && !p.Folder && validName(name)
}

// searchOfName is the query of the recipe search that asks for a name's references.
func searchOfName(name string) url.Values { return url.Values{queryPattern: {name + "/*"}} }

// ShadowProbe implements [formats.ShadowProber]: the probe asks the package's own document, read up to the bound of a JSON answer.
func (remoteAdapter) ShadowProbe(_ formats.RemoteContext, doc formats.Path) (formats.Path, int64, bool) {
	if _, ok := packageSearch(doc); !ok {
		return formats.Path{}, 0, false
	}
	return doc, maxAnswerBytes, true
}

// ReadShadowProbe implements [formats.ShadowProber]: the name is served when the search answers a reference of it and not served when
// it answers none, 404 or 410. Every doubt is undetermined: another status, a body past the bound, an answer that is no search's, and one
// that lists more references than are read with none of the name among those.
func (remoteAdapter) ReadShadowProbe(_ formats.RemoteContext, probe formats.Path, status int, body []byte, cut bool) formats.ShadowVerdict {
	name, ok := packageSearch(probe)
	switch {
	case !ok:
		return formats.ShadowUndetermined
	case status == http.StatusNotFound || status == http.StatusGone:
		return formats.ShadowNotServed
	case status != http.StatusOK || cut:
		return formats.ShadowUndetermined
	}
	found, listed, err := readResults(body, workmem.NewMeter(context.Background(), untrusted.ListingStep))
	if err != nil {
		return formats.ShadowUndetermined
	}
	for _, r := range found {
		if r.Name == name {
			return formats.ShadowServed
		}
	}
	if listed > maxAnswerEntries {
		return formats.ShadowUndetermined
	}
	return formats.ShadowNotServed
}
