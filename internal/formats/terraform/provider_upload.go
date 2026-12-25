package terraform

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/terraform/providerdocs"
	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/formats/terraform/version"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The media types of the stored files of a provider version.
const (
	mediaZip       = "application/zip"
	mediaSums      = "text/plain; charset=utf-8"
	mediaSignature = "application/pgp-signature"
	mediaManifest  = "application/json"
	mediaDocs      = "application/gzip"
)

// providerPublish is what a provider publish hands OnCommit with its lead, the first zip by name (R-TF-006): the version as a whole.
// The lead's OnCommit stores the generic version and sets versionID, which the companions' OnCommit link their items to.
type providerPublish struct {
	provider  Provider
	version   string
	protocols []string
	platforms []providerPlatformAttr
	signedBy  string
	// sigs are the signatures of the rendered SHA256SUMS, the primary key's first: the publish stores it as its file, the others
	// beside it while a rotation runs (R-TF-021).
	sigs []rows.Signature
	// lead is the lead zip's stored name and h1: hash.
	lead, leadH1 string
	// files are every stored file of the publish, for package.published.
	files []publishedFile
	// guard is what the request found of a first version (R-TF-020).
	guard publishGuard
	// docs is the documentation the publish carried (R-TF-023), nil without its archive; docsSum the archive's SHA-256 in hex.
	docs    *rows.DocSet
	docsSum string
	// versionID is the generic version the lead's OnCommit inserted, at the time of the package's new revision.
	versionID formats.VersionID
	at        time.Time
}

// publishedFile is one stored file of a publish.
type publishedFile struct {
	path string
	sum  [32]byte
	size int64
}

// providerCompanion is the payload of every other file of the publish: its stored name below the version's folder and, for a zip, its
// h1: hash.
type providerCompanion struct {
	pub        *providerPublish
	file, h1   string
	properties map[string]string
}

// spooledZip is an uploaded zip after its check.
type spooledZip struct {
	file  providerFile
	sp    formats.Spooled
	facts providerZipFacts
}

// spooledDocs is the uploaded archive of the documentation after its read (R-TF-023).
type spooledDocs struct {
	sp  formats.Spooled
	set rows.DocSet
}

// providerUpload is PUT upload/providers/<ns>/<type>/<version> (R-TF-006, Q-TF-7): the release in one multipart/form-data request,
// one part per file. The caller's deploy on a stored path is decided before its bytes are kept (Q-TF-160): on Quader's own two files,
// which every publish writes, before the body is read, on a zip and on the documentation before the part is spooled. Each zip is spooled
// and checked as untrusted input outside any transaction; an uploaded SHA256SUMS is compared with the uploaded files. Quader renders the version's SHA256SUMS from its own digests and signs it with the repository's primary key
// (R-TF-008), and with the next key as well while a rotation runs (R-TF-021), and the zips, Quader's SHA256SUMS and signature and the publisher's manifest, SHA256SUMS and signature commit in one
// transaction: the version is sealed, no platform is added later. The same zips again answer 200 with the stored version, other zips
// 409, a deleted number 409.
func (f Format) providerUpload(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	pr, ok := ParseProvider(rq.Params.Get(paramNamespace), rq.Params.Get(paramType))
	if !ok {
		return invalidName("The provider address " + quote(rq.Params.Get(paramNamespace)+"/"+rq.Params.Get(paramType)) +
			" is outside the grammar: a namespace is 1 to 64 ASCII letters, digits, - and _, a type 1 to 64 ASCII letters, digits and -, " +
			"neither starting or ending with - or _, and no --.")
	}
	sv, err := version.ParseUpload(rq.Params.Get(paramVersion))
	if err != nil {
		return invalidVersion(rq.Params.Get(paramVersion))
	}
	boundary, err := multipartBoundary(rq.Header.Get("Content-Type"))
	if err != nil {
		return err
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return err
	}
	pkg, ver := pr.Package(), sv.String
	rel := pr.Release(ver)
	deploy := func(names ...string) error {
		for _, name := range names {
			if err := rq.Host.Authorize(ctx, rq, formats.Target{
				Package: pkg, Version: ver, Path: ProviderFilePath(pkg, ver, name), Actions: []formats.Action{formats.ActionDeploy},
			}); err != nil {
				return err
			}
		}
		return nil
	}
	if err := deploy(rel.SumsName(), rel.SumsSigName()); err != nil {
		return err
	}
	var zips []spooledZip
	var docs *spooledDocs
	parts, err := readProviderParts(rq.Body, boundary, rel, func(pf providerFile, r io.Reader) error {
		if err := deploy(spooledName(rel, pf)); err != nil {
			return err
		}
		if pf.Kind == providerFileDocs {
			d, err := spoolDocs(ctx, rq, r)
			docs = d
			return err
		}
		z, err := spoolZip(ctx, rq, rel, pf, r)
		if err == nil {
			zips = append(zips, z)
		}
		return err
	})
	if err != nil {
		return archiveError(err)
	}
	slices.SortFunc(zips, func(a, b spooledZip) int {
		return strings.Compare(rel.ZipName(a.file.OS, a.file.Arch), rel.ZipName(b.file.OS, b.file.Arch))
	})
	if err := checkPublisherSums(parts, zips); err != nil {
		return err
	}
	docsSum := ""
	if docs != nil {
		docsSum = hex.EncodeToString(docs.sp.Digests().SHA256)
	}
	small := slices.DeleteFunc(publisherFiles(rel, parts), func(name string) bool { return name == dirPublisher+"/"+rel.DocsName() })
	if err := deploy(small...); err != nil {
		return err
	}
	leadPath := ProviderFilePath(pkg, ver, spooledName(rel, zips[0].file))
	target := formats.Target{Package: pkg, Version: ver, Path: leadPath, Actions: []formats.Action{formats.ActionDeploy}}
	repo := rq.RepoRef()
	live, _, err := rq.Host.Packages().Versions(ctx, repo, pkg)
	if err != nil {
		return err
	}
	if err := rq.Host.CheckOwnership(ctx, rq, target, formats.OwnershipWrite{Publish: true, FirstVersion: len(live) == 0}); err != nil {
		return err
	}
	if dead, err := st.Tombstoned(ctx, nil, repo.ID, pkg, ver); err != nil {
		return err
	} else if dead {
		return versionDeleted(pr.Display(), ver)
	}
	platforms := platformsOf(rel, zips)
	for _, v := range live {
		if v.Version != ver {
			continue
		}
		if a, ok := providerAttributesOf(v.Attributes); ok && samePlatforms(a.Platforms, platforms) && a.Docs == docsSum {
			return writeProviderAnswer(w, http.StatusOK, pr, ver, a)
		}
		return versionExists(pr.Display(), ver)
	}
	guard, err := checkShadowing(ctx, rq, pkg, formats.OwnVersions(live))
	if err != nil {
		return err
	}
	sums := make(map[string][]byte, len(zips))
	for _, z := range zips {
		sums[rel.ZipName(z.file.OS, z.file.Arch)] = z.sp.Digests().SHA256
	}
	rendered := renderSHA256SUMS(sums)
	sigs, err := st.Sign(ctx, repo.ID, rendered)
	if err != nil {
		return err
	}
	pub := &providerPublish{
		provider: pr, version: ver, protocols: parts.Protocols, platforms: platforms, signedBy: sigs[0].Fingerprint, sigs: sigs,
		lead: platforms[0].File, leadH1: platforms[0].H1, guard: guard, docsSum: docsSum,
	}
	if docs != nil {
		pub.docs = &docs.set
	}
	companions, err := providerCompanions(ctx, rq, pub, rel, zips, docs, parts, rendered, sigs[0].Signature)
	if err != nil {
		return err
	}
	lead := zips[0]
	insp := &formats.Inspection{Package: pkg, Version: ver, Properties: zipProperties(pr, lead.file, lead.facts.H1), Payload: pub}
	if _, err := rq.Host.Ingest().Commit(ctx, rq, lead.sp, formats.Commit{
		Path: formats.Path{Path: leadPath}, MediaType: mediaZip, CreateOnly: true, Inspection: insp, Payload: pub, Companions: companions,
	}); err != nil {
		return err
	}
	return writeProviderAnswer(w, http.StatusCreated, pr, ver, pub.attributes())
}

// attributes are the generic version's attributes of the publish (R-TF-006, R-TF-023).
func (p *providerPublish) attributes() providerAttributes {
	return providerAttributes{Kind: "provider", Protocols: p.protocols, Platforms: p.platforms, SignedBy: p.signedBy, Docs: p.docsSum}
}

// multipartBoundary reads the boundary of a multipart/form-data body; any other body is 400.
func multipartBoundary(contentType string) (string, error) {
	mt, params, err := mime.ParseMediaType(contentType)
	if err != nil || mt != "multipart/form-data" || params["boundary"] == "" {
		return "", errs.E(errs.Invalid, errs.CodeInvalid,
			"A provider version is published as multipart/form-data with a boundary, one part per file (R-TF-006).")
	}
	return params["boundary"], nil
}

// spoolZip spools one platform's zip and checks it (R-TF-006).
func spoolZip(ctx context.Context, rq *formats.Request, rel providerRelease, pf providerFile, r io.Reader) (spooledZip, error) {
	sp, err := rq.Host.Ingest().Spool(ctx, rq, r, formats.IngestOptions{MediaType: mediaZip})
	if err != nil {
		return spooledZip{}, ioError(err)
	}
	ra, err := sp.ReaderAt()
	if err != nil {
		return spooledZip{}, err
	}
	actx, cancel := providerZipLimits.Context(ctx)
	defer cancel()
	facts, err := inspectProviderZip(actx, ra, sp.Size(), rel.Type)
	if err != nil {
		return spooledZip{}, err
	}
	return spooledZip{file: pf, sp: sp, facts: facts}, nil
}

// spoolDocs spools the archive of the documentation and reads its pages (R-TF-023): the archive is untrusted input, read once as a
// stream outside any transaction. A refusal of its structure is 422 terraform_invalid_docs naming the rule, a bound 413; either way
// nothing of the publish is stored.
func spoolDocs(ctx context.Context, rq *formats.Request, r io.Reader) (*spooledDocs, error) {
	sp, err := rq.Host.Ingest().Spool(ctx, rq, r, formats.IngestOptions{MediaType: mediaDocs, MaxSize: providerdocs.MaxArchiveBytes})
	if err != nil {
		return nil, ioError(err)
	}
	if sp.Size() > providerdocs.MaxArchiveBytes {
		return nil, untrusted.TooLarge(fmt.Sprintf("The documentation's archive is larger than %d bytes.", providerdocs.MaxArchiveBytes))
	}
	rc, err := sp.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	set, err := providerdocs.Read(ctx, rc)
	if err != nil {
		return nil, docsError(err)
	}
	return &spooledDocs{sp: sp, set: set}, nil
}

// checkPublisherSums compares an uploaded SHA256SUMS with the uploaded zips and manifest, by the names the request gave them.
func checkPublisherSums(parts *providerParts, zips []spooledZip) error {
	if parts.Sums == nil {
		return nil
	}
	digests := map[string][]byte{}
	names := make([]string, 0, len(zips))
	for _, z := range zips {
		digests[z.file.Name] = z.sp.Digests().SHA256
		names = append(names, z.file.Name)
	}
	if parts.Manifest != nil {
		sum := sha256.Sum256(parts.Manifest)
		digests[parts.ManifestName] = sum[:]
	}
	return checkUploadedSums(parts.Sums, digests, names)
}

// spooledName is the stored name of a part that is spooled as it arrives: a platform's zip or the documentation's archive.
func spooledName(rel providerRelease, pf providerFile) string {
	if pf.Kind == providerFileDocs {
		return dirPublisher + "/" + rel.DocsName()
	}
	return rel.ZipName(pf.OS, pf.Arch)
}

// publisherFiles are the stored names of the publisher's files that were sent, in the order they commit: the signature after the
// SHA256SUMS it signs.
func publisherFiles(rel providerRelease, parts *providerParts) []string {
	var out []string
	if parts.Docs != nil {
		out = append(out, dirPublisher+"/"+rel.DocsName())
	}
	if parts.Manifest != nil {
		out = append(out, dirPublisher+"/"+rel.ManifestName())
	}
	if parts.Sums != nil {
		out = append(out, dirPublisher+"/"+rel.SumsName())
	}
	if parts.Sig != nil {
		out = append(out, dirPublisher+"/"+rel.SumsSigName())
	}
	return out
}

// platformsOf are the platforms of the zips in name order.
func platformsOf(rel providerRelease, zips []spooledZip) []providerPlatformAttr {
	out := make([]providerPlatformAttr, 0, len(zips))
	for _, z := range zips {
		out = append(out, providerPlatformAttr{
			OS: z.file.OS, Arch: z.file.Arch, File: rel.ZipName(z.file.OS, z.file.Arch),
			SHA256: hex.EncodeToString(z.sp.Digests().SHA256), H1: z.facts.H1,
		})
	}
	return out
}

// samePlatforms reports whether a stored version has exactly the uploaded zips: the same files with the same SHA-256.
func samePlatforms(stored, uploaded []providerPlatformAttr) bool {
	if len(stored) != len(uploaded) {
		return false
	}
	want := map[string]string{}
	for _, p := range stored {
		want[p.File] = p.SHA256
	}
	for _, p := range uploaded {
		if want[p.File] != p.SHA256 {
			return false
		}
	}
	return true
}

// providerCompanions spools the generated and the publisher's files and names every file of the publish but the lead.
func providerCompanions(ctx context.Context, rq *formats.Request, pub *providerPublish, rel providerRelease, zips []spooledZip,
	docs *spooledDocs, parts *providerParts, sums, sig []byte,
) ([]formats.Companion, error) {
	pkg, ver := pub.provider.Package(), pub.version
	lead := zips[0]
	pub.files = append(pub.files, fileOf(ProviderFilePath(pkg, ver, pub.lead), lead.sp))
	out := make([]formats.Companion, 0, len(zips)+5)
	for _, z := range zips[1:] {
		name := rel.ZipName(z.file.OS, z.file.Arch)
		out = append(out, formats.Companion{
			Spooled: z.sp, Path: formats.Path{Path: ProviderFilePath(pkg, ver, name)}, MediaType: mediaZip,
			Payload: &providerCompanion{pub: pub, file: name, h1: z.facts.H1, properties: zipProperties(pub.provider, z.file, z.facts.H1)},
		})
		pub.files = append(pub.files, fileOf(ProviderFilePath(pkg, ver, name), z.sp))
	}
	type extra struct {
		name, media string
		body        []byte
		generated   bool
	}
	extras := []extra{{rel.SumsName(), mediaSums, sums, true}, {rel.SumsSigName(), mediaSignature, sig, true}}
	for _, name := range publisherFiles(rel, parts) {
		switch {
		case strings.HasSuffix(name, "_docs.tar.gz"):
			path := ProviderFilePath(pkg, ver, name)
			out = append(out, formats.Companion{
				Spooled: docs.sp, Path: formats.Path{Path: path}, MediaType: mediaDocs,
				Payload: &providerCompanion{pub: pub, file: name, properties: fileProperties(pub.provider)},
			})
			pub.files = append(pub.files, fileOf(path, docs.sp))
			continue
		case strings.HasSuffix(name, "_manifest.json"):
			extras = append(extras, extra{name, mediaManifest, parts.Manifest, false})
		case strings.HasSuffix(name, ".sig"):
			extras = append(extras, extra{name, mediaSignature, parts.Sig, false})
		default:
			extras = append(extras, extra{name, mediaSums, parts.Sums, false})
		}
	}
	for _, e := range extras {
		sp, err := rq.Host.Ingest().Spool(ctx, rq, bytes.NewReader(e.body), formats.IngestOptions{MediaType: e.media, Length: int64(len(e.body))})
		if err != nil {
			return nil, ioError(err)
		}
		path := ProviderFilePath(pkg, ver, e.name)
		out = append(out, formats.Companion{
			Spooled: sp, Path: formats.Path{Path: path}, MediaType: e.media, Generated: e.generated,
			Payload: &providerCompanion{pub: pub, file: e.name, properties: fileProperties(pub.provider)},
		})
		pub.files = append(pub.files, fileOf(path, sp))
	}
	return out, nil
}

func fileOf(path string, sp formats.Spooled) publishedFile {
	f := publishedFile{path: path, size: sp.Size()}
	copy(f.sum[:], sp.Digests().SHA256)
	return f
}

// fileProperties are the read-only properties of every file of a provider version (FMT-008).
func fileProperties(pr Provider) map[string]string {
	return map[string]string{"terraform.kind": "provider", "terraform.namespace": pr.Namespace, "terraform.type": pr.Type}
}

// zipProperties add a zip's platform and h1: hash.
func zipProperties(pr Provider, f providerFile, h1 string) map[string]string {
	p := fileProperties(pr)
	p["terraform.os"], p["terraform.arch"], p["terraform.h1"] = f.OS, f.Arch, h1
	return p
}

// providerUploadAnswer is the body of a provider publish (R-TF-006): the protocols and, per platform, the file with the zh: and h1:
// hashes a lock file records, and the key ID of the signature.
type providerUploadAnswer struct {
	Namespace string                   `json:"namespace"`
	Type      string                   `json:"type"`
	Version   string                   `json:"version"`
	Protocols []string                 `json:"protocols"`
	Platforms []providerUploadPlatform `json:"platforms"`
	KeyID     string                   `json:"keyId"`
}

type providerUploadPlatform struct {
	OS       string `json:"os"`
	Arch     string `json:"arch"`
	Filename string `json:"filename"`
	ZH       string `json:"zh"`
	H1       string `json:"h1"`
}

func writeProviderAnswer(w http.ResponseWriter, status int, pr Provider, ver string, a providerAttributes) error {
	out := providerUploadAnswer{
		Namespace: pr.Namespace, Type: pr.Type, Version: ver, Protocols: a.Protocols, KeyID: keyIDOf(a.SignedBy),
		Platforms: make([]providerUploadPlatform, 0, len(a.Platforms)),
	}
	for _, p := range a.Platforms {
		out.Platforms = append(out.Platforms, providerUploadPlatform{OS: p.OS, Arch: p.Arch, Filename: p.File, ZH: "zh:" + p.SHA256, H1: p.H1})
	}
	body, err := json.Marshal(out)
	if err != nil {
		return err
	}
	h := w.Header()
	h.Set("Content-Type", "application/json")
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(status)
	_, _ = w.Write(body)
	return nil
}
