package helm

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/chartarchive"
	"github.com/guided-traffic/quader/internal/formats/helm/chart"
	"github.com/guided-traffic/quader/internal/formats/helm/rows"
	"github.com/guided-traffic/quader/internal/formats/helm/version"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The package screens of the format (R-HELM-004, R-HELM-021, R-HELM-022, Q-HELM-31): a version row is keyed by its canonical form and
// ordered by SemVer precedence as Helm's library orders it, and described by the facts of its Chart.yaml in the shape an OCI chart's page
// reads (formats/oci.md R-OCI-042, api-and-ui.md Q-UI-2030), so that a chart reads the same in both formats:
//
//	summary  description, keywords, the deprecation (Chart.yaml's or the platform's, R-HELM-012)
//	details  + licence, kind "helm-chart", chart (Chart.yaml in the OCI chart's field names), digest, images, homepage, repositoryUrl
//	facts    + chartFiles (values.yaml) and the README, read from the stored archive (content of the archive's path)

// Facts is the part of the data port (Store) the screens, the extractors and the deprecation read and write (R-HELM-012, R-HELM-021,
// R-HELM-022).
type Facts interface {
	// PutVersionFacts writes the rows of the runtime and the dependencies a version declares (package_runtimes, package_dependencies)
	// from the JSON of its Chart.yaml's facts, in tx.
	PutVersionFacts(ctx context.Context, tx formats.Tx, versionID int64, chart []byte) error
	// ViewVersions reads what the screens show of versions; a version without attributes is absent.
	ViewVersions(ctx context.Context, versionIDs []int64) (map[int64]rows.ViewVersion, error)
	// ViewFind returns at most limit versions of the repositories (qualified names) whose description contains text in any case or
	// whose keywords hold keyword; exactly one of the two is set.
	ViewFind(ctx context.Context, repos []string, text, keyword string, limit int) ([]int64, error)
	// ViewDeprecated returns at most limit versions of the repositories that are deprecated, by their Chart.yaml or the platform.
	ViewDeprecated(ctx context.Context, repos []string, limit int) ([]int64, error)
	// SetDeprecation sets or clears the platform's deprecation of a live version in tx, `deprecated` of what the index writes of it
	// (Q-HELM-32), and records package.metadata_changed; changed is false when the version held it already.
	SetDeprecation(ctx context.Context, tx formats.Tx, c rows.DeprecationChange) (changed bool, err error)
	// ChartFiles reads the README and values of a stored archive, kept per digest for the OCI and the Helm formats' pages (Q-HELM-40);
	// ok is false on a replica that reads no blobs, err the failure to open the archive.
	ChartFiles(ctx context.Context, sha256 [32]byte, size int64) (files chartarchive.Files, ok bool, err error)
}

// View is the format's part of the package screens.
func (f *Format) View() formats.ViewAdapter { return viewAdapter{} }

type viewAdapter struct{}

var _ formats.ViewAdapter = viewAdapter{}

// Compare orders versions by SemVer precedence (R-HELM-004); a string that is no version sorts first, and two builds of one version
// (equal precedence) by their strings, as their sort keys do.
func (viewAdapter) Compare(a, b string) int {
	va, ea := version.Parse(a)
	vb, eb := version.Parse(b)
	switch {
	case ea != nil && eb != nil:
		return strings.Compare(a, b)
	case ea != nil:
		return -1
	case eb != nil:
		return 1
	}
	if c := version.Compare(va, vb); c != 0 {
		return c
	}
	return strings.Compare(a, b)
}

// SortKey is the stored key of a version, built from the canonical form the row is keyed by, so that key and row cannot disagree.
func (viewAdapter) SortKey(v string) []byte { return version.SortKey(v) }

// Prerelease is true for a version with a pre-release part, which Helm passes over unless asked for it (R-HELM-004).
func (viewAdapter) Prerelease(v string) bool {
	pv, err := version.Parse(v)
	return err == nil && pv.Prerelease()
}

// Stored lists the versions a local repository serves of a chart, the newest upload first.
func (viewAdapter) Stored(ctx context.Context, ports formats.DataPorts, q formats.StoredQuery) (formats.Stored, error) {
	if q.Repo.Class != formats.Local || q.Limit <= 0 {
		return formats.Stored{}, nil
	}
	st, err := hostPort(ports)
	if err != nil {
		return formats.Stored{}, err
	}
	vs, err := st.StoredVersions(ctx, q.Repo.ID, q.Package, q.Limit)
	return formats.Stored{Versions: vs}, err
}

// Withheld names none: a deleted archive takes its version with it.
func (viewAdapter) Withheld(context.Context, formats.DataPorts, []string) ([]formats.VersionID, error) {
	return nil, nil
}

// Find returns the versions whose Chart.yaml's description contains the text or whose keywords hold the keyword (R-HELM-021).
func (viewAdapter) Find(ctx context.Context, ports formats.DataPorts, f formats.ViewFind, limit int) ([]formats.VersionID, error) {
	if (f.Text == "") == (f.Keyword == "") || len(f.Repos) == 0 {
		return nil, nil
	}
	st, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	ids, err := st.ViewFind(ctx, f.Repos, f.Text, f.Keyword, limit+1)
	return versionIDs(ids), err
}

// Describe reads what the screens show of versions (the table at the top of this file) in one statement, and for the version's page the
// stored archive's README and values. A version whose attributes are no Chart.yaml's facts describes nothing.
func (viewAdapter) Describe(ctx context.Context, ports formats.DataPorts, vs []formats.ViewVersion, want formats.ViewFields, _ func(string) bool) (map[formats.VersionID]formats.ViewData, error) {
	out := make(map[formats.VersionID]formats.ViewData, len(vs))
	if len(vs) == 0 {
		return out, nil
	}
	st, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, len(vs))
	for i, v := range vs {
		ids[i] = int64(v.ID)
	}
	rs, err := st.ViewVersions(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, v := range vs {
		r, ok := rs[int64(v.ID)]
		if !ok {
			continue
		}
		var m chart.Metadata
		if json.Unmarshal(r.Chart, &m) != nil || m.Name == "" {
			continue
		}
		d := describeVersion(m, r, want)
		if want.Has(formats.ViewFacts) || want.Has(formats.ViewReadme) {
			chartFiles(ctx, st, &d, r, want)
		}
		out[v.ID] = d
	}
	return out, nil
}

// The members of a version's metadata (R-HELM-021, Q-HELM-31): the names an OCI chart's page reads, so that one set of blocks shows both.
const (
	memberKind       = "kind"
	memberChart      = "chart"
	memberChartFiles = "chartFiles"
	memberDigest     = "digest"
	memberSize       = "size"
	memberImages     = "images"
	kindChart        = "helm-chart"
	// annotationLicense is Artifact Hub's annotation of a chart's licence, which an OCI chart's page reads as its licence too.
	annotationLicense = "artifacthub.io/license"
)

// chartView is a chart's Chart.yaml in the field names of an OCI chart's configuration (formats/oci.md R-OCI-042): the annotations a
// list sorted by key.
type chartView struct {
	APIVersion   string             `json:"apiVersion,omitempty"`
	Name         string             `json:"name,omitempty"`
	Version      string             `json:"version,omitempty"`
	AppVersion   string             `json:"appVersion,omitempty"`
	Description  string             `json:"description,omitempty"`
	Type         string             `json:"type,omitempty"`
	KubeVersion  string             `json:"kubeVersion,omitempty"`
	Home         string             `json:"home,omitempty"`
	Icon         string             `json:"icon,omitempty"`
	Deprecated   bool               `json:"deprecated,omitempty"`
	Keywords     []string           `json:"keywords,omitempty"`
	Sources      []string           `json:"sources,omitempty"`
	Maintainers  []chart.Maintainer `json:"maintainers,omitempty"`
	Dependencies []chart.Dependency `json:"dependencies,omitempty"`
	Annotations  []annotationView   `json:"annotations,omitempty"`
}

type annotationView struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

func chartViewOf(m chart.Metadata) chartView {
	c := chartView{
		APIVersion: m.APIVersion, Name: m.Name, Version: m.Version, AppVersion: m.AppVersion, Description: m.Description, Type: m.Type,
		KubeVersion: m.KubeVersion, Home: m.Home, Icon: m.Icon, Deprecated: m.Deprecated, Keywords: m.Keywords, Sources: m.Sources,
		Maintainers: m.Maintainers, Dependencies: m.Dependencies,
	}
	keys := make([]string, 0, len(m.Annotations))
	for k := range m.Annotations {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		c.Annotations = append(c.Annotations, annotationView{Name: k, Value: m.Annotations[k]})
	}
	return c
}

// describeVersion is the summary and, when asked, the details of a version from its facts and its row.
func describeVersion(m chart.Metadata, r rows.ViewVersion, want formats.ViewFields) formats.ViewData {
	d := formats.ViewData{Description: m.Description, Keywords: m.Keywords}
	// A version is deprecated by its Chart.yaml or through the platform, without a message (R-HELM-012, Q-HELM-32).
	if m.Deprecated || r.Deprecated {
		d.Deprecation = &formats.Deprecation{}
	}
	if !want.Has(formats.ViewDetails) {
		return d
	}
	if lic := strings.TrimSpace(m.Annotations[annotationLicense]); lic != "" {
		d.Licenses = []string{lic}
	}
	md := map[string]any{memberKind: kindChart, memberChart: chartViewOf(m)}
	if r.Path != "" {
		md[memberDigest] = "sha256:" + hex.EncodeToString(r.SHA256[:])
		md[memberSize] = r.Size
	}
	if m.Home != "" {
		md["homepage"] = m.Home
	}
	if len(m.Sources) > 0 && m.Sources[0] != "" {
		md["repositoryUrl"] = m.Sources[0]
	}
	if imgs := chartarchive.ImagesOf(m.Annotations); len(imgs.List) > 0 || imgs.Omitted > 0 || imgs.Invalid {
		md[memberImages] = map[string]any{"list": nonNil(imgs.List), "omitted": imgs.Omitted, "invalid": imgs.Invalid}
	}
	d.Metadata = md
	return d
}

func nonNil(l []chartarchive.Image) []chartarchive.Image {
	if l == nil {
		return []chartarchive.Image{}
	}
	return l
}

// The reasons of an archive that was not read to its end, the words an OCI chart's page reads (formats/oci.md R-OCI-042).
const (
	unreadableTooLarge = "too-large"
	unreadableInvalid  = "invalid"
)

// chartFiles adds a chart's README and values, read from its stored archive once per digest (Q-HELM-40), as an OCI chart's are read
// from its content layer: with facts, whether it has a README and its values (content of the archive's path); with the README, its
// text and its file's name. An archive the repository does not hold, or a replica that reads no blobs, gives neither.
func chartFiles(ctx context.Context, st Store, d *formats.ViewData, r rows.ViewVersion, want formats.ViewFields) {
	if r.Path == "" {
		return
	}
	files, ok, err := st.ChartFiles(ctx, r.SHA256, r.Size)
	if err != nil || !ok {
		return
	}
	d.HasReadme = files.Readme != ""
	if want.Has(formats.ViewReadme) {
		d.Readme, d.ReadmeFile = files.Readme, files.ReadmeName
	}
	if !want.Has(formats.ViewFacts) {
		return
	}
	if d.Metadata == nil {
		d.Metadata = map[string]any{}
	}
	docs := map[string]any{"hasValues": files.HasValues}
	if files.HasValues {
		docs["values"], docs["valuesCut"] = files.Values, files.ValuesCut
	}
	if files.ReadmeCut {
		docs["readmeCut"] = true
	}
	if files.Err != nil {
		docs["unreadable"] = unreadableInvalid
		if untrusted.IsTooLarge(files.Err) {
			docs["unreadable"] = unreadableTooLarge
		}
	}
	d.Metadata[memberChartFiles] = docs
	d.ContentMetadata = append(d.ContentMetadata, memberChartFiles)
	d.ContentPaths = append(d.ContentPaths, r.Path)
}

func versionIDs(in []int64) []formats.VersionID {
	out := make([]formats.VersionID, len(in))
	for i, id := range in {
		out[i] = formats.VersionID(id)
	}
	return out
}
