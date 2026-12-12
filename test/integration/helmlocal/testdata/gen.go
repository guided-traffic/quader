//go:build ignore

// gen writes the signed chart of the helmlocal tests once (formats/helm.md R-HELM-023): an archive as `helm package` writes it, its
// provenance file as `helm package --sign` writes it with a new Ed25519 key, and that key's public half, the anchor the test adds. The
// secret key is not kept. Run from the repository's root:
//
//	go run ./test/integration/helmlocal/testdata/gen.go
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/guided-traffic/quader/internal/openpgp"
)

const (
	dir     = "test/integration/helmlocal/testdata"
	name    = "signed"
	version = "0.1.0"
)

func main() {
	chartYAML := "apiVersion: v2\nname: " + name + "\ndescription: A signed chart\ntype: application\nversion: " + version + "\n"
	archive := tgz(map[string]string{name + "/Chart.yaml": chartYAML, name + "/values.yaml": "replicaCount: 1\n"})
	created := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	secret, public, _, err := openpgp.Generate("Chart publisher", created)
	if err != nil {
		log.Fatal(err)
	}
	key, err := openpgp.ParseSecret(secret, nil, time.Now(), openpgp.DefaultLimits())
	if err != nil {
		log.Fatal(err)
	}
	sum := sha256.Sum256(archive)
	text := chartYAML + "...\nfiles:\n  " + name + "-" + version + ".tgz: sha256:" + hex.EncodeToString(sum[:]) + "\n"
	prov, err := openpgp.ClearSign([]byte(text), []*openpgp.Key{key}, created.Add(time.Minute))
	if err != nil {
		log.Fatal(err)
	}
	for file, data := range map[string][]byte{name + "-" + version + ".tgz": archive, name + "-" + version + ".tgz.prov": prov, "publisher.asc": public} {
		if err := os.WriteFile(filepath.Join(dir, file), data, 0o644); err != nil {
			log.Fatal(err)
		}
	}
}

// tgz is a gzipped tar of the files, in a fixed order with fixed times, so that the archive's bytes depend on its files alone.
func tgz(files map[string]string) []byte {
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	tw := tar.NewWriter(gz)
	for _, n := range []string{name + "/Chart.yaml", name + "/values.yaml"} {
		if err := tw.WriteHeader(&tar.Header{Name: n, Mode: 0o644, Size: int64(len(files[n])), Typeflag: tar.TypeReg}); err != nil {
			log.Fatal(err)
		}
		_, _ = tw.Write([]byte(files[n]))
	}
	if err := tw.Close(); err != nil {
		log.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		log.Fatal(err)
	}
	return b.Bytes()
}
