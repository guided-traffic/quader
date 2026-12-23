package apk

import (
	"bytes"
	"context"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/apk/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// unreadable are the two indexes of a directory whose frame reads and whose one entry does not, signed by the key: a reader that decodes
// the entry says so, one that verifies the signature first never reaches it.
func unreadable(key *rsa.PrivateKey) map[string][]byte {
	pkg := newRemotePkg("libfoo", "1.0-r0", "x86_64")
	pkg.info.Name = "-libfoo"
	return map[string][]byte{remoteDir + "/" + IndexV2: indexV2("x86_64", key, pkg), remoteDir + "/" + IndexV3: indexV3(key, pkg)}
}

// virtualOverRemote is a virtual repository over one remote member that trusts the upstream's key and holds docs, as the plan of r says.
func virtualOverRemote(t *testing.T, docs map[string][]byte, r func(member formats.RepoRef) formats.Resolver) *formattest.Host {
	t.Helper()
	member := formats.RepoRef{ID: 12, Name: qname.Repo{Project: "it", Key: "apk-remote"}, Class: formats.Remote, Format: ID}
	config, err := json.Marshal(map[string]any{"apk": keyMember(upstreamKey())})
	if err != nil {
		t.Fatal(err)
	}
	o := hostOptions()
	o.Class, o.RepoKey, o.Remote, o.Resolver = formats.Virtual, "apk-all", &formattest.MemRemote{Docs: docs}, r(member)
	o.Members = []repository.Repository{{
		ID: "12", Name: member.Name, Class: member.Class, Format: string(ID), Lifecycle: repository.Active, Version: 1, Config: config,
	}}
	return formattest.NewHost(New(), o)
}

// TestR_APK_016_AnIndexIsVerifiedBeforeAnEntryOfItIsRead: an upstream's index with an entry no reader takes is refused for its signature
// where no key of apk.upstreamKeys verifies it, and for its entry only where one does: at the fill, in the connection test and for a
// member of a virtual repository. A change of the keys verifies the stored index without reading an entry, so the same index is served
// (SR-017, SR-054). Unit tier, indexes of one entry, two RSA keys made once per run.
func TestR_APK_016_AnIndexIsVerifiedBeforeAnEntryOfItIsRead(t *testing.T) {
	trusted := keyMember(upstreamKey())
	for _, c := range []struct {
		name        string
		key         *rsa.PrivateKey
		code, probe string
	}{
		{"a key the remote does not trust", otherKey(), errs.CodeAPKUpstreamSignatureInvalid, errs.CodeAPKUpstreamSignatureInvalid},
		{"the upstream's key", upstreamKey(), errs.CodeUpstreamError, probeIndexUnreadable},
	} {
		docs := unreadable(c.key)
		h := virtualOverRemote(t, docs, func(m formats.RepoRef) formats.Resolver { return vresolver{member: m} })
		for path, doc := range docs {
			if _, err := prepare(t, path, doc, trusted); codeOf(err) != c.code {
				t.Errorf("the fill of %s signed by %s: %v, want %s", path, c.name, err, c.code)
			}
			a := formats.ProbeAnswer{Address: "https://apk.upstream.test/" + path, Status: http.StatusOK, Body: doc}
			if v := (remoteAdapter{f: New()}).ProbeVerify(a, trusted); v.Code != c.probe {
				t.Errorf("the test of %s signed by %s: %+v, want %s", path, c.name, v, c.probe)
			}
			if r := must(get(h, path)); r.Code != http.StatusBadGateway || !strings.Contains(r.Body.String(), c.code) {
				t.Errorf("%s of a virtual's member signed by %s: %d %s, want %s", path, c.name, r.Code, r.Body.String(), c.code)
			}
		}
	}

	for path, doc := range unreadable(upstreamKey()) {
		tw := newTwin()
		if err := tw.PutRemoteIndex(t.Context(), nil, 1, rows.RemoteIndex{Path: path, Dir: remoteDir, DocSHA256: sha256Of(doc), KeysSHA256: [32]byte{1}}, nil); err != nil {
			t.Fatal(err)
		}
		o := remoteHost()
		o.Data, o.Class, o.RemoteURL = tw, formats.Remote, "https://apk.upstream.test/"
		o.Remote = &formattest.MemRemote{Docs: map[string][]byte{path: doc}}
		res, err := formattest.NewHost(New(), o).Serve(context.Background(), http.MethodGet, path, nil, false)
		if err != nil || res.Code != http.StatusOK || !bytes.Equal(res.Body.Bytes(), doc) || tw.indexes[path].KeysSHA256 != sha256Of([]byte(SettingsOf(trusted).UpstreamKeys)) {
			t.Errorf("%s after a change of the keys: %v %v, want it served and its record naming the keys", path, res, err)
		}
	}
}
