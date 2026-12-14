package support

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"

	"github.com/guided-traffic/quader/internal/observability"
)

// The redaction of a support bundle (operations-and-observability.md R-OPS-013, R-OPS-027, Q-OPS-489). A bundle leaves the
// installation by hand, to a vendor or a colleague, so everything written into it passes through [Text] or [JSON] first, whatever its
// source already did. A value is redacted by what it is, not only by the name of the field that holds it: the scrubber of the logs
// knows Quader's tokens in both spellings, Authorization values, the user information and the signed query of an address, the CI
// providers' tokens and the handover; this adds the shapes a credential of another system has wherever it stands (a private key in
// PEM, a JSON Web Token, a cloud provider's access key, a Hugging Face Hub token, a password or secret written as key=value in free
// text). A field whose name says it holds a secret loses its value as well, whatever the value looks like.

// The shapes a credential has, beyond the scrubber's.
var (
	// pemPrivateKey is a PEM block of a private key of any type, up to its end line, or to the end of the text when that is cut.
	pemPrivateKey = regexp.MustCompile(`-----BEGIN ((?:[A-Z0-9]+ )*PRIVATE KEY)-----(?s:.*?)(?:-----END (?:[A-Z0-9]+ )*PRIVATE KEY-----|\z)`)
	// jwt is a JSON Web Token: two base64url segments that start as a JSON object and a third.
	jwt = regexp.MustCompile(`\beyJ[A-Za-z0-9_\-]{8,}\.eyJ[A-Za-z0-9_\-]{8,}\.[A-Za-z0-9_\-]*`)
	// cloudKey is an access key ID of AWS (long-term and temporary) and of Google Cloud's HMAC keys: the ID alone names the account.
	cloudKey = regexp.MustCompile(`\b(AKIA|ASIA|GOOG)[0-9A-Z]{16,}\b`)
	// hubToken is a token of the Hugging Face Hub (hf_ and 30 or more letters and digits); Quader's own tokens in the Hub's spelling
	// (hf_qdr…) are the scrubber's.
	hubToken = regexp.MustCompile(`\bhf_[A-Za-z0-9]{30,}\b`)
	// assignedSecret is a value written after a key that names a secret in free text: password=…, "secret": "…", api_key: …. The
	// key stays, so the line still says what was set.
	assignedSecret = regexp.MustCompile(`(?i)(\b[a-z0-9_\-]*(?:password|passwd|secret|api[_\-]?key|private[_\-]?key|credential|token)[a-z0-9_\-]*"?\s*[:=]\s*"?)([^\s"',;&}\]]+)`)
)

// Text redacts every secret this package recognises in free text: a log line, a goroutine dump, a metrics exposition, a statement.
func Text(s string) string {
	if s == "" {
		return s
	}
	out := observability.Scrub(s)
	if strings.Contains(out, "PRIVATE KEY-----") {
		out = pemPrivateKey.ReplaceAllString(out, "-----BEGIN ${1}-----"+observability.RedactedValue)
	}
	if strings.Contains(out, "eyJ") {
		out = jwt.ReplaceAllString(out, observability.RedactedValue)
	}
	if strings.Contains(out, "AKIA") || strings.Contains(out, "ASIA") || strings.Contains(out, "GOOG") {
		out = cloudKey.ReplaceAllString(out, "${1}"+observability.RedactedValue)
	}
	if strings.Contains(out, "hf_") {
		out = hubToken.ReplaceAllString(out, "hf_"+observability.RedactedValue)
	}
	return assignedSecret.ReplaceAllStringFunc(out, redactAssigned)
}

// redactAssigned replaces the value of one key=value match, unless it is a redaction already or an ID field of R-OPS-013 rule 2
// (token_id, token_type), which carries no secret.
func redactAssigned(m string) string {
	sub := assignedSecret.FindStringSubmatch(m)
	key, value := sub[1], sub[2]
	name := strings.ToLower(strings.TrimRight(key, "\"\t :="))
	if value == observability.RedactedValue || strings.HasPrefix(value, observability.RedactedValue) || !observability.SensitiveKey(name) {
		return m
	}
	return key + observability.RedactedValue
}

// JSON redacts a JSON document: every string value passes [Text], and the value of a member whose name says it holds a secret
// (observability.SensitiveKey) is replaced whole, unless it is empty or false. Numbers keep their text; the output is indented. raw must
// be valid JSON.
func JSON(raw []byte) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(redactValue(v)); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// MarshalJSON encodes v and redacts the result as [JSON] does.
func MarshalJSON(v any) ([]byte, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return JSON(raw)
}

func redactValue(v any) any {
	switch x := v.(type) {
	case string:
		return Text(x)
	case map[string]any:
		for k, e := range x {
			if observability.SensitiveKey(k) && holdsValue(e) {
				x[k] = observability.RedactedValue
				continue
			}
			x[k] = redactValue(e)
		}
	case []any:
		for i, e := range x {
			x[i] = redactValue(e)
		}
	}
	return v
}

// holdsValue reports whether a member under a secret's name holds something to hide: not null, not an empty string, not false and not
// the redaction itself. An object or an array is walked instead (a member named "tokens" that lists IDs and hints, "secretRef" that
// names a file), so only its strings are judged.
func holdsValue(v any) bool {
	switch x := v.(type) {
	case nil, bool:
		return false
	case string:
		return x != "" && x != observability.RedactedValue
	case map[string]any, []any:
		return false
	}
	return true
}
