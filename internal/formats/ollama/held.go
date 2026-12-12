package ollama

import (
	"context"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// What a remote holds of a name (formats/ollama.md R-OLL-016, repositories-and-proxy.md Q-REPO-494). No Ollama registry lists a name's
// tags: registry.ollama.ai and the Hub answer tags/list with 404. The tags a remote knows are the tag documents it stored, each with the
// manifest's row its fill recorded, and they stay the remote's whether or not the upstream still has them. The catalogue answers them as
// a name's versions, and a manifest by digest under rules that narrow the tags is delivered while a held tag names it.
//
//	remote_cache_entries "<name>/_tags/<tag>" ──join── ollama_manifests (digest, content size) ─▶ rows.HeldTag

// maxHeld bounds the tags of one name a read of what a remote holds returns: a model has a few dozen quantisations and sizes, a remote
// that holds more than this many of one name answers its most recently fetched.
const maxHeld = 1000

// heldVersions are the facts of the tags a remote holds of a name, by tag: the manifest's digest and the size of what it names.
func heldVersions(ctx context.Context, st RemoteStore, repoID int64, name string) (map[string]discover.VersionFacts, error) {
	held, err := st.HeldTags(ctx, repoID, name, maxHeld)
	if err != nil {
		return nil, err
	}
	out := make(map[string]discover.VersionFacts, len(held))
	for _, h := range held {
		out[h.Tag] = discover.VersionFacts{Version: h.Tag, Size: h.ContentSize, Digest: DigestText(h.Digest)}
	}
	return out, nil
}

// sortedVersions lists the facts newest first by the format's order of tags (view.go Compare), as the catalogue answers versions.
func sortedVersions(facts map[string]discover.VersionFacts) []discover.VersionFacts {
	out := make([]discover.VersionFacts, 0, len(facts))
	for _, v := range facts {
		out = append(out, v)
	}
	slices.SortFunc(out, func(a, b discover.VersionFacts) int { return strings.Compare(b.Version, a.Version) })
	return out
}
