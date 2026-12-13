//go:build integration

package golocal

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

// TestR_GO_008_WhatALocalRepositoryServes: a module of a release, a pre-release and a pseudo-version lists the first two, oldest first,
// and @latest is the release; of a module of pseudo-versions alone @latest is the highest of them; .info names the version and the time
// of its publish; the list answers its ETag with 304 and moves with a publish; a zip answers its ETag with 304 (R-GO-008). One
// installation, about fifteen requests of zips below 600 bytes.
func TestR_GO_008_WhatALocalRepositoryServes(t *testing.T) {
	e := newEnv(t)
	const lib, tip = "git.example.com/acme/lib", "git.example.com/acme/tip"
	const pseudo = "v1.0.1-0.20261213101500-0123456789ab"
	start := time.Now().Add(-time.Minute)
	for _, v := range []string{"v1.1.0-rc.1", "v1.0.0", pseudo} {
		if a := e.put(e.tokA, lib, v, module(t, lib, v, v)); a.Status != http.StatusCreated {
			t.Fatalf("the publish of %s: %d %s", v, a.Status, a.Body)
		}
	}
	for _, v := range []string{"v0.0.0-20261212101500-0123456789ab", "v0.0.0-20261213101500-abcdef012345"} {
		if a := e.put(e.tokA, tip, v, module(t, tip, v, v)); a.Status != http.StatusCreated {
			t.Fatalf("the publish of %s: %d %s", v, a.Status, a.Body)
		}
	}

	list := e.get(e.tokC, lib+"/@v/list")
	if list.Status != http.StatusOK || string(list.Body) != "v1.0.0\nv1.1.0-rc.1\n" || list.Header.Get("ETag") == "" {
		t.Fatalf("the list: %d %q, ETag %q", list.Status, list.Body, list.Header.Get("ETag"))
	}
	if a := e.get(e.tokC, lib+"/@v/list", "If-None-Match", list.Header.Get("ETag")); a.Status != http.StatusNotModified {
		t.Fatalf("If-None-Match of the list: %d", a.Status)
	}

	info := func(p string) (string, time.Time) {
		t.Helper()
		a := e.get(e.tokC, p)
		var b struct {
			Version string
			Time    time.Time
		}
		if a.Status != http.StatusOK || a.Header.Get("Content-Type") != "application/json" || json.Unmarshal(a.Body, &b) != nil {
			t.Fatalf("%s: %d %s (%s)", p, a.Status, a.Body, a.Header.Get("Content-Type"))
		}
		return b.Version, b.Time
	}
	if v, _ := info(lib + "/@latest"); v != "v1.0.0" {
		t.Errorf("@latest of %s is %s", lib, v)
	}
	if v, _ := info(tip + "/@latest"); v != "v0.0.0-20261213101500-abcdef012345" {
		t.Errorf("@latest of %s is %s", tip, v)
	}
	if v, at := info(lib + "/@v/" + pseudo + ".info"); v != pseudo || at.Before(start) || at.After(time.Now().Add(time.Minute)) {
		t.Errorf(".info of the pseudo-version: %s %s", v, at)
	}

	z := e.get(e.tokC, lib+"/@v/v1.0.0.zip")
	if a := e.get(e.tokC, lib+"/@v/v1.0.0.zip", "If-None-Match", z.Header.Get("ETag")); z.Status != http.StatusOK || a.Status != http.StatusNotModified {
		t.Fatalf("If-None-Match of a zip: %d then %d", z.Status, a.Status)
	}

	if a := e.put(e.tokA, lib, "v1.1.0", module(t, lib, "v1.1.0", "new")); a.Status != http.StatusCreated {
		t.Fatalf("the publish of v1.1.0: %d %s", a.Status, a.Body)
	}
	a := e.get(e.tokC, lib+"/@v/list", "If-None-Match", list.Header.Get("ETag"))
	if a.Status != http.StatusOK || string(a.Body) != "v1.0.0\nv1.1.0-rc.1\nv1.1.0\n" {
		t.Fatalf("the list after a publish: %d %q", a.Status, a.Body)
	}
}
