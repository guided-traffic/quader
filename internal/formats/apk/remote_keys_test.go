package apk

import (
	"context"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// A package asked for after a change of apk.upstreamKeys (R-APK-016, Q-APK-71250), over the in-memory remote: one package of about 600
// bytes and indexes under 1 KiB.

// rekeyed is a remote that stored its indexes before a change of the keys. Asked past its stored ones, it fetches what the upstream serves
// now as the engine does: verified with the keys in force, and stored with its rows. A package goes through the format's gate.
type rekeyed struct {
	*formattest.MemRemote
	t      *testing.T
	tw     *twin
	now    json.RawMessage   // the keys in force
	serves map[string][]byte // what the upstream serves now
	since  []string
	holds  bool // the package is stored
}

func (r *rekeyed) store(path string, doc []byte, keys json.RawMessage) error {
	fill, err := prepare(r.t, path, doc, keys)
	if err != nil {
		return err
	}
	r.Docs[path] = doc
	return r.tw.PutRemoteIndex(r.t.Context(), nil, 1, fill.record, fill.entries)
}

func (r *rekeyed) MetadataSince(ctx context.Context, rq *formats.Request, p formats.Path, v string, _ time.Time) (*formats.RemoteDocument, error) {
	r.since = append(r.since, p.Path)
	if err := r.store(p.Path, r.serves[p.Path], r.now); err != nil {
		return nil, err
	}
	return r.Metadata(ctx, rq, p, v)
}

func (r *rekeyed) Artifact(ctx context.Context, rq *formats.Request, p formats.Path, want formats.Digests, w http.ResponseWriter) error {
	a, _ := rq.Host.(*formattest.Host)
	if _, err := a.Format().Remote().BeforeArtifact(ctx, rq.Host, rq, p); err != nil {
		return err
	}
	return r.MemRemote.Artifact(ctx, rq, p, want, w)
}

func (r *rekeyed) Cached(context.Context, *formats.Request, formats.Path) (formats.Item, bool, error) {
	return formats.Item{}, r.holds, nil
}

// TestR_APK_016_AfterAKeyChangeAPackageIsFetchedOnlyByAnIndexTheNewKeysVerify: an index stored under a key taken out vouches for no
// package: it is fetched again before the package is, the directory's other indexes are read where it does not verify, and with none that
// does the answer is the index's 502 and the upstream is not asked for the package. Keys that verify the stored index cost no fetch, and a
// package the remote stored is served as before. Unit tier, milliseconds.
func TestR_APK_016_AfterAKeyChangeAPackageIsFetchedOnlyByAnIndexTheNewKeysVerify(t *testing.T) {
	foo, bar := newRemotePkg("libfoo", "1.0-r0", "x86_64"), newRemotePkg("libbar", "2.0-r0", "x86_64")
	file := remoteDir + "/" + FileName("libfoo", "1.0-r0")
	index := func(path string, key *rsa.PrivateKey, p remotePkg) []byte {
		if path == v2Path {
			return indexV2("x86_64", key, p)
		}
		return indexV3(key, p)
	}
	type served map[string]*rsa.PrivateKey // the key the upstream signs an index with now
	before, after := upstreamKey(), otherKey()
	for _, c := range []struct {
		name   string
		keys   []*rsa.PrivateKey
		serves served
		lists  remotePkg // what the served indexes signed with the new key list
		holds  bool
		status int
		code   string
		again  []string // the indexes fetched again
		unread string   // the index the engine holds no copy of and whose fetch the keys refused
	}{
		{"the upstream signs as before", []*rsa.PrivateKey{after}, served{v2Path: before, v3Path: before}, foo, false, http.StatusBadGateway, errs.CodeAPKUpstreamSignatureInvalid, []string{v2Path, v3Path}, ""},
		{"the upstream signs with the new key", []*rsa.PrivateKey{after}, served{v2Path: after, v3Path: after}, foo, false, http.StatusOK, "", []string{v2Path}, ""},
		{"another index is signed with the new key", []*rsa.PrivateKey{after}, served{v2Path: before, v3Path: after}, foo, false, http.StatusOK, "", []string{v2Path, v3Path}, ""},
		{"the new key's index lists it no more", []*rsa.PrivateKey{after}, served{v2Path: before, v3Path: after}, bar, false, http.StatusNotFound, errs.CodeNotFound, []string{v2Path, v3Path}, ""},
		{"an index whose fetch the keys refuse", []*rsa.PrivateKey{after}, served{v2Path: before, v3Path: after}, foo, false, http.StatusOK, "", []string{v3Path}, v2Path},
		{"a key added", []*rsa.PrivateKey{after, before}, served{v2Path: before, v3Path: before}, foo, false, http.StatusOK, "", nil, ""},
		{"a stored package", []*rsa.PrivateKey{after}, served{v2Path: before, v3Path: before}, foo, true, http.StatusOK, "", nil, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			up := &rekeyed{
				MemRemote: &formattest.MemRemote{Docs: map[string][]byte{}, Artifacts: map[string][]byte{file: foo.body}},
				t:         t, tw: newTwin(), now: keyMember(c.keys...), serves: map[string][]byte{}, holds: c.holds,
			}
			for _, p := range []string{v2Path, v3Path} {
				if err := up.store(p, index(p, before, foo), keyMember(before)); err != nil {
					t.Fatal(err)
				}
				up.serves[p] = up.Docs[p]
				if c.serves[p] == after {
					up.serves[p] = index(p, after, c.lists)
				}
			}
			if c.unread != "" {
				up.Refused = map[string]error{c.unread: signatureInvalid("no key verifies it")}
			}
			o := hostOptions()
			o.Class, o.RemoteURL, o.Data, o.Remote = formats.Remote, "https://apk.upstream.test/", up.tw, up
			o.Document = map[string]any{"apk": up.now}
			h := formattest.NewHost(New(), o)
			r := must(get(h, file))
			if r.Code != c.status || !strings.Contains(r.Body.String(), c.code) || !slices.Equal(up.since, c.again) {
				t.Fatalf("%d %.80q, fetched again %v; want %d %s, %v", r.Code, r.Body.String(), up.since, c.status, c.code, c.again)
			}
			if asked := slices.Contains(up.Asked(), "artifact "+file); asked != (c.status == http.StatusOK) {
				t.Errorf("the upstream was asked for the package: %v", asked)
			}
			if c.status != http.StatusOK || c.holds {
				return
			}
			// The record names the keys in force now: the next package asks for no index.
			n := len(up.Asked())
			if r := must(get(h, file)); r.Code != http.StatusOK || !slices.Equal(up.Asked()[n:], []string{"artifact " + file}) {
				t.Errorf("the next request: %d, asked %v; want the package alone", r.Code, up.Asked()[n:])
			}
		})
	}
}

// TestR_APK_016_APackageFetchedWhileTheKeysChangeIsTriedAgain: a fetched package no index the keys in force verified names is not stored and
// is no wrong file of the upstream's: the answer is 503 with a Retry-After, which no replica remembers. Unit tier, milliseconds.
func TestR_APK_016_APackageFetchedWhileTheKeysChangeIsTriedAgain(t *testing.T) {
	foo := newRemotePkg("libfoo", "1.0-r0", "x86_64")
	tw := newTwin()
	fill, err := prepare(t, v2Path, indexV2("x86_64", upstreamKey(), foo), keyMember(upstreamKey()))
	if err != nil {
		t.Fatal(err)
	}
	if err := tw.PutRemoteIndex(t.Context(), nil, 1, fill.record, fill.entries); err != nil {
		t.Fatal(err)
	}
	if err := fillUnder(t, tw, keyMember(upstreamKey()), FileName("libfoo", "1.0-r0"), foo.body); err != nil {
		t.Errorf("under the keys that verified the index: %v", err)
	}
	err = fillUnder(t, tw, keyMember(otherKey()), FileName("libfoo", "1.0-r0"), foo.body)
	if e, ok := errs.As(err); !ok || e.Kind != errs.Unavailable || e.RetryAfter <= 0 {
		t.Errorf("under other keys: %v, want 503 with a Retry-After", err)
	}
}
