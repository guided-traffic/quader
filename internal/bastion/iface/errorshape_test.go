package iface_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/bastion/iface"
)

// TestR_PUB_023_TheFormatTableTakesTheShapePub: a format table that names the sixth error shape pub is valid at a Bastion of
// interface version 31, and a shape the interface does not name is refused, so a Bastion never renders a shape it does not know
// (formats/pub.md R-PUB-023, bastion.md R-BAS-095). Microseconds.
func TestR_PUB_023_TheFormatTableTakesTheShapePub(t *testing.T) {
	if iface.InterfaceVersion < 31 {
		t.Fatalf("the shape pub is a member of interface version 31; InterfaceVersion is %d", iface.InterfaceVersion)
	}
	table := func(shape iface.ErrorShape) iface.HandshakeFormats {
		return iface.HandshakeFormats{{ID: "pub", RateLimitedStatus: http.StatusTooManyRequests, ErrorShape: shape, ReadWithBody: []iface.BodyRoute{}}}
	}
	if err := table(iface.ErrorShapePub).Validate(); err != nil {
		t.Fatalf("the shape pub: %v", err)
	}
	for _, s := range []iface.ErrorShape{"Pub", "pub2", ""} {
		if err := table(s).Validate(); err == nil {
			t.Errorf("the shape %q was taken", s)
		}
	}
}

// TestR_BAS_023_TheFormatTableNamesPairedDocuments: a format table may pair a document with its signature and name the shape
// erlang-term from interface version 37 on; Pair finds either half's other one at the same root and no other path, and a pair a Bastion
// cannot build a path from is refused. Microseconds.
func TestR_BAS_023_TheFormatTableNamesPairedDocuments(t *testing.T) {
	if iface.InterfaceVersion < 37 {
		t.Fatalf("paired documents are a member of interface version 37; InterfaceVersion is %d", iface.InterfaceVersion)
	}
	const doc, sig = "repodata/repomd.xml", "repodata/repomd.xml.asc"
	f := func(pairs ...iface.DocumentPair) iface.HandshakeFormat {
		return iface.HandshakeFormat{ID: "rpm", RateLimitedStatus: http.StatusTooManyRequests, ErrorShape: iface.ErrorShapeErlangTerm, PairedDocuments: pairs}
	}
	rpm := f(iface.DocumentPair{Document: doc, Signature: sig})
	if err := (iface.HandshakeFormats{rpm}).Validate(); err != nil {
		t.Fatal(err)
	}
	for rest, want := range map[string]struct {
		other         string
		signature, ok bool
	}{
		doc:                  {sig, false, true},
		sig:                  {doc, true, true},
		"el10/x86_64/" + doc: {"el10/x86_64/" + sig, false, true},
		"el%31/" + sig:       {"el%31/" + doc, true, true},
		"x" + doc:            {},
		doc + ".key":         {},
		doc + "/x":           {},
		"repomd.xml":         {},
		"":                   {},
	} {
		if other, signature, ok := rpm.Pair(rest); other != want.other || signature != want.signature || ok != want.ok {
			t.Errorf("Pair(%q) = %q %v %v, want %+v", rest, other, signature, ok, want)
		}
	}
	for name, pairs := range map[string][]iface.DocumentPair{
		"no signature":        {{Document: doc}},
		"no document":         {{Signature: sig}},
		"itself":              {{Document: doc, Signature: doc}},
		"a leading slash":     {{Document: "/" + doc, Signature: sig}},
		"a dot segment":       {{Document: doc, Signature: "../" + sig}},
		"an escaped name":     {{Document: "a%2Fb", Signature: sig}},
		"a query":             {{Document: doc, Signature: doc + "?asc"}},
		"a document of two":   {{Document: doc, Signature: sig}, {Document: doc, Signature: "other"}},
		"a signature of both": {{Document: doc, Signature: sig}, {Document: sig, Signature: "other"}},
	} {
		if err := (iface.HandshakeFormats{f(pairs...)}).Validate(); err == nil {
			t.Errorf("a pair with %s was taken", name)
		}
	}
}

// TestR_BAS_019_TheFormatTableNamesConstantRoutes: a format table may name routes with one answer from interface version 42 on; a GET or
// HEAD of the pattern's own spelling reaches one and no other request does, and a route a Bastion cannot answer from is refused.
// Microseconds.
func TestR_BAS_019_TheFormatTableNamesConstantRoutes(t *testing.T) {
	if iface.InterfaceVersion < 42 {
		t.Fatalf("constant routes are a member of interface version 42; InterfaceVersion is %d", iface.InterfaceVersion)
	}
	const path = "/api/hex/{project}/{repo}/installs/hex-1.x.csv"
	f := func(routes ...iface.ConstantRoute) iface.HandshakeFormat {
		return iface.HandshakeFormat{ID: "hex", RateLimitedStatus: http.StatusTooManyRequests, ErrorShape: iface.ErrorShapeErlangTerm, ConstantRoutes: routes}
	}
	csv := iface.ConstantRoute{Path: path, ContentType: "text/csv; charset=utf-8"}
	hex := f(csv, iface.ConstantRoute{Path: "/api/hex/{project}/{repo}/me", Page: "user-settings/tokens"})
	if err := (iface.HandshakeFormats{hex}).Validate(); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		method, path string
		want         bool
	}{
		{http.MethodGet, "/api/hex/web/any/installs/hex-1.x.csv", true},
		{http.MethodHead, "/api/hex/web/any/installs/hex-1.x.csv", true},
		{http.MethodPost, "/api/hex/web/any/installs/hex-1.x.csv", false},
		{http.MethodGet, "/api/hex/web/any/installs/hex-1%2Ex.csv", false},
		{http.MethodGet, "/api/hex/web/any/installs/hex-1.x.csv/", false},
		{http.MethodGet, "/api/hex/web/any/installs", false},
	} {
		if got, ok := hex.ConstantRoute(c.method, c.path); ok != c.want || ok && got != csv {
			t.Errorf("%s %s: %+v %v, want %v", c.method, c.path, got, ok, c.want)
		}
	}
	for name, routes := range map[string][]iface.ConstantRoute{
		"no content type":        {{Path: path}},
		"no media type":          {{Path: path, ContentType: "text/"}},
		"a page and a body":      {{Path: path, Page: "user-settings", Body: "x"}},
		"a body past the bound":  {{Path: path, ContentType: "text/plain", Body: strings.Repeat("x", iface.MaxConstantBody+1)}},
		"another format's path":  {{Path: "/api/npm/{project}/{repo}/x", ContentType: "text/plain"}},
		"a placeholder in parts": {{Path: "/api/hex/{project}/{repo}/a{b}", ContentType: "text/plain"}},
		"a placeholder behind":   {{Path: "/api/hex/{project}/{repo}/{any}", ContentType: "text/plain"}},
		"no repository":          {{Path: "/api/hex/{project}/x", ContentType: "text/plain"}},
		"one path twice":         {csv, csv},
	} {
		if err := (iface.HandshakeFormats{f(routes...)}).Validate(); err == nil {
			t.Errorf("%s was taken", name)
		}
	}
}
