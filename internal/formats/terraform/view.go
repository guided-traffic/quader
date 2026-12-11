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
// archive, the archive's size and SHA-256, and a module the README at its root (R-TF-022). A module has no description and no keywords:
// the registry protocol names none, and its HCL is not parsed (Q-TF-16).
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
// whether a module has a README, with ViewReadme it returns the README's text and file name (R-TF-022).
func (viewAdapter) Describe(ctx context.Context, ports formats.DataPorts, vs []formats.ViewVersion, want formats.ViewFields, _ func(string) bool) (map[formats.VersionID]formats.ViewData, error) {
	p, err := hostPort(ports)
	if err != nil {
		return nil, err
	}
	keys := make([]rows.VersionKey, len(vs))
	for i, v := range vs {
		keys[i] = rows.VersionKey{VersionID: int64(v.ID), RepoID: v.Repo.ID, Name: v.Package, Version: v.Version}
	}
	rs, err := p.ViewRows(ctx, keys, want.Has(formats.ViewReadme))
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
				d.Metadata["providerDocs"] = map[string]any{"source": r.Docs.Source, "pages": r.Docs.Pages}
				d.WikiMetadata = []string{"providerDocs"}
			}
		}
		if want.Has(formats.ViewReadme) {
			d.Readme, d.ReadmeFile = r.Readme.Text, r.Readme.File
		}
		out[formats.VersionID(r.VersionID)] = d
	}
	return out, nil
}

// Metadata is the object of a version's details (R-TF-013): its kind and the files of the version, a module's one archive; a provider's
// protocols, its platforms with the two hashes Terraform and OpenTofu record of each in .terraform.lock.hcl, and the key that signed its
// SHA256SUMS by fingerprint and key ID, the ID the clients print when they verified the signature.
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
