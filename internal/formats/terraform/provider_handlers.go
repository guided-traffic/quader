package terraform

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/terraform/rows"
	"github.com/guided-traffic/quader/internal/formats/terraform/version"
)

// providerAttributes are the attributes of a provider's generic version row (R-TF-006): what the version list and the download answer
// read, so that neither reads a row of the format but the signing key.
type providerAttributes struct {
	Kind      string                 `json:"kind"`
	Protocols []string               `json:"protocols"`
	Platforms []providerPlatformAttr `json:"platforms"`
	// SignedBy is the fingerprint of the key that signed the version's SHA256SUMS.
	SignedBy string `json:"signedBy"`
	// Docs is the SHA-256 (hex) of the documentation's archive the publish carried (R-TF-023); "" without one. A publish of the same
	// zips again is the same version only with the same archive, or again without one.
	Docs string `json:"docs,omitempty"`
}

// providerPlatformAttr is one platform of a version: its zip's stored name, SHA-256 (hex) and h1: hash.
type providerPlatformAttr struct {
	OS     string `json:"os"`
	Arch   string `json:"arch"`
	File   string `json:"file"`
	SHA256 string `json:"sha256"`
	H1     string `json:"h1"`
}

// providerOf is the provider the parameters of a protocol route name; the route's matcher checked the grammars.
func providerOf(p formats.Params) Provider {
	return Provider{Namespace: p.Get(paramNamespace), Type: p.Get(paramType)}
}

// docOf is the protocol's view of a stored version.
func (a providerAttributes) docOf(ver string) providerVersionDoc {
	d := providerVersionDoc{Version: ver, Protocols: a.Protocols, Platforms: make([]providerPlatformDoc, 0, len(a.Platforms))}
	for _, p := range a.Platforms {
		sum, _ := hex.DecodeString(p.SHA256)
		d.Platforms = append(d.Platforms, providerPlatformDoc{OS: p.OS, Arch: p.Arch, File: p.File, SHA256: sum})
	}
	return d
}

func providerAttributesOf(raw json.RawMessage) (providerAttributes, bool) {
	var a providerAttributes
	if json.Unmarshal(raw, &a) != nil || a.Kind != "provider" || a.SignedBy == "" {
		return providerAttributes{}, false
	}
	return a, true
}

// providerVersions is GET v1/providers/<ns>/<type>/versions (R-TF-007): the stored versions, newest first by precedence, each with its
// protocols and platforms; 404 when the repository holds none.
func (f Format) providerVersions(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	pr := providerOf(rq.Params)
	pkg := pr.Package()
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: pkg, Path: ProviderVersionsPath(pkg), Actions: readAction()}); err != nil {
		return err
	}
	if rq.Repo.Class == formats.Virtual {
		return f.virtualList(ctx, rq, w, ProviderVersionsPath(pkg), errs.NotFoundBecause("no member of this repository has a version of the provider "+pr.Display()))
	}
	live, _, err := rq.Host.Packages().Versions(ctx, rq.RepoRef(), pkg)
	if err != nil {
		return err
	}
	docs := make([]providerVersionDoc, 0, len(live))
	for _, v := range live {
		if a, ok := providerAttributesOf(v.Attributes); ok {
			docs = append(docs, a.docOf(v.Version))
		}
	}
	if len(docs) == 0 {
		return errs.NotFoundBecause("the repository holds no version of the provider " + pr.Display())
	}
	slices.SortFunc(docs, func(a, b providerVersionDoc) int { return version.Compare(b.Version, a.Version) })
	body, err := renderProviderVersions(docs)
	if err != nil {
		return err
	}
	return writeDocument(rq, w, http.StatusOK, body)
}

// providerDownload is GET v1/providers/<ns>/<type>/<version>/download/<os>/<arch> (R-TF-007): the platform's zip, the three absolute
// URLs with the request token's grant, and the key that made the signature the answer points to: the primary key's stored signature
// once a rotation's job signed the version, else the signature of its publish (R-TF-021, Q-TF-55).
func (f Format) providerDownload(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	pr := providerOf(rq.Params)
	pkg, ver := pr.Package(), rq.Params.Get(paramVersion)
	osName, arch := rq.Params.Get(paramOS), rq.Params.Get(paramArch)
	target := formats.Target{Package: pkg, Version: ver, Path: ProviderDownloadPath(pkg, ver, osName, arch), Actions: readAction()}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	if rq.Repo.Class == formats.Virtual {
		return f.virtualProviderDownload(ctx, rq, w, pr, ver)
	}
	a, found, err := storedProvider(ctx, rq, pkg, ver)
	if err != nil {
		return err
	}
	if !found {
		return errs.NotFoundBecause("the repository holds no version " + ver + " of the provider " + pr.Display())
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return err
	}
	served, found, err := st.ServedKey(ctx, rq.RepoRef().ID, pkg, ver, a.SignedBy)
	if err != nil {
		return err
	}
	if !found {
		return errs.E(errs.Internal, errs.CodeInternal, "terraform: the key that signed "+pr.Display()+" "+ver+" is not stored")
	}
	rel := pr.Release(ver)
	// The answer's shasums_signature_url names the signature of the key it names (R-TF-021).
	stored := map[string]string{rel.SumsName(): rel.SumsName(), rel.SumsSigName(): rel.SumsSigName()}
	if served.Stored {
		stored[rel.SumsSigName()] = rows.ResignedSigName(rel.SumsName(), keyIDOf(served.Fingerprint))
	}
	for _, p := range a.Platforms {
		if p.OS == osName && p.Arch == arch {
			stored[p.File] = p.File
		}
	}
	// The clients fetch the three files without their credential, so each URL carries the grant of the request's token (R-EP-021).
	urls := map[string]string{}
	for name, file := range stored {
		u, err := rq.Host.DownloadGrants().URL(rq, rq.Host.Links(rq).Path(protocolV1+ProviderFilePath(pkg, ver, file)))
		if err != nil {
			return err
		}
		urls[name] = u
	}
	key := providerSigningKey{KeyID: keyIDOf(served.Fingerprint), ASCIIArmor: served.PublicKey}
	body, err := renderProviderDownload(a.docOf(ver), rel, osName, arch, func(file string) string { return urls[file] }, key)
	if err != nil {
		return err
	}
	return writeDocument(rq, w, http.StatusOK, body)
}

// keyIDOf is the 64-bit key ID of a v4 fingerprint: its last 16 hexadecimal digits (RFC 4880 12.2).
func keyIDOf(fingerprint string) string {
	if len(fingerprint) != 40 {
		return ""
	}
	return strings.ToUpper(fingerprint[24:])
}

// storedProvider is the attributes of a live provider version; found is false for a version the repository does not hold.
func storedProvider(ctx context.Context, rq *formats.Request, pkg, ver string) (providerAttributes, bool, error) {
	live, _, err := rq.Host.Packages().Versions(ctx, rq.RepoRef(), pkg)
	if err != nil {
		return providerAttributes{}, false, err
	}
	for _, v := range live {
		if v.Version == ver {
			a, ok := providerAttributesOf(v.Attributes)
			return a, ok, nil
		}
	}
	return providerAttributes{}, false, nil
}

// serveProviderFile is GET and HEAD of a version's zip, SHA256SUMS or SHA256SUMS.sig (R-TF-007): the stored file with the streaming, range
// and conditional rules of the core. SHA256SUMS is the one Quader rendered from its digests and signed; the publisher's upload is not
// served here (R-TF-008). SHA256SUMS.<key ID>.sig is the signature of a rotation's key (R-TF-021, Q-TF-55), served from its row.
func (f Format) serveProviderFile(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	pr := providerOf(rq.Params)
	pkg, ver, file := pr.Package(), rq.Params.Get(paramVersion), rq.Params.Get(paramFile)
	path := ProviderFilePath(pkg, ver, file)
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: pkg, Version: ver, Path: path, Actions: readAction()}); err != nil {
		return err
	}
	if rq.Repo.Class == formats.Virtual {
		return f.virtualProviderFile(ctx, rq, w, pr, ver, file)
	}
	if keyID, keyed := resignedKeyID(pr.Release(ver), file); keyed {
		return serveResigned(ctx, rq, w, pr, ver, file, keyID)
	}
	it, found, err := rq.Host.Items().Stat(ctx, rq.RepoRef(), formats.Path{Path: path})
	if err != nil {
		return err
	}
	if !found || it.Folder {
		return errs.NotFoundBecause("the repository holds no " + file + " of " + pr.Display() + " " + ver)
	}
	return rq.Host.Items().Serve(ctx, rq, w, it, formats.ServeMayRevalidate)
}

// serveResigned answers a stored signature of a rotation's key; a version the repository does not serve, or a key that has not signed
// it, answers 404.
func serveResigned(ctx context.Context, rq *formats.Request, w http.ResponseWriter, pr Provider, ver, file, keyID string) error {
	st, err := hostPort(rq.Host)
	if err != nil {
		return err
	}
	sig, found, err := st.StoredSignature(ctx, rq.RepoRef().ID, pr.Package(), ver, keyID)
	if err != nil {
		return err
	}
	if !found {
		return errs.NotFoundBecause("the repository holds no " + file + " of " + pr.Display() + " " + ver)
	}
	return writeTyped(rq, w, http.StatusOK, mediaSignature, sig)
}

// signingKey is GET signing-key.asc (R-TF-008, R-TF-021): the armored public keys of the repository's primary key and, while a rotation
// runs, its next key, a read of the repository. A repository without a key answers 404.
func (f Format) signingKey(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Path: SigningKeyPath, Actions: readAction()}); err != nil {
		return err
	}
	st, err := hostPort(rq.Host)
	if err != nil {
		return err
	}
	keys, err := st.Keys(ctx, rq.RepoRef().ID)
	if err != nil {
		return err
	}
	var body []byte
	for _, k := range keys {
		if k.State != "retired" {
			body = append(body, k.PublicKey...)
		}
	}
	if len(body) == 0 {
		return notFound("The repository has no signing key.")
	}
	return writeTyped(rq, w, http.StatusOK, "application/pgp-keys", body)
}
