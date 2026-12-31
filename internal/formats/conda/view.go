package conda

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/conda/rows"
	"github.com/guided-traffic/quader/internal/formats/conda/version"
)

// The package screens of the format (R-CONDA-022): a version row is keyed by its version as written and ordered by conda's order
// (R-CONDA-003), and described by the facts of a file's about.json, kept as the version's attributes (declareVersion), and on its page by
// its live files.
//
//	summary  about.json's summary
//	details  + the license (index.json's, else about.json's); kind "conda-package"; home, source and documentation (about.json's home,
//	         dev_url and doc_url); whether there is a README (about.json's description)
//	facts    + files: every live file by subdir and file name (subdir, file, build, buildNumber, type, size, published, noarch, depends
//	         and constrains, each a name and the spec after it, and md5 and sha256, details by R-UI-283); unverified on a remote's file
//	         no record named (Q-CONDA-41); filesCut past maxViewFiles
//	runs     with the details, the link scripts of every live file (R-CONDA-11570), once those of each are known
//	readme   + the description, shown as text

// View is the format's part of the package screens.
func (f *Format) View() formats.ViewAdapter { return viewAdapter{} }

type viewAdapter struct{}

var _ formats.ViewAdapter = viewAdapter{}

// Compare orders versions by conda's VersionOrder (R-CONDA-003); a string that is no version sorts before every version.
func (viewAdapter) Compare(a, b string) int {
	va, ea := version.Parse(a)
	vb, eb := version.Parse(b)
	switch {
	case ea != nil && eb != nil:
		if a < b {
			return -1
		} else if a > b {
			return 1
		}
		return 0
	case ea != nil:
		return -1
	case eb != nil:
		return 1
	}
	return version.Compare(va, vb)
}

// SortKey is the stored key of a version (version.SortKeyOf).
func (viewAdapter) SortKey(v string) []byte { return version.SortKeyOf(v) }

// Prerelease is false for every version: conda has no channel of pre-releases a solver passes over by the version alone; a `rc` or
// `dev` version is installed when it is the highest one a spec allows.
func (viewAdapter) Prerelease(string) bool { return false }

// Stored lists the versions a local or a remote repository holds of a package: those with a live file, the newest first.
func (viewAdapter) Stored(ctx context.Context, ports formats.DataPorts, q formats.StoredQuery) (formats.Stored, error) {
	if !holdsRecords(q.Repo) || q.Limit <= 0 {
		return formats.Stored{}, nil
	}
	st, err := hostPort(ports)
	if err != nil {
		return formats.Stored{}, err
	}
	vs, err := st.StoredVersions(ctx, q.Repo.ID, q.Package, q.Limit)
	return formats.Stored{Versions: vs}, err
}

// Withheld names none: a version the format does not serve has no live file.
func (viewAdapter) Withheld(context.Context, formats.DataPorts, []string) ([]formats.VersionID, error) {
	return nil, nil
}

// Find returns the versions whose summary holds the text (R-CONDA-022, R-API-062); conda has no keywords a search could name.
func (viewAdapter) Find(ctx context.Context, ports formats.DataPorts, f formats.ViewFind, limit int) ([]formats.VersionID, error) {
	if f.Text == "" || len(f.Repos) == 0 {
		return nil, nil
	}
	st, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	ids, err := st.ViewFind(ctx, f.Repos, f.Text, limit+1)
	out := make([]formats.VersionID, len(ids))
	for i, id := range ids {
		out[i] = formats.VersionID(id)
	}
	return out, err
}

// attributes are a version's attributes as a file gives them: the facts of about.json (condapkg.About), the license index.json names
// in place of about.json's.
type attributes = condapkg.About

// attributesOf are the attributes a file gives its version, nil for a file whose about.json gave no fact: the version then has those of
// another of its files.
func attributesOf(rec condapkg.Record, about condapkg.About) json.RawMessage {
	if about.Empty() {
		return nil
	}
	if rec.Index.License != "" {
		about.License = condapkg.Cut(rec.Index.License, condapkg.MaxLicenseBytes)
	}
	b, err := json.Marshal(about)
	if err != nil {
		return nil
	}
	return b
}

// maxViewFiles bounds the files a version's page lists: conda-forge's numpy 2.3.5 has about a hundred.
const maxViewFiles = 500

// Describe reads what the screens show of versions (the table at the top of this file): their attributes in one statement, with
// ViewDetails the names of their link scripts in another, and with ViewFacts their live files. Attributes that do not parse describe nothing but the files.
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
	attrs, err := st.VersionAttributes(ctx, ids)
	if err != nil {
		return nil, err
	}
	files, scripts := map[int64][]rows.ViewFile{}, map[int64][]string{}
	if want.Has(formats.ViewDetails) {
		if scripts, err = st.ScriptNames(ctx, ids); err != nil {
			return nil, err
		}
	}
	if want.Has(formats.ViewDetails | formats.ViewFacts) {
		fs, err := st.ViewFiles(ctx, ids)
		if err != nil {
			return nil, err
		}
		for _, f := range fs {
			files[f.VersionID] = append(files[f.VersionID], f)
		}
	}
	for _, v := range vs {
		var a attributes
		_ = json.Unmarshal(attrs[int64(v.ID)], &a) // attributes that do not parse describe nothing
		d := describe(a, files[int64(v.ID)], want)
		if names, known := scripts[int64(v.ID)]; known {
			condapkg.SortLinkScripts(names)
			d.Runs = formats.ScriptRuns(formats.RunLinkScripts, names, true)
		}
		out[v.ID] = d
	}
	return out, nil
}

// The members of a version's metadata (R-CONDA-022).
const (
	memberKind          = "kind"
	memberHome          = "home"
	memberSource        = "source"
	memberDocumentation = "documentation"
	memberFiles         = "files"
	memberFilesCut      = "filesCut"
	kindPackage         = "conda-package"
)

// fileView is one file of the member files.
type fileView struct {
	Path        string        `json:"path"`
	Subdir      string        `json:"subdir"`
	File        string        `json:"file"`
	Build       string        `json:"build"`
	BuildNumber int64         `json:"buildNumber"`
	Type        string        `json:"type"`
	Size        int64         `json:"size"`
	Published   string        `json:"published"`
	Noarch      string        `json:"noarch,omitempty"`
	Depends     []dependsView `json:"depends"`
	Constrains  []dependsView `json:"constrains"`
	MD5         string        `json:"md5"`
	SHA256      string        `json:"sha256"`
	Unverified  bool          `json:"unverified,omitempty"`
}

// dependsView is an entry of depends or constrains: the name, and the spec after it, its version and its build without spaces in the
// version.
type dependsView struct {
	Name string `json:"name"`
	Spec string `json:"spec"`
}

// describe is what the screens show of one version from its attributes and live files.
func describe(a attributes, files []rows.ViewFile, want formats.ViewFields) formats.ViewData {
	d := formats.ViewData{Description: a.Summary}
	if !want.Has(formats.ViewDetails) {
		return d
	}
	md := map[string]any{memberKind: kindPackage}
	for k, v := range map[string]string{memberHome: a.Home, memberSource: a.Source, memberDocumentation: a.Documentation} {
		if v != "" {
			md[k] = v
		}
	}
	license := a.License
	if want.Has(formats.ViewFacts) {
		views := make([]fileView, 0, min(len(files), maxViewFiles))
		for _, f := range files[:min(len(files), maxViewFiles)] {
			fv, ix, ok := fileOf(f)
			if !ok {
				continue
			}
			if license == "" {
				license = ix.License
			}
			views = append(views, fv)
		}
		md[memberFiles] = views
		if len(files) > maxViewFiles {
			md[memberFilesCut] = true
		}
	}
	if license != "" {
		d.Licenses = []string{license}
	}
	d.Metadata, d.HasReadme = md, a.Description != ""
	if want.Has(formats.ViewReadme) && d.HasReadme {
		// about.json's description is plain text, never rendered as Markdown.
		d.Readme, d.ReadmeText = a.Description, true
	}
	return d
}

// fileOf is the view of a live file from its stored record; a record that no longer parses is left out.
func fileOf(f rows.ViewFile) (fileView, condapkg.Index, bool) {
	rec, err := condapkg.ParseRecord(f.JSON)
	if err != nil {
		return fileView{}, condapkg.Index{}, false
	}
	ix := rec.Index
	typ := "conda"
	if strings.HasSuffix(f.File, ".tar.bz2") {
		typ = "tar.bz2"
	}
	return fileView{
		Path: f.Subdir + "/" + f.File, Subdir: f.Subdir, File: f.File, Build: ix.Build, BuildNumber: ix.BuildNumber, Type: typ,
		Size: rec.Size, Published: f.StoredAt.UTC().Format(time.RFC3339), Noarch: ix.Noarch,
		Depends: dependsOf(ix.Depends), Constrains: dependsOf(ix.Constrains),
		MD5: hex.EncodeToString(rec.MD5[:]), SHA256: hex.EncodeToString(rec.SHA256[:]), Unverified: f.Unverified,
	}, ix, true
}

// dependsOf is the view of entries of depends or constrains, in their order; an entry that starts with no name is shown whole as its
// spec.
func dependsOf(entries []string) []dependsView {
	out := make([]dependsView, 0, len(entries))
	for _, e := range entries {
		d, ok := condapkg.ParseDepend(e)
		if !ok {
			out = append(out, dependsView{Spec: strings.TrimSpace(e)})
			continue
		}
		spec := d.Version
		if d.Build != "" {
			spec = strings.TrimSpace(spec + " " + d.Build)
		}
		out = append(out, dependsView{Name: d.Name, Spec: spec})
	}
	return out
}
