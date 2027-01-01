// Package helm is the format of Helm chart repositories (formats/helm.md R-HELM-001 to R-HELM-024): the `index.yaml` and the chart
// archives that `helm repo add`, `helm install` and `helm dependency update` read, and ChartMuseum's upload API that the push plugin
// `helm cm-push` and `curl` post an archive to (Q-HELM-9).
//
//	helm cm-push ─▶ POST <repo>api/charts  multipart: chart (and prov), or the archive as the body ─▶ charts/<name>/<name>-<version>.tgz
//	curl -T      ─▶ PUT  /files/<p>/<r>/charts/<name>/<name>-<version>.tgz[.prov]           ─▶ the same upload (R-HELM-011)
//	helm install ─▶ GET  <repo>index.yaml, charts/<name>/<archive>[.prov]                   ─▶ the index rendered from the rows (R-HELM-006)
//
// The leaves names, version, chart and index read a chart's name, its version and its Chart.yaml and write an index; the archive is
// read through internal/formats/chartarchive, which the format oci shares. This package holds the routes, the upload, the index and the
// storage hooks over the data port (store.go) that internal/formatdata/helm implements, the three classes (remote.go, virtual.go), and
// the client setup and guide (setup.go, guide.go).
package helm

import (
	"context"
	"net/http"
	"reflect"
	"sync/atomic"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/helm/names"
)

// ID is the format name.
const ID formats.ID = "helm"

// Layout is the name of the format's one layout: `charts/<name>/<name>-<version>.tgz` (Q-HELM-2).
const Layout = "helm"

// Format implements formats.Format for Helm chart repositories.
type Format struct {
	formats.Base
	routes []formats.Route

	// port is the data port the composition root bound (Bind), read by the upstream catalogue of a remote, whose calls are handed no
	// Host (catalogue.go).
	port atomic.Pointer[portBox]
}

var _ formats.Format = (*Format)(nil)

// New creates the format.
func New() *Format {
	f := &Format{}
	f.routes = f.buildRoutes()
	return f
}

// Descriptor returns the catalog entry of R-HELM-001: the class local here, the class remote and its rows from remoteFacts (remote.go),
// the virtual class's from virtualFacts (virtual.go).
func (f *Format) Descriptor() formats.Descriptor {
	d := formats.Descriptor{
		Facts: catalog.Facts{
			ID:               ID,
			DisplayName:      "Helm",
			Classes:          []formats.Class{formats.Local},
			Layout:           Layout,
			ProtocolBasePath: "/api/helm/{project}/{key}/",
			// Patterns, claims and rules act on the chart's name as written (R-HELM-003).
			PatternSubject: formats.SubjectName,
			PackageNames:   true,
			// A chart repository has one index for all its charts: no chart has a document of its own (R-HELM-001, R-HELM-015).
			NoPackageDocument: "a chart repository has one index for all its charts",
			PinsAndClaims:     true,
			// The README read from a chart's archive is wiki content (R-HELM-005, R-AUTHZ-034); index.yaml carries the description alone.
			Wiki: true,
			// A local chart's name keeps remotes away from it: a write passes the ownership check with the chart as the package.
			OwnershipDefault: catalog.OwnershipEnforce,
			Bastion:          bastionFacts(),
		},
		ContractVersion: formats.ContractVersion,
		Clients:         clients(), // helm and its push plugin, and their setup (setup.go, R-HELM-020)
		Names:           chartNames{},
		Fold:            &catalog.NameFold{Key: names.Fold}, // one spelling ignoring case (Q-HELM-3)
		PropertyPrefix:  "helm.",
		// The archive is the version; its provenance file is no fetch (R-HELM-001).
		VersionFetch: formats.FetchLeadFile,
		DataPort:     reflect.TypeFor[Store](),
	}
	remoteFacts(&d)
	virtualFacts(&d)
	return d
}

// Routes returns the endpoint map of R-HELM-002.
func (f *Format) Routes() []formats.Route { return f.routes }

// Match resolves a method and the escaped repository-relative path to one route.
func (f *Format) Match(method, escapedPath string) (*formats.Route, formats.Params, error) {
	return formats.MatchRoutes(f.routes, method, escapedPath)
}

// WriteError renders every error of the format's routes as ChartMuseum's `{"error": "<detail>"}` (Q-HELM-22), with the Basic challenge
// on a 401 (R-HELM-002).
func (f *Format) WriteError(w http.ResponseWriter, r *http.Request, err error) {
	writeError(w, r, err)
}

// Inspect reads the identity of a chart archive that reached the repository by a path of its layout (R-HELM-005): the path names the
// chart and the version, and the archive's Chart.yaml must say the same. A provenance file is named by its path alone. A rule of the
// archive is 422 content_refused, a bound 413 (R-ARCH-028); the upload answers the same refusals with 400 invalid_chart (upload.go).
func (f *Format) Inspect(ctx context.Context, in formats.InspectInput) (*formats.Inspection, error) {
	if a, ok := provOf(in.Path.Path); ok {
		return &formats.Inspection{Package: a.name, Version: canonical(a.version)}, nil
	}
	a, ok := archiveOf(in.Path.Path)
	if !ok {
		return nil, errs.E(errs.Unprocessable, errs.CodeContentRefused, "The path "+in.Path.Path+" is no chart archive of the layout charts/<name>/<name>-<version>.tgz.")
	}
	m, _, err := readChart(ctx, in.Body, a.file, in.Limits)
	if err != nil {
		if e, ok := errs.As(err); ok && e.Kind == errs.Invalid {
			return nil, errs.E(errs.Unprocessable, errs.CodeContentRefused, e.Detail, errs.WithCause(err))
		}
		return nil, err
	}
	if m.Name != a.name {
		return nil, errs.E(errs.Unprocessable, errs.CodeContentRefused, "The archive is the chart "+quote(m.Name)+" and lies below charts/"+a.name+"/.")
	}
	v, _ := parseVersion(m.Version)
	return &formats.Inspection{Package: m.Name, Version: v.Canonical(), Properties: properties(m)}, nil
}

// chartNames is the format's name rule (R-HELM-003): the name as written is the identity, case and all, so nothing is folded; a string
// that is no chart name is refused unless it holds a pattern character, which passes through as it stands.
type chartNames struct{}

func (chartNames) Normalize(name string) (string, bool) {
	if names.Check(name) == nil || hasPattern(name) {
		return name, true
	}
	return "", false
}

// hasPattern reports whether s holds one of the pattern characters of R-AUTHZ-005.
func hasPattern(s string) bool {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '*', '?', '[', ']', '{', '}', ',', '!', '\\':
			return true
		}
	}
	return false
}
