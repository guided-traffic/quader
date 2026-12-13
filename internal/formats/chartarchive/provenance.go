package chartarchive

// A chart's provenance file as Helm reads it (formats/helm.md R-HELM-023, Q-HELM-12): an OpenPGP cleartext-signed message whose text is
// the chart's Chart.yaml, a line `...`, and `files:` with the archive's SHA-256.
//
//	-----BEGIN PGP SIGNED MESSAGE-----
//	Hash: SHA512
//
//	apiVersion: v2          ┐
//	name: app               │ the chart's metadata: Name, Version
//	version: 0.1.0          ┘
//	...
//	files:
//	  app-0.1.0.tgz: sha256:9f86d0…   ─ Digest
//	-----BEGIN PGP SIGNATURE-----
//	…
//
// Nothing here checks a signature: the platform's OpenPGP verifier does, against the keys the repository trusts (signatures.md
// R-SIG-022).

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/guided-traffic/quader/internal/openpgp"
)

// MaxProvenanceBytes bounds a provenance file (R-HELM-023): a Chart.yaml and one line of digests fit many times over.
const MaxProvenanceBytes = 64 << 10

// MaxProvenanceSignatures bounds the signature packets of one provenance file; `helm package --sign` writes one.
const MaxProvenanceSignatures = 16

// provenanceSeparator is the line between the chart's metadata and the digests, as Helm writes and splits it.
const provenanceSeparator = "\n...\n"

// ErrInvalidProvenance is what every refusal of ParseProvenance wraps.
var ErrInvalidProvenance = errors.New("provenance: invalid")

// Provenance is what a provenance file says.
type Provenance struct {
	// Name and Version are the chart's, as its Chart.yaml writes them.
	Name, Version string
	// Archive is the archive's file name the digest is of: `<name>-<version>.tgz`.
	Archive string
	// Digest is the SHA-256 the signed text names for Archive.
	Digest [32]byte
}

// ParseProvenance reads msg: one cleartext-signed message of at most MaxProvenanceBytes with at most MaxProvenanceSignatures
// signatures, whose text names the chart's name and version and, under `files`, the SHA-256 of the archive `<name>-<version>.tgz`.
func ParseProvenance(msg []byte) (Provenance, error) {
	if len(msg) > MaxProvenanceBytes {
		return Provenance{}, invalidProvenance("the file is larger than %d bytes", MaxProvenanceBytes)
	}
	text, err := openpgp.ClearText(msg, openpgp.Limits{MaxMessageBytes: MaxProvenanceBytes, MaxSignatures: MaxProvenanceSignatures})
	if err != nil {
		return Provenance{}, invalidProvenance("%s", clearTextError(err))
	}
	return ProvenanceText(text)
}

// ProvenanceText reads the signed text of a provenance file, as the OpenPGP check has it from the message (an OCI chart's provenance
// layer, signatures.md Q-SIG-470): what ParseProvenance reads after the signature's frame.
func ProvenanceText(text []byte) (Provenance, error) {
	if len(text) > MaxProvenanceBytes {
		return Provenance{}, invalidProvenance("the signed text is larger than %d bytes", MaxProvenanceBytes)
	}
	text = bytes.ReplaceAll(text, []byte("\r\n"), []byte("\n"))
	meta, sums, ok := bytes.Cut(text, []byte(provenanceSeparator))
	if !ok {
		return Provenance{}, invalidProvenance("the signed text holds no line ... between the chart's metadata and its files")
	}
	var md struct {
		Name    string `yaml:"name"`
		Version string `yaml:"version"`
	}
	if err := yaml.Unmarshal(meta, &md); err != nil {
		return Provenance{}, invalidProvenance("the chart's metadata is no YAML Helm reads: %v", err)
	}
	if md.Name == "" || md.Version == "" {
		return Provenance{}, invalidProvenance("the chart's metadata names no name and version")
	}
	var sc struct {
		Files map[string]string `yaml:"files"`
	}
	if err := yaml.Unmarshal(sums, &sc); err != nil {
		return Provenance{}, invalidProvenance("the files are no YAML Helm reads: %v", err)
	}
	f := Provenance{Name: md.Name, Version: md.Version, Archive: md.Name + "-" + md.Version + ".tgz"}
	sum, ok := sc.Files[f.Archive]
	if !ok {
		return Provenance{}, invalidProvenance("files names no digest of %s", f.Archive)
	}
	h, ok := strings.CutPrefix(sum, "sha256:")
	if !ok || len(h) != 2*len(f.Digest) {
		return Provenance{}, invalidProvenance("the digest of %s is not sha256:<64 hexadecimal digits>", f.Archive)
	}
	if _, err := hex.Decode(f.Digest[:], []byte(h)); err != nil {
		return Provenance{}, invalidProvenance("the digest of %s is not sha256:<64 hexadecimal digits>", f.Archive)
	}
	return f, nil
}

// clearTextError is what the OpenPGP leaf found wrong with the message, without its prefix: nothing was verified.
func clearTextError(err error) string {
	var ve *openpgp.VerifyError
	if errors.As(err, &ve) {
		return "not a cleartext-signed message Helm verifies: " + ve.Detail
	}
	return err.Error()
}

func invalidProvenance(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrInvalidProvenance}, args...)...)
}
