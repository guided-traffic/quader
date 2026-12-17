package rpm

import (
	"crypto/sha256"
	"encoding/json"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/rpm/rows"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmtest/rpmtree"
	"github.com/guided-traffic/quader/internal/openpgp"
)

// The remote's fixtures: an upstream key made once per run, a root of a tree it signs, and the packages the root lists.

const (
	remoteUpstream = "https://rpm.upstream.test"
	remoteRoot     = "10/BaseOS/x86_64/os"
)

// upstreamKey is the key the fake upstream signs its repomd.xml with; otherKey one no remote trusts.
type testKey struct {
	key    *openpgp.Key
	public string
	fp     string
}

var (
	upstreamKey = sync.OnceValue(func() testKey { return mustKey("upstream") })
	otherKey    = sync.OnceValue(func() testKey { return mustKey("other") })
)

func mustKey(uid string) testKey {
	created := time.Now().Add(-time.Hour)
	secret, public, fp, err := openpgp.Generate(uid, created)
	if err != nil {
		panic(err)
	}
	k, err := openpgp.ParseSecret(secret, nil, time.Now(), openpgp.DefaultLimits())
	if err != nil {
		panic(err)
	}
	return testKey{key: k, public: string(public), fp: fp}
}

// signer signs a repomd.xml with the key, a minute back.
func (k testKey) signer() func([]byte) ([]byte, error) {
	return func(b []byte) ([]byte, error) {
		return openpgp.DetachSign(b, []*openpgp.Key{k.key}, time.Now().Add(-time.Minute))
	}
}

// keyMember is the rpm member of a remote that trusts the keys.
func keyMember(keys ...testKey) json.RawMessage {
	var text string
	for _, k := range keys {
		text += k.public
	}
	raw, err := json.Marshal(map[string]string{"upstreamKeys": text})
	if err != nil {
		panic(err)
	}
	return raw
}

// remotePkg is a package of the fake upstream's root.
type remotePkg struct {
	name, evr, arch, href string
	body                  []byte
}

func newRemotePkg(name, version, release, arch string) remotePkg {
	return remotePkg{
		name: name, evr: version + "-" + release, arch: arch, href: "Packages/" + fileName(name, version, release, arch),
		body: pkg(name, version, release, arch),
	}
}

// path is the package's path below the remote.
func (p remotePkg) path() string { return remoteRoot + "/" + p.href }

// row is the row the parse writes of the package.
func (p remotePkg) row() rows.RemotePackage {
	sum := sha256.Sum256(p.body)
	return rows.RemotePackage{
		Root: remoteRoot, Path: p.path(), Name: p.name, EVR: p.evr, Arch: p.arch, Size: int64(len(p.body)), ChecksumType: "sha256",
		Checksum: sum[:],
	}
}

// tree is the fake upstream's root of the packages, its repomd.xml signed with the key; the files by their paths below the remote.
func tree(key testKey, pkgs ...remotePkg) map[string][]byte {
	in := make([]rpmtree.Package, len(pkgs))
	for i, p := range pkgs {
		in[i] = rpmtree.Package{Href: p.href, Body: p.body}
	}
	r, err := rpmtree.Build(in, nil, time.Unix(1765000000, 0), key.signer(), nil)
	if err != nil {
		panic(err)
	}
	out := map[string][]byte{}
	for p, b := range r.Files {
		out[remoteRoot+"/"+p] = b
	}
	return out
}

// listed writes the rows the parse of the root writes.
func listed(h *formattest.Host, pkgs ...remotePkg) {
	ps := make([]rows.RemotePackage, len(pkgs))
	for i, p := range pkgs {
		ps[i] = p.row()
	}
	twinOf(h).parsed(h.Ref().ID, remoteRoot, ps...)
}

// bound binds the format to the Host, as the composition root does: the catalogue reads the rows through it.
func bound(h *formattest.Host) {
	if f, ok := h.Format().(*Format); ok {
		f.Bind(h, nil, nil)
	}
}
