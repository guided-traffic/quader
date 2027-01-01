package condapkg_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
)

// TestR_CONDA_005_TheFactsOfAboutJSON: the facts of about.json the screens show, as conda-build writes them; a member that is no string,
// a link that is no absolute http or https URL and an empty value are none; a summary past its bound is cut at a character boundary.
// Literals, microseconds.
func TestR_CONDA_005_TheFactsOfAboutJSON(t *testing.T) {
	raw := json.RawMessage(`{"summary":" Render rich text ","description":"Rich is a library.","license":"MIT","home":"https://github.com/Textualize/rich",
		"dev_url":"javascript:alert(1)","doc_url":"https://rich.readthedocs.io","channels":["conda-forge"],"keywords":["x"]}`)
	want := condapkg.About{
		Summary: "Render rich text", Description: "Rich is a library.", License: "MIT", Home: "https://github.com/Textualize/rich",
		Documentation: "https://rich.readthedocs.io",
	}
	if got := condapkg.ParseAbout(raw); got != want {
		t.Errorf("%+v, want %+v", got, want)
	}
	for _, none := range []string{``, `[]`, `{"summary":1,"home":"//host/x","dev_url":"/relative","doc_url":""}`} {
		if got := condapkg.ParseAbout(json.RawMessage(none)); !got.Empty() {
			t.Errorf("%s: %+v", none, got)
		}
	}
	long, _ := json.Marshal(map[string]string{"summary": strings.Repeat("ü", condapkg.MaxSummaryBytes)})
	if got := condapkg.ParseAbout(long).Summary; len(got) != condapkg.MaxSummaryBytes || !strings.HasSuffix(got, "ü") {
		t.Errorf("a long summary is cut to %d bytes", len(got))
	}
}

// TestR_CONDA_023_AnEntryOfDependsIsItsNameVersionAndBuild: an entry of depends as conda-build and rattler-build write it: a name alone,
// with a version spec, with a build; a spec of several words joined by its operators and commas; no name. Literals, microseconds.
func TestR_CONDA_023_AnEntryOfDependsIsItsNameVersionAndBuild(t *testing.T) {
	for in, want := range map[string]condapkg.Depend{
		"pip":                       {Name: "pip"},
		"python >=3.10,<3.11.0a0":   {Name: "python", Version: ">=3.10,<3.11.0a0"},
		"python 3.10.* *_cpython":   {Name: "python", Version: "3.10.*", Build: "*_cpython"},
		"numpy >=1.21, <3":          {Name: "numpy", Version: ">=1.21,<3"},
		"libgcc-ng >= 12":           {Name: "libgcc-ng", Version: ">=12"},
		"openssl 1.1.1* | 3.*":      {Name: "openssl", Version: "1.1.1*|3.*"},
		"zope.interface 5.4 py39_0": {Name: "zope.interface", Version: "5.4", Build: "py39_0"},
		"__glibc >=2.17":            {Name: "__glibc", Version: ">=2.17"},
		"numpy=1.26":                {Name: "numpy", Version: "=1.26"},
		"  r-base   4.5.*  ":        {Name: "r-base", Version: "4.5.*"},
		"libsigc++ >=2.10":          {Name: "libsigc++", Version: ">=2.10"},
		"libsigc++>=2.10,<4":        {Name: "libsigc++", Version: ">=2.10,<4"},
		"b[version='>=1']":          {Name: "b", Version: "[version='>=1']"},
	} {
		got, ok := condapkg.ParseDepend(in)
		if !ok || got != want {
			t.Errorf("%q: %+v %v, want %+v", in, got, ok, want)
		}
	}
	for _, bad := range []string{"", "   ", ">=1.2", "*", "^b-.*$"} {
		if _, ok := condapkg.ParseDepend(bad); ok {
			t.Errorf("%q is an entry", bad)
		}
	}
}
