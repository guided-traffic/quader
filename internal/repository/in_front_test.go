package repository

import "testing"

// TestR_REPO_048_WhatAWriterInFrontOfARemotePackageIsTold: the header and the sentence of what an upload's answer and a copy's note say,
// with the remote named only where every pair names one, without a name where the writer reads no virtual repository, and with the way
// back that fits a claimed name and an unclaimed one. Microseconds, no data.
func TestR_REPO_048_WhatAWriterInFrontOfARemotePackageIsTold(t *testing.T) {
	both := InFrontPair{Virtual: "web/all", Remote: "web/remote"}
	cases := map[string]struct {
		f                InFront
		header, sentence string
	}{
		"a claimed name": {
			InFront{Repository: "web/local", Claimed: true, Pairs: []InFrontPair{both}},
			`repository="web/local", claimed, in=("web/all";remote="web/remote")`,
			"With this version the package comes from web/local in web/all, no longer from web/remote. " +
				"To undo it, delete the version and remove the claim of its name in the repository's settings, under Names.",
		},
		"an unclaimed name": {
			InFront{Repository: "web/local", Pairs: []InFrontPair{both, {Virtual: "web/more", Remote: "web/remote"}}},
			`repository="web/local", in=("web/all";remote="web/remote" "web/more";remote="web/remote")`,
			"With this version the package comes from web/local first in web/all, web/more, before web/remote. To undo it, delete the version.",
		},
		"a remote repository the writer does not read": {
			InFront{Repository: "web/local", Claimed: true, Pairs: []InFrontPair{both, {Virtual: "web/more"}}},
			`repository="web/local", claimed, in=("web/all";remote="web/remote" "web/more")`,
			"With this version the package comes from web/local in web/all, web/more, no longer from a remote repository. " +
				"To undo it, delete the version and remove the claim of its name in the repository's settings, under Names.",
		},
		"no virtual repository the writer reads": {
			InFront{Repository: "web/local", Claimed: true},
			`repository="web/local", claimed, in=()`,
			"With this version the package comes from web/local in virtual repositories you cannot open, no longer from a remote repository. " +
				"To undo it, delete the version and remove the claim of its name in the repository's settings, under Names.",
		},
		"more than are named": {
			InFront{Repository: "web/local", Pairs: []InFrontPair{both}, More: true},
			`repository="web/local", in=("web/all";remote="web/remote"), more`,
			"With this version the package comes from web/local first in web/all and more, before a remote repository. To undo it, delete the version.",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := tc.f.Header(); got != tc.header {
				t.Errorf("header\n got %s\nwant %s", got, tc.header)
			}
			if got := tc.f.Sentence(); got != tc.sentence {
				t.Errorf("sentence\n got %s\nwant %s", got, tc.sentence)
			}
		})
	}
}
