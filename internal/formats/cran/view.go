package cran

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cran/rows"
	"github.com/guided-traffic/quader/internal/formats/cran/version"
)

// The package screens of the format (R-CRAN-024, R-CRAN-025): a version row is keyed by its version as its first upload wrote it and
// ordered by R's order (R-CRAN-003). What a version shows is read from its live files, a local's upload and a remote's stored file
// alike (Q-CRAN-71): the facts from the DESCRIPTION of its source package, or of the file stored first where it has none; its source and
// its binaries by platform and R version; its dependencies by kind. The members of its metadata:
//
//	kind          "cran-package"
//	package       name, version, title, description, author, maintainer, license, url, bugReports, published (Date/Publication as
//	              written), storedAt (the speaking file's upload)
//	requires      r (the conditions Depends puts on R, `>= 4.1`), systemRequirements, needsCompilation
//	dependencies  per kind of Depends, Imports, LinkingTo, Suggests and Enhances, each package once with its constraint, base for one
//	              of R's base packages; a field Quader cannot read is one entry of its kind with its text
//	source        the source package's file: path, file, size, storedAt, sha256, md5 (absent for a version of binaries only)
//	binaries      each binary's file as source, with platform (windows, macos or R 4.6's system), build, rVersion and built
//
// A version without a live file (a virtual's, or a remote's not stored yet) describes nothing here.

// View is the format's part of the package screens.
func (f *Format) View() formats.ViewAdapter { return viewAdapter{} }

type viewAdapter struct{}

var (
	_ formats.ViewAdapter   = viewAdapter{}
	_ formats.ViewCurrenter = (*Format)(nil)
)

// viewStore is the part of the data port the screens, the search and the dependencies read and write through (internal/formatdata/cran).
type viewStore interface {
	// ViewLeads reads, of each given version by its generic id, the live file whose DESCRIPTION speaks for it: its source package, else
	// the file stored first. A version without a live file is absent.
	ViewLeads(ctx context.Context, versionIDs []int64) ([]rows.ViewFile, error)
	// ViewFiles reads every live file of the given versions without its DESCRIPTION, the source package first.
	ViewFiles(ctx context.Context, versionIDs []int64) ([]rows.ViewFile, error)
	// ViewFind returns at most limit ids of versions of the repositories (by key) one of whose live files has a Title that contains text
	// in any case.
	ViewFind(ctx context.Context, repos []string, text string, limit int) ([]int64, error)
	// PutDependencies writes in tx the dependency rows of a version from the DESCRIPTIONs of its live files (R-API-086).
	PutDependencies(ctx context.Context, tx formats.Tx, versionID int64) error
}

// Compare orders versions as R's package_version (R-CRAN-003); a string that is no version sorts before every version, and two that R
// holds equal by their text.
func (viewAdapter) Compare(a, b string) int {
	va, ea := version.Parse(a)
	vb, eb := version.Parse(b)
	switch {
	case ea != nil && eb != nil:
		return compareText(a, b)
	case ea != nil:
		return -1
	case eb != nil:
		return 1
	}
	if c := version.Compare(va, vb); c != 0 {
		return c
	}
	return compareText(a, b)
}

func compareText(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// SortKey is the stored key of a version (version.SortKey).
func (viewAdapter) SortKey(v string) []byte { return version.SortKey(v) }

// Prerelease is false for every version: R has no pre-release; a development version is a fourth part by convention (R-CRAN-003).
func (viewAdapter) Prerelease(string) bool { return false }

// Stored lists the versions a local repository serves of a package: those with a live file, the newest upload first.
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

// Withheld names none: a version the format does not serve has no live file.
func (viewAdapter) Withheld(context.Context, formats.DataPorts, []string) ([]formats.VersionID, error) {
	return nil, nil
}

// Find returns the versions whose Title contains the text in any case (R-CRAN-024, R-API-062); a DESCRIPTION has no keywords, so a
// keyword finds none.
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

// Describe reads what the screens show of versions (the members at the top of this file): the speaking DESCRIPTION of each in one
// statement, and with ViewDetails every file of each in a second.
func (viewAdapter) Describe(ctx context.Context, ports formats.DataPorts, vs []formats.ViewVersion, want formats.ViewFields, _ func(string) bool) (map[formats.VersionID]formats.ViewData, error) {
	out := make(map[formats.VersionID]formats.ViewData, len(vs))
	ids := make([]int64, 0, len(vs))
	for _, v := range vs {
		if v.Repo.Class != formats.Virtual {
			ids = append(ids, int64(v.ID))
		}
	}
	if len(ids) == 0 {
		return out, nil
	}
	st, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	leads, err := st.ViewLeads(ctx, ids)
	if err != nil {
		return nil, err
	}
	files := map[int64][]rows.ViewFile{}
	if want.Has(formats.ViewDetails) {
		all, err := st.ViewFiles(ctx, ids)
		if err != nil {
			return nil, err
		}
		for _, f := range all {
			files[f.VersionID] = append(files[f.VersionID], f)
		}
	}
	for _, l := range leads {
		out[formats.VersionID(l.VersionID)] = describe(l, files[l.VersionID], want)
	}
	return out, nil
}

// ViewCurrent implements [formats.ViewCurrenter] (R-CRAN-024, Q-CRAN-120): the version install.packages takes of the package through
// each remote, the highest entry of the source index the remote stores. A remote that stores no index names none, and so does one whose
// stored index cannot be read: the page shows its versions without a mark.
func (*Format) ViewCurrent(ctx context.Context, ports formats.DataPorts, pkg string, remotes []formats.RepoRef) (map[int64]string, error) {
	out := map[int64]string{}
	if len(remotes) == 0 {
		return out, nil
	}
	st, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	for _, r := range remotes {
		lists, err := st.RemoteIndexes(ctx, r.ID)
		if err != nil {
			return nil, err
		}
		if !hasSourceIndex(lists) {
			continue
		}
		x, err := remoteIndex(ctx, formats.ReadingsOf(ports), st, lists[0])
		if err != nil {
			if ctx.Err() != nil {
				return nil, err
			}
			continue
		}
		if v, ok := x.newest[pkg]; ok {
			out[r.ID] = v.String()
		}
	}
	return out, nil
}

// The members of a version's metadata and the names of its DESCRIPTION's fields the screens read (R-CRAN-024, R-CRAN-025).
const (
	memberKind         = "kind"
	memberPackage      = "package"
	memberRequires     = "requires"
	memberDependencies = "dependencies"
	memberSource       = "source"
	memberBinaries     = "binaries"
	kindPackage        = "cran-package"

	fieldTitle              = "Title"
	fieldDescription        = "Description"
	fieldAuthor             = "Author"
	fieldMaintainer         = "Maintainer"
	fieldLicense            = "License"
	fieldURL                = "URL"
	fieldBugReports         = "BugReports"
	fieldPublication        = "Date/Publication"
	fieldSystemRequirements = "SystemRequirements"
	fieldDepends            = "Depends"
)

// packageView is the member package: the version as its DESCRIPTION names it.
type packageView struct {
	Name        string    `json:"name"`
	Version     string    `json:"version"`
	Title       string    `json:"title,omitempty"`
	Description string    `json:"description,omitempty"`
	Author      string    `json:"author,omitempty"`
	Maintainer  string    `json:"maintainer,omitempty"`
	License     string    `json:"license,omitempty"`
	URL         string    `json:"url,omitempty"`
	BugReports  string    `json:"bugReports,omitempty"`
	Published   string    `json:"published,omitempty"`
	StoredAt    time.Time `json:"storedAt"`
}

// requiresView is the member requires: what the package asks of the R it is installed into and of the system.
type requiresView struct {
	R                  string `json:"r,omitempty"`
	SystemRequirements string `json:"systemRequirements,omitempty"`
	NeedsCompilation   *bool  `json:"needsCompilation,omitempty"`
}

// dependencyView is one entry of the member dependencies: a package of a kind with its constraint, or the text of a field Quader cannot
// read (Name "").
type dependencyView struct {
	Kind       string `json:"kind"`
	Name       string `json:"name,omitempty"`
	Constraint string `json:"constraint,omitempty"`
	Base       bool   `json:"base,omitempty"`
	Text       string `json:"text,omitempty"`
}

// fileEntry is the member source or one of binaries.
type fileEntry struct {
	Path     string    `json:"path"`
	File     string    `json:"file"`
	Platform string    `json:"platform,omitempty"`
	Build    string    `json:"build,omitempty"`
	RVersion string    `json:"rVersion,omitempty"`
	Built    string    `json:"built,omitempty"`
	Size     int64     `json:"size"`
	StoredAt time.Time `json:"storedAt"`
	SHA256   string    `json:"sha256"`
	MD5      string    `json:"md5"`
}

// fieldsOf reads the DESCRIPTION a file's row keeps (rows.File.Description): the value of each field by its name.
func fieldsOf(b []byte) map[string]string {
	var pairs [][2]string
	if json.Unmarshal(b, &pairs) != nil {
		return nil
	}
	out := make(map[string]string, len(pairs))
	for _, p := range pairs {
		out[p[0]] = p[1]
	}
	return out
}

// describe is what the screens show of one version from the file that speaks for it and, with ViewDetails, all of its files.
func describe(lead rows.ViewFile, files []rows.ViewFile, want formats.ViewFields) formats.ViewData {
	fd := fieldsOf(lead.Description)
	d := formats.ViewData{Description: flat(fd[fieldTitle])}
	if !want.Has(formats.ViewDetails) {
		return d
	}
	if l := strings.TrimSpace(fd[fieldLicense]); l != "" {
		d.Licenses = []string{l}
	}
	md := map[string]any{
		memberKind: kindPackage,
		memberPackage: packageView{
			Name: lead.Name, Version: lead.Version, Title: d.Description, Description: fd[fieldDescription], Author: fd[fieldAuthor],
			Maintainer: fd[fieldMaintainer], License: fd[fieldLicense], URL: fd[fieldURL], BugReports: fd[fieldBugReports],
			Published: fd[fieldPublication], StoredAt: lead.StoredAt.UTC(),
		},
		memberDependencies: dependenciesOf(fd),
	}
	req := requiresView{SystemRequirements: fd[fieldSystemRequirements]}
	if _, r, err := version.Uses(fd[fieldDepends]); err == nil {
		req.R = r.String()
	}
	switch fd[fieldNeedsCompilation] {
	case "yes":
		req.NeedsCompilation = ptr(true)
	case "no":
		req.NeedsCompilation = ptr(false)
	}
	md[memberRequires] = req
	binaries := []fileEntry{}
	for _, f := range files {
		v := fileEntryOf(f.File)
		if v.Platform == "" {
			md[memberSource] = v
			continue
		}
		binaries = append(binaries, v)
	}
	md[memberBinaries] = binaries
	d.Runs = runsOf(files, req.NeedsCompilation)
	d.ContentKey = contentKey(files)
	d.Metadata = md
	return d
}

// runsOf is what the version runs on the machine that installs it (R-UI-221): a source package's R code, and the compilation of its
// sources where its DESCRIPTION says that it needs one. A binary package is installed as it was built.
func runsOf(files []rows.ViewFile, needsCompilation *bool) []formats.Run {
	if !slices.ContainsFunc(files, func(f rows.ViewFile) bool { return fileEntryOf(f.File).Platform == "" }) {
		return []formats.Run{}
	}
	r := formats.Run{Kind: formats.RunSourceInstall}
	if needsCompilation != nil && *needsCompilation {
		r.Names = []string{formats.RunCompiledCode}
	}
	return []formats.Run{r}
}

func ptr[T any](v T) *T { return &v }

// flat is a field's value on one line, as a list shows it: a DESCRIPTION's continuation lines joined by a space.
func flat(s string) string { return strings.Join(strings.Fields(s), " ") }

// dependenciesOf is the member dependencies: the kinds in R's order, each package of a kind once in the order of the field (Q-CRAN-71).
func dependenciesOf(fd map[string]string) []dependencyView {
	out := []dependencyView{}
	for _, kind := range version.DependencyKinds {
		field := fd[kind]
		uses, _, err := version.Uses(field)
		if err != nil {
			out = append(out, dependencyView{Kind: kind, Text: field})
			continue
		}
		for _, u := range uses {
			out = append(out, dependencyView{Kind: kind, Name: u.Name, Constraint: u.Range.String(), Base: u.Base})
		}
	}
	return out
}

// fileEntryOf is a file of the version: a binary names its platform, its build where the tree has one and the R version of its tree.
func fileEntryOf(f rows.File) fileEntry {
	v := fileEntry{
		Path: f.Dir + "/" + f.File, File: f.File, Built: f.Built, Size: f.Size, StoredAt: f.StoredAt.UTC(),
		SHA256: hex.EncodeToString(f.SHA256[:]), MD5: hex.EncodeToString(f.MD5[:]),
	}
	l, ok := parsePath(v.Path)
	if !ok || !l.dir.binary() {
		return v
	}
	v.Build, v.RVersion = l.dir.build, l.dir.minor
	switch l.dir.kind {
	case dirWindows:
		v.Platform = sysWindows
	case dirMacOS:
		v.Platform = "macos"
	default:
		v.Platform = l.dir.system
	}
	return v
}

// contentKey names the files of a copy of the version (formats.ViewData.ContentKey): the SHA-256 of each file's path and digest, in the
// order of the paths, so that two copies share it exactly when they hold the same files at the same paths (Q-CRAN-71). "" without a file.
func contentKey(files []rows.ViewFile) string {
	if len(files) == 0 {
		return ""
	}
	lines := make([]string, len(files))
	for i, f := range files {
		lines[i] = f.Dir + "/" + f.File.File + " " + hex.EncodeToString(f.SHA256[:]) + "\n"
	}
	slices.Sort(lines)
	h := sha256.New()
	for _, l := range lines {
		h.Write([]byte(l))
	}
	return "sha256 " + hex.EncodeToString(h.Sum(nil))
}
