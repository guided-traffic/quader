package condapkg_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

func contentsOf(t *testing.T, member, value string) error {
	t.Helper()
	ix, err := condapkg.ParseIndex(indexWith(`"`+member+`":`+value), untrusted.Limits{})
	if err != nil {
		t.Fatalf("%s %s: %v", member, value, err)
	}
	return ix.CheckContents()
}

// R-CONDA-005 (Q-CONDA-60790): an upload whose depends, constrains or extra_depends hold an entry that is no match spec, whose purls hold one that
// is no package URL, or whose noarch is written another way is refused with the member and what is wrong with it. Microseconds; strings.
func TestR_CONDA_005_AMemberIsHeldToItsContent(t *testing.T) {
	for _, c := range []struct{ member, value, what string }{
		{"constrains", `[""]`, `"" in constrains of info/index.json is no match spec: it names no package`},
		{"constrains", `["b", " "]`, "it names no package"},
		{"constrains", `[">=1.0"]`, "it does not start with a package name"},
		{"constrains", `["conda-forge::"]`, "it names no package"},
		{"constrains", `["b >="]`, `its version ">="`},
		{"constrains", `["libsigc++ >="]`, `its version ">="`},
		{"constrains", `["b =>1.0"]`, `its version "=>1.0"`},
		{"constrains", `["b >=1.0,"]`, `its version ">=1.0,"`},
		{"constrains", `["b >=1.0 <2"]`, `its version ">=1.0<2"`},
		{"constrains", `["b (>=1.0"]`, `its version "(>=1.0"`},
		{"constrains", `["b 1..0"]`, `its version "1..0"`},
		{"constrains", `["b[build=py_0"]`, "its bracket is not closed"},
		{"constrains", `["b 1.0 or a later one"]`, "more than a name, a version and a build"},
		{"extra_depends", `{"x":["b"],"full":["b >=1", "b >="]}`, `"b >=" in extra_depends ("full") of info/index.json is no match spec`},
		{"purls", `["pkg:pypi/b","b"]`, `"b" in purls of info/index.json is no package URL (pkg:<type>/<name>): it does not start with pkg:`},
		{"purls", `[""]`, "it does not start with pkg:"},
		{"purls", `["https://example.org/b"]`, "it does not start with pkg:"},
		{"purls", `["pkg:pypi"]`, "it has no name"},
		{"purls", `["pkg:pypi/"]`, "it has no name"},
		{"purls", `["pkg:pypi/@1.0?b=c#d"]`, "it has no name"},
		{"purls", `["pkg:/b"]`, "it has no name"},
		{"purls", `["pkg:3d/b"]`, `its type "3d"`},
		{"purls", `["pkg:py pi/b"]`, `its type "py pi"`},
		{"noarch", `"Python"`, `the noarch of info/index.json is "Python", not "python"`},
		{"noarch", `"GENERIC"`, `the noarch of info/index.json is "GENERIC", not "generic"`},
	} {
		wantRefused(t, contentsOf(t, c.member, c.value), c.what)
		if c.member == "constrains" {
			wantRefused(t, contentsOf(t, "depends", c.value), strings.Replace(c.what, "constrains", "depends", 1))
		}
	}
}

// R-CONDA-005 (Q-CONDA-60790): no form that packages of public channels hold is refused, nor one the check does not read whole: a pattern,
// a build expression, a version with "-", what stands in brackets, a channel, a condition or a comment. The entries without a mark are
// conda-forge's of 2026-12-28; a name ends at white space or an operator. Microseconds; strings.
func TestR_CONDA_005_WhatPackagesHoldIsTaken(t *testing.T) {
	specs := []string{
		"b", "imath<3.2.0a0", "statsforecast>=0.5.2", "Pillow *", "Pygments  >=2.15.0", "tqdm <5.0.0,>=4.5.0", "modflow-devtools >=1.7.0,!=1.9.0,<2",
		"spey ==0.2.7", "prettytable 3.9.*", "libstdcxx-ng ==16.2.0=*_10", "redis-py >=4.2.0-rc1,<5.0.0", "r-terra >=1.6-41",
		"__archspec 1.* ^(power10le)$", `__archspec 1.*[build="^(cannonlake|zen4)$"]`, `collier-static >=1.2.10[build_number=">=1"]`,
		"fast-array-utils[extras=[accel, dask, sparse]]",
		// Forms of the grammar, not seen there.
		"b >=1.2, <2", "b >= 1.2", "b (<1.20|>=1.26),!=1.27", "b=1.8=py_0", "b 1.8 py_0", "b >1.12*", "b ~=2026.08*", "b ==2.7.*.*|>=3.6", "b 1!2.0+cu12",
		"libsigc++ >=2.10", "libsigc++", "libsigc++>=2.10,<4", "conda-forge::libsigc++ 2.10 h0_0", "conda-forge::b >=1", "conda-forge/linux-64::b 1.0 py_0", "*", "py*", "^b-.*$", `[name="b"]`, "b >=1; if python >=3.12", "b 3.* # a note",
		"b " + strings.Repeat("1.0|", 80) + "1.0",
	}
	list, err := json.Marshal(specs)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ member, value string }{
		{"depends", string(list)},
		{"depends", `[]`},
		{"constrains", string(list)},
		{"constrains", `[]`},
		{"extra_depends", `{"full":` + string(list) + `,"none":[]}`},
		{"purls", `["pkg:pypi/b","pkg:pypi/b@1.0?source=x#y","PKG:PyPI/b","pkg://npm/@acme/b@1.0","pkg:npm/%40acme/b","pkg:github/acme/b@v1/","pkg:vscode-extension/a/b"]`},
		{"purls", `[]`},
		{"noarch", `"python"`},
		{"noarch", `"generic"`},
		{"noarch", `true`},
		{"noarch", `false`},
		{"noarch", `null`},
		{"noarch", `""`},
	} {
		if err := contentsOf(t, c.member, c.value); err != nil {
			t.Errorf("%s: %v", c.member, err)
		}
	}
}

// R-CONDA-005 (Q-CONDA-109740): an upload's index.json is nested at most 62 levels deep and its run_exports.json 61; one level more is
// refused with the number, and the shard of a record at either bound reads. Microseconds; strings.
func TestR_CONDA_005_ARecordIsNestedAsDeepAsAShardHoldsIt(t *testing.T) {
	object := func(levels int) string {
		return `{"a":` + strings.Repeat("[", levels-1) + "1" + strings.Repeat("]", levels-1) + "}"
	}
	recordOf := func(member, runExports string) condapkg.Record {
		ix, err := condapkg.ParseIndex(indexWith(member), untrusted.Limits{})
		if err != nil {
			t.Fatal(err)
		}
		rec, err := condapkg.Package{Index: ix, RunExports: json.RawMessage(runExports)}.NewRecord(condapkg.Digests{})
		if err != nil {
			t.Fatal(err)
		}
		return rec
	}
	for _, c := range []struct {
		name    string
		bound   int
		written func(levels int) condapkg.Record
	}{
		{"index.json", 62, func(levels int) condapkg.Record { return recordOf(`"a":`+object(levels-1), `{}`) }},
		{"run_exports.json", 61, func(levels int) condapkg.Record { return recordOf(`"a":1`, object(levels)) }},
	} {
		rec := c.written(c.bound)
		if err := condapkg.CheckStored(rec.JSON()); err != nil {
			t.Errorf("%s of %d levels: %v", c.name, c.bound, err)
		}
		raw, err := repodata.EncodeRecord(rec)
		if err != nil {
			t.Fatal(err)
		}
		body, _, err := repodata.WriteShard(repodata.Shard{Conda: []repodata.ShardRecord{{File: "a-1.0-0.conda", Raw: raw}}})
		if err != nil {
			t.Fatal(err)
		}
		if s, err := repodata.ReadShard(t.Context(), body, untrusted.Limits{}); err != nil || len(s.Conda) != 1 {
			t.Errorf("the shard of %s of %d levels lists %d files: %v", c.name, c.bound, len(s.Conda), err)
		}
		wantRefused(t, condapkg.CheckStored(c.written(c.bound+1).JSON()), "nested deeper than 62 levels")
	}
}
