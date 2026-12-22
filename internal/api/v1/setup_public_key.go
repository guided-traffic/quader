package v1

import (
	"context"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/repokeys"
)

// publicKeyField is the name a template or a guide section reads the repository's primary public key by (formats/hex.md R-HEX-022:
// rebar3's repo_public_key); only a format whose text names it has the key read.
const publicKeyField = ".PublicKey"

// readsPublicKey reports whether a template or a guide section of the format names [publicKeyField].
func readsPublicKey(templates []formats.SetupTemplate, guide []formats.GuideSection) bool {
	for _, t := range templates {
		if strings.Contains(t.Template, publicKeyField) {
			return true
		}
	}
	for _, g := range guide {
		if strings.Contains(g.Markdown, publicKeyField) {
			return true
		}
	}
	return false
}

// setupPublicKey is the PEM of the repository's primary signing key for a format whose snippets or guide name it, "" for every other
// format, without the custody, for a repository without a primary key and when the list fails: the snippet then shows its example in
// the key's place. The caller reads the repository; the public key is what its key route serves to such a caller (R-REPO-080).
func (s *Server) setupPublicKey(ctx context.Context, templates []formats.SetupTemplate, guide []formats.GuideSection, repoID int64) string {
	if s.o.SigningKeys == nil || !readsPublicKey(templates, guide) {
		return ""
	}
	l, err := s.o.SigningKeys.List(ctx, repoID)
	if err != nil {
		return ""
	}
	for _, k := range l.Keys {
		if k.State == repokeys.StatePrimary {
			return k.PublicKey
		}
	}
	return ""
}
