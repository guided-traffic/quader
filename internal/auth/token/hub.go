package token

import "strings"

// The Hub spelling of a token (R-AUTH-022, ADR-368): qdr_<type>_<rest> written hf_qdr<type><rest>, so that a client that sends a token
// only in the Hugging Face Hub's own form (hf_ and letters and digits; llama.cpp's -hf) sends a Quader token. It is the same credential,
// with the same random part and checksum; nothing of it is stored. Only the routes that declare it read it (formats.Route.HubTokenSpelling,
// every route of the format huggingface); anywhere else it is no Quader token.
const (
	// HubPrefix begins every token in the Hub spelling.
	HubPrefix = "hf_qdr"
	// HubLength is the length of every token in the Hub spelling: one more than [Length], the two underscores dropped and "hf_" added.
	HubLength = Length + 1
)

// hubType reports whether a type has a Hub spelling: the types a client sends to a route of a format. A Bastion token is accepted by the
// Bastion interface only, a link only from the path of its route.
func hubType(t Type) bool { return t == TypePAT || t == TypeSAT || t == TypeCIT }

// HubSpelling is the token in the Hub spelling, "" for a value that is no well-formed token of a type with one.
func HubSpelling(raw string) string {
	t, err := Check(raw)
	if err != nil || !hubType(t) {
		return ""
	}
	return HubPrefix + string(t) + raw[prefixLength:]
}

// FromHubSpelling is the token a value in the Hub spelling stands for, and whether it is one: the prefix hf_qdr, a type with a Hub
// spelling, the exact length, and the syntax step of the token it stands for (alphabet and checksum). A token of the Hub itself (hf_ and
// 34 letters and digits) is never one.
func FromHubSpelling(s string) (string, bool) {
	if len(s) != HubLength || !strings.HasPrefix(s, HubPrefix) {
		return "", false
	}
	t := Type(s[len(HubPrefix) : len(HubPrefix)+3])
	if !hubType(t) {
		return "", false
	}
	raw := "qdr_" + string(t) + "_" + s[len(HubPrefix)+3:]
	if _, err := Check(raw); err != nil {
		return "", false
	}
	return raw, true
}
