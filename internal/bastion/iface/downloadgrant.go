package iface

import (
	"crypto/sha256"
	"encoding/base64"
	"strconv"
	"strings"
	"time"
)

// The query parameters of a download grant (endpoints.md R-EP-021), as the main installation mints them.
const (
	grantExpires   = "qdr_exp"
	grantToken     = "qdr_tid"
	grantSignature = "qdr_sig"
	// grantMaxTokenID bounds qdr_tid as the main installation does: a token ID is a UUID.
	grantMaxTokenID = 64
	// grantMaxExpires bounds the digits of qdr_exp as the main installation does.
	grantMaxExpires = 18
)

// DownloadGrantPresent reports whether a raw query carries a parameter of a download grant (endpoints.md R-EP-021), read as the
// main installation's authentication stage reads it: a name as sent, so qdr%5Fsig is no grant's. On a request without
// Authorization such a query is the request's credential there, on a route that declares it, and a 401 everywhere else; it is never
// the anonymous caller (Q-BAS-563).
func DownloadGrantPresent(rawQuery string) bool {
	if !strings.Contains(rawQuery, "qdr_") {
		return false
	}
	for part := range strings.SplitSeq(rawQuery, "&") {
		name, _, _ := strings.Cut(part, "=")
		if name == grantExpires || name == grantToken || name == grantSignature {
			return true
		}
	}
	return false
}

// DownloadGrantExpiry reads the expiry of the download grant in a raw query without verifying it: ok is false for a query whose
// grant is not of the form the main installation mints, qdr_exp=<unix seconds>&qdr_tid=<token ID>&qdr_sig=v1.<key ID>.<base64url
// of two MACs>, each parameter once. A Bastion holds no key of the grant, so it reads the form and the expiry only and passes the query to
// the main installation, which verifies both, over the host, the path, the expiry and the token ID, and over the token's stored hash
// besides (Q-EP-11780); trusting the expiry can only refuse, because a grant whose expiry was changed fails the first anyway (Q-BAS-563).
func DownloadGrantExpiry(rawQuery string) (exp time.Time, ok bool) {
	var expires, tokenID, sig string
	seen := map[string]bool{}
	for part := range strings.SplitSeq(rawQuery, "&") {
		name, value, _ := strings.Cut(part, "=")
		switch name {
		case grantExpires, grantToken, grantSignature:
		default:
			continue
		}
		if seen[name] {
			return time.Time{}, false
		}
		seen[name] = true
		switch name {
		case grantExpires:
			expires = value
		case grantToken:
			tokenID = value
		default:
			sig = value
		}
	}
	secs, err := strconv.ParseInt(expires, 10, 64)
	if err != nil || len(expires) > grantMaxExpires || strings.ContainsAny(expires, "+-") ||
		tokenID == "" || len(tokenID) > grantMaxTokenID || strings.ContainsFunc(tokenID, notTokenIDRune) || !grantSignatureForm(sig) {
		return time.Time{}, false
	}
	return time.Unix(secs, 0), true
}

// grantSignatureForm reports whether qdr_sig reads v1.<key ID>.<MACs>, the two of 16 bytes each in one unpadded base64url. A key ID may
// hold dots, so the MACs are the part after the last one.
func grantSignatureForm(sig string) bool {
	rest, ok := strings.CutPrefix(sig, "v1.")
	i := strings.LastIndexByte(rest, '.')
	if !ok || i <= 0 {
		return false
	}
	raw, err := base64.RawURLEncoding.DecodeString(rest[i+1:])
	return err == nil && len(raw) == sha256.Size
}

func notTokenIDRune(r rune) bool {
	return (r < '0' || r > '9') && (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && r != '-'
}
