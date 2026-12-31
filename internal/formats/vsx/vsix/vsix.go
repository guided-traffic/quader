// Package vsix reads the two members of a .vsix that say what it is (formats/vsx.md R-VSX-014, R-VSX-028): extension/package.json
// through the untrusted JSON object reader and extension.vsixmanifest through the untrusted XML reader, both found by the untrusted zip
// reader within its member count, sizes and ratio; nothing is extracted and no other member is read. An archive in which another entry
// could take the place of one of the two when an editor unpacks it is refused, as is a member that says twice who the extension is.
//
// Both members are returned as written, and where they disagree the disagreement is reported, never resolved: a caller decides which
// member a fact is taken from (Open VSX 1.5.0 takes the identity, the platform, the pre-release flag, the dependencies and the pack
// from the manifest and the engine from package.json, ExtensionProcessor.java). Names, versions and platforms are strings here; their
// rules are the leaves formats/vsx/names, version and platform. A leaf: it imports errs, workmem, internal/formats/untrusted and
// the standard library only.
package vsix

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The members read, by the names vsce writes and Open VSX looks up (exact names, ArchiveUtil.readEntry).
const (
	PackageMember  = "extension/package.json"
	ManifestMember = "extension.vsixmanifest"
)

// The bounds of what is read (R-VSX-014, Q-VSX-4430): MaxPackage of package.json, which holds an extension's commands, menus and
// settings and grows with them, MaxMember of the manifest and of each document it names.
const (
	MaxPackage = 4 << 20
	MaxMember  = 1 << 20
)

// packageCost is how many times its size package.json costs in memory at most while it is read, measured at 79 MiB for
// a crafted one of 4 MiB (Q-VSX-4430).
const packageCost = 20

// Universal is the target platform of a .vsix whose manifest names none (Open VSX's TargetPlatform.NAME_UNIVERSAL).
const Universal = "universal"

// webTag is the tag vsce writes into the manifest of a web extension and VS Code's gallery client reads (WEB_EXTENSION_TAG).
const webTag = "__web_extension"

// ErrMissingMember is under the Refused error of a .vsix that lacks one of the two members.
var ErrMissingMember = errors.New("the .vsix lacks a member that says what it is")

// Package is what extension/package.json says, as written.
type Package struct {
	Publisher, Name, Version string
	// Engine is engines.vscode, empty when it is missing or not a string.
	Engine string
	// Dependencies and Pack are extensionDependencies and extensionPack: IDs as written, empty strings dropped; a member that is not
	// an array of strings reads as none.
	Dependencies, Pack []string
	// Browser is the web entry point; vsce marks a .vsix with one as a web extension.
	Browser string
	// DisplayName, Description, License and Homepage are the members of those names; Repository and Bugs the member's URL, written as a
	// string or as an object with a url.
	DisplayName, Description, License, Homepage, Repository, Bugs string
}

// Manifest is what extension.vsixmanifest says, as written.
type Manifest struct {
	// Publisher, Name and Version are the Identity's Publisher, Id and Version.
	Publisher, Name, Version string
	// TargetPlatform is the Identity's TargetPlatform, empty when the manifest names none; Platform gives the platform it means.
	TargetPlatform string
	// Engine, Dependencies, Pack and ExtensionKind are the properties Microsoft.VisualStudio.Code.Engine, .ExtensionDependencies,
	// .ExtensionPack and .ExtensionKind; the lists split at commas, empty entries dropped.
	Engine                            string
	Dependencies, Pack, ExtensionKind []string
	// PreRelease is the property Microsoft.VisualStudio.Code.PreRelease: Open VSX's pre-release channel, not a SemVer pre-release.
	PreRelease bool
	// Web is the web-extension flag: the tag __web_extension, which VS Code reads, or the kind web, which Open VSX reads.
	Web bool
	// DisplayName and Description are the texts of those elements; Categories and Tags their lists, split at commas, without the tags
	// that begin with __, which vsce writes for the editors.
	DisplayName, Description string
	Categories, Tags         []string
	// Homepage, Repository and Bugs are the properties Microsoft.VisualStudio.Services.Links.Learn, .Source and .Support.
	Homepage, Repository, Bugs string
}

// Platform is the target platform the manifest means: its TargetPlatform, Universal when it names none.
func (m Manifest) Platform() string {
	if m.TargetPlatform == "" {
		return Universal
	}
	return m.TargetPlatform
}

// Info is what a .vsix says of itself, both members as written.
type Info struct {
	Package  Package
	Manifest Manifest
	// Documents are the members the manifest names for the asset types of Documents() that the archive holds within MaxMember, by asset
	// type: the documents ReadAssets reads.
	Documents map[string]string
}

// Read opens the .vsix in ra, size bytes long, within l, its time included, and reads its two members, package.json up to MaxPackage and
// the manifest up to MaxMember. An archive the zip reader refuses, a member that crosses a bound and a member that is no JSON or XML of the
// expected shape are untrusted's TooLarge (413) or Refused (422); a missing member is Refused with ErrMissingMember under it. What
// package.json costs is charged to the work memory of ctx until Read ends; the memory guard's refusal, the end of ctx and a failure of the
// source pass through.
func Read(ctx context.Context, ra io.ReaderAt, size int64, l untrusted.Limits) (Info, error) {
	ctx, cancel := l.Context(ctx)
	defer cancel()
	z, err := open(ctx, ra, size, l)
	if err != nil {
		return Info{}, err
	}
	defer z.Close()
	pkg, release, err := packageJSON(ctx, z)
	if err != nil {
		return Info{}, err
	}
	defer release()
	man, err := member(z, ManifestMember, MaxMember)
	if err != nil {
		return Info{}, err
	}
	var info Info
	if info.Package, err = readPackage(pkg, l); err != nil {
		return Info{}, err
	}
	raw, err := readManifest(man, l)
	if err != nil {
		return Info{}, err
	}
	info.Manifest, info.Documents = raw.manifest(), raw.documents(z)
	return info, nil
}

// members are the names Read finds a member by; each has one spelling in the archive.
var members = untrusted.Reserve(PackageMember, ManifestMember)

// open opens the .vsix and refuses one unpacksAlike refuses.
func open(ctx context.Context, ra io.ReaderAt, size int64, l untrusted.Limits) (*untrusted.ZipReader, error) {
	z, err := untrusted.NewZip(ctx, ra, size, l)
	if err != nil {
		return nil, err
	}
	if err := unpacksAlike(z); err != nil {
		z.Close()
		return nil, err
	}
	return z, nil
}

// unpacksAlike refuses an archive in which an entry could take the place of one of the two members when an editor unpacks it.
func unpacksAlike(z *untrusted.ZipReader) error {
	if err := z.CheckNames(members); err != nil {
		return err
	}
	for _, e := range z.Entries() {
		for _, name := range e.Names() {
			if !unpacksAsNamed(name, e.Dir) {
				return untrusted.Refused(fmt.Sprintf("an editor unpacks the entry %q to a place its name does not say", name))
			}
		}
	}
	return nil
}

// unpacksAsNamed reports whether an entry lands where its name says. VS Code and its relatives drop the text "extension" from the front
// of an entry's name, without asking for a slash behind it, and unpack what is left into the extension's folder; an entry that does not
// begin with it is skipped. So extensionpackage.json becomes package.json, and extension.vsixmanifest becomes .vsixmanifest, as
// extension/.vsixmanifest would.
func unpacksAsNamed(name string, dir bool) bool {
	top, rest, below := strings.Cut(name, "/")
	switch {
	case name == ManifestMember || !strings.HasPrefix(top, "extension"):
		return true
	case below:
		return top == "extension" && !strings.EqualFold(rest, ".vsixmanifest")
	}
	return top == "extension" && dir
}

// member reads the entry of that exact name, of at most limit bytes. A member declared above it is refused with the bound marked: the
// bound is Quader's, which a remote's download names as Quader's and does not retry (remote-curation.md R-CUR-034).
func member(z *untrusted.ZipReader, name string, limit int64) ([]byte, error) {
	e, ok := find(z, name)
	if !ok {
		return nil, untrusted.Refused("the .vsix holds no "+name, errs.WithCause(ErrMissingMember))
	}
	if e.Size > limit {
		return nil, errs.E(errs.TooLarge, errs.CodeTooLarge, fmt.Sprintf("entry %q is larger than %d bytes", name, limit),
			errs.WithBound(errs.BoundVsixMemberBytes, limit, e.Size))
	}
	return z.ReadEntry(e, limit)
}

// find is the entry of that exact name that is no folder.
func find(z *untrusted.ZipReader, name string) (untrusted.ZipEntry, bool) {
	for _, e := range z.Entries() {
		if e.Name == name && !e.Dir {
			return e, true
		}
	}
	return untrusted.ZipEntry{}, false
}

// packageJSON reads package.json once the memory its reading costs is charged; release gives that back.
func packageJSON(ctx context.Context, z *untrusted.ZipReader) (data []byte, release func(), err error) {
	if e, ok := find(z, PackageMember); ok {
		if release, err = workmem.Charge(ctx, packageCost*min(e.Size, MaxPackage)); err != nil {
			return nil, nil, err
		}
		defer func() {
			if err != nil {
				release()
			}
		}()
	}
	data, err = member(z, PackageMember, MaxPackage)
	return data, release, err
}

// readPackage reads package.json by the exact names of its members, as the editor does, and refuses one that says twice who the
// extension is. These members have one kind; an optional one of another kind reads as none instead of refusing the archive.
func readPackage(data []byte, l untrusted.Limits) (Package, error) {
	raw, err := untrusted.JSONObject(data, l, "publisher", "name", "version", "engines")
	if err != nil {
		return Package{}, err
	}
	p := Package{
		Dependencies: jsonStrings(raw["extensionDependencies"]),
		Pack:         jsonStrings(raw["extensionPack"]),
		Browser:      jsonString(raw["browser"]),
		DisplayName:  jsonString(raw["displayName"]),
		Description:  jsonString(raw["description"]),
		License:      jsonString(raw["license"]),
		Homepage:     jsonString(raw["homepage"]),
		Repository:   jsonURL(raw["repository"]),
		Bugs:         jsonURL(raw["bugs"]),
	}
	var engines map[string]json.RawMessage
	for _, m := range []struct {
		name string
		into any
	}{{"publisher", &p.Publisher}, {"name", &p.Name}, {"version", &p.Version}, {"engines", &engines}} {
		if v, ok := raw[m.name]; ok {
			if err := json.Unmarshal(v, m.into); err != nil {
				return Package{}, untrusted.Refused(fmt.Sprintf("%q of %s is of another kind than an extension's", m.name, PackageMember),
					errs.WithCause(err))
			}
		}
	}
	p.Engine = jsonString(engines["vscode"])
	return p, nil
}

// jsonURL is raw as a string, or the url of an object as package.json writes a repository and its bugs; empty when it is neither.
func jsonURL(raw json.RawMessage) string {
	if s := jsonString(raw); s != "" {
		return s
	}
	var o map[string]json.RawMessage
	if len(raw) == 0 || json.Unmarshal(raw, &o) != nil {
		return ""
	}
	return jsonString(o["url"])
}

// jsonString is raw as a string, empty when it is none.
func jsonString(raw json.RawMessage) string {
	var s string
	if len(raw) == 0 || json.Unmarshal(raw, &s) != nil {
		return ""
	}
	return s
}

// jsonStrings is raw as a list of strings without the empty ones, none when it is no such list.
func jsonStrings(raw json.RawMessage) []string {
	var list []string
	if len(raw) == 0 || json.Unmarshal(raw, &list) != nil {
		return nil
	}
	return nonEmpty(list)
}

// rawManifest is the part of extension.vsixmanifest that is read. The names are matched without their namespace, as Open VSX's XML
// mapper reads them. Metadata and Identity are lists, so that one given twice is seen and refused rather than read as the last.
type rawManifest struct {
	Metadata []rawMetadata `xml:"Metadata"`
	Assets   struct {
		Asset []struct {
			Type string `xml:"Type,attr"`
			Path string `xml:"Path,attr"`
		} `xml:"Asset"`
	} `xml:"Assets"`
}

type rawMetadata struct {
	Identity []struct {
		ID             string `xml:"Id,attr"`
		Version        string `xml:"Version,attr"`
		Publisher      string `xml:"Publisher,attr"`
		TargetPlatform string `xml:"TargetPlatform,attr"`
	} `xml:"Identity"`
	DisplayName string `xml:"DisplayName"`
	Description string `xml:"Description"`
	Categories  string `xml:"Categories"`
	Tags        string `xml:"Tags"`
	Properties  struct {
		Property []struct {
			ID    string `xml:"Id,attr"`
			Value string `xml:"Value,attr"`
		} `xml:"Property"`
	} `xml:"Properties"`
}

// readManifest reads extension.vsixmanifest and holds it to at most one Metadata with at most one Identity.
func readManifest(data []byte, l untrusted.Limits) (rawManifest, error) {
	var raw rawManifest
	if err := untrusted.UnmarshalXML(data, l, &raw); err != nil {
		return rawManifest{}, err
	}
	if len(raw.Metadata) > 1 || len(raw.Metadata) == 1 && len(raw.Metadata[0].Identity) > 1 {
		return rawManifest{}, untrusted.Refused(ManifestMember + " says twice which extension it describes")
	}
	return raw, nil
}

// asset is the path of the first asset of that type, "" for none.
func (raw *rawManifest) asset(kind string) string {
	for _, a := range raw.Assets.Asset {
		if a.Type == kind {
			return a.Path
		}
	}
	return ""
}

// property is the value of the first property of that ID, as Open VSX's findByIdInArray takes it.
func (raw *rawManifest) property(id string) string {
	for _, md := range raw.Metadata {
		for _, p := range md.Properties.Property {
			if p.ID == id {
				return p.Value
			}
		}
	}
	return ""
}

// documents are the members the manifest names for the asset types of Documents that ReadAssets reads.
func (raw *rawManifest) documents(z *untrusted.ZipReader) map[string]string {
	out := map[string]string{}
	for _, kind := range Documents() {
		name := strings.TrimPrefix(raw.asset(kind), "/")
		if name == "" {
			continue
		}
		for _, e := range z.Entries() {
			if e.Name == name && !e.Dir && e.Size <= MaxMember {
				out[kind] = name
				break
			}
		}
	}
	return out
}

// manifest is what the manifest says.
func (raw *rawManifest) manifest() Manifest {
	m := Manifest{
		Engine:        raw.property("Microsoft.VisualStudio.Code.Engine"),
		Dependencies:  split(raw.property("Microsoft.VisualStudio.Code.ExtensionDependencies"), ","),
		Pack:          split(raw.property("Microsoft.VisualStudio.Code.ExtensionPack"), ","),
		ExtensionKind: split(raw.property("Microsoft.VisualStudio.Code.ExtensionKind"), ","),
		// Jackson's asBoolean of a text node: "true" after trimming.
		PreRelease: strings.TrimSpace(raw.property("Microsoft.VisualStudio.Code.PreRelease")) == "true",
		Homepage:   raw.property("Microsoft.VisualStudio.Services.Links.Learn"),
		Repository: raw.property("Microsoft.VisualStudio.Services.Links.Source"),
		Bugs:       raw.property("Microsoft.VisualStudio.Services.Links.Support"),
	}
	var tags []string
	for _, md := range raw.Metadata { // one at most
		for _, id := range md.Identity {
			m.Publisher, m.Name, m.Version, m.TargetPlatform = id.Publisher, id.ID, id.Version, id.TargetPlatform
		}
		m.DisplayName, m.Description = strings.TrimSpace(md.DisplayName), strings.TrimSpace(md.Description)
		m.Categories, tags = split(md.Categories, ","), split(md.Tags, ",")
	}
	m.Web = slices.Contains(tags, webTag) || slices.Contains(m.ExtensionKind, "web")
	m.Tags = slices.DeleteFunc(tags, func(t string) bool { return strings.HasPrefix(t, "__") })
	return m
}

// split cuts s at sep and drops the entries that are empty after trimming spaces.
func split(s, sep string) []string { return nonEmpty(strings.Split(s, sep)) }

func nonEmpty(list []string) []string {
	var out []string
	for _, s := range list {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}
