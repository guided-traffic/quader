//go:build integration

package backup

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// change patches one top-level member of a repository in place, as a person who edits single settings does.
func (w *narrowWorld) change(key, member string, edit func(m map[string]any)) {
	w.t.Helper()
	patch := func(cur []byte) ([]byte, error) {
		var doc map[string]any
		if err := json.Unmarshal(cur, &doc); err != nil {
			return nil, err
		}
		m, _ := doc[member].(map[string]any)
		if m == nil {
			m = map[string]any{}
		}
		edit(m)
		doc[member] = m
		return json.Marshal(doc)
	}
	if _, err := w.svc.Patch(context.Background(), repoCaller, qname.Repo{Project: "web", Key: key}, repository.Precondition{Any: true}, patch); err != nil {
		w.t.Fatalf("change %s of %s: %v", member, key, err)
	}
}

func publicKeyPEM(t *testing.T) string {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&k.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
}

// TestR_REPO_061_ATightenedSettingClosesTheRepositoryAndARemovedKeyIsGoneAgain: after a restore to t, a remote that went offline after t
// and one whose credential was replaced after t are disabled for an administrator's review; a key taken out of apk.upstreamKeys after t
// is out of the restored list again and the repository serves on. A setting that was loosened, and a save that repeats the stored
// credential, write no entry. About two seconds; five repositories without content.
func TestR_REPO_061_ATightenedSettingClosesTheRepositoryAndARemovedKeyIsGoneAgain(t *testing.T) {
	withPassword := func(offline, file string) string {
		return `"remote":{"url":"https://upstream.example.test/","authMode":"basic","username":"reader","password":{"secretRef":{"file":"upstream.example.test/` +
			file + `"}},"availability":{"mode":"` + offline + `"}}`
	}
	gone, kept := publicKeyPEM(t), publicKeyPEM(t)
	keys, _ := json.Marshal(gone + kept)
	w := newNarrowWorld(t)
	raw := func(key, format, extra string) {
		t.Helper()
		body := `{"key":"` + key + `","class":"remote","format":"` + format + `",` + extra + `}`
		if _, err := w.svc.Create(context.Background(), repoCaller, "web", []byte(body)); err != nil {
			t.Fatalf("create %s: %v", key, err)
		}
	}
	raw("offline", "npm", `"remote":{"url":"https://upstream.example.test/"}`)
	raw("rotated", "npm", withPassword("online", "old"))
	raw("resaved", "npm", withPassword("online", "old"))
	raw("loosened", "npm", withPassword("offline", "old"))
	raw("alpine", "apk", `"remote":{"url":"https://upstream.example.test/"},"apk":{"upstreamKeys":`+string(keys)+`}`)
	w.snapshot()
	mode := func(v string) func(map[string]any) {
		return func(m map[string]any) { m["availability"].(map[string]any)["mode"] = v }
	}
	password := func(file string) func(map[string]any) {
		return func(m map[string]any) {
			m["password"] = map[string]any{"secretRef": map[string]any{"file": "upstream.example.test/" + file}}
		}
	}
	w.change("offline", "remote", mode("offline"))
	w.change("rotated", "remote", password("new"))
	w.change("resaved", "remote", func(m map[string]any) {
		password("old")(m)
		m["readTimeoutMs"] = 20000
	})
	w.change("loosened", "remote", mode("online"))
	w.change("alpine", "apk", func(m map[string]any) { m["upstreamKeys"] = kept })
	store := w.ship(3)
	w.src.close()

	rst := w.tw.open(w.tw.restored)
	sum, _ := rst.replay(store, w.tw.copied, rst.changes)
	got := outcomes(sum)
	for key, want := range map[string]journal.Outcome{"offline": journal.Suspended, "rotated": journal.Suspended, "alpine": journal.Applied} {
		if o := got["repository.narrowed web/"+key]; !slices.Equal(o, []journal.Outcome{want}) {
			t.Errorf("%s: %v, want %s", key, o, want)
		}
		if closed := rst.disabledRepo(key); closed != (want == journal.Suspended) {
			t.Errorf("%s: disabled %v after %s", key, closed, want)
		}
	}
	var apk struct {
		UpstreamKeys    string
		UpstreamKeyList []any
	}
	if err := json.Unmarshal([]byte(rst.member("alpine", "apk")), &apk); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(apk.UpstreamKeys) != strings.TrimSpace(kept) || len(apk.UpstreamKeyList) != 1 {
		t.Errorf("alpine: %d listed keys, the removed key is back: %v", len(apk.UpstreamKeyList), strings.Contains(apk.UpstreamKeys, gone))
	}
	for _, r := range sum.Results {
		if r.Outcome == journal.Suspended && !strings.Contains(string(r.Detail), "settingsTightened") {
			t.Errorf("the suspension does not name the part: %s", r.Detail)
		}
	}
	secondPass(t, rst, store, w.tw.copied, 3)
}
