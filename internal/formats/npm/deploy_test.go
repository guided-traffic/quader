package npm

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/repository"
)

// deployTarball builds a package tarball of the given entries, in order, each a regular file: a few hundred bytes.
func deployTarball(t *testing.T, entries ...[2]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	for _, e := range entries {
		if err := tw.WriteHeader(&tar.Header{Name: e[0], Mode: 0o644, Size: int64(len(e[1])), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		_, _ = tw.Write([]byte(e[1]))
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// TestR_NPM_036_ADeployReadsThePublishFromTheTarball: a tarball deployed through /files/ is read as npm publish reads one
// (readDeploy): the name and the version come from its package.json, which is normalized as npm normalizes what it publishes and
// stripped of what only a client sets, the dist-tag is the request's, the path must be the tarball's canonical path (400
// npm_deploy_path naming it), and every rule of a publish without a request body refuses with the publish's own code.
func TestR_NPM_036_ADeployReadsThePublishFromTheTarball(t *testing.T) {
	ctx := context.Background()
	cfg := defaultReplica().cfg.Publish
	pkgJSON := func(body string) [2]string { return [2]string{"package/package.json", body} }

	t.Run("the package.json names the publish and is its manifest", func(t *testing.T) {
		tgz := deployTarball(t,
			pkgJSON(`{"name":" @acme/ui ","version":"v1.3.0","bin":"cli.js","_npmUser":{"name":"mallory"},"_nodeVersion":"0.1","dependencies":{"left-pad":"^1.0.0"}}`),
			[2]string{"package/cli.js", "#!/usr/bin/env node\n"})
		req, res, err := readDeploy(ctx, &memSpool{b: tgz}, cfg, "next", "@acme/ui/-/ui-1.3.0.tgz")
		if err != nil {
			t.Fatalf("readDeploy: %v", err)
		}
		if req.Name.String() != "@acme/ui" || req.Version.Canonical() != "1.3.0" || req.Tag != "next" {
			t.Fatalf("publish %s@%s tag %s, want @acme/ui@1.3.0 tag next", req.Name, req.Version.Canonical(), req.Tag)
		}
		m := req.Manifest
		if m["name"] != "@acme/ui" || m["version"] != "1.3.0" {
			t.Errorf("manifest names %v@%v, want the normalized @acme/ui@1.3.0", m["name"], m["version"])
		}
		if bin, _ := m["bin"].(map[string]any); bin["ui"] != "cli.js" {
			t.Errorf("bin = %#v, want npm's object form {ui: cli.js}", m["bin"])
		}
		for _, k := range []string{"_npmUser", "_nodeVersion"} {
			if _, ok := m[k]; ok {
				t.Errorf("the manifest keeps %s, which only a publishing client sets", k)
			}
		}
		if res.FileCount != 2 || res.Integrity() == "" {
			t.Errorf("the tarball pass counted %d files, integrity %q", res.FileCount, res.Integrity())
		}
	})

	t.Run("an unscoped package at its canonical path", func(t *testing.T) {
		tgz := deployTarball(t, pkgJSON(`{"name":"left-pad","version":"1.0.0"}`))
		if _, _, err := readDeploy(ctx, &memSpool{b: tgz}, cfg, "latest", "left-pad/-/left-pad-1.0.0.tgz"); err != nil {
			t.Fatalf("readDeploy: %v", err)
		}
	})

	refusals := []struct {
		name, path, tag, code string
		tgz                   []byte
	}{
		{
			"another path names the canonical one", "misc/ui.tgz", "latest", errs.CodeNPMDeployPath,
			deployTarball(t, pkgJSON(`{"name":"@acme/ui","version":"1.3.0"}`)),
		},
		{
			"the path of another version", "@acme/ui/-/ui-1.2.0.tgz", "latest", errs.CodeNPMDeployPath,
			deployTarball(t, pkgJSON(`{"name":"@acme/ui","version":"1.3.0"}`)),
		},
		{
			"a name npm refuses for a new package", "Acme/-/Acme-1.0.0.tgz", "latest", errs.CodeNPMInvalidName,
			deployTarball(t, pkgJSON(`{"name":"Acme","version":"1.0.0"}`)),
		},
		{
			"a version with build metadata", "a/-/a-1.0.0.tgz", "latest", errs.CodeNPMInvalidVersion,
			deployTarball(t, pkgJSON(`{"name":"a","version":"1.0.0+build.7"}`)),
		},
		{
			"no version", "a/-/a-1.0.0.tgz", "latest", errs.CodeNPMInvalidVersion,
			deployTarball(t, pkgJSON(`{"name":"a"}`)),
		},
		{
			"a tag that is a range", "a/-/a-1.0.0.tgz", "1.x", errs.CodeNPMInvalidTag,
			deployTarball(t, pkgJSON(`{"name":"a","version":"1.0.0"}`)),
		},
		{
			"two package.json entries", "a/-/a-1.0.0.tgz", "latest", errs.CodeNPMBadPublish,
			deployTarball(t, pkgJSON(`{"name":"a","version":"1.0.0"}`), pkgJSON(`{"name":"a","version":"1.0.0","scripts":{"postinstall":"x"}}`)),
		},
		{"not a tarball", "a/-/a-1.0.0.tgz", "latest", errs.CodeNPMBadPublish, []byte("plain text, not gzip")},
	}
	for _, c := range refusals {
		t.Run(c.name, func(t *testing.T) {
			_, _, err := readDeploy(ctx, &memSpool{b: c.tgz}, cfg, c.tag, c.path)
			e, ok := errs.As(err)
			if !ok || e.Kind != errs.Invalid || e.Code != c.code {
				t.Fatalf("err = %v, want 400 %s", err, c.code)
			}
			if c.code == errs.CodeNPMDeployPath && e.Extensions["canonicalPath"] != "@acme/ui/-/ui-1.3.0.tgz" {
				t.Errorf("the refusal names %v, want the canonical path @acme/ui/-/ui-1.3.0.tgz", e.Extensions["canonicalPath"])
			}
		})
	}
}

// TestR_NPM_036_ADeployOfAnotherFileIsRefusedBeforeTheBody: a path that cannot hold a package tarball, and a dist-tag npm refuses,
// answer 400 before a byte of the body is read or a decision is asked: the host of this test has no ingestor, and a call to it panics.
func TestR_NPM_036_ADeployOfAnotherFileIsRefusedBeforeTheBody(t *testing.T) {
	f := New()
	for _, c := range []struct{ path, query, code string }{
		{"docs/readme.md", "", errs.CodeNPMDeployPath},
		{"@acme/ui/-/", "", errs.CodeNPMDeployPath},
		{"@acme/ui/-/ui-1.0.0.tgz", "?distTag=v1.2", errs.CodeNPMInvalidTag},
	} {
		t.Run(c.path+c.query, func(t *testing.T) {
			p, err := repository.CleanPath(c.path)
			if err != nil {
				t.Fatal(err)
			}
			rq := &formats.Request{
				Request: httptest.NewRequest("PUT", "http://quader.test/files/it/npm-local/"+c.path+c.query, strings.NewReader("body")),
				Repo:    &repository.Repository{ID: "7", Name: qr("npm-local"), Class: formats.Local, Format: "npm"},
				Path:    p, Host: &fakeHost{authorize: func(*formats.Request, formats.Target) error { panic("decided before the path was refused") }},
			}
			_, err = f.RawDeploy(context.Background(), rq, formats.Digests{})
			if e, ok := errs.As(err); !ok || e.Kind != errs.Invalid || e.Code != c.code {
				t.Fatalf("err = %v, want 400 %s", err, c.code)
			}
		})
	}
}
