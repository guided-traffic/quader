package catalog

import (
	"strings"
	"testing"
)

// refusing is a format that refuses the keys given, for the reason given.
func refusing(id, reason string, keys ...string) Entry {
	e := valid(id)
	e.RefusedKeys, e.RefusedKeysReason = keys, reason
	return e
}

// R-REPO-002, Q-CONDA-18: a format names the repository keys its clients read as a part of its protocol, with the reason; Register
// refuses an entry that is no key, a key twice, keys without a reason or a reason without keys, and an upstream preset whose id is one.
func TestR_REPO_002_AFormatRefusesTheKeysItsClientsRead(t *testing.T) {
	r := NewRegistry()
	r.Register(refusing("subdirs", "conda reads it as a subdir", "noarch", "linux-64"))
	e, _ := r.Lookup("subdirs")
	if why, ok := e.RefusesKey("linux-64"); !ok || why != "conda reads it as a subdir" {
		t.Fatalf("a refused key: %q %v", why, ok)
	}
	if _, ok := e.RefusesKey("conda-local"); ok {
		t.Fatal("a valid key is refused")
	}
	if _, ok := valid("other").RefusesKey("noarch"); ok {
		t.Fatal("a format that refuses nothing refuses a key")
	}
	withPreset := refusing("presetkey", "a subdir", "noarch")
	withPreset.Classes = []Class{Local, Remote}
	withPreset.UpstreamPresets = []UpstreamPreset{preset("noarch", "https://a.example.com/", true)}
	for name, bad := range map[string]Entry{
		"an entry that is no key":  refusing("nokey", "a subdir", "Linux-64"),
		"an empty entry":           refusing("empty", "a subdir", ""),
		"a key twice":              refusing("twice", "a subdir", "noarch", "noarch"),
		"keys without a reason":    refusing("noreason", "", "noarch"),
		"a reason without keys":    refusing("nokeys", "a subdir"),
		"a preset's id it refuses": withPreset,
	} {
		t.Run("Register panics on "+name, func(t *testing.T) {
			defer func() {
				if msg, _ := recover().(string); !strings.Contains(msg, "refuse") {
					t.Fatalf("no panic of the rule: %q", msg)
				}
			}()
			NewRegistry().Register(bad)
		})
	}
}
