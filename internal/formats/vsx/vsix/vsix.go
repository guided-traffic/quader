// Package vsix reads the two members of a .vsix that say what it is (formats/vsx.md R-VSX-014, R-VSX-028): extension/package.json
// through the untrusted JSON reader and extension.vsixmanifest through the untrusted XML reader, both found by the untrusted zip
// reader within its member count, sizes and ratio; nothing is extracted and no other member is read. Both members are returned as
// written, and where they disagree the disagreement is reported, never resolved: a caller decides which member a fact is taken from
// (Open VSX 1.5.0 takes the identity, the platform, the pre-release flag, the dependencies and the pack from the manifest and the
// engine from package.json, ExtensionProcessor.java). Names, versions and platforms are strings here; their rules are the leaves
// formats/vsx/names, version and platform. A leaf: it imports errs, internal/formats/untrusted and the standard library only.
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
)

// The members read, by the names vsce writes and Open VSX looks up (exact names, ArchiveUtil.readEntry).
const (
	PackageMember  = "extension/package.json"
	ManifestMember = "extension.vsixmanifest"
)

// MaxMember bounds each of the two members (R-VSX-014: at most 1 MiB each).
const MaxMember = 1 << 20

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

// Read opens the .vsix in ra, size bytes long, within l and reads its two members, each at most MaxMember. An archive the zip reader
// refuses, a member that crosses a bound and a member that is no JSON or XML of the expected shape are untrusted's TooLarge (413) or
// Refused (422); a missing member is Refused with ErrMissingMember under it. The end of ctx and a failure of the source pass through.
func Read(ctx context.Context, ra io.ReaderAt, size int64, l untrusted.Limits) (Info, error) {
	z, err := untrusted.NewZip(ctx, ra, size, l)
	if err != nil {
		return Info{}, err
	}
	pkg, err := member(z, PackageMember)
	if err != nil {
		return Info{}, err
	}
	man, err := member(z, ManifestMember)
	if err != nil {
		return Info{}, err
	}
	var info Info
	if info.Package, err = readPackage(pkg, l); err != nil {
		return Info{}, err
	}
	var raw rawManifest
	if err := untrusted.UnmarshalXML(man, l, &raw); err != nil {
		return Info{}, err
	}
	info.Manifest, info.Documents = raw.manifest(), raw.documents(z)
	return info, nil
}

// member reads the entry of that exact name, within MaxMember. A member declared above MaxMember is refused with the bound marked: the
// bound is Quader's, which a remote's download names as Quader's and does not retry (remote-curation.md R-CUR-034).
func member(z *untrusted.ZipReader, name string) ([]byte, error) {
	for _, e := range z.Entries() {
		if e.Name == name && !e.Dir {
			if e.Size > MaxMember {
				return nil, errs.E(errs.TooLarge, errs.CodeTooLarge, fmt.Sprintf("entry %q is larger than %d bytes", name, MaxMember),
					errs.WithBound(errs.BoundVsixMemberBytes, MaxMember, e.Size))
			}
			return z.ReadEntry(e, MaxMember)
		}
	}
	return nil, untrusted.Refused("the .vsix holds no "+name, errs.WithCause(ErrMissingMember))
}

// rawPackage is package.json with the members that are read; the optional ones stay raw, so that one of another type reads as none
// instead of refusing the archive.
type rawPackage struct {
	Publisher             string                     `json:"publisher"`
	Name                  string                     `json:"name"`
	Version               string                     `json:"version"`
	Engines               map[string]json.RawMessage `json:"engines"`
	ExtensionDependencies json.RawMessage            `json:"extensionDependencies"`
	ExtensionPack         json.RawMessage            `json:"extensionPack"`
	Browser               json.RawMessage            `json:"browser"`
	DisplayName           json.RawMessage            `json:"displayName"`
	Description           json.RawMessage            `json:"description"`
	License               json.RawMessage            `json:"license"`
	Homepage              json.RawMessage            `json:"homepage"`
	Repository            json.RawMessage            `json:"repository"`
	Bugs                  json.RawMessage            `json:"bugs"`
}

func readPackage(data []byte, l untrusted.Limits) (Package, error) {
	var raw rawPackage
	if err := untrusted.UnmarshalJSON(data, l, &raw); err != nil {
		return Package{}, err
	}
	return Package{
		Publisher: raw.Publisher, Name: raw.Name, Version: raw.Version,
		Engine:       jsonString(raw.Engines["vscode"]),
		Dependencies: jsonStrings(raw.ExtensionDependencies),
		Pack:         jsonStrings(raw.ExtensionPack),
		Browser:      jsonString(raw.Browser),
		DisplayName:  jsonString(raw.DisplayName),
		Description:  jsonString(raw.Description),
		License:      jsonString(raw.License),
		Homepage:     jsonString(raw.Homepage),
		Repository:   jsonURL(raw.Repository),
		Bugs:         jsonURL(raw.Bugs),
	}, nil
}

// jsonURL is raw as a string, or the url of an object as package.json writes a repository and its bugs; empty when it is neither.
func jsonURL(raw json.RawMessage) string {
	if s := jsonString(raw); s != "" {
		return s
	}
	var o struct {
		URL json.RawMessage `json:"url"`
	}
	if len(raw) == 0 || json.Unmarshal(raw, &o) != nil {
		return ""
	}
	return jsonString(o.URL)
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
// mapper reads them.
type rawManifest struct {
	Metadata struct {
		Identity struct {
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
	} `xml:"Metadata"`
	Assets struct {
		Asset []struct {
			Type string `xml:"Type,attr"`
			Path string `xml:"Path,attr"`
		} `xml:"Asset"`
	} `xml:"Assets"`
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
	for _, p := range raw.Metadata.Properties.Property {
		if p.ID == id {
			return p.Value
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
	id := raw.Metadata.Identity
	m := Manifest{
		Publisher: id.Publisher, Name: id.ID, Version: id.Version, TargetPlatform: id.TargetPlatform,
		Engine:        raw.property("Microsoft.VisualStudio.Code.Engine"),
		Dependencies:  split(raw.property("Microsoft.VisualStudio.Code.ExtensionDependencies"), ","),
		Pack:          split(raw.property("Microsoft.VisualStudio.Code.ExtensionPack"), ","),
		ExtensionKind: split(raw.property("Microsoft.VisualStudio.Code.ExtensionKind"), ","),
		// Jackson's asBoolean of a text node: "true" after trimming.
		PreRelease:  strings.TrimSpace(raw.property("Microsoft.VisualStudio.Code.PreRelease")) == "true",
		DisplayName: strings.TrimSpace(raw.Metadata.DisplayName),
		Description: strings.TrimSpace(raw.Metadata.Description),
		Categories:  split(raw.Metadata.Categories, ","),
		Homepage:    raw.property("Microsoft.VisualStudio.Services.Links.Learn"),
		Repository:  raw.property("Microsoft.VisualStudio.Services.Links.Source"),
		Bugs:        raw.property("Microsoft.VisualStudio.Services.Links.Support"),
	}
	tags := split(raw.Metadata.Tags, ",")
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
