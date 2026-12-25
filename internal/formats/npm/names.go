package npm

import (
	"encoding/json"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/npm/merge"
	"github.com/guided-traffic/quader/internal/formats/npm/remote"
)

// Who published a version of a local repository is a name of the installation: an answer holds it only for a caller who is told who
// uploaded (formats.Request.Uploaders, signatures.md Q-SIG-2240, Q-NPM-1830). It stands in `_npmUser` of a version and `maintainers` of the
// full document, in the search's hits, in the lookup's publishedBy and in the version's metadata. What an upstream says of its own
// publishers is public and stays for everybody (R-NPM-027), so a virtual repository's document is told apart per version by the note the
// merge left (merge.LocalNames). The rendition key and the validator carry the answer, as they carry the wiki's.

// uploadersPart is the part of a variant, and so of a key and a validator, that tells the two answers apart.
func uploadersPart(rq *formats.Request) string { return "#names=" + wikiBit(rq.Uploaders) }

// readablePublishers takes the merge's note out of the merged document of a virtual repository and, for a caller who is not told who uploaded,
// the names it speaks of. It runs before the endpoint's filter, which lists the publishers of the versions it keeps. A merged document
// without a note that can be read names no publisher to such a caller.
func readablePublishers(rq *formats.Request, p *remote.Parsed) error {
	if rq.Repo.Class != formats.Virtual {
		return nil
	}
	raw, noted := p.Top[merge.LocalNamesKey]
	delete(p.Top, merge.LocalNamesKey)
	if rq.Uploaders {
		return nil
	}
	var names merge.LocalNames
	if !noted || json.Unmarshal(raw, &names) != nil {
		names = merge.LocalNames{Versions: p.Ordered(), Maintainers: true}
	}
	if names.Maintainers {
		delete(p.Top, "maintainers")
	}
	for _, v := range names.Versions {
		entry, ok := p.Versions[v]
		if !ok {
			continue
		}
		var m map[string]json.RawMessage
		if err := json.Unmarshal(entry, &m); err != nil {
			return err
		}
		if _, ok := m["_npmUser"]; !ok {
			continue
		}
		delete(m, "_npmUser")
		out, err := json.Marshal(m)
		if err != nil {
			return err
		}
		p.Versions[v] = out
	}
	return nil
}
