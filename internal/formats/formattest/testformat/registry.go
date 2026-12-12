package testformat

import (
	"context"
	"net/http"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
)

// RegistryID is the format name of [Registry].
const RegistryID formats.ID = "testreg"

// Registry is a fixture format that declares catalog.Facts.BoundRegistry (endpoints.md R-EP-022): its clients address a repository
// by a host bound to it and call /v2/<namespace>/<model>/… there, so the platform's bound /v2/, its token service and its enforcement
// point are tested without the format that needs them. A name is two segments of lower-case letters, digits, '.', '_' and '-'. It
// has a manifest read, a manifest write and a blob read whose URL carries a grant (R-EP-023); every handler records the request it was handed in Seen and answers 204.
type Registry struct {
	formats.Base
	// Seen collects the requests the handlers were handed; nil collects nothing.
	Seen *[]formats.Request
}

// Descriptor implements formats.Format.
func (Registry) Descriptor() formats.Descriptor {
	return formats.Descriptor{
		Facts: catalog.Facts{
			ID: RegistryID, DisplayName: "Test registry", Classes: []formats.Class{formats.Local}, Layout: string(RegistryID),
			ProtocolBasePath: "/api/" + string(RegistryID) + "/{project}/{key}/", PatternSubject: formats.SubjectPath, BoundRegistry: true,
		},
		ContractVersion: formats.ContractVersion,
	}
}

// Routes implements formats.Format.
func (g Registry) Routes() []formats.Route {
	return []formats.Route{
		{
			Name: "testreg.manifest.get", Method: http.MethodGet, Template: "/v2/{namespace}/{model}/manifests/{reference}",
			Examples: []string{"v2/ns/m/manifests/1"}, Match: registryMatch("manifests"), PackageParam: "name",
			Action: formats.ActionRead, Kind: formats.Metadata, Handler: g.record,
		},
		{
			Name: "testreg.manifest.put", Method: http.MethodPut, Template: "/v2/{namespace}/{model}/manifests/{reference}",
			Examples: []string{"v2/ns/m/manifests/1"}, Match: registryMatch("manifests"), PackageParam: "name",
			Action: formats.ActionDeploy, Kind: formats.Upload, Handler: g.record,
		},
		{
			Name: "testreg.blob.get", Method: http.MethodGet, Template: "/v2/{namespace}/{model}/blobs/{reference}",
			Examples: []string{"v2/ns/m/blobs/sha256:00"}, Match: registryMatch("blobs"), PackageParam: "name",
			Action: formats.ActionRead, Kind: formats.Download, Handler: g.record,
			// A blob's URL carries a grant of the registry token's request for a day (R-EP-023), as a client that reads it in parts
			// without a credential needs.
			DownloadGrant: true, RegistryTokenGrant: true, DownloadGrantTTL: formats.MaxDownloadGrantTTL,
		},
	}
}

func (g Registry) record(_ context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if g.Seen != nil {
		*g.Seen = append(*g.Seen, *rq)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// registryMatch matches "v2/<namespace>/<model>/<kind>/<reference>" with the name "<namespace>/<model>".
func registryMatch(kind string) func(string) (formats.Params, bool) {
	return func(p string) (formats.Params, bool) {
		seg := strings.Split(p, "/")
		if len(seg) != 5 || seg[0] != "v2" || seg[3] != kind || seg[4] == "" || strings.Contains(seg[4], "%") {
			return nil, false
		}
		name := seg[1] + "/" + seg[2]
		if !RegistryName(name) {
			return nil, false
		}
		return formats.Params{"name": name, "reference": seg[4]}, true
	}
}

// RegistryName reports whether s is a name of [Registry]: two segments of lower-case letters, digits, '.', '_' and '-'.
func RegistryName(s string) bool {
	ns, model, ok := strings.Cut(s, "/")
	return ok && registrySegment(ns) && registrySegment(model)
}

func registrySegment(s string) bool {
	if s == "" || s == "." || s == ".." {
		return false
	}
	for i := range len(s) {
		c := s[i]
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '.' && c != '_' && c != '-' {
			return false
		}
	}
	return true
}

// Match implements formats.Format.
func (g Registry) Match(method, path string) (*formats.Route, formats.Params, error) {
	return formats.MatchRoutes(g.Routes(), method, path)
}

// Classify implements formats.Format: a manifest is the name's document, a blob its content.
func (Registry) Classify(p formats.Path) formats.PathInfo {
	seg := strings.Split(p.Path, "/")
	if len(seg) < 4 || seg[0] != "v2" {
		return formats.PathInfo{Kind: formats.Content}
	}
	info := formats.PathInfo{Kind: formats.Content, Package: seg[1] + "/" + seg[2]}
	if seg[3] == "manifests" {
		info.Kind = formats.PathMetadata
	}
	return info
}

// PackageDocumentPath implements formats.Format: the manifests of a name.
func (Registry) PackageDocumentPath(name string) (formats.Path, bool) {
	if !RegistryName(name) {
		return formats.Path{}, false
	}
	return formats.Path{Path: "v2/" + name + "/manifests"}, true
}

// Signatures implements formats.Format.
func (Registry) Signatures() formats.SignatureAdapter {
	return formats.NoSignatures("a fixture format of the platform's tests", "a fixture format of the platform's tests")
}
