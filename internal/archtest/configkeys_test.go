package archtest

import (
	"strings"
	"testing"
)

// R-HA-029 (Q-HA-77060): every key of a configuration is read by the binary that loads it. The fixture has one key of each kind the
// check tells apart; the current tree shares the typed load of the module with the other checks of the package.
func TestR_HA_029_EveryKeyIsReadByTheBinaryThatLoadsIt(t *testing.T) {
	fixture, err := LoadTyped(fixtureDir(t, "configkeys"))
	if err != nil {
		t.Fatal(err)
	}
	t.Run("the fixture", func(t *testing.T) {
		trees := []configTree{
			{root: "Config", binary: "cmd/quader", except: map[string]string{
				"validated": "the validation is its effect", "read": "a key that is read after all",
			}},
			{root: "BastionConfig", binary: "cmd/quader-bastion"},
		}
		vs := CheckConfigKeysRead("example.test/fix", fixture, trees)
		var got []string
		for _, v := range vs {
			if v.Rule != configKeysRule {
				t.Errorf("violation %s", v)
			}
			got = append(got, strings.TrimPrefix(v.From, "internal/config.")+" "+v.To)
		}
		want := []string{
			"BastionConfig log.override", "BastionConfig mapped.unused", "BastionConfig same.unused",
			"Config defaulted", "Config list[].note", "Config not_called", "Config read", "Config unread", "Config written",
		}
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("violations:\n%s\nwant:\n%s", strings.Join(Strings(vs), "\n"), strings.Join(want, "\n"))
		}
	})
	t.Run("the fixture without its exceptions names the key only the validation reads", func(t *testing.T) {
		vs := Strings(CheckConfigKeysRead("example.test/fix", fixture, []configTree{{root: "Config", binary: "cmd/quader"}}))
		if !strings.Contains(strings.Join(vs, "\n"), "-> validated:") {
			t.Errorf("violations:\n%s\nwant validated among them", strings.Join(vs, "\n"))
		}
	})
	t.Run("the current tree", func(t *testing.T) {
		module, pkgs := realTyped(t)
		wantClean(t, CheckConfigKeysRead(module, pkgs, ConfigTrees()))
	})
}
