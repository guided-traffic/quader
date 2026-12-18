package rpm

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/rpm/rows"
)

// TestR_RPM_018_ARemoteWithoutKeysWhoseStoredSignatureAKeyCouldCheckIsNamed holds the rule of the settings page's notice (api-and-ui.md
// Q-UI-2379): the roots whose stored repomd.xml.asc holds a signature a key could check, version 4 or openSUSE's version 3 (Q-RPM-89,
// Leap 15.6's own signature of keys/testdata), of a remote without upstream keys, as the stage Signature decides (Q-RPM-94); a packet
// of a version Quader does not read is none. Microseconds; signatures of under 1 KB.
func TestR_RPM_018_ARemoteWithoutKeysWhoseStoredSignatureAKeyCouldCheckIsNamed(t *testing.T) {
	files := tree(upstreamKey(), newRemotePkg("libfoo", "1.0", "1.el10", "x86_64"))
	signed := files[repoMDPath(remoteRoot)+".asc"]
	leap, err := os.ReadFile(filepath.Join("keys", "testdata", "leap-15.6-repomd.xml.asc"))
	if err != nil {
		t.Fatal(err)
	}
	stored := []rows.RootSignature{
		{Root: "el10/x86_64", Signature: signed},
		{Root: "version-5", Signature: []byte{0x88, 0x01, 0x05}}, // a version Quader does not read: no key would make it check it
		{Root: "broken", Signature: []byte("not a signature")},
		{Root: "distribution/leap/15.6/repo/oss", Signature: leap},
		{Root: "el9/x86_64", Signature: signed},
	}
	config := func(member json.RawMessage) json.RawMessage {
		if member == nil {
			return json.RawMessage(`{}`)
		}
		b, err := json.Marshal(map[string]json.RawMessage{"rpm": member})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	for name, c := range map[string]struct {
		config json.RawMessage
		stored []rows.RootSignature
		want   []string
	}{
		"no keys":               {config(nil), stored, []string{"el10/x86_64", "distribution/leap/15.6/repo/oss", "el9/x86_64"}},
		"empty keys":            {config(json.RawMessage(`{"upstreamKeys":"  "}`)), stored, []string{"el10/x86_64", "distribution/leap/15.6/repo/oss", "el9/x86_64"}},
		"keys":                  {config(keyMember(upstreamKey())), stored, []string{}},
		"keys that do not read": {config(json.RawMessage(`{"upstreamKeys":"-----BEGIN PGP PUBLIC KEY BLOCK-----"}`)), stored, []string{}},
		"nothing stored yet":    {config(nil), nil, []string{}},
		"only another version":  {config(nil), stored[1:3], []string{}},
		"openSUSE's version 3":  {config(nil), stored[3:4], []string{"distribution/leap/15.6/repo/oss"}},
	} {
		if got := UncheckedRoots(c.config, c.stored); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
	if KeysSetting != "/rpm/upstreamKeys" {
		t.Errorf("the keys' setting is %q", KeysSetting)
	}
}
