package terraform

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/openpgp"
)

// providerVersionDoc is what the provider registry protocol tells of one stored version (R-TF-007).
type providerVersionDoc struct {
	Version   string
	Protocols []string
	Platforms []providerPlatformDoc
}

// providerPlatformDoc is one platform of a version: its zip and the zip's SHA-256.
type providerPlatformDoc struct {
	OS, Arch, File string
	SHA256         []byte
}

// providerSigningKey is the key a download answer names: the one that made the version's stored signature (R-TF-007, R-TF-008).
type providerSigningKey struct {
	// KeyID is the 64-bit key ID in 16 upper-case hexadecimal digits.
	KeyID string
	// ASCIIArmor is the armored public key.
	ASCIIArmor string
}

// signingKeyOf is the download answer's form of a certificate.
func signingKeyOf(c openpgp.Certificate) providerSigningKey {
	return providerSigningKey{KeyID: c.KeyID(), ASCIIArmor: string(openpgp.ArmorCertificates(c))}
}

type providerVersionsJSON struct {
	Versions []providerVersionJSON `json:"versions"`
}

type providerVersionJSON struct {
	Version   string                 `json:"version"`
	Protocols []string               `json:"protocols"`
	Platforms []providerPlatformJSON `json:"platforms"`
}

type providerPlatformJSON struct {
	OS   string `json:"os"`
	Arch string `json:"arch"`
}

// renderProviderVersions is the answer of GET v1/providers/<ns>/<type>/versions: the versions in the order given, each with its
// protocols and its platforms sorted by os and arch.
func renderProviderVersions(versions []providerVersionDoc) ([]byte, error) {
	out := providerVersionsJSON{Versions: make([]providerVersionJSON, 0, len(versions))}
	for _, v := range versions {
		pv := providerVersionJSON{Version: v.Version, Protocols: v.Protocols, Platforms: make([]providerPlatformJSON, 0, len(v.Platforms))}
		for _, p := range sortedPlatforms(v.Platforms) {
			pv.Platforms = append(pv.Platforms, providerPlatformJSON{OS: p.OS, Arch: p.Arch})
		}
		out.Versions = append(out.Versions, pv)
	}
	return marshalProviderDoc(out)
}

type providerDownloadJSON struct {
	Protocols           []string               `json:"protocols"`
	OS                  string                 `json:"os"`
	Arch                string                 `json:"arch"`
	Filename            string                 `json:"filename"`
	DownloadURL         string                 `json:"download_url"`
	ShasumsURL          string                 `json:"shasums_url"`
	ShasumsSignatureURL string                 `json:"shasums_signature_url"`
	Shasum              string                 `json:"shasum"`
	SigningKeys         providerSigningKeyJSON `json:"signing_keys"`
}

type providerSigningKeyJSON struct {
	GPGPublicKeys []providerGPGKeyJSON `json:"gpg_public_keys"`
}

type providerGPGKeyJSON struct {
	KeyID      string `json:"key_id"`
	ASCIIArmor string `json:"ascii_armor"`
}

// renderProviderDownload is the answer of GET v1/providers/<ns>/<type>/<version>/download/<os>/<arch> (R-TF-007): the zip's file, its
// SHA-256, the three absolute URLs fileURL makes of a file name (with a download grant for a token caller), and exactly the key that
// signed the version. A platform the version lacks is the 404 problem.
func renderProviderDownload(v providerVersionDoc, rel providerRelease, osName, arch string, fileURL func(file string) string, key providerSigningKey) ([]byte, error) {
	for _, p := range v.Platforms {
		if p.OS != osName || p.Arch != arch {
			continue
		}
		return marshalProviderDoc(providerDownloadJSON{
			Protocols: v.Protocols, OS: p.OS, Arch: p.Arch, Filename: p.File,
			DownloadURL: fileURL(p.File), ShasumsURL: fileURL(rel.SumsName()), ShasumsSignatureURL: fileURL(rel.SumsSigName()),
			Shasum:      hex.EncodeToString(p.SHA256),
			SigningKeys: providerSigningKeyJSON{GPGPublicKeys: []providerGPGKeyJSON{{KeyID: key.KeyID, ASCIIArmor: key.ASCIIArmor}}},
		})
	}
	return nil, errs.E(errs.NotFound, errs.CodeNotFound, fmt.Sprintf("Version %s has no package for %s_%s.", v.Version, osName, arch))
}

func sortedPlatforms(ps []providerPlatformDoc) []providerPlatformDoc {
	out := append([]providerPlatformDoc(nil), ps...)
	sort.Slice(out, func(i, j int) bool {
		if out[i].OS != out[j].OS {
			return out[i].OS < out[j].OS
		}
		return out[i].Arch < out[j].Arch
	})
	return out
}

// marshalProviderDoc writes a document without HTML escaping, so that the "&" of a grant's query stays as it is.
func marshalProviderDoc(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n")), nil
}
