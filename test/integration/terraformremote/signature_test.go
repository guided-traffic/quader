//go:build integration

package terraformremote

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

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
	testenv.WaitFor(t, "the upstream's signature checked", 20*time.Second, func() bool {
		got = e.st.Text(`SELECT coalesce(string_agg(s.role || ':' || s.state, ',' ORDER BY s.id), '')
		                   FROM signatures s JOIN signature_attachments a ON a.signature_id = s.id WHERE a.repo_id = $1`, e.repoID(repo))
		return got != "" && !strings.Contains(got, "pending")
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
