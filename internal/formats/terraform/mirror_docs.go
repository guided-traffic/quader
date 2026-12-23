package terraform

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/terraform/version"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The documents of a remote's providers (R-TF-015, R-TF-016): what Quader reads of the upstream's provider registry protocol, and the
// two documents of the network mirror protocol it answers. The upstream's documents are untrusted input: each is bounded, its versions
// and platforms are held to the grammars of R-TF-003, and a field the protocol does not define is ignored.

// maxUpstreamDocument bounds an upstream document Quader reads: the version list of hashicorp/aws, the largest provider of
// registry.terraform.io, held about 0.6 MB on 2026-12-10 (about 400 versions of 14 platforms).
const maxUpstreamDocument = 16 << 20

// maxUpstreamPlatforms bounds the platforms of one version, and maxSumsLines the lines of a SHA256SUMS.
const (
	maxUpstreamPlatforms = 256
	maxSumsLines         = 1024
)

// upstreamVersion is one version of the upstream's version list: its protocols and platforms.
type upstreamVersion struct {
	Version   string
	Protocols []string
	Platforms []providerPlatformJSON
}

// parseUpstreamVersions reads the upstream's GET v1/providers/<ns>/<type>/versions. A version or a platform outside the grammars of
// R-TF-003 is left out: Quader could neither store nor serve it. Versions are unique; the first entry of a version wins.
func parseUpstreamVersions(doc []byte) ([]upstreamVersion, error) {
	var d providerVersionsJSON
	if len(doc) > maxUpstreamDocument || json.Unmarshal(doc, &d) != nil || d.Versions == nil {
		return nil, upstreamBroken("a provider version list (a JSON object with versions)")
	}
	out := make([]upstreamVersion, 0, len(d.Versions))
	seen := map[string]bool{}
	for _, v := range d.Versions {
		ver := strings.TrimPrefix(v.Version, "v")
		if !version.Valid(ver) || seen[ver] {
			continue
		}
		seen[ver] = true
		uv := upstreamVersion{Version: ver, Protocols: protocolsOf(v.Protocols)}
		for _, p := range v.Platforms {
			if providerPlatformWord.MatchString(p.OS) && providerPlatformWord.MatchString(p.Arch) && len(uv.Platforms) < maxUpstreamPlatforms {
				uv.Platforms = append(uv.Platforms, p)
			}
		}
		out = append(out, uv)
	}
	return out, nil
}

// protocolsOf keeps the protocol versions of the form the manifest has ("5.0"), at most 16.
func protocolsOf(in []string) []string {
	out := []string{}
	for _, p := range in {
		if providerProtocol.MatchString(p) && len(out) < 16 && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out
}

// findVersion is the entry of a version in the upstream's list.
func findVersion(vs []upstreamVersion, ver string) (upstreamVersion, bool) {
	for _, v := range vs {
		if v.Version == ver {
			return v, true
		}
	}
	return upstreamVersion{}, false
}

// upstreamDownload is what Quader reads of the upstream's download answer of one platform.
type upstreamDownload struct {
	Protocols []string
	OS, Arch  string
	Filename  string
	// DownloadURL, ShasumsURL and ShasumsSignatureURL are absolute http or https URLs.
	DownloadURL, ShasumsURL, ShasumsSignatureURL *url.URL
	// Shasum is the zip's SHA-256.
	Shasum []byte
	// Keys are the armored public keys the upstream returned, in its order; none for an upstream that returns none.
	Keys []string
}

type upstreamDownloadJSON struct {
	Protocols           []string `json:"protocols"`
	OS                  string   `json:"os"`
	Arch                string   `json:"arch"`
	Filename            string   `json:"filename"`
	DownloadURL         string   `json:"download_url"`
	ShasumsURL          string   `json:"shasums_url"`
	ShasumsSignatureURL string   `json:"shasums_signature_url"`
	Shasum              string   `json:"shasum"`
	SigningKeys         struct {
		GPGPublicKeys []struct {
			ASCIIArmor string `json:"ascii_armor"`
		} `json:"gpg_public_keys"`
	} `json:"signing_keys"`
}

// parseUpstreamDownload reads the upstream's download answer of the platform of the version, relative URLs resolved against base (the
// answer's own address); with base nil the URLs are not read. The zip must be named as R-TF-006 names it, so that the file a client asks
// for is the file the upstream signed.
func parseUpstreamDownload(doc []byte, base *url.URL, rel providerRelease, osName, arch string) (upstreamDownload, error) {
	var d upstreamDownloadJSON
	if len(doc) > maxUpstreamDocument || json.Unmarshal(doc, &d) != nil {
		return upstreamDownload{}, upstreamBroken("a provider download answer (a JSON object with download_url and shasum)")
	}
	out := upstreamDownload{Protocols: protocolsOf(d.Protocols), OS: d.OS, Arch: d.Arch, Filename: d.Filename}
	if d.OS != osName || d.Arch != arch {
		return upstreamDownload{}, verifyRefused(fmt.Sprintf("the upstream's download answer for %s_%s names the platform %s_%s", osName, arch, shortName(d.OS), shortName(d.Arch)))
	}
	if d.Filename != rel.ZipName(osName, arch) {
		return upstreamDownload{}, verifyRefused(fmt.Sprintf("the upstream names the zip %q, not %s", shortName(d.Filename), rel.ZipName(osName, arch)))
	}
	sum, err := hex.DecodeString(d.Shasum)
	if err != nil || len(sum) != 32 {
		return upstreamDownload{}, verifyRefused("the upstream's download answer carries no SHA-256 in shasum")
	}
	out.Shasum = sum
	for _, k := range d.SigningKeys.GPGPublicKeys {
		if strings.TrimSpace(k.ASCIIArmor) != "" {
			out.Keys = append(out.Keys, k.ASCIIArmor)
		}
	}
	if base == nil {
		// The verification of a stored answer reads its keys and digest; its addresses were checked and mapped when it was stored.
		return out, nil
	}
	for _, f := range []struct {
		raw string
		dst **url.URL
	}{{d.DownloadURL, &out.DownloadURL}, {d.ShasumsURL, &out.ShasumsURL}, {d.ShasumsSignatureURL, &out.ShasumsSignatureURL}} {
		u, err := absoluteURL(base, f.raw)
		if err != nil {
			return upstreamDownload{}, upstreamBroken("a provider download answer with the URLs of the zip, SHA256SUMS and its signature")
		}
		*f.dst = u
	}
	return out, nil
}

// absoluteURL resolves a URL of an upstream document: an http or https URL with a host, without user information or fragment.
func absoluteURL(base *url.URL, raw string) (*url.URL, error) {
	ref, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || raw == "" {
		return nil, errBadURL
	}
	u := ref
	if base != nil {
		u = base.ResolveReference(ref)
	}
	if (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil {
		return nil, errBadURL
	}
	u.Fragment, u.RawFragment = "", ""
	return u, nil
}

var errBadURL = fmt.Errorf("not an absolute http or https URL")

// parseSums reads a SHA256SUMS of the upstream: "<hex>  <file>" or "<hex> *<file>" per line, LF or CRLF. A line that is not one, or a
// file named twice, refuses it; so do more than maxSumsLines, counted before the document is taken apart (R-ARCH-028).
func parseSums(data []byte) (map[string][]byte, error) {
	data = bytes.TrimSuffix(data, []byte("\n"))
	if len(data) == 0 {
		return nil, verifyRefused("the upstream's SHA256SUMS is empty")
	}
	out := map[string][]byte{}
	err := untrusted.WalkText(data, "\n", maxSumsLines, func(line []byte) error {
		sum, file, err := sumsLine(strings.TrimSuffix(string(line), "\r"))
		if err != nil {
			return verifyRefused(fmt.Sprintf("line %d of the upstream's SHA256SUMS is not \"<sha256>  <file>\"", len(out)+1))
		}
		if _, dup := out[file]; dup {
			return verifyRefused(fmt.Sprintf("the upstream's SHA256SUMS names %q twice", shortName(file)))
		}
		out[file] = sum
		return nil
	})
	if b, over := errs.BoundOf(err); over {
		// Quader's bound, not a sum that fails: a download names it as Quader's and does not retry it (remote-curation.md R-CUR-034).
		return nil, verifyRefused(fmt.Sprintf("the upstream's SHA256SUMS has more than %d lines", maxSumsLines),
			errs.WithBound(errs.BoundSumsLines, b.Limit, b.Value))
	}
	if err != nil {
		return nil, err
	}
	return out, nil
}

// mirrorIndexJSON is the network mirror's GET <hostname>/<ns>/<type>/index.json (R-TF-015).
type mirrorIndexJSON struct {
	Versions map[string]struct{} `json:"versions"`
}

// renderMirrorIndex lists the versions, each with an empty object as the protocol has it.
func renderMirrorIndex(versions []string) ([]byte, error) {
	d := mirrorIndexJSON{Versions: make(map[string]struct{}, len(versions))}
	for _, v := range versions {
		d.Versions[v] = struct{}{}
	}
	return marshalProviderDoc(d)
}

// mirrorArchive is one platform of the network mirror's <version>.json: the zip's URL relative to the document, and its hashes.
type mirrorArchive struct {
	URL    string   `json:"url"`
	Hashes []string `json:"hashes,omitempty"`
}

type mirrorVersionJSON struct {
	Archives map[string]mirrorArchive `json:"archives"`
}

// mirrorPlatform is what the version document says of one platform: the zip's name, its SHA-256 from the verified SHA256SUMS or the
// stored zip, and its h1: hash once the zip is stored.
type mirrorPlatform struct {
	OS, Arch, File string
	SHA256         []byte
	H1             string
}

// renderMirrorVersion is the network mirror's GET <hostname>/<ns>/<type>/<version>.json (R-TF-015): per platform the zip's URL, relative
// to the document and made by fileURL (with a grant for a token caller), and its hashes, h1: first where the zip is stored, then zh:.
func renderMirrorVersion(platforms []mirrorPlatform, fileURL func(file string) string) ([]byte, error) {
	d := mirrorVersionJSON{Archives: make(map[string]mirrorArchive, len(platforms))}
	for _, p := range platforms {
		var hashes []string
		if p.H1 != "" {
			hashes = append(hashes, p.H1)
		}
		hashes = append(hashes, "zh:"+hex.EncodeToString(p.SHA256))
		d.Archives[p.OS+"_"+p.Arch] = mirrorArchive{URL: fileURL(p.File), Hashes: hashes}
	}
	return marshalProviderDoc(d)
}

// sortedMirrorPlatforms orders platforms by "<os>_<arch>".
func sortedMirrorPlatforms(ps []mirrorPlatform) []mirrorPlatform {
	out := append([]mirrorPlatform(nil), ps...)
	sort.Slice(out, func(i, j int) bool { return out[i].OS+"_"+out[i].Arch < out[j].OS+"_"+out[j].Arch })
	return out
}

// upstreamDiscovery is what Quader reads of the upstream's service discovery document: the base URL of each registry protocol it
// serves, nil for one it does not.
type upstreamDiscovery struct {
	providers, modules *url.URL
}

// The services of a discovery document Quader reads.
const (
	serviceProviders = "providers.v1"
	serviceModules   = "modules.v1"
)

// parseUpstreamDiscovery reads {"providers.v1": "/v1/providers/", "modules.v1": "/v1/modules/"} of the upstream at upstream (its
// discovery document lies at the host's root). Each address is resolved against the document's and must stay on the upstream's scheme
// and host: the remote's credential and egress rules are the upstream's. A document that names neither service is refused.
func parseUpstreamDiscovery(doc []byte, upstream *url.URL) (*upstreamDiscovery, error) {
	var d map[string]json.RawMessage
	if len(doc) > 64<<10 || json.Unmarshal(doc, &d) != nil {
		return nil, upstreamBroken("a service discovery document (a JSON object at /.well-known/terraform.json)")
	}
	out := &upstreamDiscovery{}
	for _, s := range []struct {
		name string
		dst  **url.URL
	}{{serviceProviders, &out.providers}, {serviceModules, &out.modules}} {
		v, ok := d[s.name]
		if !ok {
			continue
		}
		u, err := serviceBase(v, upstream)
		if err != nil {
			return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed, "The upstream's service discovery document names "+s.name+
				" at "+fmt.Sprintf("%q", shortName(string(v)))+", which is not a path on the upstream's host.")
		}
		*s.dst = u
	}
	if out.providers == nil && out.modules == nil {
		return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed,
			"The upstream's service discovery document names neither providers.v1 nor modules.v1: it serves no registry protocol.")
	}
	return out, nil
}

// serviceBase reads the address of one service of a discovery document: a string, resolved against the document's address, on the
// upstream's scheme and host, without a query, ending in "/".
func serviceBase(v json.RawMessage, upstream *url.URL) (*url.URL, error) {
	var raw string
	if json.Unmarshal(v, &raw) != nil || raw == "" {
		return nil, errBadURL
	}
	u, err := absoluteURL(discoveryURL(upstream), raw)
	if err != nil || u.Scheme != upstream.Scheme || !strings.EqualFold(u.Host, upstream.Host) || u.RawQuery != "" {
		return nil, errBadURL
	}
	if !strings.HasSuffix(u.Path, "/") {
		u.Path += "/"
		u.RawPath = ""
	}
	return u, nil
}

// discoveryURL is the address of the upstream's service discovery document: /.well-known/terraform.json at its host's root.
func discoveryURL(upstream *url.URL) *url.URL {
	return &url.URL{Scheme: upstream.Scheme, Host: upstream.Host, Path: "/" + DiscoveryPath}
}

// upstreamBroken is the 502 of an upstream document that is not what the protocol sends.
func upstreamBroken(what string) error {
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed, "The upstream did not answer "+what+".")
}

// sameBytes compares two digests.
func sameBytes(a, b []byte) bool { return len(a) > 0 && bytes.Equal(a, b) }
