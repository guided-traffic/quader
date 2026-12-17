package rpm

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// The connection test of an RPM remote (R-RPM-018, Q-RPM-63, Q-ARCH-1339). The test asks the probe's repomd.xml: the preset's root
// below a preset's URL, <url>repodata/repomd.xml below any other. The stage Format reads the answer for what it says of the address
// (the hint); the stage Signature reads repomd.xml whole and, beside it, repomd.xml.asc, and verifies the pair with rpm.upstreamKeys
// as the remote's snapshot does (remote_snapshot.go).
//
//	Format     the hint of probe_hint.go
//	Signature  repomd.xml unread   ─▶ rpm_repomd_unreadable
//	           no rpm.upstreamKeys ─▶ passed: upstreamKeys none, the metadata files it lists
//	           keys, no pair       ─▶ rpm_upstream_signature_invalid, the sentence of the remote's refusal, the key the signature names
//	           keys verify it      ─▶ passed: signedBy the key's user ID

// probeRepoMDBytes bounds the repomd.xml the stage Signature reads: openSUSE Leap 16.0's is 14,414 bytes, the largest of the presets'
// probes on 2026-12-17.
const probeRepoMDBytes = 1 << 20

// probeRepoMDUnreadable is the stage's code of an answer that is no repomd.xml Quader reads.
const probeRepoMDUnreadable = "rpm_repomd_unreadable"

// Fact names of the stage Signature.
const (
	factDataFiles    = "dataFiles"
	factUpstreamKeys = "upstreamKeys"
	factSignedBy     = "signedBy"
)

var (
	_ formats.ProbeVerifier      = remoteAdapter{}
	_ formats.ProbeSignatureFile = remoteAdapter{}
)

// ProbeBodyBytes bounds the repomd.xml the stage Signature reads.
func (remoteAdapter) ProbeBodyBytes() int64 { return probeRepoMDBytes }

// ProbeSignatureSuffix names repomd.xml.asc beside the probe's repomd.xml.
func (remoteAdapter) ProbeSignatureSuffix() string { return ".asc" }

// ProbeVerify reads the probe's repomd.xml and verifies it with repomd.xml.asc and the keys of the member (R-RPM-017, R-RPM-018).
func (remoteAdapter) ProbeVerify(a formats.ProbeAnswer, settings json.RawMessage) formats.ProbeVerdict {
	md, err := readRepoMD(a.Body)
	if err != nil {
		return formats.ProbeVerdict{Code: probeRepoMDUnreadable, Message: "GET " + a.Address + " answered no repomd.xml Quader reads: " + detailOf(err)}
	}
	facts := []formats.ProbeFact{{Name: factDataFiles, Value: strconv.Itoa(len(md.Data))}}
	keys, err := keysOf(settings)
	if err != nil {
		return signatureVerdict(facts, "rpm.upstreamKeys do not read: "+detailOf(err))
	}
	if !keys.set() {
		return formats.ProbeVerdict{Facts: append(facts, formats.ProbeFact{Name: factUpstreamKeys, Value: "none"})}
	}
	facts = append(facts, formats.ProbeFact{Name: factUpstreamKeys, Value: strconv.Itoa(len(keys.certs))})
	var sig []byte
	switch s := a.Signature; {
	case s == nil || s.Status == http.StatusNotFound || s.Status == http.StatusGone:
	case s.Status != http.StatusOK:
		return signatureVerdict(facts, "No key of rpm.upstreamKeys verifies the upstream's repomd.xml: GET "+s.Address+" answered "+
			strconv.Itoa(s.Status)+".")
	case s.Cut:
		return signatureVerdict(facts, "No key of rpm.upstreamKeys verifies the upstream's repomd.xml: its repomd.xml.asc is larger than "+
			"the test reads.")
	default:
		sig = s.Body
	}
	signer, err := verifyPair(a.Body, sig, keys)
	if err != nil {
		return signatureVerdict(facts, detailOf(err))
	}
	return formats.ProbeVerdict{Facts: append(facts, formats.ProbeFact{Name: factSignedBy, Value: keys.nameOf(signer)})}
}

// nameOf names the key of rpm.upstreamKeys with the fingerprint fp by its user ID, what a person recognises ("Rocky Enterprise Software
// Foundation - Release key 2022 <releng@rockylinux.org>"): a fingerprint is a detail on a screen (R-UI-283, Q-RPM-63). A key without a
// user ID is named by its fingerprint, the one name it has.
func (k upstreamKeys) nameOf(fp string) string {
	for _, c := range k.certs {
		if strings.EqualFold(c.Fingerprint, fp) && c.UserID != "" {
			return c.UserID
		}
	}
	return fp
}

// signatureVerdict fails the stage with rpm_upstream_signature_invalid and the sentence, keeping the facts learned.
func signatureVerdict(facts []formats.ProbeFact, why string) formats.ProbeVerdict {
	return formats.ProbeVerdict{Facts: facts, Code: errs.CodeRPMUpstreamSignatureInvalid, Message: why}
}
