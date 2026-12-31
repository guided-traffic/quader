package gomod

import (
	"archive/zip"
	"bytes"
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/go/modpath"
	"github.com/guided-traffic/quader/internal/formats/go/modzip"
	"github.com/guided-traffic/quader/internal/formats/go/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

func newHost() *formattest.Host { return formattest.NewHost(New(), hostOptions()) }

// TestR_GO_006_AZipAtAnotherPathIsNamedItsOwn: a deploy through /files/ to a path that is no module zip's answers 400 with the path the
// zip's first entry names, of a module path of one part and of several. Milliseconds; zips below 300 bytes.
func TestR_GO_006_AZipAtAnotherPathIsNamedItsOwn(t *testing.T) {
	for first, want := range map[string]string{
		"example.com@v1.0.0/go.mod":              "example.com/@v/v1.0.0.zip",
		"git.example.com/acme/Lib@v1.0.0/go.mod": "git.example.com/acme/!lib/@v/v1.0.0.zip",
		"git.example.com/acme/lib/go.mod":        "",
	} {
		module, v, ok, _ := prefixOf(context.Background(), formattest.Spool(zipOf(zipEntry{name: first})), New().limits())
		got := ""
		if ok {
			got, _ = ZipPath(module, v)
		}
		if got != want {
			t.Errorf("a zip of %s belongs at %q, want %q", first, got, want)
		}
	}
}

// TestR_GO_006_AZipOfManyFilesAtAnotherPathIsNamedItsOwn: a deploy through /files/ to a path that is no module zip's reads the zip within
// the format's bounds, not the 10,000 entries of R-ARCH-028, so the refusal names the path where it belongs. A zip of 10,001 empty files,
// 1.4 MB.
func TestR_GO_006_AZipOfManyFilesAtAnotherPathIsNamedItsOwn(t *testing.T) {
	const mod, v = "git.example.com/acme/lib", "v1.0.0"
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for i := range untrusted.DefaultLimits().Entries + 1 {
		if _, err := zw.CreateRaw(&zip.FileHeader{Name: mod + "@" + v + "/f" + strconv.Itoa(i)}); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	module, version, ok, _ := prefixOf(context.Background(), formattest.Spool(b.Bytes()), New().limits())
	if !ok || module != mod || version != v {
		t.Errorf("the zip's prefix names %q %q, %v; want %s %s", module, version, ok, mod, v)
	}
}

// TestR_GO_006_WhatTheGoCommandLeavesOutIsLeftOutOfThePublish: a zip with folder entries, another module's folder and a vendored package
// is stored as the go command zips the same tree: the kept files below the prefix, no folder entry; the answer names what was left out,
// and the version's h1: is the stored zip's (R-GO-005, R-GO-006, Q-GO-23). Milliseconds; a zip of under a kilobyte.
func TestR_GO_006_WhatTheGoCommandLeavesOutIsLeftOutOfThePublish(t *testing.T) {
	const mod, v = "git.example.com/acme/lib", "v1.0.0"
	p := mod + "@" + v + "/"
	h := newHost()
	r, err := put(h, mod, v, zipOf(
		zipEntry{name: p}, zipEntry{name: p + "go.mod", body: "module " + mod + "\n\ngo 1.24\n"},
		zipEntry{name: p + "lib.go", body: "package lib\n"},
		zipEntry{name: p + "tools/"}, zipEntry{name: p + "tools/go.mod", body: "module " + mod + "/tools\n"},
		zipEntry{name: p + "tools/tool.go", body: "package tools\n"},
		zipEntry{name: p + "vendor/modules.txt", body: "# example.com/dep v1.0.0\n"},
		zipEntry{name: p + "vendor/example.com/dep/dep.go", body: "package dep\n"},
	))
	if err != nil {
		t.Fatal(err)
	}
	if r.Code != http.StatusCreated || !strings.HasPrefix(r.Body.String(), mod+" "+v+" published; left out: ") {
		t.Fatalf("publish: %d %q", r.Code, r.Body.String())
	}
	for _, f := range []string{"tools", "vendor"} {
		if !strings.Contains(r.Body.String(), f) {
			t.Errorf("the answer %q does not name %s", r.Body.String(), f)
		}
	}
	zp, _ := ZipPath(mod, v)
	got, err := h.Serve(context.Background(), http.MethodGet, zp, nil, false)
	if err != nil || got.Code != http.StatusOK {
		t.Fatalf("GET the zip: %v %d", err, got.Code)
	}
	stored := got.Body.Bytes()
	zr, err := zip.NewReader(bytes.NewReader(stored), int64(len(stored)))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	if want := []string{p + "go.mod", p + "lib.go"}; !slices.Equal(names, want) {
		t.Errorf("the stored zip holds %q, want %q", names, want)
	}
	m, err := modzip.Read(context.Background(), bytes.NewReader(stored), int64(len(stored)), mod, v, untrusted.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	row, _, _ := twinOf(h).Version(context.Background(), nil, 1, mod, v)
	if row.ZipHash != m.ZipHash || row.ModHash != m.ModHash {
		t.Errorf("the version's hashes %s %s are not the stored zip's %s %s", row.ZipHash, row.ModHash, m.ZipHash, m.ModHash)
	}
	if pub := twinOf(h).published; len(pub) != 1 || len(pub[0].LeftOut) == 0 {
		t.Errorf("package.published: %+v", pub)
	}
}

// TestR_GO_006_ThePublishsLineNamesThreeOfWhatItLeftOutAndCountsTheRest: the answer stays one short line however many folders a zip holds
// that the go command leaves out (Q-GO-34070). Microseconds; no zip.
func TestR_GO_006_ThePublishsLineNamesThreeOfWhatItLeftOutAndCountsTheRest(t *testing.T) {
	folders := []string{"tools", "vendor/a", "vendor/b", "vendor/c", "vendor/d"}
	for n, want := range map[int]string{
		0: "",
		3: "; left out: tools, vendor/a, vendor/b",
		4: "; left out: tools, vendor/a, vendor/b and 1 more",
		5: "; left out: tools, vendor/a, vendor/b and 2 more",
	} {
		o := outcome{module: "example.com/m", version: "v1.2.0", leftOut: folders[:n]}
		if got := o.line(); got != "example.com/m v1.2.0 published"+want+"\n" {
			t.Errorf("%d folders left out: %q, want %q", n, got, want)
		}
	}
}

// TestR_GO_006_AToolchainIsNotPublished: the go command takes a toolchain only as the checksum database lists it, and a local repository
// relays none, so a publish of golang.org/toolchain is refused by the PUT and by the deploy through /files/ with the reason and the ways
// that work, before the body is read and with nothing stored. A module whose path only begins alike is published. Milliseconds; zips
// below a kilobyte.
func TestR_GO_006_AToolchainIsNotPublished(t *testing.T) {
	const v = "v0.0.1-go1.27.4.linux-amd64"
	h := newHost()
	body := moduleZip(modpath.Toolchain, v, "go", map[string]string{"src/vendor/example.org/dep/dep.go": "package dep\n"})
	r, err := put(h, modpath.Toolchain, v, body)
	if err != nil {
		t.Fatal(err)
	}
	if r.Code != http.StatusBadRequest || r.Body.String() != "invalid_module: "+toolchainNotPublished {
		t.Errorf("the PUT: %d %q, want 400 invalid_module with the ways that work", r.Code, r.Body.String())
	}
	// The go command prints at most 648 bytes of an answer.
	if n := r.Body.Len(); n > 648 {
		t.Errorf("the refusal has %d bytes", n)
	}
	p, _ := ZipPath(modpath.Toolchain, v)
	rq, err := h.NewRequest(t.Context(), http.MethodPut, p, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New().RawDeploy(t.Context(), rq, formats.Digests{}); !hasCode(err, errs.CodeInvalidModule) {
		t.Errorf("the deploy through /files/: %v, want invalid_module", err)
	}
	if n := h.SpooledBytes(); n != 0 {
		t.Errorf("the refusals spooled %d bytes", n)
	}
	if _, _, ok := h.VersionRows(modpath.Toolchain, v); ok {
		t.Error("a refused toolchain is stored")
	}
	if err := publish(modpath.Toolchain+"s", "v1.0.0")(h); err != nil {
		t.Errorf("a module of a longer path: %v", err)
	}
}

// TestR_GO_007_AVersionIsTakenByItsHashesInEveryState: the rule a publish and its commit apply to a version the repository took before
// (R-GO-007): a live version with the same h1: hashes is a repeat, with other files 409; a trashed version 409; a tombstone takes the
// same files again, also in a zip of other timestamps, and refuses other files naming the removal. The rows are the twin's, written in
// the states the removal of R-GO-009 will write. Milliseconds; zips of a few hundred bytes.
func TestR_GO_007_AVersionIsTakenByItsHashesInEveryState(t *testing.T) {
	const mod, v = "git.example.com/acme/lib", "v1.0.0"
	read := func(data []byte) *incoming {
		m, err := modzip.Read(context.Background(), bytes.NewReader(data), int64(len(data)), mod, v, untrusted.DefaultLimits())
		if err != nil {
			t.Fatal(err)
		}
		return &incoming{m: m}
	}
	held := read(moduleZip(mod, v, "held", nil))
	later := time.Date(2026, 12, 14, 8, 0, 0, 0, time.UTC)
	same := read(zipOfModule(mod, v, "held", later))
	other := read(moduleZip(mod, v, "other", nil))
	for _, c := range []struct {
		state  string
		in     *incoming
		repeat bool
		word   string // a word of the 409's line; "" for none
	}{
		{rows.StateLive, same, true, ""},
		{rows.StateLive, other, false, "never replaced"},
		{rows.StateTrashed, same, false, "trash"},
		{rows.StateDeleted, same, false, ""},
		{rows.StateDeleted, other, false, "deleted"},
	} {
		st := newTwin()
		st.versions[vkey{1, mod, v}] = rows.Version{RepoID: 1, Module: mod, Folded: mod, Version: v, ZipHash: held.m.ZipHash, ModHash: held.m.ModHash, State: c.state}
		repeat, err := c.in.admit(context.Background(), st, nil, 1)
		e, isErr := errs.As(err)
		switch {
		case c.word == "" && err != nil:
			t.Errorf("%s, same files %t: %v", c.state, c.in == same, err)
		case c.word != "" && (!isErr || e.Code != errs.CodeGoVersionExists || !strings.Contains(e.Detail, c.word)):
			t.Errorf("%s, same files %t: %v, want go_version_exists naming %q", c.state, c.in == same, err, c.word)
		case repeat != c.repeat:
			t.Errorf("%s, same files %t: repeat %t, want %t", c.state, c.in == same, repeat, c.repeat)
		}
	}
}

// TestR_GO_008_LatestIsTheHighestReleaseElsePreReleaseElsePseudoVersion: @latest of a local repository (Q-GO-6). Microseconds.
func TestR_GO_008_LatestIsTheHighestReleaseElsePreReleaseElsePseudoVersion(t *testing.T) {
	rows := func(vs ...string) []formats.VersionRow {
		out := make([]formats.VersionRow, len(vs))
		for i, v := range vs {
			out[i] = formats.VersionRow{Version: v}
		}
		return out
	}
	const pseudoLow, pseudoHigh = "v0.0.0-20261213101500-0123456789ab", "v0.0.0-20261213111500-0123456789ab"
	for _, c := range []struct {
		vs   []formats.VersionRow
		want string
	}{
		{rows("v1.0.0", "v1.0.1-0.20261213101500-0123456789ab", "v1.1.0-rc.1"), "v1.0.0"},
		{rows("v1.0.0-rc.1", "v1.1.0-rc.1", pseudoHigh), "v1.1.0-rc.1"},
		{rows(pseudoLow, pseudoHigh), pseudoHigh},
		{rows("v1.0.0", "v2.0.0+incompatible"), "v2.0.0+incompatible"},
	} {
		if got := latest(c.vs).Version; got != c.want {
			t.Errorf("latest of %v = %s, want %s", c.vs, got, c.want)
		}
	}
}

// TestR_ARCH_028_AReplicaWithoutRoomDoesNotCallAZipNoModule: a zip at a path that is not its own is answered with the memory guard's
// refusal when there is no room for its entries, not as a body that is no module zip. Unit, microseconds; a zip below 300 bytes.
func TestR_ARCH_028_AReplicaWithoutRoomDoesNotCallAZipNoModule(t *testing.T) {
	full := formattest.WorkLedger{Refuse: true}
	sp := formattest.Spool(zipOf(zipEntry{name: "example.com@v1.0.0/go.mod"}))
	if module, _, ok, err := prefixOf(full.In(t.Context()), sp, New().limits()); ok || !untrusted.NoRoom(err) {
		t.Errorf("%q, %t, %v, want the guard's refusal", module, ok, err)
	}
}
