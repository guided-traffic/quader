package terraform

import (
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"regexp"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The files of one provider version (R-TF-006). A release names each file after the provider's type and the version: the zip of a
// platform, the manifest with the protocol versions, SHA256SUMS and its signature, and the archive of the provider's documentation
// (R-TF-023, Q-TF-76).
type providerFileKind int

const (
	providerFileZip providerFileKind = iota + 1
	providerFileManifest
	providerFileSums
	providerFileSumsSig
	providerFileDocs
)

// providerFile is one file of a provider version, named as R-TF-006 names it.
type providerFile struct {
	// Name is the file name as the release spells it.
	Name string
	Kind providerFileKind
	// OS and Arch are the platform of a zip.
	OS, Arch string
}

// Platform is "<os>_<arch>" of a zip.
func (f providerFile) Platform() string { return f.OS + "_" + f.Arch }

// providerRelease names the files of one version of a provider: its type (lower case, the package name's) and its version without a
// leading "v".
type providerRelease struct {
	Type, Version string
}

func (r providerRelease) prefix() string {
	return "terraform-provider-" + r.Type + "_" + r.Version + "_"
}

// ZipName is the file of a platform.
func (r providerRelease) ZipName(osName, arch string) string {
	return r.prefix() + osName + "_" + arch + ".zip"
}

// SumsName is the version's SHA256SUMS.
func (r providerRelease) SumsName() string { return r.prefix() + "SHA256SUMS" }

// SumsSigName is the detached signature of SHA256SUMS.
func (r providerRelease) SumsSigName() string { return r.prefix() + "SHA256SUMS.sig" }

// resignedKeyID reads the name of a stored signature of a rotation (Q-TF-55, rows.ResignedSigName): the version's SHA256SUMS, the
// 64-bit ID of the key in 16 upper-case hexadecimal digits, ".sig". ok is false for every other name.
func resignedKeyID(r providerRelease, name string) (keyID string, ok bool) {
	rest, found := strings.CutSuffix(name, ".sig")
	if !found || len(rest) < 17 || rest[len(rest)-17] != '.' {
		return "", false
	}
	sums, keyID := rest[:len(rest)-17], rest[len(rest)-16:]
	if strings.Trim(keyID, "0123456789ABCDEF") != "" {
		return "", false
	}
	if f, err := r.classify(sums); err != nil || f.Kind != providerFileSums {
		return "", false
	}
	return keyID, true
}

// ManifestName is the release's manifest.
func (r providerRelease) ManifestName() string { return r.prefix() + "manifest.json" }

// DocsName is the archive of the provider's documentation (R-TF-023, Q-TF-76): its docs/ folder as a gzip-compressed tar archive.
func (r providerRelease) DocsName() string { return r.prefix() + "docs.tar.gz" }

// providerPlatformWord is the grammar of a zip's os and arch (R-TF-003).
var providerPlatformWord = regexp.MustCompile(`^[a-z0-9]{1,32}$`)

// classify reads a file name of the release. The type is compared without regard to ASCII case, as the provider's address is; the
// version as the path spells it. Any other name is refused with the names the release may use.
func (r providerRelease) classify(name string) (providerFile, error) {
	p := r.prefix()
	if len(name) <= len(p) || !strings.EqualFold(name[:len(p)], p) || name[len(p)-len(r.Version)-1:len(p)] != r.Version+"_" {
		return providerFile{}, r.badName(name)
	}
	f := providerFile{Name: name}
	switch rest := name[len(p):]; rest {
	case "manifest.json":
		f.Kind = providerFileManifest
	case "SHA256SUMS":
		f.Kind = providerFileSums
	case "SHA256SUMS.sig":
		f.Kind = providerFileSumsSig
	case "docs.tar.gz":
		f.Kind = providerFileDocs
	default:
		platform, ok := strings.CutSuffix(rest, ".zip")
		osName, arch, two := strings.Cut(platform, "_")
		if !ok || !two || !providerPlatformWord.MatchString(osName) || !providerPlatformWord.MatchString(arch) {
			return providerFile{}, r.badName(name)
		}
		f.Kind, f.OS, f.Arch = providerFileZip, osName, arch
	}
	return f, nil
}

func (r providerRelease) badName(name string) error {
	return untrusted.Refused(fmt.Sprintf("The file %q is not a file of this version: a part is named %s, %s, %s, %s or %s.",
		shortName(name), r.ZipName("<os>", "<arch>"), r.ManifestName(), r.SumsName(), r.SumsSigName(), r.DocsName()))
}

// shortName cuts a name taken from a request for a message.
func shortName(s string) string {
	if len(s) > 120 {
		return s[:120] + "..."
	}
	return s
}

// The bounds of the parts of one provider publish (R-TF-006). A platform's zip is streamed to the caller; the other files are small
// and read here. 64 platforms is more than four times the 14 of hashicorp/aws 6.75.0.
const (
	maxProviderZips          = 64
	maxProviderManifestBytes = 64 << 10
	maxProviderSumsBytes     = 64 << 10
	maxProviderSigBytes      = 64 << 10
	maxProviderPreamble      = 64 << 10
)

// providerParts is what readProviderParts kept of the small files; the zips and the documentation's archive went to the caller.
type providerParts struct {
	// Zips are the platforms in the order of the request.
	Zips []providerFile
	// Docs is the documentation's archive, nil when it was not sent.
	Docs *providerFile
	// Protocols are the manifest's protocol versions, ["5.0"] without a manifest.
	Protocols []string
	// Manifest, Sums and Sig are the uploaded bytes, nil when the file was not sent.
	Manifest, Sums, Sig []byte
	// ManifestName is the manifest's file name as the request spelled it, which an uploaded SHA256SUMS names it by.
	ManifestName string
}

// readProviderParts reads the multipart/form-data body of a provider publish: one part per file, the part's file name naming it
// (R-TF-006, Q-TF-7). Each zip and the documentation's archive are handed to spool as they arrive, in the request's order; the caller
// spools them. A part without a file name, a name that is not a file of the release, a file sent twice, a signature without SHA256SUMS
// or a body without a zip is refused (422).
func readProviderParts(body io.Reader, boundary string, rel providerRelease, spool func(providerFile, io.Reader) error) (*providerParts, error) {
	pre := &preambleLimit{r: body, left: maxProviderPreamble}
	mr := multipart.NewReader(pre, boundary)
	out := &providerParts{}
	seen := map[string]bool{}
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, malformedParts(err)
		}
		pre.left = -1 // the parser reads ahead; the bound holds for the preamble and the first part's headers
		f, err := providerPart(part, rel, seen)
		if err != nil {
			return nil, err
		}
		if err := out.take(f, part, spool); err != nil {
			var typed *errs.Error
			if errors.Is(err, io.ErrUnexpectedEOF) && !asErr(err, &typed) {
				return nil, malformedParts(err) // the body ended inside the part
			}
			return nil, err
		}
	}
	if len(out.Zips) == 0 {
		return nil, untrusted.Refused(fmt.Sprintf("A provider version needs at least one platform: a part named %s.", rel.ZipName("<os>", "<arch>")))
	}
	if out.Sig != nil && out.Sums == nil {
		return nil, untrusted.Refused(fmt.Sprintf("The signature %s is kept only with the SHA256SUMS it signs.", rel.SumsSigName()))
	}
	if out.Protocols == nil {
		out.Protocols = []string{"5.0"}
	}
	return out, nil
}

func malformedParts(err error) error {
	return errs.E(errs.Invalid, errs.CodeInvalid, "The multipart body of a provider publish is malformed.", errs.WithCause(err))
}

func providerPart(part *multipart.Part, rel providerRelease, seen map[string]bool) (providerFile, error) {
	name := part.FileName()
	if name == "" {
		return providerFile{}, untrusted.Refused("Every part of a provider publish is a file: its Content-Disposition names the file (filename=...).")
	}
	f, err := rel.classify(name)
	if err != nil {
		return providerFile{}, err
	}
	key := strings.ToLower(f.Name)
	if seen[key] {
		return providerFile{}, untrusted.Refused(fmt.Sprintf("The file %q is sent twice.", shortName(f.Name)))
	}
	seen[key] = true
	return f, nil
}

func (p *providerParts) take(f providerFile, r io.Reader, spool func(providerFile, io.Reader) error) error {
	var err error
	switch f.Kind {
	case providerFileZip:
		if len(p.Zips) == maxProviderZips {
			return untrusted.TooLarge(fmt.Sprintf("A provider version has at most %d platforms.", maxProviderZips))
		}
		p.Zips = append(p.Zips, f)
		return spool(f, r)
	case providerFileDocs:
		p.Docs = &f
		return spool(f, r)
	case providerFileManifest:
		p.ManifestName = f.Name
		if p.Manifest, err = untrusted.ReadAll(r, maxProviderManifestBytes); err != nil {
			return err
		}
		p.Protocols, err = parseProviderManifest(p.Manifest)
	case providerFileSums:
		p.Sums, err = untrusted.ReadAll(r, maxProviderSumsBytes)
	case providerFileSumsSig:
		p.Sig, err = untrusted.ReadAll(r, maxProviderSigBytes)
	}
	return err
}

// providerProtocol is a protocol version of the manifest: major and minor, as "5.0" and "6.0".
var providerProtocol = regexp.MustCompile(`^[0-9]{1,3}\.[0-9]{1,3}$`)

// parseProviderManifest reads metadata.protocol_versions of a release's manifest (R-TF-006). A manifest without the member says
// what a release without a manifest says, ["5.0"]; an empty list, or an entry that is no protocol version, is refused.
func parseProviderManifest(data []byte) ([]string, error) {
	var m struct {
		Metadata struct {
			ProtocolVersions *[]string `json:"protocol_versions"`
		} `json:"metadata"`
	}
	if err := untrusted.UnmarshalJSON(data, untrusted.Limits{JSONDepth: 8, JSONMembers: 1024}, &m); err != nil {
		return nil, err
	}
	if m.Metadata.ProtocolVersions == nil {
		return []string{"5.0"}, nil
	}
	got := *m.Metadata.ProtocolVersions
	if len(got) == 0 || len(got) > 16 {
		return nil, untrusted.Refused("The manifest names 1 to 16 protocol versions in metadata.protocol_versions.")
	}
	out := make([]string, 0, len(got))
	seen := map[string]bool{}
	for _, v := range got {
		if !providerProtocol.MatchString(v) {
			return nil, untrusted.Refused(fmt.Sprintf("The manifest's protocol version %q is not of the form 6.0.", shortName(v)))
		}
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out, nil
}

// preambleLimit fails a read once left bytes were consumed; a negative left lifts the limit. The multipart parser would otherwise
// read an unbounded run of bytes looking for its first boundary.
type preambleLimit struct {
	r    io.Reader
	left int64
}

func (l *preambleLimit) Read(p []byte) (int, error) {
	if l.left >= 0 {
		if l.left == 0 {
			return 0, errors.New("the multipart preamble is too long")
		}
		if int64(len(p)) > l.left {
			p = p[:l.left]
		}
	}
	n, err := l.r.Read(p)
	if l.left >= 0 {
		l.left -= int64(n)
	}
	return n, err
}
