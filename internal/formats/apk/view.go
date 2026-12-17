package apk

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/apk/rows"
	"github.com/guided-traffic/quader/internal/formats/apk/version"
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

// Describe describes the versions from the rows of their package files (R-APK-022): the description and the licence of the first file
// by path, and with the details the metadata of metadataOf. A version without a live file is absent.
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
	out := make(map[formats.VersionID]formats.ViewData, len(got))
	for id, files := range got {
		if len(files) == 0 {
			continue
		}
		d := formats.ViewData{Description: files[0].Description}
		if files[0].License != "" {
			d.Licenses = []string{files[0].License}
		}
		if want.Has(formats.ViewDetails) {
			d.Metadata = metadataOf(files)
		}
		out[formats.VersionID(id)] = d
	}
	return out, nil
}

// metadataOf is the `metadata` object of a version's details (R-APK-022): what the package declares, from its first file by path (the
// files of one version differ in their directory and rarely in the rest; its URL as the `homepage` every format's links read, its licence
// in ViewData.Licenses), and per file its directory, architecture, generation, sizes
// and the hashes a screen shows only in the details (R-UI-283): the identity an index names (`Q1…`, `Q2…`), a v2 package's datahash and
// the file's SHA-256. A member that is empty is left out.
func metadataOf(files []rows.Package) map[string]any {
	first := files[0]
	m := map[string]any{}
	text := func(key, v string) {
		if v != "" {
			m[key] = v
		}
	}
	list := func(key string, v []string) {
		if len(v) > 0 {
			m[key] = v
		}
	}
	text("origin", first.Origin)
	text("homepage", first.URL)
	text("maintainer", first.Maintainer)
	text("commit", first.Commit)
	if first.BuildTime > 0 {
		m["buildTime"] = time.Unix(first.BuildTime, 0).UTC().Format(time.RFC3339)
	}
	if first.InstalledSize > 0 {
		m["installedSize"] = first.InstalledSize
	}
	if first.ProviderPriority != 0 {
		m["providerPriority"] = first.ProviderPriority
	}
	list("depends", first.Depends)
	list("provides", first.Provides)
	list("installIf", first.InstallIf)
	list("replaces", first.Replaces)
	fs := make([]map[string]any, 0, len(files))
	for _, p := range files {
		f := map[string]any{
			"path": p.Path, "directory": p.Dir, "architecture": p.PackageArch, "packageFormat": p.Format, "size": p.Size,
			"identity": identityText(p.Identity), "sha256": hex.EncodeToString(p.SHA256[:]),
		}
		if p.InstalledSize > 0 {
			f["installedSize"] = p.InstalledSize
		}
		if len(p.DataHash) > 0 {
			f["datahash"] = hex.EncodeToString(p.DataHash)
		}
		fs = append(fs, f)
	}
	m["files"] = fs
	return m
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
