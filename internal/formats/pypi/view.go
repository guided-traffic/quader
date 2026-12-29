package pypi

import (
	"context"
	"encoding/json"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pypi/dist"
	"github.com/guided-traffic/quader/internal/formats/pypi/pep440"
	"github.com/guided-traffic/quader/internal/formats/pypi/rows"
)

// View is the format's part of the package screens (R-PYPI-004, R-PYPI-021): a version row is keyed by its canonical form and ordered by
// PEP 440, and a version is described by the facts of its first file (facts.go) and, on its page, the README of its stored core metadata.
func (f *Format) View() formats.ViewAdapter { return viewAdapter{} }

type viewAdapter struct{}

var _ formats.ViewAdapter = viewAdapter{}

// Compare orders versions by PEP 440's precedence (R-PYPI-004).
func (viewAdapter) Compare(a, b string) int { return pep440.CompareStrings(a, b) }

// SortKey is the stored key of a version, built from the canonical form the row is keyed by, so that key and row cannot disagree.
func (viewAdapter) SortKey(version string) []byte { return pep440.SortKey(version) }

// Prerelease is true for a version with a pre-release or a development segment (R-PYPI-004).
func (viewAdapter) Prerelease(version string) bool {
	v, err := pep440.Parse(version)
	return err == nil && v.IsPrerelease()
}

// Stored lists the versions a local repository serves of a project: those with a live file, the newest upload first.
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

// Withheld names none: a deleted file leaves its version with its last file.
func (viewAdapter) Withheld(context.Context, formats.DataPorts, []string) ([]formats.VersionID, error) {
	return nil, nil
}

// Find has nothing to search beyond the name until the facts of a version are read for the screens (R-PYPI-021).
func (viewAdapter) Find(context.Context, formats.DataPorts, formats.ViewFind, int) ([]formats.VersionID, error) {
	return nil, nil
}

// Describe reads what the screens show of a version beyond the generic rows (R-PYPI-021) from its attributes: the summary and the
// keywords always; with ViewDetails the license, the metadata (Requires-Python, the dependencies and the extras as written, the project
// links, author and maintainer, the README's media type), whether a README exists: a description, and a stored file to read it from, and
// what an install runs, both by the version's live files (Store.VersionFiles); with ViewReadme the README, the description of the stored core metadata (Store.CoreMetadata), at most
// maxReadme bytes. A version's yank is given whatever fields are asked, so every
// list and the details mark it (R-PYPI-012, R-API-085). Attributes that do not parse describe nothing but the yank.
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
	yanks, err := st.Yanks(ctx, ids)
	if err != nil {
		return nil, err
	}
	attrs, err := st.VersionAttributes(ctx, ids)
	if err != nil {
		return nil, err
	}
	files := map[int64]rows.VersionFiles{}
	if want.Has(formats.ViewDetails) {
		if files, err = st.VersionFiles(ctx, ids); err != nil {
			return nil, err
		}
	}
	for _, v := range vs {
		d, described, err := describeVersion(ctx, st, v.ID, attrs[int64(v.ID)], want, files[int64(v.ID)].Readable)
		if err != nil {
			return nil, err
		}
		if reason, ok := yanks[int64(v.ID)]; ok {
			d.Yanked = &formats.Yank{Reason: reason}
			described = true
		}
		if held, ok := files[int64(v.ID)]; ok {
			d.Runs, described = runsOf(held, v.Repo.Class), true
		}
		if described {
			out[v.ID] = d
		}
	}
	return out, nil
}

// runsOf is what an install of the version runs (R-UI-221), by the kinds of its files: installing a source distribution builds it, which
// runs the package's build code; a wheel is unpacked. A local repository holds every file of its release, so without a wheel every
// install builds. A remote holds the files its clients asked for, and its upstream may have a wheel: of its source distribution alone it
// says what it says of both, that it is built where no wheel fits.
func runsOf(held rows.VersionFiles, class formats.Class) []formats.Run {
	switch {
	case !held.Sdist:
		return []formats.Run{}
	case held.Wheel || class == formats.Remote:
		return []formats.Run{{Kind: formats.RunSourceFallback}}
	}
	return []formats.Run{{Kind: formats.RunSourceOnly}}
}

// describeVersion reads a version's facts from its attributes; readable says that a stored file holds its core metadata. described is
// false for a version without attributes or with attributes that do not parse.
func describeVersion(ctx context.Context, st Store, id formats.VersionID, raw []byte, want formats.ViewFields, readable bool) (d formats.ViewData, described bool, err error) {
	var a versionAttributes
	if raw == nil || !parses(raw, &a) {
		return d, false, nil
	}
	d = formats.ViewData{Description: a.Summary, Keywords: a.Keywords}
	if want.Has(formats.ViewDetails) {
		describeDetails(&d, a, readable)
	}
	if want.Has(formats.ViewReadme) && a.Readme != "" {
		if d.Readme, err = readmeOf(ctx, st, id); err != nil {
			return d, false, err
		}
		// Markdown is rendered; reStructuredText and plain text are shown as written, never read as Markdown (R-PYPI-021).
		d.ReadmeText = !markdown(a.Readme)
	}
	return d, true, nil
}

// parses reads a version's attributes into a; attributes that do not parse describe nothing, so their error is the answer false.
func parses(raw []byte, a *versionAttributes) bool { return json.Unmarshal(raw, a) == nil }

// markdown reports whether a Description-Content-Type names Markdown (`text/markdown`, with or without parameters such as
// `charset=UTF-8; variant=GFM`), in any case.
func markdown(contentType string) bool {
	mt, _, _ := strings.Cut(contentType, ";")
	return strings.EqualFold(strings.TrimSpace(mt), "text/markdown")
}

// maxReadme bounds a README a version's page shows, as an npm or a NuGet README is bounded (64 KiB); the rest is cut.
const maxReadme = 64 << 10

// describeDetails adds the details of a version's page: each member of the metadata only when the version has it. A README exists when
// the first file's metadata had a description and a stored file can be read for it (readable): a remote's wheel whose .metadata no
// client fetched, as the version's only file, leaves none to show.
func describeDetails(d *formats.ViewData, a versionAttributes, readable bool) {
	if a.License != "" {
		d.Licenses = []string{a.License}
	}
	d.HasReadme = a.Readme != "" && readable
	md := map[string]any{}
	for k, v := range map[string]string{"requiresPython": a.RequiresPython, "author": a.Author, "maintainer": a.Maintainer, "readmeContentType": a.Readme} {
		if v != "" {
			md[k] = v
		}
	}
	if len(a.RequiresDist) > 0 {
		md["dependencies"] = a.RequiresDist
	}
	if len(a.ProvidesExtra) > 0 {
		md["extras"] = a.ProvidesExtra
	}
	if len(a.ProjectURLs) > 0 {
		links := make([]map[string]string, len(a.ProjectURLs))
		for i, l := range a.ProjectURLs {
			links[i] = map[string]string{"label": l.Label, "url": l.URL}
		}
		md["projectUrls"] = links
	}
	if len(md) > 0 {
		d.Metadata = md
	}
}

// readmeOf reads the description of a version's stored core metadata, cut at maxReadme bytes on a character boundary; "" when no file of
// the version can be read, which the screens show as a version without a README.
func readmeOf(ctx context.Context, st Store, id formats.VersionID) (string, error) {
	raw, found, err := st.CoreMetadata(ctx, int64(id))
	if err != nil || !found {
		return "", err
	}
	m, err := dist.ParseMetadata(raw)
	if err != nil {
		return "", nil //nolint:nilerr // a stored metadata file that no longer parses shows no README; the file itself is unchanged
	}
	text := m.Description
	if len(text) > maxReadme {
		cut := maxReadme
		for cut > 0 && !utf8.RuneStart(text[cut]) {
			cut--
		}
		text = text[:cut]
	}
	return text, nil
}
