package terraform

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// listsOf are an upstream's version lists of the entries, a module's and a provider's.
func listsOf(entries ...string) (module, provider []byte) {
	list := strings.Join(entries, ",")
	return []byte(`{"modules":[{"versions":[` + list + `]}]}`), []byte(`{"versions":[` + list + `]}`)
}

// providerListed are the versions parseUpstreamVersions reads.
func providerListed(doc []byte) ([]string, error) {
	vs, err := parseUpstreamVersions(doc)
	var out []string
	for _, v := range vs {
		out = append(out, v.Version)
	}
	return out, err
}

// refusedBy holds err to the 502 of a document one of Quader's bounds refused: the bound's mark, which a failed download names (R-CUR-034).
func refusedBy(t *testing.T, what string, err error, want errs.Bound) {
	t.Helper()
	e, _ := errs.As(err)
	if e == nil || e.Kind != errs.UpstreamFailed || e.Code != errs.CodeUpstreamFailed || !strings.HasPrefix(e.Detail, "Quader does not read ") {
		t.Fatalf("%s: %v, want 502 upstream_failed in Quader's name", what, err)
	}
	if b, ok := errs.BoundOf(err); !ok || b != want {
		t.Errorf("%s: the bound %+v (%t), want %+v", what, b, ok, want)
	}
}

// R-TF-016, R-TF-017: a version list of the upstream is counted while it is read: one entry past the bound refuses it, and at the bound each
// version is read once, in the upstream's order. The bound is lowered to 10. Unit, under 1 KB, under a millisecond.
func TestR_TF_016_AnUpstreamsVersionListIsCountedWhileItIsRead(t *testing.T) {
	defer func(n int) { maxUpstreamVersions = n }(maxUpstreamVersions)
	maxUpstreamVersions = 10
	entries := []string{`{"version":"2.0.0"}`, `{"version":"v2.0.0"}`, `{"version":"1.0.0"}`, `{"version":"not one"}`, `null`, `{}`, `{"version":"2.0.0"}`}
	want := []string{"2.0.0", "1.0.0"}
	for i := len(entries); i < maxUpstreamVersions; i++ {
		entries, want = append(entries, fmt.Sprintf(`{"version":"3.0.%d"}`, i)), append(want, fmt.Sprintf("3.0.%d", i))
	}
	module, provider := listsOf(entries...)
	for what, got := range map[string]func() ([]string, error){
		"module":   func() ([]string, error) { return parseModuleVersions(module) },
		"provider": func() ([]string, error) { return providerListed(provider) },
	} {
		if vs, err := got(); err != nil || !slices.Equal(vs, want) {
			t.Errorf("a %s's list at the bound: %v %v, want %v", what, vs, err, want)
		}
	}
	module, provider = listsOf(append(entries, `{}`)...)
	over := errs.Bound{Key: errs.BoundUpstreamListEntries, Limit: 10, Value: 11}
	_, err := parseModuleVersions(module)
	refusedBy(t, "a module's list", err, over)
	_, err = parseUpstreamVersions(provider)
	refusedBy(t, "a provider's list", err, over)
}

// R-TF-016, R-TF-017: a module without versions has an empty list, whether the upstream writes null, nothing or an empty list; a document
// without the list the protocol names is no version list. Unit, bytes.
func TestR_TF_017_WhatAnUpstreamWritesForNoVersions(t *testing.T) {
	for _, doc := range []string{
		`{"modules":[]}`, `{"modules":[null]}`, `{"modules":[{}]}`, `{"modules":[{"versions":null}]}`, `{"modules":[{"versions":[]}]}`,
		`{ "id" : 1 , "modules" : [ { "source" : null , "versions" : null } , { "versions" : [ { "version" : "9.0.0" } ] } ] }`,
	} {
		if vs, err := parseModuleVersions([]byte(doc)); err != nil || len(vs) != 0 {
			t.Errorf("%s: %v %v, want no version", doc, vs, err)
		}
	}
	for _, doc := range []string{
		`{}`, `{"modules":null}`, `{"modules":{}}`, `{"modules":[{"versions":{}}]}`, `{"modules":[{"versions":[{"version":1}]}]}`, `{"modules":[]} x`,
		`{"modules":[],"modules":[]}`,
	} {
		if _, err := parseModuleVersions([]byte(doc)); err == nil || !strings.Contains(err.Error(), "did not answer a module's version list") {
			t.Errorf("%s: %v, want the refusal of a broken upstream", doc, err)
		}
	}
	for _, doc := range []string{`{}`, `{"versions":null}`, `{"versions":{}}`, `{"versions":[{"version":1}]}`} {
		if _, err := parseUpstreamVersions([]byte(doc)); err == nil || !strings.Contains(err.Error(), "did not answer a provider version list") {
			t.Errorf("%s: %v, want the refusal of a broken upstream", doc, err)
		}
	}
	if vs, err := parseUpstreamVersions([]byte(`{"versions":[]}`)); err != nil || len(vs) != 0 {
		t.Errorf("an empty provider list: %v %v", vs, err)
	}
}

// R-TF-016, R-ARCH-028: every document of the upstream passes the shared check of its depth and its number of values before anything of
// it is built, and one larger than 16 MiB is refused by its size alone; a failed download names the bound. Unit, bytes: the check is
// shown at its depth, which needs no document of two million values.
func TestR_TF_016_AnUpstreamsDocumentIsCheckedBeforeItIsBuilt(t *testing.T) {
	deep := `"x":` + strings.Repeat("[", 70) + strings.Repeat("]", 70)
	rel := MirrorProvider{Hostname: "registry.example", Provider: Provider{Namespace: "acme", Type: "x"}}.Release("1.0.0")
	for what, read := range map[string]func() error{
		"a module's version list": func() error {
			_, err := parseModuleVersions([]byte(`{` + deep + `,"modules":[]}`))
			return err
		},
		"a provider's version list": func() error {
			_, err := parseUpstreamVersions([]byte(`{` + deep + `,"versions":[]}`))
			return err
		},
		"a download answer": func() error {
			_, err := parseUpstreamDownload([]byte(`{`+deep+`,"os":"linux"}`), nil, rel, "linux", "amd64")
			return err
		},
		"a member's module list":   func() error { _, err := parseList([]byte(`{`+deep+`,"modules":[]}`), false); return err },
		"a member's provider list": func() error { _, err := parseList([]byte(`{`+deep+`,"versions":[]}`), true); return err },
	} {
		e, _ := errs.As(read())
		if e == nil || e.Kind != errs.UpstreamFailed || !strings.Contains(fmt.Sprint(e.Detail, e.Err), "nested deeper than 64 levels") {
			t.Errorf("%s: %v, want 502 for its depth", what, e)
		}
	}
	const size = maxUpstreamDocument + 1
	_, err := remoteAdapter{}.PrepareFill(context.Background(), formats.RemoteContext{}, formats.Path{Path: VersionsDocumentPath(moduleUpstreamPkg)}, "",
		bytes.NewReader(nil), size)
	refusedBy(t, "a document of 16 MiB and a byte", err, errs.Bound{Key: errs.BoundUpstreamDocumentBytes, Limit: maxUpstreamDocument, Value: size})
}

// R-TF-017: a remote's list has each version once, the upstream's entry before the held one, in order. Unit, bytes.
func TestR_TF_017_ARemotesListHasEachVersionOnce(t *testing.T) {
	entry := func(v, src string) listEntry { return listEntry{version: v, raw: []byte(src)} }
	var got []string
	for _, e := range remoteList(moduleUpstreamPkg, []listEntry{
		entry("2.0.0", "upstream"), entry("1.0.0", "upstream"), entry("2.0.0", "again"), entry("1.0.0", "held"), entry("0.9.0", "held"), entry("0.9.0", "again"),
	}, nil) {
		got = append(got, e.version+" "+string(e.raw))
	}
	if want := []string{"2.0.0 upstream", "1.0.0 upstream", "0.9.0 held"}; !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
}
