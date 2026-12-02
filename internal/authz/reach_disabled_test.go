package authz

import "testing"

// R-BAS-012, R-REPO-004: the reach a Bastion keeps its answers on reads no disabled repository. A disabled repository is none with the
// 404 its protocol routes answer, for an administrator too, and a virtual repository over a disabled member is not full, as a whole
// and for a package, so a Bastion serves nothing that came from it without asking the main installation again, also while the main
// installation is unreachable. Unit tier, milliseconds, no data.
func TestR_BAS_012_ADisabledRepositoryReachesNobody(t *testing.T) {
	f := newFixture().
		repo("npm-a", "local", "npm", "").
		repo("npm-off", "local", "npm", `{"disabled":true}`).
		repo("npm-v", "virtual", "npm", `{"virtual":{"members":["npm-a","npm-off"]}}`).
		repo("npm-va", "virtual", "npm", `{"virtual":{"members":["npm-a"]}}`)
	f.bind(RoleAdmin, idOps)
	e := newTestEngine(t, f, nil)
	keys := []string{"npm-a", "npm-off", "npm-v", "npm-va"}
	idx, err := e.Begin(t.Context(), adminSub, qrs(keys)...)
	if err != nil {
		t.Fatal(err)
	}
	got, err := e.ReachOn(t.Context(), idx, adminSub, qrs(keys))
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]Reach{"npm-a": ReachFull, "npm-va": ReachFull, "npm-off": ReachNone, "npm-v": ReachPartial} {
		if got[qr(key)].Reach != want {
			t.Errorf("%s: reach %v, want %v", key, got[qr(key)].Reach, want)
		}
	}
	if d := got[qr("npm-off")].Denial; d != DenyHidden {
		t.Errorf("the disabled repository's refusal is %v, want the 404", d)
	}
	pkgs, err := e.PackageReachOn(t.Context(), idx, adminSub, qr("npm-v"), []string{"left-pad"})
	if err != nil {
		t.Fatal(err)
	}
	if pkgs["left-pad"] != ReachPartial {
		t.Errorf("a package of the virtual repository over a disabled member is %v, want partial", pkgs["left-pad"])
	}
}
