package rpm

import (
	"encoding/json"

	"github.com/guided-traffic/quader/internal/formats/rpm/rows"
)

// KeysSetting is the JSON pointer of rpm.upstreamKeys in a repository document: the field the notice of a remote without keys leads to
// (api-and-ui.md Q-UI-2379), and the setting the connection test offers a key for (Q-RPM-95).
const KeysSetting = keysSetting

// UncheckedRoots are the roots of a remote whose stored repomd.xml.asc a key could check while the remote holds no upstream keys, so
// its metadata rests on TLS though the upstream signs it: the notice on the remote's settings page (api-and-ui.md Q-UI-2379) and the
// comment of its setup snippets (Q-RPM-27620).
// It reads only what the remote's fills stored, never its upstream. The rule is the test's (Q-RPM-94): a signature of version 3
// (openSUSE's, Q-RPM-89), 4 or 6 counts; a packet of another version does not, as no key would make Quader check it. A remote with keys,
// and one whose keys do not read, has none: its keys decide what it stores (R-RPM-017).
//
// config is the repository's document, as the repository model stores it.
func UncheckedRoots(config json.RawMessage, stored []rows.RootSignature) []string {
	member, err := json.Marshal(struct {
		UpstreamKeys string `json:"upstreamKeys"`
	}{SettingsOf(config).UpstreamKeys})
	if err != nil {
		return []string{}
	}
	keys, err := keysOf(member)
	if err != nil || keys.set() {
		return []string{}
	}
	out := []string{}
	for _, s := range stored {
		if checkableSignature(s.Signature) {
			out = append(out, s.Root)
		}
	}
	return out
}
