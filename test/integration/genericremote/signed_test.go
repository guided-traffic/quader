//go:build integration

package genericremote

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// signatureNames are the files a signature of a file may stand in, beside it (signatures.md R-SIG-032).
func signatureNames(p string) []string {
	return []string{p + ".asc", p + ".sig", p + ".sigstore.json", p + ".jws.sig", p + ".cose.sig"}
}

// Integration, area genericremote: files of 64 bytes over three remotes and a virtual repository; the key is made in the test.
func TestR_GENERIC_023_AGatedFileIsJudgedWithTheSignatureFilesItsUpstreamHasBesideIt(t *testing.T) {
	e := newEnv(t)
	e.repo("gr-gated", nil, nil)
	e.repo("gr-quiet", nil, nil)
	e.repo("gr-member", nil, nil)
	for repo, doc := range map[string]string{"gr-gated": `{"onlyVerified":true}`, "gr-quiet": `{"onlyVerified":true,"fetch":false}`} {
		e.st.Exec(`UPDATE repositories SET config = config || jsonb_build_object('signatures', $2::jsonb) WHERE key = $1`, repo, doc)
	}
	e.start()
	if a := e.st.Do(e.r, http.MethodPost, "/api/v1/projects/"+project+"/repositories", e.admin, map[string]any{
		"key": "gv-gated", "class": "virtual", "format": "generic", "virtual": map[string]any{"members": []string{"gr-member"}},
		"signatures": map[string]any{"onlyVerified": true},
	}); a.Status != http.StatusCreated {
		t.Fatalf("the virtual repository: %d %s", a.Status, a.Body)
	}
	secret, public, _, err := openpgp.Generate("Release key", time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	key, err := openpgp.ParseSecret(secret, nil, time.Now(), openpgp.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	signed := func(p string, body []byte) {
		sig, err := openpgp.DetachSign(body, []*openpgp.Key{key}, time.Now().Add(-time.Minute))
		if err != nil {
			t.Fatal(err)
		}
		e.stub.file(p, "application/octet-stream", body)
		e.stub.file(p+".asc", "application/octet-stream", sig)
	}
	if a := e.st.Do(e.r, http.MethodPost, "/api/v1/signatures/anchors", e.admin, map[string]any{
		"key": "release-key", "title": "Release key", "kind": "openpgp", "openpgp": map[string]string{"keys": string(public)},
	}); a.Status != http.StatusCreated {
		t.Fatalf("the anchor: %d %s", a.Status, a.Body)
	}

	t.Run("a signed file is served to the first who asks", func(t *testing.T) {
		e := e.at(t)
		body := bytesOf("signed ", 64)
		signed("tool.bin", body)
		served(t, "the first GET", e.get("gr-gated", "tool.bin"), body)
		for _, p := range signatureNames("tool.bin") {
			if n := e.stub.requests(http.MethodGet, p); n != 1 {
				t.Errorf("%s was asked for %d times, want once", p, n)
			}
		}
	})

	t.Run("a signed file in deep folders is served to the first who asks", func(t *testing.T) {
		e := e.at(t)
		body := bytesOf("deep ", 64)
		p := strings.Repeat(strings.Repeat("d", 210)+"/", 6) + "tool.bin"
		signed(p, body)
		served(t, "the first GET of a path of about 1,300 bytes", e.get("gr-gated", p), body)
	})

	t.Run("a file without a signature is refused, and its names are asked for once", func(t *testing.T) {
		e := e.at(t)
		e.stub.file("bare.bin", "application/octet-stream", bytesOf("bare ", 64))
		for range 2 {
			refusedUnsigned(t, "a GET of an unsigned file", e.get("gr-gated", "bare.bin"))
		}
		for _, p := range signatureNames("bare.bin") {
			if n := e.stub.requests(http.MethodGet, p); n != 1 {
				t.Errorf("%s was asked for %d times, want once", p, n)
			}
		}
	})

	t.Run("a remote that fetches no signatures asks for none", func(t *testing.T) {
		e := e.at(t)
		signed("quiet.bin", bytesOf("quiet ", 64))
		refusedUnsigned(t, "a GET with the fetch off", e.get("gr-quiet", "quiet.bin"))
		if n := e.stub.requests(http.MethodGet, "quiet.bin.asc"); n != 0 {
			t.Errorf("the signature was asked for %d times, want never", n)
		}
	})

	t.Run("the gate of a virtual repository over a remote without one", func(t *testing.T) {
		e := e.at(t)
		body := bytesOf("member ", 64)
		signed("member.bin", body)
		served(t, "a GET of the ungated remote", e.get("gr-member", "member.bin"), body)
		if n := e.stub.requests(http.MethodGet, "member.bin.asc"); n != 0 {
			t.Errorf("a remote no gate judges asked for the signature %d times, want never", n)
		}
		served(t, "a GET of the virtual repository", e.get("gv-gated", "member.bin"), body)
	})
}

func refusedUnsigned(t *testing.T, what string, a testenv.Answer) {
	t.Helper()
	if a.Status != http.StatusForbidden || a.Code(t) != "signature_not_verified" {
		t.Fatalf("%s: %d %s, want 403 signature_not_verified", what, a.Status, a.Body)
	}
}
