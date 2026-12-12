package chartarchive

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/openpgp"
)

const digest = "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"

func sign(t *testing.T, text string) []byte {
	t.Helper()
	created := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	secret, _, _, err := openpgp.Generate("Chart publisher", created)
	if err != nil {
		t.Fatal(err)
	}
	k, err := openpgp.ParseSecret(secret, nil, created.Add(time.Hour), openpgp.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	msg, err := openpgp.ClearSign([]byte(text), []*openpgp.Key{k}, created.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	return msg
}

// TestR_HELM_023_TheProvenanceFileReadsAsHelmReadsIt: the chart's name and version from the metadata, the archive's digest from files;
// a text without `...`, without the archive's line, with a digest that is no SHA-256, an unsigned text and a file over the bound are
// refused as ErrInvalidProvenance. Milliseconds; one Ed25519 key.
func TestR_HELM_023_TheProvenanceFileReadsAsHelmReadsIt(t *testing.T) {
	meta := "apiVersion: v2\nname: app\nversion: v0.1.0\ndescription: x\n"
	ok := sign(t, meta+"...\nfiles:\n  app-v0.1.0.tgz: sha256:"+digest+"\n")
	f, err := ParseProvenance(ok)
	if err != nil || f.Name != "app" || f.Version != "v0.1.0" || f.Archive != "app-v0.1.0.tgz" || f.Digest[0] != 0x9f || f.Digest[31] != 0x08 {
		t.Fatalf("ParseProvenance = %+v, %v", f, err)
	}
	for name, msg := range map[string][]byte{
		"no separator":        sign(t, meta+"files:\n  app-v0.1.0.tgz: sha256:"+digest+"\n"),
		"another archive":     sign(t, meta+"...\nfiles:\n  app-0.1.0.tgz: sha256:"+digest+"\n"),
		"no SHA-256":          sign(t, meta+"...\nfiles:\n  app-v0.1.0.tgz: md5:"+digest[:32]+"\n"),
		"no hexadecimal":      sign(t, meta+"...\nfiles:\n  app-v0.1.0.tgz: sha256:"+strings.Repeat("z", 64)+"\n"),
		"no name":             sign(t, "version: 1.0.0\n...\nfiles:\n  -1.0.0.tgz: sha256:"+digest+"\n"),
		"no signature":        []byte(meta + "...\nfiles:\n  app-v0.1.0.tgz: sha256:" + digest + "\n"),
		"text after the sign": append(bytes.Clone(ok), "trailing\n"...),
		"over the bound":      bytes.Repeat([]byte("a"), MaxProvenanceBytes+1),
	} {
		if _, err := ParseProvenance(msg); !errors.Is(err, ErrInvalidProvenance) {
			t.Errorf("%s: ParseProvenance = %v, want ErrInvalidProvenance", name, err)
		}
	}
}
