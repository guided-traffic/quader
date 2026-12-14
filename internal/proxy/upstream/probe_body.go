package upstream

import (
	"encoding/base64"
	"mime"
	"net/url"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/repository"
)

// maxBodyText bounds the excerpt of an upstream's error answer in the test's result, as the screen's notice of a failed answer
// bounds a body (R-UI-216).
const maxBodyText = 4000

// redacted stands where the repository's credential stood in an upstream's answer.
const redacted = "[redacted]"

// answerBody is the excerpt of an upstream's answer to the probe that the result carries (Q-REPO-489): for an error status of the
// upstream itself, the text a person reads to find the cause ("repository not found", a proxy's error page). Only a textual answer
// is kept as text: every value of the repository's credential in it is replaced first, in each encoded form (an upstream that echoes
// the request's headers or its query), and then it is cut to at most maxBodyText bytes at a character, so no credential that straddles
// the cut leaves its first part. The body of a token service's answer is never read into a result: it holds the token.
func answerBody(contentType string, body []byte, read int, credential []string) *repository.UpstreamAnswerBody {
	b := &repository.UpstreamAnswerBody{ContentType: contentType, Bytes: read}
	if !textual(contentType) || !utf8.Valid(body) {
		return b
	}
	text := string(body)
	for _, v := range encodedForms(credential) {
		text = strings.ReplaceAll(text, v, redacted)
	}
	if len(text) > maxBodyText {
		cut := maxBodyText
		for cut > 0 && !utf8.RuneStart(text[cut]) {
			cut--
		}
		text, b.Cut = text[:cut], true
	}
	b.Text = text
	return b
}

// encodedForms are the values with their query-escaped, path-escaped and Base64-URL forms, longest first so that a value inside
// another (the token inside its Authorization header) does not leave the longer one's rest.
func encodedForms(values []string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(v string) {
		if v != "" && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	for _, v := range values {
		add(v)
		add(url.QueryEscape(v))
		add(url.PathEscape(v))
		add(base64.URLEncoding.EncodeToString([]byte(v)))
		add(base64.RawURLEncoding.EncodeToString([]byte(v)))
	}
	sort.SliceStable(out, func(i, j int) bool { return len(out[i]) > len(out[j]) })
	return out
}

// textual reports whether an answer of this media type is text a person can read: text/*, JSON, XML and their kin. An answer
// without a type is read as text when it is valid UTF-8.
func textual(contentType string) bool {
	if contentType == "" {
		return true
	}
	t, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return false
	}
	return strings.HasPrefix(t, "text/") || strings.HasSuffix(t, "json") || strings.HasSuffix(t, "xml") ||
		t == "application/javascript" || t == "application/x-www-form-urlencoded"
}

// credentialValues are the values of the repository's credential as they could stand in an answer: the Authorization header, its
// token or Base64 part, and a Basic credential's password. Empty without a credential.
func (c *Client) credentialValues() []string {
	if c.cred == nil {
		return nil
	}
	var out []string
	// The values of the sensitive custom headers (R-REPO-036) are credentials too.
	all := c.cred.headers()
	for _, ch := range c.cred.custom {
		if ch.secret != nil && !strings.EqualFold(ch.name, "Authorization") {
			if v := all.Get(ch.name); v != "" {
				out = append(out, v)
			}
		}
	}
	h := all.Get("Authorization")
	if h == "" {
		return out
	}
	out = append(out, h)
	scheme, v, _ := strings.Cut(h, " ")
	if v == "" {
		return out
	}
	out = append(out, v)
	if strings.EqualFold(scheme, "basic") {
		if raw, err := base64.StdEncoding.DecodeString(v); err == nil {
			if _, pw, ok := strings.Cut(string(raw), ":"); ok && pw != "" {
				out = append(out, pw)
			}
		}
	}
	return out
}
