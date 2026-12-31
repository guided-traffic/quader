package apk

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/apk/rows"
	"github.com/guided-traffic/quader/internal/formats/apk/version"
	"github.com/guided-traffic/quader/internal/formats/scripttext"
)

// The package screens of the format (R-APK-022): a version row is keyed by its version as written and ordered by apk's order
// (R-APK-005); its details are the rows of its package files, one per architecture directory.

// View is the format's part of the package screens.
func (f *Format) View() formats.ViewAdapter { return viewAdapter{} }

type viewAdapter struct{}

var _ formats.ViewAdapter = viewAdapter{}

// Compare orders versions by apk's order (R-APK-005).
func (viewAdapter) Compare(a, b string) int { return version.Compare(a, b) }

// SortKey is the stored key of a version (version.SortKey).
func (viewAdapter) SortKey(v string) []byte { return version.SortKey(v) }

// Prerelease is false for every version (Q-APK-28): apk installs the highest version an index lists, `_rc1` and `_alpha` included, so no
// version is passed over.
func (viewAdapter) Prerelease(string) bool { return false }

// Stored lists the versions a local or a remote repository holds of a package: those with a live file, the newest upload or fill first.
func (viewAdapter) Stored(ctx context.Context, ports formats.DataPorts, q formats.StoredQuery) (formats.Stored, error) {
	if q.Repo.Class == formats.Virtual || q.Limit <= 0 {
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

// Find searches the descriptions of the packages of the repositories. apk has no keywords: the keyword of a search is the origin, so the
// packages built from one origin are the package list filtered by it (R-APK-022), as Debian's source (Q-APK-56).
func (viewAdapter) Find(ctx context.Context, ports formats.DataPorts, f formats.ViewFind, limit int) ([]formats.VersionID, error) {
	if f.Text == "" && f.Keyword == "" {
		return nil, nil
	}
	st, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	text := f.Text
	if f.Keyword != "" {
		text = ""
	}
	ids, err := st.FindVersions(ctx, f.Repos, text, f.Keyword, limit+1)
	if err != nil {
		return nil, err
	}
	out := make([]formats.VersionID, 0, len(ids))
	for _, id := range ids {
		out = append(out, formats.VersionID(id))
	}
	return out, nil
}

// Describe describes the versions from the rows of their package files (R-APK-022): the description of the first file by path, the
// licences of all, and with the details the metadata of metadataOf and the scripts it runs (R-APK-11560). A version without a live file is
// absent.
func (viewAdapter) Describe(ctx context.Context, ports formats.DataPorts, vs []formats.ViewVersion, want formats.ViewFields, _ func(string) bool) (map[formats.VersionID]formats.ViewData, error) {
	st, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(vs))
	for _, v := range vs {
		ids = append(ids, int64(v.ID))
	}
	got, err := st.ViewRows(ctx, ids)
	if err != nil {
		return nil, err
	}
	var scripts map[int64][]string
	if want.Has(formats.ViewDetails) {
		if scripts, err = st.ScriptNames(ctx, ids); err != nil {
			return nil, err
		}
	}
	out := make(map[formats.VersionID]formats.ViewData, len(got))
	for id, files := range got {
		if len(files) == 0 {
			continue
		}
		d := formats.ViewData{Description: files[0].Description}
		for _, p := range files {
			if p.License != "" && !slices.Contains(d.Licenses, p.License) {
				d.Licenses = append(d.Licenses, p.License)
			}
		}
		if want.Has(formats.ViewDetails) {
			d.Metadata = metadataOf(files)
			names, known := scripts[id]
			d.Runs = formats.ScriptRuns(formats.RunInstallScripts, scripttext.Once(names, scripttext.Kind), known)
		}
		out[formats.VersionID(id)] = d
	}
	return out, nil
}

// metadataOf is the `metadata` object of a version's details (R-APK-022): what its package files declare, and per file its directory,
// architecture, generation, size and the hashes a screen shows only in the details (R-UI-283): the identity an index names (`Q1…`,
// `Q2…`), a v2 package's datahash and the file's SHA-256. A package is built once per architecture, so its files need not declare the same
// (Q-APK-37451): a fact every file has alike stands at the top, one that differs in each file that has it; of a relation the entries every
// file has stand at the top, the rest of a file's in the file. The URL is the `homepage` every format's links read. A member that is
// empty is left out.
func metadataOf(files []rows.Package) map[string]any {
	m := map[string]any{}
	fs := make([]map[string]any, len(files))
	for i, p := range files {
		fs[i] = map[string]any{
			"path": p.Path, "directory": p.Dir, "architecture": p.PackageArch, "packageFormat": p.Format, "size": p.Size,
			"identity": identityText(p.Identity), "sha256": hex.EncodeToString(p.SHA256[:]),
		}
		if len(p.DataHash) > 0 {
			fs[i]["datahash"] = hex.EncodeToString(p.DataHash)
		}
	}
	for _, f := range viewFacts() {
		values := make([]any, len(files))
		alike := true
		for i, p := range files {
			values[i] = f.of(p)
			alike = alike && values[i] == values[0]
		}
		if alike {
			if !f.inData {
				setFact(m, f.key, values[0])
			}
			continue
		}
		for i, v := range values {
			setFact(fs[i], f.key, v)
		}
	}
	for _, r := range viewRelations() {
		lists := make([][]string, len(files))
		for i, p := range files {
			lists[i] = r.of(p)
		}
		shared := sharedBy(lists)
		if len(shared) > 0 {
			m[r.key] = shared
		}
		for i, list := range lists {
			if rest := without(list, shared); len(rest) > 0 {
				fs[i][r.key] = rest
			}
		}
	}
	m["files"] = fs
	return m
}

// viewFact is one fact a package declares once, "" or 0 where it declares none. One inData stands in ViewData, and in the metadata only
// where the files differ in it.
type viewFact struct {
	key    string
	inData bool
	of     func(rows.Package) any
}

func viewFacts() []viewFact {
	return []viewFact{
		{"origin", false, func(p rows.Package) any { return p.Origin }},
		{"homepage", false, func(p rows.Package) any { return p.URL }},
		{"maintainer", false, func(p rows.Package) any { return p.Maintainer }},
		{"commit", false, func(p rows.Package) any { return p.Commit }},
		{"buildTime", false, func(p rows.Package) any {
			if p.BuildTime <= 0 {
				return ""
			}
			return time.Unix(p.BuildTime, 0).UTC().Format(time.RFC3339)
		}},
		{"installedSize", false, func(p rows.Package) any { return max(p.InstalledSize, 0) }},
		{"providerPriority", false, func(p rows.Package) any { return p.ProviderPriority }},
		{"description", true, func(p rows.Package) any { return p.Description }},
		{"license", true, func(p rows.Package) any { return p.License }},
	}
}

// viewRelation is one relation of the metadata, in apk's text form.
type viewRelation struct {
	key string
	of  func(rows.Package) []string
}

func viewRelations() []viewRelation {
	return []viewRelation{
		{"depends", func(p rows.Package) []string { return p.Depends }},
		{"provides", func(p rows.Package) []string { return p.Provides }},
		{"installIf", func(p rows.Package) []string { return p.InstallIf }},
		{"replaces", func(p rows.Package) []string { return p.Replaces }},
	}
}

// setFact sets a member unless its value is "" or 0.
func setFact(m map[string]any, key string, v any) {
	if v != "" && v != int64(0) {
		m[key] = v
	}
}

// sharedBy are the entries of the first list that every other holds.
func sharedBy(lists [][]string) []string {
	shared := lists[0]
	for _, list := range lists[1:] {
		held := setOf(list)
		shared = slices.DeleteFunc(slices.Clone(shared), func(e string) bool { return !held[e] })
	}
	return shared
}

// without are the entries of list that taken does not hold.
func without(list, taken []string) []string {
	held := setOf(taken)
	return slices.DeleteFunc(slices.Clone(list), func(e string) bool { return held[e] })
}

func setOf(list []string) map[string]bool {
	set := make(map[string]bool, len(list))
	for _, e := range list {
		set[e] = true
	}
	return set
}

// identityText is an identity as an index's C: field writes it: Q1 and the base64 of a v2 package's SHA-1, Q2 and that of a v3 package's
// SHA-256 (R-APK-003, R-APK-004).
func identityText(id []byte) string {
	switch len(id) {
	case 20:
		return "Q1" + base64.StdEncoding.EncodeToString(id)
	case 32:
		return "Q2" + base64.StdEncoding.EncodeToString(id)
	}
	return ""
}
