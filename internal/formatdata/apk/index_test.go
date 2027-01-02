package apk

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/blob/object"
	"github.com/guided-traffic/quader/internal/formatdata/indexjob"
	"github.com/guided-traffic/quader/internal/formatdata/indexjob/indexjobtest"
	"github.com/guided-traffic/quader/internal/formats/apk/dirindex"
	"github.com/guided-traffic/quader/internal/formats/apk/rows"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/repokeys"
)

// custody is the custody as the port reads it: the repository's signers in their order, each secret a fresh copy, kept to see that the
// port clears it.
type custody struct {
	// none, when set and true, says that the keys are withdrawn.
	none   func() bool
	keys   []*rsa.PrivateKey
	handed [][]byte
}

func (c *custody) List(context.Context, int64) (repokeys.Listing, error) {
	return repokeys.Listing{}, nil
}

func (c *custody) Signers(context.Context, int64) ([]repokeys.SigningKey, error) {
	if c.none != nil && c.none() {
		return nil, nil
	}
	var out []repokeys.SigningKey
	for i, k := range c.keys {
		der, err := x509.MarshalPKCS8PrivateKey(k)
		if err != nil {
			return nil, err
		}
		secret := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
		c.handed = append(c.handed, secret)
		name := repokeys.RSAKeyName("alpine-local", &k.PublicKey)
		out = append(out, repokeys.SigningKey{Key: repokeys.Key{Fingerprint: []string{"primary", "next"}[i], KeyName: name}, Secret: secret})
	}
	return out, nil
}

// TestR_APK_012_ThePortsSignersSignTheIndexesAsTheKeysDid: the keys the data port hands the format (a primary and a next key, co-sign)
// are no key type, and the indexes of a directory rendered with them are byte for byte those rendered with the keys themselves (RSA
// PKCS #1 v1.5 is deterministic, the writers fix every time and name); every secret the custody opened is cleared (Q-ARCH-1503). Two RSA
// keys of 2048 bits made in the test, two package rows; about 0.2 s.
func TestR_APK_012_ThePortsSignersSignTheIndexesAsTheKeysDid(t *testing.T) {
	var keys []*rsa.PrivateKey
	for range 2 {
		k, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			t.Fatal(err)
		}
		keys = append(keys, k)
	}
	c := &custody{keys: keys}
	signers, err := (&Store{o: Options{Keys: c}}).Signers(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(signers) != 2 {
		t.Fatalf("%d signers, want the primary and the next key", len(signers))
	}
	raw := make([]dirindex.Signer, len(keys))
	for i, s := range signers {
		switch s.Key.(type) {
		case *rsa.PrivateKey, *ecdsa.PrivateKey, ed25519.PrivateKey:
			t.Fatalf("signer %d is the key type %T", i, s.Key)
		}
		if !keys[i].PublicKey.Equal(s.Key.Public()) {
			t.Fatalf("signer %d is not key %d", i, i)
		}
		raw[i] = dirindex.Signer{KeyName: s.KeyName, Key: keys[i]}
	}
	for i, s := range c.handed {
		if !bytes.Equal(s, make([]byte, len(s))) {
			t.Errorf("secret %d was not cleared", i)
		}
	}
	pkgs := []rows.Package{
		{Name: "hello", Version: "1.0-r0", Format: rows.FormatV2, PackageArch: "noarch", Identity: bytes.Repeat([]byte{1}, 20), Size: 1024},
		{Name: "tool", Version: "2.0-r1", Format: rows.FormatV3, PackageArch: "x86_64", Identity: bytes.Repeat([]byte{2}, 32), Size: 2048},
	}
	before, err := dirindex.Render("team/alpine-local", "v3.25/main/x86_64", pkgs, raw)
	if err != nil {
		t.Fatal(err)
	}
	after, err := dirindex.Render("team/alpine-local", "v3.25/main/x86_64", pkgs, signers)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(after.V2, before.V2) || !bytes.Equal(after.V3, before.V3) {
		t.Fatal("the indexes signed through the port differ from those the keys themselves signed")
	}
}

// states counts the transactions that record a state.
type states struct{ n int }

func (s *states) InTx(context.Context, func(meta.Tx) error) error { s.n++; return nil }

// TestR_APK_009_ABuildSaysThatTheStoreIsFull: of two directories whose builds fail, the second because the object store is full, the run ends
// with an error its job waits for, as the publication returned it. Two directories of one package, one RSA key; about 0.1 s.
func TestR_APK_009_ABuildSaysThatTheStoreIsFull(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	port, full := indexjobtest.New(t), blob.MapStoreError(&object.StoreError{Op: "PutObject", Kind: object.KindFull})
	port.PublishErr = func(n int) error { return []error{errors.New("the rows are gone"), full}[n-1] }
	x := &Indexer{Store: &Store{o: Options{Keys: &custody{keys: []*rsa.PrivateKey{key}}, DB: &states{}}}, Publisher: func() items.Publisher { return port }}
	x.read = func(_ context.Context, _ int64, dir string, _ bool) (dirInput, bool, error) {
		pkg := rows.Package{Name: "hello", Version: "1.0-r0", Format: rows.FormatV2, PackageArch: "noarch", Identity: bytes.Repeat([]byte{1}, 20), Size: 1024}
		return dirInput{row: q.ApkDueDirsRow{Dir: dir, ChangeSeq: 1}, pkgs: []rows.Package{pkg}, now: time.Now()}, true, nil
	}
	due := []q.ApkDueDirsRow{{Dir: "v3.25/main/aarch64", ChangeSeq: 1}, {Dir: "v3.25/main/x86_64", ChangeSeq: 1}}
	err = x.buildDirs(t.Context(), buildRepo{ref: items.RepoRef{ID: 1, Class: "local"}, name: "os/alpine"}, due, false)
	if w := indexKind.Spec().Waits(err); w.Reason != indexjob.ReasonStoreFull || reasonOf(full) != indexjob.ReasonStoreFull {
		t.Errorf("the run ends with %v, for which the job waits %+v", err, w)
	}
}

// TestR_APK_009_AKeyWithdrawnDuringABuildSignsNothing: the keys are opened for each directory after it was read, so one withdrawn while a
// directory is read signs neither that one nor a later one, and one there again signs: a directory without a key is recorded and not
// retried. Two directories of one package, one RSA key; about 0.1 s.
func TestR_APK_009_AKeyWithdrawnDuringABuildSignsNothing(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	pkg := rows.Package{Name: "hello", Version: "1.0-r0", Format: rows.FormatV2, PackageArch: "noarch", Identity: bytes.Repeat([]byte{1}, 20), Size: 1024}
	due := []q.ApkDueDirsRow{{Dir: "v3.25/main/aarch64", ChangeSeq: 1}, {Dir: "v3.25/main/x86_64", ChangeSeq: 1}}
	for name, c := range map[string]struct {
		withdrawn    int // the number of directories read when the key goes, 0 for never
		publications int
	}{"the key stays": {0, 2}, "it goes while the second is read": {2, 1}, "it goes while the first is read": {1, 0}} {
		read, db, port := 0, &states{}, indexjobtest.New(t)
		keys := &custody{keys: []*rsa.PrivateKey{key}, none: func() bool { return c.withdrawn > 0 && read >= c.withdrawn }}
		x := &Indexer{Store: &Store{o: Options{Keys: keys, DB: db}}, Publisher: func() items.Publisher { return port }}
		x.read = func(_ context.Context, _ int64, dir string, _ bool) (dirInput, bool, error) {
			read++
			return dirInput{row: q.ApkDueDirsRow{Dir: dir, ChangeSeq: 1}, pkgs: []rows.Package{pkg}, now: time.Now()}, true, nil
		}
		err := x.buildDirs(t.Context(), buildRepo{ref: items.RepoRef{ID: 1, Class: "local"}, name: "os/alpine"}, due, false)
		if err != nil || port.Publications != c.publications || db.n != 2-c.publications {
			t.Errorf("%s: %d publications, %d states recorded, the build says %v; want %d publications and a state for each other directory",
				name, port.Publications, db.n, err, c.publications)
		}
	}
}
