package create

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/backup/format"
	"github.com/guided-traffic/quader/internal/backup/listing/fixture"
	"github.com/guided-traffic/quader/internal/backup/target"
)

// authenticity is what a reader with the trusted keys says about the backup.
func (e *env) authenticity(id string, trusted *format.TrustedKeys) format.Authenticity {
	e.t.Helper()
	l := format.Layout{Prefix: "quader"}
	raw, _ := e.mem.Data(l.Manifest(format.ID(id)))
	var sig []byte
	if b, ok := e.mem.Data(l.ManifestSignature(format.ID(id))); ok {
		sig = b
	}
	_, a, err := format.OpenManifest(format.ID(id), raw, sig, trusted, format.AcceptUnauthenticated)
	if err != nil {
		e.t.Fatal(err)
	}
	return a
}

// noSignature is a target that refuses manifest.sig.
type noSignature struct{ target.Store }

func (s noSignature) Put(ctx context.Context, key string, body []byte, opts target.PutOptions) (target.Object, error) {
	if strings.HasSuffix(key, format.ManifestSignatureName) {
		return target.Object{}, target.ErrWriteRefused
	}
	return s.Store.Put(ctx, key, body, opts)
}

func TestR_BAK_033_ABackupIsSignedBeforeItIsOne(t *testing.T) {
	e := newEnv(t)
	res, err := e.create(backup.CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if a := e.authenticity(res.BackupID, e.trusted); !a.Verified() || res.SignatureKeyID != e.key.Public().ID() || len(res.Warnings) != 0 {
		t.Fatalf("signature %+v, result %+v", a, res)
	}
	// The signature is there before the manifest makes the directory a backup (R-BAK-002): a target that refuses it leaves none.
	e = newEnv(t)
	e.build()
	e.deps.Target = noSignature{e.mem}
	p, err := New(e.deps)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Create(context.Background(), backup.CreateOptions{}); err == nil || e.hasManifest() {
		t.Fatalf("err %v, manifest %v", err, e.hasManifest())
	}
}

func TestR_BAK_033_WithoutASigningKeyTheBackupIsUnsignedAndSaysSo(t *testing.T) {
	e := newEnv(t)
	trusted := e.trusted
	e.key, e.trusted = nil, nil
	res, err := e.create(backup.CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if a := e.authenticity(res.BackupID, trusted); a.State != format.SignatureUnsigned || res.SignatureKeyID != "" {
		t.Fatalf("signature %+v, result %+v", a, res)
	}
	if len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "not signed") || !strings.Contains(res.Warnings[0], "--accept-unauthenticated") {
		t.Fatalf("warnings %q", res.Warnings)
	}
	// An installation that trusts the key of the one it was restored from and has none of its own yet still backs up.
	e.trusted = trusted
	if res, err = e.create(backup.CreateOptions{}); err != nil || len(res.Warnings) == 0 || !strings.Contains(res.Warnings[0], trusted.IDs()[0]) {
		t.Fatalf("err %v, warnings %q", err, res.Warnings)
	}
}

func TestR_BAK_033_ASigningKeyTheInstallationDoesNotTrustIsRefused(t *testing.T) {
	e := newEnv(t)
	e.build()
	for name, trusted := range map[string]*format.TrustedKeys{"none": nil, "another": func() *format.TrustedKeys { _, o := fixture.SigningKey(t); return o }()} {
		d := e.deps
		d.Trusted = trusted
		_, err := New(d)
		exitOf(t, err, backup.ExitUsage, backup.CodeConfig)
		// The message is the fix: the line to add.
		if !strings.Contains(err.Error(), e.key.Public().String()) {
			t.Errorf("trusted %s: %v", name, err)
		}
	}
}

// Whoever may write to the target could name every blob as stored in a forged newest backup, and the run would copy none of them.
func TestR_BAK_034_TheRunTakesNothingFromABackupNobodyTrustedSigned(t *testing.T) {
	e := newEnv(t)
	d := e.addBlob("alpha")
	first, err := e.create(backup.CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	fresh := e.addBlob("beta")
	forged := fixture.Put(t, e.mem, format.Layout{Prefix: "quader"}, fixture.Spec{
		ID: "20990101T000000Z-aaaa", Installation: e.manifest(first.BackupID).InstallationID, Incarnation: e.manifest(first.BackupID).Incarnation,
		Blobs: []string{"alpha", "beta"},
	})
	e.mem.Remove(format.Layout{Prefix: "quader"}.Pool(fresh))
	second, err := e.create(backup.CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	m := e.manifest(second.BackupID)
	if m.PreviousBackupID == nil || string(*m.PreviousBackupID) != first.BackupID {
		t.Fatalf("previous backup %v, want the signed %s and not %s", m.PreviousBackupID, first.BackupID, forged.Manifest.BackupID)
	}
	for _, want := range []format.Digest{d, fresh} {
		if !slices.Contains(e.mem.Keys(), format.Layout{Prefix: "quader"}.Pool(want)) {
			t.Errorf("pool object %s is missing", want.Hex())
		}
	}
}
