package rpm

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/rpm/rows"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmver"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/formats/versionkey"
)

// The package screens of the format (R-RPM-026): a version row is keyed by its <EVR> and ordered by rpm's order (R-RPM-004).

// View is the format's part of the package screens.
func (f *Format) View() formats.ViewAdapter { return viewAdapter{} }

type viewAdapter struct{}

var _ formats.ViewAdapter = viewAdapter{}

// Compare orders versions as rpm orders packages: epoch, then version, then release (R-RPM-004).
func (viewAdapter) Compare(a, b string) int {
	return rpmver.CompareEVR(rpmver.ParseEVR(a), rpmver.ParseEVR(b))
}

// SortKey is the stored key of a version (sortKey).
func (viewAdapter) SortKey(v string) []byte { return sortKey(v) }

// Prerelease is false for every version: dnf installs the highest version a root lists, a `~rc1` included, so no version is passed
// over.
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

// Find has nothing to search beyond the name: the package search matches an RPM package by its name alone (R-RPM-026).
func (viewAdapter) Find(context.Context, formats.DataPorts, formats.ViewFind, int) ([]formats.VersionID, error) {
	return nil, nil
}

// viewChanges is the number of changelog entries a version's page shows, the newest first (R-RPM-026).
const viewChanges = 5

// Describe describes the versions of a local or a remote repository from the entries of their files (R-RPM-026): the summary in every
// list, and on the details the licence, the metadata and the scripts it runs (R-RPM-8530). A version is described by its first
// binary package by architecture (a source package only when it has no other), whose frames alone are read, for a list the primary one up
// to its summary (Q-RPM-60600); a version without a file whose header was read and a frame that does not read add no description.
func (viewAdapter) Describe(ctx context.Context, ports formats.DataPorts, vs []formats.ViewVersion, want formats.ViewFields, _ func(string) bool) (map[formats.VersionID]formats.ViewData, error) {
	out := make(map[formats.VersionID]formats.ViewData, len(vs))
	ids := make([]int64, 0, len(vs))
	for _, v := range vs {
		out[v.ID] = formats.ViewData{}
		ids = append(ids, int64(v.ID))
	}
	if len(ids) == 0 || !want.Has(formats.ViewSummary) && !want.Has(formats.ViewDetails) {
		return out, nil
	}
	st, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	pkgs, err := st.Describe(ctx, ids)
	if err != nil {
		return nil, err
	}
	byVersion := map[int64][]rows.Package{}
	for _, p := range pkgs {
		byVersion[p.VersionID] = append(byVersion[p.VersionID], p)
	}
	details := want.Has(formats.ViewDetails)
	leads := make([]int64, 0, len(byVersion))
	for _, files := range byVersion {
		leads = append(leads, leadOf(files).ItemID)
	}
	var frames map[int64]rows.Frames
	if len(leads) > 0 {
		if frames, err = st.Frames(ctx, leads, details); err != nil {
			return nil, err
		}
	}
	if details {
		scripts, err := st.ScriptNames(ctx, ids)
		if err != nil {
			return nil, err
		}
		for _, v := range vs {
			names, known := scripts[int64(v.ID)]
			out[v.ID] = formats.ViewData{Runs: runsOf(names, known)}
		}
	}
	for id, files := range byVersion {
		lead := leadOf(files)
		f, ok := frames[lead.ItemID]
		if !ok {
			continue // removed since
		}
		data := out[formats.VersionID(id)]
		if !details {
			if data.Description, err = repodata.Summary(ctx, f.Primary); err == nil {
				out[formats.VersionID(id)] = data
			} else if untrusted.NoRoom(err) {
				return nil, err
			}
			continue
		}
		d, err := repodata.Describe(ctx, f.Primary, f.Other, viewChanges)
		if untrusted.NoRoom(err) {
			return nil, err
		}
		if err != nil {
			continue
		}
		data.Description = d.Summary
		if d.License != "" {
			data.Licenses = []string{d.License}
		}
		data.Metadata = metadataOf(d, lead.Arch, files)
		out[formats.VersionID(id)] = data
	}
	return out, nil
}

// leadOf is the file a version is described by: its first binary package, a source package only when it has no other.
func leadOf(files []rows.Package) rows.Package {
	return files[max(0, slices.IndexFunc(files, func(p rows.Package) bool { return !p.Source }))]
}

// metadataOf is the metadata object of a version's details (R-RPM-026): the description's paragraphs, the homepage, the header's facts
// of the package it is described by, its requirements and provides with the architecture they are of, how many each list has and, of a list
// that is cut, the kinds it holds more of (Q-RPM-60600), the newest changelog entries and the architectures of the version's files, whose
// paths name their folders.
func metadataOf(d repodata.Description, arch string, files []rows.Package) map[string]any {
	m := map[string]any{"describedArch": arch}
	set := func(key, v string) {
		if v != "" {
			m[key] = v
		}
	}
	set("homepage", d.URL)
	set("vendor", d.Vendor)
	set("packager", d.Packager)
	set("group", d.Group)
	set("sourceRpm", d.SourceRPM)
	if d.BuildTime > 0 {
		m["buildTime"] = time.Unix(d.BuildTime, 0).UTC().Format(time.RFC3339)
	}
	if d.InstalledSize > 0 {
		m["installedSize"] = d.InstalledSize
	}
	if long := paragraphs(d.Description); len(long) > 0 {
		m["longDescription"] = long
	}
	for key, deps := range map[string]repodata.Listed{"requires": d.Requires, "provides": d.Provides} {
		if deps.Total == 0 {
			continue
		}
		list := make([]map[string]string, 0, len(deps.Shown))
		for _, e := range deps.Shown {
			list = append(list, map[string]string{"name": e.Name, "op": depOp(e.Flags), "version": depEVR(e)})
		}
		m[key], m[key+"Total"] = list, deps.Total
		if len(deps.Kinds) > 0 {
			kinds := make([]map[string]any, 0, len(deps.Kinds))
			for _, k := range deps.Kinds {
				kinds = append(kinds, map[string]any{"name": k.Name, "count": k.Count, "shown": k.Shown})
			}
			m[key+"Kinds"] = kinds
		}
	}
	if len(d.Changelog) > 0 {
		log := make([]map[string]any, 0, len(d.Changelog))
		for _, c := range d.Changelog {
			log = append(log, map[string]any{"author": c.Author, "date": time.Unix(c.Date, 0).UTC().Format(time.RFC3339), "text": c.Text})
		}
		m["changelog"] = log
	}
	arches := []string{}
	for _, f := range files {
		if !slices.Contains(arches, f.Arch) {
			arches = append(arches, f.Arch)
		}
	}
	m["architectures"] = arches
	return m
}

// depOp is a comparison of primary's flags as a person reads it, "" for none.
func depOp(flags string) string {
	switch flags {
	case "EQ":
		return "="
	case "LT":
		return "<"
	case "LE":
		return "<="
	case "GT":
		return ">"
	case "GE":
		return ">="
	}
	return ""
}

// depEVR is the <EVR> a dependency compares with, its epoch written only when it is not 0 (R-RPM-004).
func depEVR(e repodata.Dependency) string {
	if e.Ver == "" {
		return ""
	}
	v := e.Ver
	if e.Epoch != "" && e.Epoch != "0" {
		v = e.Epoch + ":" + v
	}
	if e.Rel != "" {
		v += "-" + e.Rel
	}
	return v
}

// paragraphs splits a description at its blank lines into the blocks the details show as text (the shape of Debian's longDescription).
func paragraphs(s string) []map[string]any {
	var out []map[string]any
	for p := range strings.SplitSeq(strings.ReplaceAll(s, "\r\n", "\n"), "\n\n") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, map[string]any{"text": p, "verbatim": false})
		}
	}
	return out
}

// The classes of a token of rpmvercmp in the order Compare gives them (R-RPM-004): `~` before anything, the end of a part before `^`,
// `^` before anything but the end, letters before digits.
const (
	classTilde byte = iota
	classEnd
	classCaret
	classLetters
	classDigits
)

// sortKey is the stored sort key of an <EVR> (api-and-ui.md R-API-029, Q-API-429): bytes.Compare of the keys of two versions has the
// sign of Compare wherever Compare is not zero. The encoding is the epoch as a number, then the tokens of the version and of the release,
// each its class byte and, for letters and digits, its value, and the class of the end after each part. Every string is a version rpm
// orders, so no key is versionkey.NotVersion.
func sortKey(v string) []byte {
	e := rpmver.ParseEVR(v)
	k := versionkey.Number(nil, trimZeros(e.Epoch))
	k = appendTokens(k, e.Version)
	k = appendTokens(k, e.Release)
	return versionkey.Of(k, true, v)
}

// appendTokens appends the tokens of one part as rpmvercmp splits it: every byte that is no ASCII letter, digit, `~` or `^` separates
// and is no token; a run of digits is a number without its leading zeros, a run of letters its bytes.
func appendTokens(k []byte, s string) []byte {
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == '~':
			k = append(k, classTilde)
			i++
		case c == '^':
			k = append(k, classCaret)
			i++
		case isDigit(c):
			j := i
			for j < len(s) && isDigit(s[j]) {
				j++
			}
			k = versionkey.Number(append(k, classDigits), trimZeros(s[i:j]))
			i = j
		case isLetter(c):
			j := i
			for j < len(s) && isLetter(s[j]) {
				j++
			}
			k = versionkey.Text(append(k, classLetters), s[i:j])
			i = j
		default:
			i++
		}
	}
	return append(k, classEnd)
}

func trimZeros(s string) string {
	for len(s) > 0 && s[0] == '0' {
		s = s[1:]
	}
	return s
}

func isDigit(c byte) bool  { return c >= '0' && c <= '9' }
func isLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }
