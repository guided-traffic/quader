package terraformstub

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha1" //nolint:gosec // a stand-in for a Git commit ID, not a security function
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/test/gitstub"
)

//go:embed testdata/upstream.asc testdata/upstream.pub.asc testdata/stray.asc testdata/stray.pub.asc
var keyFiles embed.FS

// The fingerprints of the stub's two keys: the upstream key the download answers return and that signs every SHA256SUMS, and the stray
// key that signs in Mode.UnknownKey, where no answer returns it, and in Mode.OtherKey, where it takes the upstream key's place.
const (
	UpstreamFingerprint = "29C79237FD443EA7530FC035F3EB354268F2991A"
	StrayFingerprint    = "6738BC9473130A84B8FCC6B897F30C056A9A39CE"
)

// keysCreated is when both keys were made (RSA 3072 and openpgp.Generate, once); the signatures are made a minute later, so
// every signature of the stub is the same bytes on every run.
var keysCreated = time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)

// signer is one of the stub's keys, opened.
type signer struct {
	key       *openpgp.Key
	publicArm string
}

func loadSigner(name string) (signer, error) {
	sec, err := keyFiles.ReadFile("testdata/" + name + ".asc")
	if err != nil {
		return signer{}, err
	}
	pub, err := keyFiles.ReadFile("testdata/" + name + ".pub.asc")
	if err != nil {
		return signer{}, err
	}
	k, err := openpgp.ParseSecret(sec, nil, keysCreated.Add(time.Hour), openpgp.Limits{})
	if err != nil {
		return signer{}, fmt.Errorf("terraformstub: key %s: %w", name, err)
	}
	return signer{key: k, publicArm: string(pub)}, nil
}

func (s signer) sign(data []byte) ([]byte, error) {
	return openpgp.DetachSignBinary(data, []*openpgp.Key{s.key}, keysCreated.Add(time.Minute))
}

// KeyID is the 16-digit key ID of a fingerprint, as a download answer names it.
func KeyID(fingerprint string) string { return fingerprint[len(fingerprint)-16:] }

// Platform is an operating system and an architecture of a provider version.
type Platform struct {
	OS   string `json:"os"`
	Arch string `json:"arch"`
}

func (p Platform) String() string { return p.OS + "_" + p.Arch }

// providerDef is a provider of the corpus with its versions, oldest first.
type providerDef struct {
	ns, typ  string
	versions []providerVersion
}

type providerVersion struct {
	version   string
	platforms []Platform
}

func (p *providerDef) name() string { return p.ns + "/" + p.typ }

func (p *providerDef) find(v string) *providerVersion {
	for i := range p.versions {
		if p.versions[i].version == v {
			return &p.versions[i]
		}
	}
	return nil
}

func (p *providerDef) clone() *providerDef {
	c := *p
	c.versions = append([]providerVersion(nil), p.versions...)
	return &c
}

// The sources of a module's locations.
const (
	// sourceGitHub is a GitHub repository at a commit, served by the codeload host.
	sourceGitHub = iota
	// sourceArchive is an HTTPS archive on the registry's host.
	sourceArchive
	// sourceGit is a Git repository at a tag, served by the Git host.
	sourceGit
)

// moduleDef is a module of the corpus: its versions, oldest first, where its locations point (source), the repository they name and,
// for a module of a subdirectory of that repository, the subdirectory ("" for the repository's root).
type moduleDef struct {
	ns, name, system string
	source           int
	owner, repo      string
	dir              string
	versions         []string
}

func (m *moduleDef) path() string { return m.ns + "/" + m.name + "/" + m.system }

// gitPath is the path of the Git repository of a module of the Git source.
func (m *moduleDef) gitPath() string { return "/" + m.owner + "/" + m.repo + ".git" }

// ref is the commit a version's location pins: a deterministic stand-in of 40 hexadecimal digits.
func (m *moduleDef) ref(version string) string {
	sum := sha1.Sum([]byte(m.path() + "@" + version)) //nolint:gosec // see the import
	return hex.EncodeToString(sum[:])
}

// DefaultPlatforms are the platforms of every provider version the stub generates unless AddVersion names others.
var DefaultPlatforms = []Platform{{"darwin", "arm64"}, {"linux", "amd64"}, {"linux", "arm64"}}

func defaultCorpus() ([]*providerDef, []*moduleDef) {
	return []*providerDef{
		{ns: "hashicorp", typ: "null", versions: []providerVersion{{"3.2.3", DefaultPlatforms}, {"3.2.4", DefaultPlatforms}}},
		{ns: "acme", typ: "tiny", versions: []providerVersion{{"0.1.0", []Platform{{"linux", "amd64"}, {"linux", "arm64"}}}}},
	}, []*moduleDef{
		{ns: "acme", name: "network", system: "aws", owner: "acme", repo: "terraform-aws-network", versions: []string{"1.0.0", "1.1.0"}},
		{ns: "acme", name: "subnet", system: "aws", owner: "acme", repo: "terraform-aws-platform", dir: SubnetDir, versions: []string{"2.0.0"}},
		{ns: "acme", name: "vault", system: "aws", source: sourceArchive, versions: []string{"3.0.0"}},
		{ns: "acme", name: "dns", system: "aws", source: sourceGit, owner: "acme", repo: "terraform-aws-dns", versions: []string{"4.0.0"}},
	}
}

// ArchiveModule and GitModule are the modules of the corpus whose locations are an HTTPS archive and a Git repository at a tag.
const (
	ArchiveModule = "acme/vault/aws"
	GitModule     = "acme/dns/aws"
)

// Release is what the stub serves of one provider version: the zip of each platform, SHA256SUMS over them and its signature by the
// upstream key, each as the original bytes (before the switches of Mode).
type Release struct {
	Provider string            `json:"provider"`
	Version  string            `json:"version"`
	Zips     map[string][]byte `json:"-"`
	// SHA256 is the hex digest of each zip by its file name.
	SHA256  map[string]string `json:"sha256"`
	Sums    []byte            `json:"-"`
	SumsSig []byte            `json:"-"`
}

// prefix is the start of every file name of the release: terraform-provider-<type>_<version>.
func releasePrefix(typ, version string) string { return "terraform-provider-" + typ + "_" + version }

// ZipName is the file name of a platform's zip.
func ZipName(typ, version string, p Platform) string {
	return releasePrefix(typ, version) + "_" + p.String() + ".zip"
}

// SumsName and SumsSigName are the file names of a version's SHA256SUMS and of its signature, in the form of releases.hashicorp.com
// (the signature names the key ID's last eight digits).
func SumsName(typ, version string) string { return releasePrefix(typ, version) + "_SHA256SUMS" }

// SumsSigName is the file name of the signature of SumsName.
func SumsSigName(typ, version string) string {
	return SumsName(typ, version) + "." + KeyID(UpstreamFingerprint)[8:] + ".sig"
}

// buildRelease generates the zips of a version (each a tiny script named as a provider's executable, never run by init), the
// SHA256SUMS that lists them in name order and its signature.
func buildRelease(p *providerDef, v *providerVersion, up signer) (*Release, error) {
	r := &Release{Provider: p.name(), Version: v.version, Zips: map[string][]byte{}, SHA256: map[string]string{}}
	names := make([]string, 0, len(v.platforms))
	for _, pl := range v.platforms {
		z, err := providerZip(p.typ, v.version, pl)
		if err != nil {
			return nil, err
		}
		name := ZipName(p.typ, v.version, pl)
		sum := sha256.Sum256(z)
		r.Zips[name], r.SHA256[name] = z, hex.EncodeToString(sum[:])
		names = append(names, name)
	}
	sort.Strings(names)
	var b strings.Builder
	for _, n := range names {
		fmt.Fprintf(&b, "%s  %s\n", r.SHA256[n], n)
	}
	r.Sums = []byte(b.String())
	sig, err := up.sign(r.Sums)
	if err != nil {
		return nil, err
	}
	r.SumsSig = sig
	return r, nil
}

// zipTime is the modification time of every entry the stub writes.
var zipTime = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

func providerZip(typ, version string, p Platform) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	h := &zip.FileHeader{Name: "terraform-provider-" + typ + "_v" + version, Method: zip.Deflate, Modified: zipTime}
	h.SetMode(0o755)
	w, err := zw.CreateHeader(h)
	if err != nil {
		return nil, err
	}
	fmt.Fprintf(w, "#!/bin/sh\n# %s %s for %s, a fixture of the Terraform test upstream; init never runs it.\nexit 1\n", typ, version, p)
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// SubnetDir is the subdirectory of the repository acme/terraform-aws-platform that is the module acme/subnet/aws: a monorepo whose
// modules/subnet uses its sibling modules/shared by "../shared" and links a file of it, as a module of a subdirectory may.
const SubnetDir = "modules/subnet"

// archiveEntry is an entry of a module's archive below its top directory: a directory when its name ends in "/", a symbolic link to link
// when it has one.
type archiveEntry struct{ name, body, link string }

// header is the entry's tar header.
func (e archiveEntry) header() *tar.Header {
	h := &tar.Header{Name: e.name, Mode: 0o644, ModTime: zipTime, Size: int64(len(e.body)), Typeflag: tar.TypeReg, Format: tar.FormatPAX}
	switch {
	case e.link != "":
		h.Typeflag, h.Linkname, h.Mode = tar.TypeSymlink, e.link, 0o777
	case strings.HasSuffix(e.name, "/"):
		h.Typeflag, h.Mode = tar.TypeDir, 0o755
	}
	return h
}

// SubnetVariable is the variable of acme/subnet/aws that its caller may set: it is declared in a file of modules/shared, and the module
// has that file as a symbolic link, as repositories share files between their modules (R-TF-017, Q-TF-121).
const SubnetVariable = "zone"

// moduleEntries are the entries of a module version's tree. A module at the repository's root has main.tf and README.md, the README a
// module's repository carries at its root, which Quader shows on the version's page (formats/terraform.md R-TF-022); in a Git repository
// docs/README.md is a link to it. A module of a subdirectory lies there with its own README, a sibling it sources and a link to a file of
// that sibling, and the repository's README at the root.
func moduleEntries(m *moduleDef, version string) []archiveEntry {
	body := fmt.Sprintf("# %s %s, a fixture of the Terraform test upstream.\noutput \"version\" {\n  value = %q\n}\n", m.path(), version, version)
	readme := fmt.Sprintf("# %s\n\nRelease %s of a fixture of the Terraform test upstream.\n", m.path(), version)
	if m.dir == "" {
		entries := []archiveEntry{{name: "main.tf", body: body}, {name: "README.md", body: readme}}
		if m.source == sourceGit {
			entries = append(entries, archiveEntry{name: "docs/README.md", link: "../README.md"})
		}
		return entries
	}
	parent, _, _ := strings.Cut(m.dir, "/")
	return []archiveEntry{
		{name: "README.md", body: "# " + m.owner + "/" + m.repo + "\n\nThe repository of a fixture of the Terraform test upstream; its modules lie below " + parent + "/.\n"},
		{name: parent + "/"},
		{name: m.dir + "/"},
		{name: m.dir + "/main.tf", body: body + "module \"shared\" {\n  source = \"../shared\"\n}\n"},
		{name: m.dir + "/README.md", body: readme},
		{name: m.dir + "/variables.tf", link: "../shared/variables.tf"},
		{name: parent + "/shared/"},
		{name: parent + "/shared/main.tf", body: "# The sibling of " + m.dir + " in a fixture of the Terraform test upstream.\n"},
		{name: parent + "/shared/variables.tf", body: "variable \"" + SubnetVariable + "\" {\n  type    = string\n  default = \"a\"\n}\n"},
	}
}

// gitFiles are a module version's tree as the files of a Git commit.
func gitFiles(m *moduleDef, version string) []gitstub.File {
	var files []gitstub.File
	for _, e := range moduleEntries(m, version) {
		if !strings.HasSuffix(e.name, "/") {
			files = append(files, gitstub.File{Path: e.name, Content: e.body, Link: e.link})
		}
	}
	return files
}

// plainArchive is the tar.gz of a module version of the archive source: the version's tree at the archive's root, as a release archive
// has it, after the PAX global header a forge's archive of a tag starts with (`git archive`, as GitLab writes it).
func plainArchive(m *moduleDef, version string) ([]byte, error) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	gz.ModTime = zipTime
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{
		Name: "pax_global_header", Typeflag: tar.TypeXGlobalHeader,
		PAXRecords: map[string]string{"comment": m.ref(version)},
	}); err != nil {
		return nil, err
	}
	for _, e := range moduleEntries(m, version) {
		if err := tw.WriteHeader(e.header()); err != nil {
			return nil, err
		}
		if _, err := tw.Write([]byte(e.body)); err != nil {
			return nil, err
		}
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	if err := gz.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// moduleArchive is the tar.gz the codeload route answers for a module version: one top directory <repo>-<ref>/ with the version's tree
// (moduleEntries), as GitHub's archives have.
// With loose, a file lies at the archive's root beside the top directory.
func moduleArchive(m *moduleDef, version string, loose bool) ([]byte, error) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	gz.ModTime = zipTime
	tw := tar.NewWriter(gz)
	// git archive writes a PAX global header with the commit first, and codeload's archives carry it.
	if err := tw.WriteHeader(&tar.Header{
		Name: "pax_global_header", Typeflag: tar.TypeXGlobalHeader,
		PAXRecords: map[string]string{"comment": m.ref(version)},
	}); err != nil {
		return nil, err
	}
	top := m.repo + "-" + m.ref(version) + "/"
	entries := []archiveEntry{{name: top}}
	for _, e := range moduleEntries(m, version) {
		e.name = top + e.name
		entries = append(entries, e)
	}
	if loose {
		entries = append(entries, archiveEntry{name: "main.tf", body: entries[1].body})
	}
	for _, e := range entries {
		if err := tw.WriteHeader(e.header()); err != nil {
			return nil, err
		}
		if _, err := tw.Write([]byte(e.body)); err != nil {
			return nil, err
		}
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	if err := gz.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
