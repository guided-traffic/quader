//go:build integration

package terraformremote

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/terraformstub"
)

// Integration, area terraformremote: a remote keeps its upstream's signature of a version's SHA256SUMS as a signature of the role
// registry (R-TF-016, Q-SIG-499); its check reads the key the stored download answer names, and the details of the zip list the
// SHA256SUMS as the document that covers it, with that signature. A further platform's download answer has the signature checked again
// (R-SIG-006). Two zips of a few hundred bytes and their version's small documents.
func TestR_TF_016_TheUpstreamsSignatureIsKeptAsARegistrySignature(t *testing.T) {
	e := newEnv(t)
	r := e.start()
	repo := e.fresh()
	zip, _ := e.archiveOf(r, repo, provider, newer, linux)
	if a := e.get(r, repo, zip); a.Status != http.StatusOK {
		t.Fatalf("the zip: %d %s", a.Status, a.Body)
	}

	var got string
	testenv.WaitForExplained(t, "the upstream's signature checked", 20*time.Second, func() bool {
		got = e.st.Text(`SELECT coalesce(string_agg(s.role || ':' || s.state, ',' ORDER BY s.id), '')
		                   FROM signatures s JOIN signature_attachments a ON a.signature_id = s.id WHERE a.repo_id = $1`, e.repoID(repo))
		return got != "" && !strings.Contains(got, "pending")
	}, func() string {
		return e.st.SignatureDiagnosisOf(`s.id IN (SELECT a.signature_id FROM signature_attachments a WHERE a.repo_id = $1)`, e.repoID(repo))
	})
	if got != "registry:valid" {
		t.Fatalf("the repository's signatures: %q, want one registry signature, valid by the key the download answer names", got)
	}

	sums := terraformstub.SumsName("null", newer)
	stored := "mirror/" + e.pkg(provider) + "/" + newer + "/" + terraformstub.ZipName("null", newer, linux)
	a := e.st.Do(r, http.MethodGet, "/api/v1/projects/"+project+"/repositories/"+repo+"/signatures?path="+url.QueryEscape(stored), e.admin, nil)
	var rep struct {
		Covering []struct {
			Release, Suite string
			Signatures     []struct {
				Role, State string
			}
		}
	}
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &rep) != nil {
		t.Fatalf("the zip's signatures: %d %.300s", a.Status, a.Body)
	}
	if len(rep.Covering) != 1 || rep.Covering[0].Suite != sums || !strings.HasSuffix(rep.Covering[0].Release, "/"+newer+"/"+sums) ||
		len(rep.Covering[0].Signatures) != 1 || rep.Covering[0].Signatures[0].Role != "registry" {
		t.Errorf("the zip's covering documents: %.600s, want the SHA256SUMS %s with one registry signature", a.Body, sums)
	}

	// The download answer of a platform nobody asked for yet (the version document reads the first's) is stored, so the signature is checked again with the keys it names (R-SIG-006).
	e.st.Exec(`UPDATE signatures s SET state = 'no_key' FROM signature_attachments a WHERE a.signature_id = s.id AND a.repo_id = $1`, e.repoID(repo))
	zip, _ = e.archiveOf(r, repo, provider, newer, terraformstub.Platform{OS: "linux", Arch: "arm64"})
	if a := e.get(r, repo, zip); a.Status != http.StatusOK {
		t.Fatalf("the zip of another platform: %d %s", a.Status, a.Body)
	}
	testenv.WaitFor(t, "the signature checked again with the other platform's answer", 20*time.Second, func() bool {
		return e.st.Number(`SELECT count(*) FROM signatures s JOIN signature_attachments a ON a.signature_id = s.id
			WHERE a.repo_id = $1 AND s.state = 'valid'`, e.repoID(repo)) == 1
	})
}

// TestR_TF_016_TheKeyOfAVersionFollowsTheNewestCheck (Q-TF-14790): the details of a version a remote holds name the key that verified its
// SHA256SUMS last: one that appears, another one, and none once the upstream returns none, whether a zip or the version's document asked
// for the check. A check that fails changes nothing. Integration, area terraformremote, about 4 s: three zips of a few hundred bytes.
func TestR_TF_016_TheKeyOfAVersionFollowsTheNewestCheck(t *testing.T) {
	e := newEnv(t)
	r := e.start()
	repo := e.fresh()
	null := []string{provider}
	document := e.mirror(provider) + newer + ".json"
	for _, c := range []struct {
		what   string
		mode   terraformstub.Mode
		path   string
		status int
		want   string
	}{
		{"an upstream without keys", terraformstub.Mode{NoKeys: null}, e.zipPath(newer, linux), http.StatusOK, ""},
		{"a key that appears", terraformstub.Mode{}, e.zipPath(newer, terraformstub.Platform{OS: "linux", Arch: "arm64"}), http.StatusOK, terraformstub.UpstreamFingerprint},
		{"another key", terraformstub.Mode{OtherKey: null}, document, http.StatusOK, terraformstub.StrayFingerprint},
		{"a check that fails", terraformstub.Mode{AlteredSums: null}, document, http.StatusBadGateway, terraformstub.StrayFingerprint},
		{"no key any more", terraformstub.Mode{NoKeys: null}, e.zipPath(newer, terraformstub.Platform{OS: "darwin", Arch: "arm64"}), http.StatusOK, ""},
		{"a key again", terraformstub.Mode{}, document, http.StatusOK, terraformstub.UpstreamFingerprint},
		{"none again", terraformstub.Mode{NoKeys: null}, document, http.StatusOK, ""},
	} {
		e.stub.SetMode(c.mode)
		e.st.Exec(`UPDATE remote_cache_entries SET expires_at = now() - interval '1 minute' WHERE repo_id = $1 AND kind = 'metadata'`, e.repoID(repo))
		if a := e.get(r, repo, c.path); a.Status != c.status {
			t.Errorf("%s: %d %.300s, want %d", c.what, a.Status, a.Body, c.status)
		}
		a := e.st.Do(r, http.MethodGet, "/api/v1/packages/"+url.PathEscape(view.ID("terraform", e.pkg(provider)))+"/versions/"+newer, e.admin, nil)
		var d struct {
			Metadata struct {
				SignedBy string `json:"signedBy"`
			} `json:"metadata"`
		}
		if a.Status != http.StatusOK || json.Unmarshal(a.Body, &d) != nil {
			t.Fatalf("%s: the version's details: %d %.300s", c.what, a.Status, a.Body)
		}
		if d.Metadata.SignedBy != c.want {
			t.Errorf("%s: the details name the key %q, want %q", c.what, d.Metadata.SignedBy, c.want)
		}
	}
}
