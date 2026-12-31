package terraform

import (
	"context"
	"encoding/hex"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/formats/terraform/version"
)

// View is the format's part of the package screens (R-TF-013): the versions order by precedence, and a version shows its kind, its
// archive, the archive's size and SHA-256, and a module what it documents (R-TF-022): the README at its root and its submodules and
// examples, each a view of its own (Q-TF-88). A module has no description and no keywords: the registry protocol names none.
func (Format) View() formats.ViewAdapter { return viewAdapter{} }

type viewAdapter struct{}

var _ formats.ViewAdapter = viewAdapter{}

// Compare orders versions by the precedence of semantic versioning; a string that is no version sorts before every version.
func (viewAdapter) Compare(a, b string) int { return version.Compare(a, b) }

// SortKey is the stored key of Compare's order (Q-API-429).
func (viewAdapter) SortKey(v string) []byte { return version.Key(v) }

// Prerelease is a version with a pre-release part, which `~>` and `>=` constraints of Terraform and OpenTofu never select unless it is
// named exactly. A string that is no version is none.
func (viewAdapter) Prerelease(v string) bool {
	sv, err := version.Parse(v)
	return err == nil && len(sv.Pre) > 0
}

// Stored lists the versions of a module a local repository serves, newest first by publish time.
func (viewAdapter) Stored(ctx context.Context, ports formats.DataPorts, q formats.StoredQuery) (formats.Stored, error) {
	if q.Repo.Class != formats.Local || q.Limit <= 0 {
		return formats.Stored{}, nil
	}
	p, err := hostPort(ports)
	if err != nil {
		return formats.Stored{}, err
	}
	vs, err := p.Stored(ctx, q.Repo.ID, q.Package, q.Limit)
	return formats.Stored{Versions: vs}, err
}

// Withheld names none: a deleted version leaves the repository with its archive, and its tombstone keeps only the number.
func (viewAdapter) Withheld(context.Context, formats.DataPorts, []string) ([]formats.VersionID, error) {
	return nil, nil
}

// Find has nothing to search beyond the name, which the generic rows answer: a module version has no description and no keywords.
func (viewAdapter) Find(context.Context, formats.DataPorts, formats.ViewFind, int) ([]formats.VersionID, error) {
	return nil, nil
}

// Describe returns the facts of each version with a row; a module has no member that names other versions. With ViewDetails it says
// whether a module has a README and names its views (metadata.moduleDocs), with ViewReadme it returns the README's text and file name
// (R-TF-022). What a module documents is wiki content (R-AUTHZ-034): the core drops it for a caller who may not read the wiki.
func (viewAdapter) Describe(ctx context.Context, ports formats.DataPorts, vs []formats.ViewVersion, want formats.ViewFields, _ func(string) bool) (map[formats.VersionID]formats.ViewData, error) {
	p, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	keys := make([]rows.VersionKey, len(vs))
	for i, v := range vs {
		keys[i] = rows.VersionKey{VersionID: int64(v.ID), RepoID: v.Repo.ID, Name: v.Package, Version: v.Version}
	}
	rs, err := p.ViewRows(ctx, keys, rows.ViewWant{Readme: want.Has(formats.ViewReadme), Views: want.Has(formats.ViewDetails)})
	if err != nil {
		return nil, err
	}
	out := make(map[formats.VersionID]formats.ViewData, len(rs))
	for _, r := range rs {
		d := formats.ViewData{}
		if want.Has(formats.ViewDetails) {
			d.Metadata = Metadata(r.Version)
			d.HasReadme = r.HasReadme
			if r.Docs != nil {
				// The documentation of a provider version is wiki content (R-AUTHZ-034, R-TF-023): the core drops the member for a
				// caller who may not read the wiki, and the page shows no tab of it.
				d.Metadata["providerDocs"] = map[string]any{"source": r.Docs.Source, "pages": r.Docs.Pages, "listed": r.Docs.Listed}
				d.WikiMetadata = []string{"providerDocs"}
			}
			if r.Kind == rows.KindModule {
				d.Metadata["moduleDocs"] = moduleMetadata(r.Version)
				d.WikiMetadata = append(d.WikiMetadata, "moduleDocs")
				d.Runs = moduleRuns(r)
			}
		}
		if want.Has(formats.ViewReadme) {
			d.Readme, d.ReadmeFile = r.Readme.Text, r.Readme.File
		}
		out[formats.VersionID(r.VersionID)] = d
	}
	return out, nil
}

var _ formats.ViewHolderMarker = Format{}

// MarkUnencryptedSource is the mark of a module's copy a remote fetched from its source over HTTP without TLS (R-TF-017, Q-TF-109): the
// repository's entry of the version's details carries it, read from the archive's property terraform.unencryptedSource.
const MarkUnencryptedSource = "unencryptedSource"

// ViewHolderMarks implements [formats.ViewHolderMarker] (Q-TF-109): each row whose module archive a remote fetched over HTTP without TLS
// is marked MarkUnencryptedSource, so the version's page says so whichever repository's row its details describe, and names the
// repositories whose copy it is. The rows are read without README and views, one statement for all of them.
func (Format) ViewHolderMarks(ctx context.Context, ports formats.DataPorts, vs []formats.ViewVersion) (map[formats.VersionID][]string, error) {
	p, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	keys := make([]rows.VersionKey, len(vs))
	for i, v := range vs {
		keys[i] = rows.VersionKey{VersionID: int64(v.ID), RepoID: v.Repo.ID, Name: v.Package, Version: v.Version}
	}
	rs, err := p.ViewRows(ctx, keys, rows.ViewWant{})
	if err != nil {
		return nil, err
	}
	out := map[formats.VersionID][]string{}
	for _, r := range rs {
		if r.Kind == rows.KindModule && slices.ContainsFunc(r.Files, func(f rows.File) bool { return f.Unencrypted }) {
			out[formats.VersionID(r.VersionID)] = []string{MarkUnencryptedSource}
		}
	}
	return out, nil
}

// Metadata is the object of a version's details (R-TF-013): its kind and the files of the version, a module's one archive; a provider's
// protocols, its platforms with the two hashes Terraform
// and OpenTofu record of each in .terraform.lock.hcl, and the key that signed its SHA256SUMS by fingerprint and key ID, the ID the clients
// print when they verified the signature.
func Metadata(v rows.Version) map[string]any {
	files := make([]map[string]any, 0, len(v.Files))
	for _, f := range v.Files {
		files = append(files, map[string]any{"name": f.Name, "size": f.Size, "sha256": hex.EncodeToString(f.SHA256[:])})
	}
	md := map[string]any{"kind": v.Kind, "files": files, "publishedAt": v.PublishedAt.UTC().Format(time.RFC3339)}
	switch {
	case v.Kind == rows.KindModule && len(v.Files) == 1:
		md["archive"] = archiveTypeOfFile(v.Files[0].Name)
	case v.Kind == rows.KindProvider:
		protocols := v.Protocols
		if protocols == nil {
			protocols = []string{}
		}
		md["protocols"] = protocols
		md["platforms"] = platformsOfVersion(v)
		if v.SignedBy != "" {
			md["signedBy"], md["keyId"] = v.SignedBy, keyIDOf(v.SignedBy)
		}
	}
	return md
}

// moduleDoc is metadata.moduleDocs of a module version's details (R-TF-022): its views, the submodules and examples a client addresses by
// "//<path>" after the module's source, in the order of their paths, and what its root's .tf files declare (Q-TF-90).
type moduleDoc struct {
	Views     []moduleViewHead `json:"views"`
	Interface *rows.Interface  `json:"interface,omitempty"`
}

// moduleViewHead names a view: its path, its kind ("module" or "example"), its directory's name, and whether it has a README.
type moduleViewHead struct {
	Path   string `json:"path"`
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Readme bool   `json:"readme"`
}

// moduleMetadata is the module member of a module version's details.
func moduleMetadata(v rows.Version) moduleDoc {
	out := moduleDoc{Views: make([]moduleViewHead, 0, len(v.Views)), Interface: v.Interface}
	for _, mv := range v.Views {
		kind, name, _ := strings.Cut(mv.Path, "/")
		out.Views = append(out.Views, moduleViewHead{Path: mv.Path, Kind: strings.TrimSuffix(kind, "s"), Name: name, Readme: mv.Readme.File != ""})
	}
	return out
}

// maxRunNames bounds the provisioners a version's page names.
const maxRunNames = 16

// moduleRuns is what applying the module runs (R-UI-221): the provisioners of its root's resources and of its submodules', nil for none. An
// example's are left out: nobody applies it with the module.
func moduleRuns(r rows.ViewRow) []formats.Run {
	names := slices.Clone(r.SubmoduleProvisioners)
	if r.Interface != nil {
		names = append(names, r.Interface.Provisioners...)
	}
	if len(names) == 0 {
		return nil
	}
	slices.Sort(names)
	names = slices.Compact(names)
	return []formats.Run{{Kind: formats.RunProvisioners, Names: names[:min(len(names), maxRunNames)]}}
}

// platform is one platform of a provider version in its details: the zip, its zh: hash (the SHA-256 that SHA256SUMS names) and its h1:
// hash.
type platform struct {
	OS   string `json:"os"`
	Arch string `json:"arch"`
	File string `json:"file"`
	ZH   string `json:"zh"`
	H1   string `json:"h1"`
}

// platformsOfVersion lists the zips of a stored provider version by platform, in the order of "<os>_<arch>".
func platformsOfVersion(v rows.Version) []platform {
	pr, _ := SplitProvider(v.Name)
	rel := pr.Release(v.Version)
	out := []platform{}
	for _, f := range v.Files {
		pf, err := rel.classify(f.Name)
		if err != nil || pf.Kind != providerFileZip {
			continue
		}
		out = append(out, platform{OS: pf.OS, Arch: pf.Arch, File: f.Name, ZH: "zh:" + hex.EncodeToString(f.SHA256[:]), H1: f.H1})
	}
	slices.SortFunc(out, func(a, b platform) int { return strings.Compare(a.OS+"_"+a.Arch, b.OS+"_"+b.Arch) })
	return out
}

func archiveTypeOfFile(name string) string {
	if name == archiveFile(ArchiveZip) {
		return ArchiveZip
	}
	return ArchiveTarGz
}
