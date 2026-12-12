package pypi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// An upload's PEP 740 attestations (R-PYPI-026, R-PYPI-027): the field `attestations` holds a JSON array of attestation objects. The
// format splits it, bounds it and hands the objects to its host's check (formats.SignatureVerdicts.CheckAttestations, signatures.md
// R-SIG-081), which reads each object, holds its statement to the file and its certificate to the publisher it writes from the uploading
// CI job, and answers that statement. A passed upload keeps the provenance object `{"version": 1, "attestation_bundles": [{"publisher":
// <the statement>, "attestations": [<the objects, byte for byte>]}]}` beside its file.

// splitAttestations splits the field into its objects: absent, empty or `[]` is none; anything but an array of at most maxAttestations
// JSON objects refuses the upload.
func splitAttestations(field []byte) ([][]byte, error) {
	if len(bytes.TrimSpace(field)) == 0 {
		return nil, nil
	}
	var raw []json.RawMessage
	if err := json.Unmarshal(field, &raw); err != nil {
		return nil, attestationInvalid("the field attestations is no JSON array of attestation objects")
	}
	if len(raw) > maxAttestations {
		return nil, attestationInvalid(fmt.Sprintf("the upload carries %d attestations, more than %d (limits_exceeded)", len(raw), maxAttestations))
	}
	out := make([][]byte, len(raw))
	for i, r := range raw {
		if t := bytes.TrimSpace(r); len(t) == 0 || t[0] != '{' {
			return nil, attestationInvalid("attestation " + strconv.Itoa(i+1) + ": it is no JSON object (malformed)")
		}
		out[i] = r
	}
	return out, nil
}

// checkAttestations has the host check an upload's attestations (R-PYPI-026) and keeps the provenance to store on the incoming file: the
// first refused attestation refuses the upload whole (Q-PYPI-41); a host whose signatures are off checked nothing, and the upload keeps
// none (Q-SIG-459).
func checkAttestations(ctx context.Context, rq *formats.Request, in *incoming) error {
	if len(in.attestations) == 0 {
		return nil
	}
	ans, err := rq.Host.Signatures().CheckAttestations(ctx, rq, rq.RepoRef(), formats.AttestationCheck{
		Path: in.path(), SubjectName: in.filename, Subject: sum32(in.sp.Digests().SHA256), Attestations: in.attestations,
	})
	if err != nil {
		return err
	}
	if !ans.Checked {
		return nil
	}
	if i, refused := ans.Refused(); refused {
		v := ans.Verdicts[i]
		return attestationInvalid("attestation " + strconv.Itoa(i+1) + ": " + v.Detail + " (" + v.Reason + ")")
	}
	if len(ans.Publisher) == 0 || len(ans.Verdicts) != len(in.attestations) {
		return errs.E(errs.Internal, errs.CodeInternal, "The check of the attestations answered no publisher or not one verdict per attestation.")
	}
	in.provenance = provenance(ans.Publisher, in.attestations)
	return nil
}

// provenance writes PEP 740's provenance object of one bundle: the publisher statement and the attestations as uploaded, byte for byte
// (Q-PYPI-42). json.Marshal would compact the objects, so the object is assembled.
func provenance(publisher []byte, atts [][]byte) []byte {
	var b bytes.Buffer
	b.WriteString(`{"version":1,"attestation_bundles":[{"publisher":`)
	b.Write(publisher)
	b.WriteString(`,"attestations":[`)
	for i, a := range atts {
		if i > 0 {
			b.WriteByte(',')
		}
		b.Write(a)
	}
	b.WriteString(`]}]}`)
	return b.Bytes()
}

func attestationInvalid(detail string) error {
	return errs.E(errs.Invalid, errs.CodeAttestationInvalid, upperFirst(detail)+".")
}
