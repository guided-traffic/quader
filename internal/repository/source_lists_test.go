package repository

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_TF_017_WhatASourceKeyMayRead: an allow-list of remote.sources names a bucket, a folder, a host or a repository and everything
// below it at whole path segments; an empty list names everything; a name another server could read as another object is on no list
// (formats/terraform.md Q-TF-22290).
func TestR_TF_017_WhatASourceKeyMayRead(t *testing.T) {
	buckets := []string{"acme-modules", "shared/terraform/net"}
	for object, want := range map[string]bool{
		"acme-modules/vpc/1.0.0.tar.gz":           true,
		"acme-modules-old/vpc/1.0.0.tar.gz":       false,
		"shared/terraform/net/1.0.0.zip":          true,
		"shared/terraform/net":                    true,
		"shared/terraform/network/1.0.0.zip":      false,
		"shared/terraform/1.0.0.zip":              false,
		"acme-modules/../payroll/q4.zip":          false,
		"acme-modules/./vpc.zip":                  false,
		"acme-modules//vpc.zip":                   false,
		`acme-modules/..\payroll/q4.zip`:          false,
		"shared/terraform/net/../../state/s.zip":  false,
		"Acme-Modules/vpc/1.0.0.tar.gz":           false,
		"":                                        false,
		"acme-modules/a%2F..%2Fnot-decoded-twice": true,
	} {
		if got := AllowsBucket(buckets, object); got != want {
			t.Errorf("AllowsBucket(%q) = %t, want %t", object, got, want)
		}
		if !AllowsBucket(nil, object) {
			t.Errorf("an empty list refuses %q", object)
		}
	}
	repos := []string{"git.example.com/platform", "git.example.com:2222/net/vpc.git", "[2001:db8::1]:2222", "code.example.com"}
	for _, tc := range []struct {
		host string
		port int
		path string
		want bool
	}{
		{"git.example.com", 22, "/platform/vpc.git", true},
		{"GIT.example.com", 22, "/platform/deep/er/vpc", true},
		{"git.example.com", 22, "/platform-old/vpc.git", false},
		{"git.example.com", 2222, "/platform/vpc.git", false},
		{"git.example.com", 2222, "/net/vpc", true},
		{"git.example.com", 2222, "/net/vpc.git", true},
		{"git.example.com", 2222, "/net/vpc2.git", false},
		{"git.example.com", 22, "/platform/../payroll.git", false},
		{"2001:DB8::1", 2222, "/any/thing.git", true},
		{"2001:db8::1", 22, "/any/thing.git", false},
		{"code.example.com", 22, "/any/thing.git", true},
	} {
		if got := AllowsRepository(repos, tc.host, tc.port, tc.path); got != tc.want {
			t.Errorf("AllowsRepository(%s, %d, %s) = %t, want %t", tc.host, tc.port, tc.path, got, tc.want)
		}
		if !AllowsRepository(nil, tc.host, tc.port, tc.path) {
			t.Errorf("an empty list refuses %s", tc.path)
		}
	}
}

// TestR_TF_017_TheListsOfASourceKeyAreChecked: an entry is stored canonical; a wildcard, an address, a name no bucket has and a host the
// remote pins no key for are refused at the entry (formats/terraform.md Q-TF-22290).
func TestR_TF_017_TheListsOfASourceKeyAreChecked(t *testing.T) {
	k := newSourceKeys(t)
	_, hostKey, _ := strings.Cut(k.knownHost, " ")
	ssh := func(entries string) string {
		return `{"ssh":{"knownHosts":` + strconv.Quote(k.knownHost+"\ncode.example.com "+hostKey) + `,"allowedRepositories":` + entries + `}}`
	}
	d, v := sourcesDoc(t, "tflike", `{"s3":{"allowedBuckets":[" acme-modules/ ","acme-modules","shared/terra form"]},"gcs":{"allowedBuckets":["acme_gcs"]},`+
		strings.TrimPrefix(ssh(`["GIT.example.org:2222/acme/net.git","code.example.com:22/acme/","code.example.com"]`), "{"))
	if err := v.err(); err != nil {
		t.Fatal(err)
	}
	s := settingsOf(t, d).Sources
	for name, got := range map[string][2][]string{
		"S3":  {s.S3.AllowedBuckets, {"acme-modules", "shared/terra form"}},
		"GCS": {s.GCS.AllowedBuckets, {"acme_gcs"}},
		"SSH": {s.SSH.AllowedRepositories, {"git.example.org:2222/acme/net.git", "code.example.com/acme", "code.example.com"}},
	} {
		if !slices.Equal(got[0], got[1]) {
			t.Errorf("%s: %q, want %q", name, got[0], got[1])
		}
	}
	many := `["` + strings.Repeat(`abc","`, maxSourceListEntries) + `abc"]`
	for _, tc := range []struct{ name, sources, pointer, code string }{
		{"a wildcard", `{"s3":{"allowedBuckets":["ok-bucket","acme-*"]}}`, fieldAllowedS3Buckets + "/1", errs.ReasonSyntax.String()},
		{"an address", `{"s3":{"allowedBuckets":["s3://acme-modules"]}}`, fieldAllowedS3Buckets + "/0", errs.ReasonSyntax.String()},
		{"no bucket's name", `{"gcs":{"allowedBuckets":["Acme"]}}`, fieldAllowedGCSBuckets + "/0", errs.ReasonSyntax.String()},
		{"a step up", `{"gcs":{"allowedBuckets":["acme/../x"]}}`, fieldAllowedGCSBuckets + "/0", errs.ReasonSyntax.String()},
		{"an empty entry", `{"gcs":{"allowedBuckets":["  "]}}`, fieldAllowedGCSBuckets + "/0", errs.ReasonSyntax.String()},
		{"too many entries", `{"gcs":{"allowedBuckets":` + many + `}}`, fieldAllowedGCSBuckets, errs.FieldOutOfRange.String()},
		{"the pinned host on another port", ssh(`["git.example.org/acme"]`), fieldAllowedRepositories + "/0", errs.ReasonNeedsOther.String()},
		{"a user", ssh(`["git@code.example.com/acme"]`), fieldAllowedRepositories + "/0", errs.ReasonSyntax.String()},
		{"the form of scp", ssh(`["code.example.com:acme/net"]`), fieldAllowedRepositories + "/0", errs.ReasonSyntax.String()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, v := sourcesDoc(t, "tflike", tc.sources)
			if got := fieldCodes(v); len(got) != 1 || got[tc.pointer] != tc.code {
				t.Errorf("fields %v, want %s at %s", got, tc.code, tc.pointer)
			}
		})
	}
}

// TestR_TF_017_AWiderListAsksForItsKeyAgain: a kept key stays while its allow-list names no more than the stored one; an entry the stored
// list does not name, or a list emptied, asks for that key alone (formats/terraform.md Q-TF-22300).
func TestR_TF_017_AWiderListAsksForItsKeyAgain(t *testing.T) {
	set := func(l ...string) RemoteSettings {
		return RemoteSettings{Sources: &RemoteSources{S3: RemoteS3{AllowedBuckets: l}}}
	}
	for _, tc := range []struct {
		name         string
		stored, next RemoteSettings
		asks         bool
	}{
		{"the first list", set(), set("acme"), false},
		{"the same list", set("acme", "net"), set("net", "acme"), false},
		{"a folder of a listed bucket", set("acme"), set("acme/net"), false},
		{"an entry less", set("acme", "net"), set("net"), false},
		{"another bucket", set("acme"), set("acme", "acme-old"), true},
		{"the bucket of a listed folder", set("acme/net"), set("acme"), true},
		{"an emptied list", set("acme"), set(), true},
	} {
		m := movesOf(&tc.stored, tc.next, false)
		if (m.s3 != "") != tc.asks || m.ssh != "" || m.gcs != "" || m.upstream != "" {
			t.Errorf("%s: %+v, want the S3 key asked for again: %t", tc.name, m, tc.asks)
		}
	}
	stored := RemoteSettings{Sources: &RemoteSources{SSH: RemoteSSH{AllowedRepositories: []string{"git.example.com/a"}}, GCS: RemoteGCS{AllowedBuckets: []string{"acme"}}}}
	if m := movesOf(&stored, RemoteSettings{Sources: &RemoteSources{}}, false); m.ssh == "" || m.gcs == "" || m.s3 != "" {
		t.Errorf("emptied SSH and Google lists: %+v", m)
	}
}
