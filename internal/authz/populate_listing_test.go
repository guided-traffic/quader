package authz

import "testing"

// listingFixture is two Conda remotes: conda-forge fills on read, conda-frozen on deploy. The developers read the names acme-* of both;
// the CI service account reads every name of conda-forge.
func listingFixture() *fixture {
	f := newFixture().
		repo("conda-forge", "remote", "conda", `{"remote":{"cacheFillAction":"read"}}`).
		repo("conda-frozen", "remote", "conda", `{"remote":{"cacheFillAction":"deploy"}}`)
	f.policy(policyDef{name: "acme", selectors: []string{"conda-forge", "conda-frozen"}, pkgInc: []string{"acme-*"}, entries: map[string][]string{idDevs: {"read"}}})
	f.policy(policyDef{name: "whole", selectors: []string{"conda-forge"}, entries: map[string][]string{idBot: {"read"}}})
	return f
}

// TestR_AUTHZ_008_AFillOfADocumentOfEveryNameIsDecidedForTheCallerAnywhereInTheRepository: the decision per caller of the populate check
// of a Conda remote's subdir index, a path in no package (formats/conda.md R-CONDA-015, Q-CONDA-68). At the index's path only a caller
// who reads every name may fill it; asked anywhere in the repository (the repository-level coordinate the host asks for a request made by
// formats.Request.WithRepositoryFill), a caller whose grant names packages fills it too, and every other rule of the check still refuses:
// the session cookie, a cacheFillAction the caller lacks, a caller with no read of the repository. A package file stays decided on its
// name. Microseconds, an index of two repositories.
func TestR_AUTHZ_008_AFillOfADocumentOfEveryNameIsDecidedForTheCallerAnywhereInTheRepository(t *testing.T) {
	e := newTestEngine(t, listingFixture(), nil)
	idx, err := e.Begin(t.Context(), bobSub)
	if err != nil {
		t.Fatal(err)
	}
	index := func(repo string) Coordinate {
		return Coordinate{Repository: qr(repo), Kind: KindMetadata, Path: "noarch/repodata_shards.msgpack.zst", Actions: []Action{Read}}
	}
	anywhere := func(repo string) Coordinate {
		return Coordinate{Repository: qr(repo), Kind: KindMetadata, Actions: []Action{Read}}
	}
	file := func(name string) Coordinate {
		return read("conda-forge", name, "noarch/"+name+"-1.0-py_0.conda")
	}
	cases := []struct {
		name    string
		sub     Subject
		c       Coordinate
		want    Outcome
		reason  string
		missing Action
	}{
		{"a caller who reads every name fills the index at its path", bearer(botSub), index("conda-forge"), Allow, ReasonAllowGrant, ""},
		{"a caller whose grant names packages does not at the index's path", bearer(bobSub), index("conda-forge"), DenyHidden, ReasonNoGrant, Read},
		{"the same caller fills it anywhere in the repository", bearer(bobSub), anywhere("conda-forge"), Allow, ReasonAllowGrant, ""},
		{"the same caller with the session cookie does not", session(bobSub), anywhere("conda-forge"), DenyVisible, ReasonPopulate, ""},
		{"the same caller without deploy does not fill a remote that fills on deploy", bearer(bobSub), anywhere("conda-frozen"), DenyVisible, ReasonPopulate, Deploy},
		{"a caller with no read of the repository gets the read's refusal", bearer(carolSub), anywhere("conda-forge"), DenyHidden, ReasonNoGrant, Read},
		{"a file of a name the caller reads is decided on its name", bearer(bobSub), file("acme-hello"), Allow, ReasonAllowGrant, ""},
		{"a file of another name is refused", bearer(bobSub), file("other"), DenyHidden, ReasonNoGrant, Read},
	}
	for _, tc := range cases {
		t.Run("R-AUTHZ-008 "+tc.name, func(t *testing.T) {
			d := e.MayPopulateOn(t.Context(), idx, tc.sub, tc.c)
			if d.Outcome != tc.want || d.Reason != tc.reason || (tc.missing != "" && d.Missing != tc.missing) {
				t.Fatalf("decision %+v, want outcome %d reason %q missing %q", d, tc.want, tc.reason, tc.missing)
			}
		})
	}
}
