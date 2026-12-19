package composer

import (
	"context"
	"crypto/sha256"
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

// tokenOf is the token of a remote archive's address (R-COMPOSER-006): the upstream's reference where it is a token, else h- and the
// first 40 hexadecimal digits of the SHA-256 of the upstream's dist URL.
func tokenOf(reference, distURL string) string { return tokenOr(reference, distURL) }

// versionSegment is the segment of a remote archive's address that names its version (R-COMPOSER-006, Q-COMPOSER-55): the version as
// the entry writes it where it is a token, else h- and the first 40 hexadecimal digits of its SHA-256 (a branch with a slash in its name).
func versionSegment(v string) string { return tokenOr(v, v) }

// tokenOr is s where it is a token, else h- and the first 40 hexadecimal digits of the SHA-256 of hashed.
func tokenOr(s, hashed string) string {
	if validToken(s) {
		return s
	}
	sum := sha256.Sum256([]byte(hashed))
	return "h-" + hex.EncodeToString(sum[:])[:40]
}

// handleDist is GET and HEAD of `dist/<name>/<version>/<token>.<type>`, a remote version's archive (R-COMPOSER-006, R-COMPOSER-016): a
// remote's is handleRemoteDist, a virtual's handleVirtualDist; a local repository stores none at the path and answers 404.
func (f *Format) handleDist(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	switch rq.Repo.Class {
	case formats.Remote:
		return f.handleRemoteDist(ctx, rq, w)
	case formats.Virtual:
		return f.handleVirtualDist(ctx, rq, w)
	}
	return notFound("archive of a remote repository")
}
