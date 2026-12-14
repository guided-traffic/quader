//go:build integration

package bastion

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	_ "github.com/guided-traffic/quader/internal/formats/all"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/hfstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/stubkit"
)

// A Hugging Face model in the public catalogue (formats/huggingface.md R-HF-014, bastion.md R-BAS-104, R-BAS-105): a public remote over
// the counting stub of the Hub (test/hfstub), whose commits the builder lists with their refs and dates as the main installation's own
// list does. The stub runs in the test process on TLS as hub.localhost; the main replica reaches it through app.Options.DialOverride.

const hfRemote = testenv.DefaultProject + "/hf-remote"

// hubWorld is the world of the role all with the web interface on and the public Hugging Face remote web/hf-remote over a stub of the
// Hub, whose metadata period is 1 s so that a moved branch is read again within the case.
func hubWorld(t *testing.T) (*world, *hfstub.Server) {
	t.Helper()
	ss, err := stubkit.NewSelfSigned("bastion-hub", hfstub.LoopbackHosts...)
	if err != nil {
		t.Fatal(err)
	}
	stub, err := hfstub.New(hfstub.Config{})
	if err != nil {
		t.Fatal(err)
	}
	run, err := stub.Start("127.0.0.1:0", ss.ServerConfig())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = run.Close() })
	ca := testenv.WriteFile(t, t.TempDir(), "hub-ca.pem", string(ss.CAPEM))
	w := newWorld(t, worldOptions{
		Role:         "all",
		Switches:     func(string) iface.Switches { return iface.Switches{GUI: true} },
		CAFiles:      []string{filepath.ToSlash(ca)},
		DialOverride: run.DialOverride(),
		Seed: func(w *world) {
			doc, err := json.Marshal(map[string]any{"remote": map[string]any{
				"url": run.URL + "/", "extraHosts": []any{}, "authMode": "none", "username": "", "password": nil, "clientCertificate": nil,
				"headers": []any{}, "forwardAuthOnRedirect": false, "outboundProxy": map[string]any{"mode": "direct"}, "connectTimeoutMs": 5000,
				"readTimeoutMs": 15000, "sourceNetwork": nil, "cacheFillAction": "read", "downloadOnProbe": false,
				"cache": map[string]any{
					"storeArtifacts": true, "metadataTtlSeconds": 1, "metadataRefreshTimeoutSeconds": 10, "notFoundTtlSeconds": 300,
					"maxStaleSeconds": 0, "unusedRetentionHours": 0,
				},
				"integrity":    map[string]any{"checksumPolicy": "verify-if-available", "blockUnexpectedContentTypes": false, "allowedContentTypes": []any{}},
				"availability": map[string]any{"mode": "online", "failureThreshold": 3, "circuitOpenSeconds": 30},
				"limits":       map[string]any{"maxArtifactBytes": 50_000_000_000, "maxMetadataBytes": nil, "maxConcurrentFetches": 16},
			}})
			if err != nil {
				t.Fatal(err)
			}
			w.st.Repository(hfRemote, "remote", "huggingface", string(doc))
		},
	})
	// The Bastion's handshake reports the base URL the documents are rendered on (R-BAS-104).
	if a := w.api("GET", iface.PathHandshake, w.bst, nil, iface.HeaderInterface, strconv.Itoa(iface.InterfaceVersion),
		"X-Forwarded-Proto", "https", "X-Forwarded-Host", baseHost); a.Status != http.StatusOK {
		t.Fatalf("handshake: %d %s", a.Status, a.Body)
	}
	w.anonymousPolicy()
	w.mustAPI("PATCH", "/api/v1/projects/"+testenv.DefaultProject+"/repositories/hf-remote", http.StatusOK,
		map[string]any{"visibility": map[string]any{"artifacts": "public", "wiki": "public"}},
		"If-Match", "*", "Content-Type", "application/merge-patch+json")
	return w, stub
}

// hubGet is a client's read below the remote's URL, as the administrator; it answers the commit the remote served.
func (w *world) hubGet(path string) string {
	w.t.Helper()
	a := w.api("GET", "/api/huggingface/"+hfRemote+"/"+path, w.admin, nil)
	if a.Status != http.StatusOK {
		w.t.Fatalf("GET %s: %d %s", path, a.Status, a.Body)
	}
	return a.Header.Get("X-Repo-Commit")
}

// commitRow is what the builder's list of a model's commits carries of a commit.
type commitRow struct {
	Version     string `json:"version"`
	CommittedAt string `json:"committedAt"`
	Refs        []struct {
		Name string `json:"name"`
		Kind string `json:"kind"`
	} `json:"refs"`
}

// modelVersions reads the catalogue's list of the model's versions (packages/<id>/versions) through the batch, by commit.
func (w *world) modelVersions(id string) map[string]commitRow {
	w.t.Helper()
	path := iface.CataloguePath{Kind: iface.CatalogueVersions, Package: id}.String()
	raw, ok := w.documents(iface.CatalogueChanges{Entries: []iface.CatalogueChange{{Path: path}}})[path]
	if !ok {
		w.t.Fatalf("the catalogue holds no %s", path)
	}
	var list struct {
		Items []commitRow `json:"items"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		w.t.Fatalf("%s: %v %s", path, err, raw)
	}
	out := map[string]commitRow{}
	for _, it := range list.Items {
		out[it.Version] = it
	}
	return out
}

// refsText writes a row's refs as "name kind" pairs, in their order.
func refsText(r commitRow) []string {
	var out []string
	for _, ref := range r.Refs {
		out = append(out, ref.Name+" "+ref.Kind)
	}
	return out
}

// TestR_HF_014_R_BAS_105_TheBastionsListOfAModelNamesAndDatesEachCommit: a client fetches a file of t/tiny through main, the stub moves
// main to a second commit, and after the metadata period the client fetches the file of the new commit. The builder's list of the model
// names the second commit by main and the first by the ref it was stored through ("formerly main"), each with its upstream date, the
// second the newer. A client then lists the model's refs, which name the first commit by its tag v1.0: no version and no file is new,
// and the next run renders the model's list again with the tag, since the stored documents that name the commits are part of the
// model's fingerprint (Q-BAS-566). Integration, the area bastion; two files of a few hundred bytes and three metadata documents, about 2 s
// beside the world's start, 1.3 s of it the period.
func TestR_HF_014_R_BAS_105_TheBastionsListOfAModelNamesAndDatesEachCommit(t *testing.T) {
	w, stub := hubWorld(t)
	start := time.Now()
	first := w.hubGet(hfstub.ModelTiny + "/resolve/main/config.json")
	fetched := time.Now()
	second, err := stub.MoveBranch(hfstub.ModelTiny, hfstub.DefaultBranch)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Until(fetched.Add(1300 * time.Millisecond)))
	if got := w.hubGet(hfstub.ModelTiny + "/resolve/main/config.json"); got != second || first == "" || first == second {
		t.Fatalf("the commits served: %q then %q, want the stub's second %q", first, got, second)
	}

	id := view.ID("huggingface", hfstub.ModelTiny)
	w.runBuilder()
	rows := w.modelVersions(id)
	a, b := rows[first], rows[second]
	if len(rows) != 2 || a.CommittedAt == "" || b.CommittedAt == "" || b.CommittedAt <= a.CommittedAt {
		t.Fatalf("the list names the commits %v; want two, each dated, the second (%s) newer than the first (%s)", rows, b.CommittedAt, a.CommittedAt)
	}
	if got := refsText(b); len(got) != 1 || got[0] != "main branch" {
		t.Errorf("the second commit is named %v, want main", got)
	}
	if got := refsText(a); len(got) != 1 || got[0] != "main former" {
		t.Errorf("the first commit is named %v, want formerly main", got)
	}

	// The refs name the first commit by its tag: the next run reads the model's list again.
	w.hubGet("api/models/" + hfstub.ModelTiny + "/refs")
	w.runBuilder()
	rows = w.modelVersions(id)
	if got := refsText(rows[first]); len(got) != 1 || got[0] != hfstub.TagTiny+" tag" {
		t.Errorf("after the refs were read the first commit is named %v, want %s", got, hfstub.TagTiny)
	}
	if got := refsText(rows[second]); len(got) != 1 || got[0] != "main branch" {
		t.Errorf("after the refs were read the second commit is named %v, want main", got)
	}
	t.Logf("the case took %s beside the world's start", time.Since(start).Round(100*time.Millisecond))
}
