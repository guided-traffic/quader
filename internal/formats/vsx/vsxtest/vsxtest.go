// Package vsxtest builds the files of the format's tests and of the stub of an Open VSX upstream (formats/vsx.md R-VSX-012, R-VSX-014,
// R-VSX-015): a .vsix of a few hundred bytes in vsce's order of members, the .sha256 and the .sigzip Open VSX writes beside it, the key
// it signs with, and the extension's documents of the REST API in Open VSX's form [V-live: open-vsx.org, 2026-12-21]. The same arguments
// give the same bytes; a key comes from a seed, so its signatures do too.
package vsxtest

import (
	"archive/zip"
	"bytes"
	"cmp"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"strconv"
	"strings"
)

// Spec is a version of an extension for one target platform.
type Spec struct {
	Namespace, Name, Version string
	// Platform is the target platform; empty and "universal" write a .vsix that names none.
	Platform string
	// PreRelease marks the version for Open VSX's pre-release channel.
	PreRelease bool
	// Pack and Dependencies are the IDs of the extensions the version bundles and depends on, as its object lists them.
	Pack, Dependencies []string
	// DisplayName, Description, Tags and Categories are the manifest's texts, and Readme the bytes of extension/readme.md, which the
	// manifest names as its details; a spec without one writes the .vsix it wrote before.
	DisplayName, Description, Readme string
	Tags, Categories                 []string
}

// ID is the extension's ID as written.
func (s Spec) ID() string { return s.Namespace + "." + s.Name }

// universal says the spec names no target platform.
func (s Spec) universal() bool { return s.Platform == "" || s.Platform == "universal" }

// FileName is the name Open VSX gives the .vsix: <ns>.<ext>-<v>[@<tp>].vsix.
func (s Spec) FileName(ext string) string {
	n := s.ID() + "-" + s.Version
	if !s.universal() {
		n += "@" + s.Platform
	}
	return n + ext
}

// Dir is the directory of the version's files below api/, as Open VSX writes its URLs: api/<ns>/<ext>[/<tp>]/<v>/file/. A universal
// version's URLs name no platform.
func (s Spec) Dir() string {
	d := "api/" + s.Namespace + "/" + s.Name + "/"
	if !s.universal() {
		d += s.Platform + "/"
	}
	return d + s.Version + "/file/"
}

// VSIXPath is the request path of the .vsix below the registry's root.
func (s Spec) VSIXPath() string { return s.Dir() + s.FileName(".vsix") }

// VSIX is the .vsix of the spec: its manifest, [Content_Types].xml, its package.json and one script, deflated, as vsce writes them.
func VSIX(s Spec) []byte { return VSIXWith(s, []byte("exports.activate = () => {};\n")) }

// VSIXWith is the spec's .vsix whose one script, extension/extension.js, holds script: a member the malware scanning reads inside the
// archive.
func VSIXWith(s Spec, script []byte) []byte {
	pkg := string(PackageJSON(s))
	members := []member{
		{"extension.vsixmanifest", string(VSIXManifest(s))},
		{"[Content_Types].xml", `<?xml version="1.0" encoding="utf-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`},
		{"extension/package.json", pkg},
		{"extension/extension.js", string(script)},
	}
	if s.Readme != "" {
		members = append(members, member{"extension/readme.md", s.Readme})
	}
	return zipOf(members...)
}

// VSIXOf is a .vsix of the members given, for one that contradicts itself or lacks a member.
func VSIXOf(manifest, packageJSON []byte) []byte {
	var members []member
	if manifest != nil {
		members = append(members, member{"extension.vsixmanifest", string(manifest)})
	}
	if packageJSON != nil {
		members = append(members, member{"extension/package.json", string(packageJSON)})
	}
	return zipOf(members...)
}

// VSIXManifest is the spec's extension.vsixmanifest, as its .vsix holds it and Open VSX serves it as the version's vsixmanifest.
func VSIXManifest(s Spec) []byte {
	platform := ""
	if !s.universal() {
		platform = ` TargetPlatform="` + s.Platform + `"`
	}
	pre := ""
	if s.PreRelease {
		pre = `<Property Id="Microsoft.VisualStudio.Code.PreRelease" Value="true" />`
	}
	texts, readme := "", ""
	if s.Description != "" {
		texts += "\n\t\t" + `<Description xml:space="preserve">` + s.Description + `</Description>`
	}
	if len(s.Tags) > 0 {
		texts += "\n\t\t<Tags>" + strings.Join(s.Tags, ",") + "</Tags>"
	}
	if len(s.Categories) > 0 {
		texts += "\n\t\t<Categories>" + strings.Join(s.Categories, ",") + "</Categories>"
	}
	if s.Readme != "" {
		readme = `<Asset Type="Microsoft.VisualStudio.Services.Content.Details" Path="extension/readme.md" Addressable="true" />`
	}
	manifest := `<?xml version="1.0" encoding="utf-8"?>
<PackageManifest Version="2.0.0" xmlns="http://schemas.microsoft.com/developer/vsx-schema/2011">
	<Metadata>
		<Identity Language="en-US" Id="` + s.Name + `" Version="` + s.Version + `" Publisher="` + s.Namespace + `"` + platform + `/>
		<DisplayName>` + cmp.Or(s.DisplayName, s.Name) + `</DisplayName>` + texts + `
		<Properties>
			<Property Id="Microsoft.VisualStudio.Code.Engine" Value="^1.90.0" />
			<Property Id="Microsoft.VisualStudio.Code.ExtensionDependencies" Value="` + strings.Join(s.Dependencies, ",") + `" />
			<Property Id="Microsoft.VisualStudio.Code.ExtensionPack" Value="` + strings.Join(s.Pack, ",") + `" />
			<Property Id="Microsoft.VisualStudio.Code.ExtensionKind" Value="workspace" />
			` + pre + `
		</Properties>
	</Metadata>
	<Installation><InstallationTarget Id="Microsoft.VisualStudio.Code"/></Installation>
	<Assets><Asset Type="Microsoft.VisualStudio.Code.Manifest" Path="extension/package.json" Addressable="true" />` + readme + `</Assets>
</PackageManifest>`
	return []byte(manifest)
}

// PackageJSON is the spec's package.json, as its .vsix holds it and Open VSX serves it as the version's manifest.
func PackageJSON(s Spec) []byte {
	return []byte(`{"name":"` + s.Name + `","version":"` + s.Version + `","publisher":"` + s.Namespace +
		`","engines":{"vscode":"^1.90.0"},"extensionDependencies":[],"extensionPack":[]}`)
}

// SHA256 is the .sha256 Open VSX serves beside a file: the hex digest alone.
func SHA256(file []byte) []byte {
	sum := sha256.Sum256(file)
	return []byte(hex.EncodeToString(sum[:]))
}

// Key is an Ed25519 key of Open VSX's signing.
type Key struct {
	// ID is the key's ID, the last segment of its URL api/-/public-key/<id>.
	ID   string
	priv ed25519.PrivateKey
}

// NewKey is the key of a seed byte, with an ID of Open VSX's UUID shape.
func NewKey(seed byte) Key {
	return Key{
		ID:   "00000000-0000-4000-8000-0000000000" + hex.EncodeToString([]byte{seed}),
		priv: ed25519.NewKeyFromSeed(bytes.Repeat([]byte{seed}, ed25519.SeedSize)),
	}
}

// Path is the request path of the key below the registry's root.
func (k Key) Path() string { return "api/-/public-key/" + k.ID }

// PEM is the key as Open VSX serves it: one PEM block PUBLIC KEY holding its SubjectPublicKeyInfo.
func (k Key) PEM() []byte {
	der, err := x509.MarshalPKIXPublicKey(k.priv.Public())
	if err != nil {
		panic(err) // an Ed25519 key always marshals
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
}

// Sigzip is the .sigzip Open VSX writes for file: the Ed25519 signature over its bytes, a manifest and the empty .signature.p7s.
func (k Key) Sigzip(file []byte) []byte {
	return SigzipOf(ed25519.Sign(k.priv, file))
}

// SigzipOf is a .sigzip that holds sig as its signature, whatever it signs.
func SigzipOf(sig []byte) []byte {
	return zipOf(
		member{".signature.sig", string(sig)},
		member{".signature.manifest", `{"package":{"size":1,"digests":{"sha256":"AA=="}},"entries":{}}`},
		member{".signature.p7s", ""},
	)
}

// Object is the object of a version in Open VSX's REST answers, its file URLs below base ("https://open-vsx.org/"). Signed names the key
// of the version's signature; without one the object lists no signature and no key. Published is the timestamp as Open VSX writes it;
// downloadSizes names the size of the spec's .vsix.
func Object(base string, s Spec, signed *Key, published string) map[string]any {
	tp := s.Platform
	if tp == "" {
		tp = "universal"
	}
	files := map[string]any{
		"download":     base + s.VSIXPath(),
		"sha256":       base + s.Dir() + s.FileName(".sha256"),
		"manifest":     base + s.Dir() + "package.json",
		"vsixmanifest": base + s.Dir() + "extension.vsixmanifest",
	}
	if signed != nil {
		files["signature"] = base + s.Dir() + s.FileName(".sigzip")
		files["publicKey"] = base + signed.Path()
	}
	return map[string]any{
		"namespace": s.Namespace, "name": s.Name, "version": s.Version, "targetPlatform": tp, "preRelease": s.PreRelease,
		"timestamp": published, "displayName": s.Name, "description": "An extension of a test.", "license": "MIT",
		"files": files, "engines": map[string]any{"vscode": "^1.90.0"}, "dependencies": references(s.Dependencies),
		"bundledExtensions": references(s.Pack),
		"extensionKind":     []any{"workspace"}, "verified": false, "deprecated": false,
		"downloadSizes": map[string]any{tp: len(VSIX(s))},
	}
}

// references are extension IDs as Open VSX's objects list them: {namespace, extension}.
func references(ids []string) []any {
	out := []any{}
	for _, id := range ids {
		ns, ext, _ := strings.Cut(id, ".")
		out = append(out, map[string]any{"namespace": ns, "extension": ext})
	}
	return out
}

// Document is the answer of api/<ns>/<ext>: the object of the version Open VSX calls latest.
func Document(latest map[string]any) []byte { return mustJSON(latest) }

// Page is the answer of api/v2/-/query with includeAllVersions=true at offset: the objects given, of totalSize in all.
func Page(offset, totalSize int, objects ...map[string]any) []byte {
	if objects == nil {
		objects = []map[string]any{}
	}
	return mustJSON(map[string]any{"offset": offset, "totalSize": totalSize, "extensions": objects})
}

// PageQuery is the query of the page at offset of an extension's versions, as a remote asks for it.
func PageQuery(namespace, name string, offset int) string {
	return "namespaceName=" + namespace + "&extensionName=" + name + "&includeAllVersions=true&size=100&offset=" + strconv.Itoa(offset)
}

// NotFoundJSON is the body of Open VSX's 404 of an extension.
func NotFoundJSON(id string) []byte {
	return mustJSON(map[string]any{"error": "Extension not found: " + strings.ToLower(id)})
}

type member struct{ name, body string }

func zipOf(members ...member) []byte {
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, m := range members {
		f, err := w.CreateHeader(&zip.FileHeader{Name: m.name, Method: zip.Deflate})
		if err == nil {
			_, err = f.Write([]byte(m.body))
		}
		if err != nil {
			panic(err) // a zip in memory does not fail
		}
	}
	if err := w.Close(); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err) // maps of strings, numbers and booleans encode
	}
	return b
}
