package upstream

import (
	"encoding/base64"
	"net/url"
	"sort"
	"strings"
)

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

// credentialValues are the values of the repository's credential as they could stand in an answer, which the upstream test's
// exchange replaces (outbound.WithSecrets with encodedForms): the Authorization header, its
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
