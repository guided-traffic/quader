package all

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/scheme"
	"github.com/guided-traffic/quader/internal/storedtext"
)

// held is o when the signature's row holds it, and otherwise the malformed result that says why (R-SIG-013, Q-SIG-540): the text is the
// object's, read before anything is verified, so a write the database refuses is within reach of whoever stores a signature. A key
// identifier in another encoding than UTF-8 (the issuer of an old certificate) refuses nothing: its bytes become U+FFFD, and the
// certificate's SHA-256 beside it still names it exactly.
func held(o scheme.Output) scheme.Output {
	if ids := o.Result.KeyIDs; len(ids) > 0 {
		o.Result.KeyIDs = make([]string, len(ids))
		for i, id := range ids {
			if strings.Contains(id, "\x00") {
				return refuse(o, signatures.ReasonContentUnreadable, "a key identifier holds the character U+0000")
			}
			o.Result.KeyIDs[i] = storedtext.Clean(id)
		}
	}
	if reason, detail := unheld(o); reason != "" {
		return refuse(o, reason, detail)
	}
	return o
}

// unheld is the reason and the sentence of what the row cannot hold of o, "" when it holds it all.
func unheld(o scheme.Output) (reason, detail string) {
	r := o.Result
	switch {
	case strings.Contains(r.PredicateType, "\x00"):
		return signatures.ReasonContentUnreadable, "the predicate type holds the character U+0000"
	case utf8.RuneCountInString(r.PredicateType) > signatures.MaxPredicateType:
		return signatures.ReasonLimitsExceeded, fmt.Sprintf("the predicate type is longer than %d characters", signatures.MaxPredicateType)
	case len(r.Signer) > signatures.MaxSigner:
		return signatures.ReasonLimitsExceeded, fmt.Sprintf("what the signature says of its signer is longer than %d KiB", signatures.MaxSigner>>10)
	case len(r.Signer) > 0 && !storedtext.Storable(r.Signer):
		return signatures.ReasonContentUnreadable, "what the signature says of its signer holds text that cannot be stored, such as the character U+0000"
	case !calendar(r.ClaimedAt) || !calendar(r.ProvenAt):
		return signatures.ReasonContentUnreadable, "the signature states a time outside the years 1 to 9999"
	case !evidenceHeld(o):
		return signatures.ReasonContentUnreadable, "the signature holds text or a number that cannot be stored, such as the character U+0000"
	}
	for _, id := range r.KeyIDs {
		if len(id) > signatures.MaxKeyID {
			return signatures.ReasonLimitsExceeded, fmt.Sprintf("a key identifier is longer than %d bytes", signatures.MaxKeyID)
		}
	}
	return "", ""
}

// evidenceHeld reports whether the evidence of o reads back as jsonb: the column is bytea and takes any bytes, but statements that read
// it cast it (SignatureHeld, SignaturePublicProvenance), and one row that does not cast fails them for every row. A bundle is kept as
// it came, members the verifier skips included. The job encodes evidence a verifier left without its JSON, so that is judged encoded.
func evidenceHeld(o scheme.Output) bool {
	doc := o.Result.Evidence
	if len(doc) == 0 && o.Evidence != nil {
		var err error
		if doc, err = json.Marshal(o.Evidence); err != nil {
			return true // the job keeps none that does not encode
		}
	}
	return len(doc) == 0 || storedtext.Storable(doc)
}

// calendar reports whether t is unset or in the years 1 to 9999: the column refuses an earlier time, and the JSON of the API cannot say a
// later one. A log entry and a COSE signature state seconds in 64 bits.
func calendar(t time.Time) bool {
	y := t.UTC().Year()
	return y >= 1 && y <= 9999
}

// refuse is o as a malformed result: its role, the count of the object's parts, whose own rows are checked as before, and the sentence
// for signer.detail. Nothing else of it is kept, so no anchor and no block matches by it.
func refuse(o scheme.Output, reason, detail string) scheme.Output {
	out := scheme.Output{Parts: o.Parts, Result: signatures.Result{State: signatures.StateMalformed, Reason: reason, Role: o.Result.Role}}
	if b, err := json.Marshal(signatures.Signer{Detail: detail}); err == nil {
		out.Result.Signer = b
	}
	return out
}
