package vsx

import (
	"cmp"
	"context"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/formats/vsx/names"
	"github.com/guided-traffic/quader/internal/formats/vsx/platform"
	"github.com/guided-traffic/quader/internal/formats/vsx/rows"
	"github.com/guided-traffic/quader/internal/formats/vsx/version"
	"github.com/guided-traffic/quader/internal/formats/vsx/vsix"
)

// What a publish checks of a .vsix before it asks anything of the repository (R-VSX-028), and the once-rule (Q-VSX-26). The identity, the
// platform and the pre-release flag are the manifest's and the engine package.json's, as Open VSX 1.5.0 takes them [V-doc].

// The bounds of a published .vsix: open-vsx.org's maxExtensionSize (Q-VSX-28), and what a version's row holds.
const (
	maxVSIXBytes  = 256 << 20
	maxEngine     = 255
	maxReferences = 1000
)

// The bounds of the texts a file's row keeps of a .vsix (Q-VSX-85). They are shown and searched, never compared, so a longer one is cut.
const (
	maxShownText    = 255
	maxDescription  = 2048
	maxShownEntries = 100
)

// published is a .vsix read for a publish: its place, what its row keeps and the documents it holds.
type published struct {
	loc      location
	contents rows.Contents
	assets   []string
}

// readPublished reads a spooled .vsix as a fill does (R-VSX-014) and applies R-VSX-028's checks of its identity.
func (f *Format) readPublished(ctx context.Context, sp formats.Spooled) (published, error) {
	ra, err := sp.ReaderAt()
	if err != nil {
		return published{}, err
	}
	info, err := vsix.Read(ctx, ra, sp.Size(), f.limits())
	if err != nil {
		if untrusted.IsRefused(err) {
			return published{}, invalidPackage("The body is no .vsix Quader reads: "+reason(err)+".", errs.WithCause(err))
		}
		return published{}, err
	}
	return identify(info)
}

// reason is the detail of a refusal of the archive, without its full stop.
func reason(err error) string {
	if e, ok := errs.As(err); ok && e.Detail != "" {
		return strings.TrimSuffix(e.Detail, ".")
	}
	return "its archive does not read"
}

// identify holds a .vsix to R-VSX-028: package.json and the manifest name one extension and version, the ID, the version and the
// platform keep Open VSX's rules, and the version's lists and engine fit their rows.
func identify(info vsix.Info) (published, error) {
	for _, d := range info.Disagreements() {
		switch d.Field {
		case vsix.FieldPublisher, vsix.FieldName, vsix.FieldVersion:
			return published{}, invalidPackage("The .vsix names the " + string(d.Field) + " " + short(cmp.Or(d.Package, "(none)")) + " in " +
				vsix.PackageMember + " and " + short(cmp.Or(d.Manifest, "(none)")) + " in " + vsix.ManifestMember + "; both must name the same.")
		}
	}
	m := info.Manifest
	if err := names.ValidNamespace(m.Publisher); err != nil {
		return published{}, err
	}
	if err := names.ValidName(m.Name); err != nil {
		return published{}, err
	}
	if _, err := version.Parse(m.Version); err != nil {
		// Open VSX's sentence, which ovsx prints [V-doc], and what the .vsix names.
		return published{}, errs.E(errs.Invalid, errs.CodeVSXInvalidVersion,
			"Invalid semantic version. See https://semver.org/. The .vsix names "+short(cmp.Or(m.Version, "(none)"))+".", errs.WithCause(err))
	}
	tp, err := platform.ParseParam(m.TargetPlatform)
	if err != nil {
		return published{}, err
	}
	if n := len(info.Package.Engine); n > maxEngine {
		return published{}, tooLarge(errs.BoundVsixEngineBytes, maxEngine, int64(n), "The editor version the .vsix asks for is longer than 255 bytes.")
	}
	for _, l := range [][]string{m.Dependencies, m.Pack} {
		if len(l) > maxReferences {
			return published{}, tooLarge(errs.BoundVsixReferences, maxReferences, int64(len(l)), "The .vsix names more than 1000 extensions it depends on or bundles.")
		}
	}
	e, _ := extensionOf(m.Publisher, m.Name)
	c, assets := contentsOf(info)
	return published{loc: location{ext: e, version: m.Version, platform: tp}, contents: c, assets: assets}, nil
}

// contentsOf is what a file's row keeps of a .vsix: the manifest's facts, package.json's where the manifest states none, cut to their
// bounds, and the kinds of the documents the archive holds.
func contentsOf(info vsix.Info) (rows.Contents, []string) {
	p, m := info.Package, info.Manifest
	c := rows.Contents{
		Namespace: m.Publisher, Name: m.Name, DisplayName: shown(cmp.Or(m.DisplayName, p.DisplayName), maxShownText),
		Description: shown(cmp.Or(m.Description, p.Description), maxDescription), License: shown(p.License, maxShownText),
		Homepage: shown(cmp.Or(m.Homepage, p.Homepage), maxDescription), Repository: shown(cmp.Or(m.Repository, p.Repository), maxDescription),
		Bugs: shown(cmp.Or(m.Bugs, p.Bugs), maxDescription), Categories: shownList(m.Categories), Tags: shownList(m.Tags),
		Engine: shown(p.Engine, maxEngine), Dependencies: idsOf(m.Dependencies), Pack: idsOf(m.Pack), PreRelease: m.PreRelease, Web: m.Web,
	}
	assets := []string{rows.AssetVSIXManifest}
	for _, k := range []fileKind{fileReadme, fileChangelog, fileLicense, fileIcon} {
		if info.Documents[assetOf(k)] != "" {
			assets = append(assets, k.upstreamFile())
		}
	}
	return c, assets
}

// assetOf is the asset type of the manifest that names the document of a kind.
func assetOf(k fileKind) string {
	switch k {
	case fileReadme:
		return vsix.AssetDetails
	case fileChangelog:
		return vsix.AssetChangelog
	case fileLicense:
		return vsix.AssetLicense
	case fileIcon:
		return vsix.AssetIcon
	}
	return ""
}

// shown is a text a row keeps, valid UTF-8 without a NUL and at most most bytes.
func shown(s string, most int) string {
	s = strings.ReplaceAll(strings.ToValidUTF8(s, "\uFFFD"), "\x00", "")
	if len(s) > most {
		s = strings.ToValidUTF8(s[:most], "")
	}
	return s
}

// shownList is a list of texts a row keeps: at most maxShownEntries, each cut.
func shownList(ss []string) []string {
	var out []string
	for _, s := range ss[:min(len(ss), maxShownEntries)] {
		out = append(out, shown(s, maxShownText))
	}
	return out
}

// idsOf are the extension IDs of a list, at most maxReferences; an entry that is no ID is left out, as Open VSX's documents name none.
func idsOf(ss []string) []string {
	var out []string
	for _, s := range ss[:min(len(ss), maxReferences)] {
		if id, err := names.ParseID(s); err == nil {
			out = append(out, id.String())
		}
	}
	return out
}

// versionRow is the row of a local repository's version for its platform, published at.
func (p published) versionRow(at time.Time) rows.Version {
	c := p.contents
	return rows.Version{
		Version: p.loc.version, Platform: string(p.loc.platform), SortKey: version.Key(p.loc.version), PublishedAt: at, PreRelease: c.PreRelease,
		Engine: c.Engine, Dependencies: c.Dependencies, Pack: c.Pack, Web: c.Web || p.loc.platform == platform.Web, SHA256Listed: true,
	}
}

// fileRow is the row of the .vsix of an item: a local's carries no registry signature (Q-VSX-29).
func (p published) fileRow(item int64) rows.File {
	return rows.File{
		ItemID: item, Version: p.loc.version, Platform: string(p.loc.platform), Signature: rows.SignatureNotSigned, Contents: p.contents,
		Assets: p.assets,
	}
}

// admit applies the once-rule (Q-VSX-26) to a .vsix of a version and platform: one the repository does not hold passes; the same bytes
// live again are a repeat; other bytes, and any bytes while the version lies in the trash, are 409 vsx_version_exists.
func admit(ctx context.Context, st Store, tx formats.Tx, repoID int64, l location, sum [32]byte) (repeat bool, err error) {
	held, found, err := st.HeldFile(ctx, tx, repoID, l.ext.id(), l.version, string(l.platform))
	switch {
	case err != nil || !found:
		return false, err
	case held.Trashed:
		return false, versionTrashed(l)
	case held.SHA256 == sum:
		return true, nil
	}
	return false, versionExists(l)
}

// versionName names a version and platform as Open VSX's sentences do: <ns>.<ext> <v>, with @<tp> unless universal.
func versionName(l location) string {
	n := l.ext.id() + " " + l.version
	if l.platform != platform.Universal {
		n += "@" + string(l.platform)
	}
	return n
}

// versionExists is the 409 of a version published before with other bytes; ovsx's --skip-duplicate takes a sentence that ends in "is
// already published." as done [V-doc].
func versionExists(l location) error {
	return errs.E(errs.Conflict, errs.CodeVSXVersionExists, "Extension "+versionName(l)+" is already published.")
}

// versionTrashed is the 409 of a version that lies in the trash.
func versionTrashed(l location) error {
	return errs.E(errs.Conflict, errs.CodeVSXVersionExists,
		"Extension "+versionName(l)+" was published before and lies in the repository's trash; restore it there, or publish a new version.")
}

// invalidPackage is the 400 of a body that is no .vsix or one that contradicts itself (R-VSX-028).
func invalidPackage(detail string, opts ...errs.Option) error {
	return errs.E(errs.Invalid, errs.CodeVSXInvalidPackage, detail, opts...)
}

// tooLarge is the 413 of a bound of Quader's own that a publish crosses, marked with it.
func tooLarge(key errs.BoundKey, limit, value int64, detail string) error {
	return errs.E(errs.TooLarge, errs.CodeTooLarge, detail, errs.WithBound(key, limit, value))
}
