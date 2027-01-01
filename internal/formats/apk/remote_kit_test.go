package apk

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"sync"

	"github.com/guided-traffic/quader/internal/formats/apk/adb"
	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
	"github.com/guided-traffic/quader/internal/formats/apk/apkindex"
	"github.com/guided-traffic/quader/internal/formats/apk/apktest"
	"github.com/guided-traffic/quader/internal/formats/apk/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// The remote's fixtures: an upstream key made once per run, indexes it signs, and the packages they list.

// upstreamKey is the key the fake upstream signs its indexes with; otherKey one no remote trusts.
var (
	upstreamKey = sync.OnceValue(func() *rsa.PrivateKey { return mustRSA() })
	otherKey    = sync.OnceValue(func() *rsa.PrivateKey { return mustRSA() })
)

func mustRSA() *rsa.PrivateKey {
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	return k
}

// pemOf is a public key in PEM, as apk.upstreamKeys holds it.
func pemOf(k *rsa.PrivateKey) string {
	der, err := x509.MarshalPKIXPublicKey(&k.PublicKey)
	if err != nil {
		panic(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
}

// keyMember is the apk member of a remote that trusts the keys.
func keyMember(keys ...*rsa.PrivateKey) json.RawMessage {
	var text string
	for _, k := range keys {
		text += pemOf(k)
	}
	raw, err := json.Marshal(map[string]string{"upstreamKeys": text})
	if err != nil {
		panic(err)
	}
	return raw
}

// namedMember is the settings member of a remote that trusts key and names its tree's directories.
func namedMember(key *rsa.PrivateKey, dirs ...string) json.RawMessage {
	raw, err := json.Marshal(map[string]any{"upstreamKeys": pemOf(key), "directories": dirs})
	if err != nil {
		panic(err)
	}
	return raw
}

// remoteHost is the kit's Host options of a remote that trusts the upstream's key.
func remoteHost() formattest.HostOptions {
	o := hostOptions()
	o.Document = map[string]any{"apk": keyMember(upstreamKey())}
	return o
}

// remotePkg is a package of the fake upstream: its bytes and what an index lists of it.
type remotePkg struct {
	body []byte
	info apkfile.Info
}

func newRemotePkg(name, v, arch string) remotePkg {
	body := apktest.Package(name, v, arch)
	in, err := readPackage(bytes.NewReader(body), New().Descriptor().Limits, nil)
	if err != nil {
		panic(err)
	}
	info := in.info
	info.FileSize = int64(len(body))
	return remotePkg{body: body, info: info}
}

// indexV2 is a directory's APKINDEX.tar.gz of the packages, signed by the key; indexV3 its Packages.adb.
func indexV2(arch string, key *rsa.PrivateKey, pkgs ...remotePkg) []byte {
	var buf bytes.Buffer
	if err := apkindex.Write(&buf, "fake upstream", arch, infosOf(pkgs), []apkindex.Signer{{KeyName: "upstream.rsa.pub", Key: key}}, nil); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

func indexV3(key *rsa.PrivateKey, pkgs ...remotePkg) []byte {
	var buf bytes.Buffer
	if err := adb.WriteIndex(&buf, adb.IndexDoc{Description: "fake upstream", Packages: infosOf(pkgs)}, []crypto.Signer{key}); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

func infosOf(pkgs []remotePkg) []apkfile.Info {
	out := make([]apkfile.Info, len(pkgs))
	for i, p := range pkgs {
		out[i] = p.info
	}
	return out
}

// vouched is the record of a stored index of dir at path that the upstream's key verified.
func vouched(path, dir string) rows.RemoteIndex {
	return rows.RemoteIndex{Path: path, Dir: dir, KeysSHA256: sha256Of([]byte(SettingsOf(keyMember(upstreamKey())).UpstreamKeys))}
}

// listed writes the rows a fill of the directory's v2 index writes, as OnFill writes them.
func listed(h *formattest.Host, dir string, pkgs ...remotePkg) error {
	path := dir + "/" + IndexV2
	return twinOf(h).PutRemoteIndex(context.Background(), nil, h.Ref().ID, vouched(path, dir), entriesOf(path, dir, infosOf(pkgs)))
}

// bound binds the format to the Host, as the composition root does: the catalogue and the mirror read the rows through it.
func bound(h *formattest.Host) {
	if f, ok := h.Format().(*Format); ok {
		f.Bind(h, nil, nil)
	}
}
