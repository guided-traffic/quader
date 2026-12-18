package composer

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"

	"github.com/guided-traffic/quader/internal/formats"
)

// The types of a dist Quader serves (R-COMPOSER-006, H-4220).
const (
	distZip = "zip"
	distTar = "tar"
)

// maxToken bounds the token of a remote archive's address (R-COMPOSER-006).
const maxToken = 128

// validToken reports whether s is a token of a remote archive's address (R-COMPOSER-006): 1 to 128 characters of [A-Za-z0-9._-], the
// first a letter or a digit. The upstream's reference where it is one, else h- and 40 hexadecimal digits of a hash, which is one too.
func validToken(s string) bool {
	if s == "" || len(s) > maxToken || !isAlnum(s[0]) {
		return false
	}
	for i := 1; i < len(s); i++ {
		if c := s[i]; !isAlnum(c) && c != '.' && c != '_' && c != '-' {
			return false
		}
	}
	return true
}

func isAlnum(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// dist is a version's dist entry (R-COMPOSER-006): a local's names its archive's address below the repository, the type zip, and the
// archive's SHA-1 as its reference and its shasum, which Composer checks the download against.
type dist struct {
	Type      string `json:"type"`
	URL       string `json:"url"`
	Reference string `json:"reference"`
	Shasum    string `json:"shasum"`
}

// localDist is the dist of a local version: repo is the repository's address with its last slash; the name needs no escape, the version
// is escaped as one segment.
func localDist(repo, name, v string, sha1 [20]byte) dist {
	sum := hex.EncodeToString(sha1[:])
	return dist{Type: distZip, URL: repo + name + "/" + url.PathEscape(v+".zip"), Reference: sum, Shasum: sum}
}

// json is the entry's member text; a dist of strings always marshals.
func (d dist) json() json.RawMessage {
	b, _ := json.Marshal(d)
	return b
}

// handleDist is GET and HEAD of `dist/<name>/<token>.<type>`, a remote version's archive (R-COMPOSER-006, R-COMPOSER-016): a local
// repository stores none and answers 404; the remote's comes with package COMPOSER-4.
func (f *Format) handleDist(context.Context, *formats.Request, http.ResponseWriter) error {
	return notFound("archive of a remote repository")
}
