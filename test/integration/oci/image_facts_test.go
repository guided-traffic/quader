//go:build integration

package oci

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"testing"

	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_OCI_040_AnImagesFactsStandOnItsPageForWhoMayReadItsConfig: a push reads the image's configuration from the repository before
// it commits (R-OCI-040), so the version's page shows the configuration Buildx wrote (the fixture of the reader's unit test), the
// layers in the manifest's order and the image's facts: the annotation's description wins over the label's, a label gives what no
// annotation gives (R-OCI-039), and the word for the artifact is image (R-OCI-041). A person whose grant excludes the blobs' paths reads
// the version, its layers and its annotations, and none of the configuration or the labels (Q-OCI-273). The package list carries the
// annotation's description, and a second tag of the image stands as the version's other tag (R-OCI-041). One replica, one push of
// three blobs of bytes and a second tag, and a replica of the role api for the page's reads; about 3 s.
func TestR_OCI_040_AnImagesFactsStandOnItsPageForWhoMayReadItsConfig(t *testing.T) {
	p := newProto(t, protoOptions{replicas: 1, setup: func(p *proto) {
		p.pathUser("noblobs", []string{"read"}, nil, []string{"**/_blobs/**"})
	}})
	cfg, err := os.ReadFile("../../../internal/formats/oci/manifest/testdata/buildx-config.json")
	if err != nil {
		t.Fatal(err)
	}
	layer := []byte("one layer of bytes")
	m, _ := json.Marshal(map[string]any{
		"schemaVersion": 2, "mediaType": manifestType,
		"config": map[string]any{"mediaType": "application/vnd.oci.image.config.v1+json", "digest": digestOf(cfg), "size": len(cfg)},
		"layers": []any{map[string]any{"mediaType": "application/vnd.oci.image.layer.v1.tar+gzip", "digest": digestOf(layer), "size": len(layer)}},
		"annotations": map[string]string{
			"org.opencontainers.image.description": "From the annotation",
			"org.opencontainers.image.url":         "https://example.com/app",
		},
	})
	img := image{config: cfg, layers: [][]byte{layer}, manifest: m}
	want(t, p.pushImage(p.as("admin"), repoLocal, "facts/app", "1.0", img), http.StatusCreated, "")

	id := view.ID("oci", "facts/app")
	// The management API's requests go to a replica of the role api, which serves no package protocol and builds no format host
	// (R-ARCH-001, Q-ARCH-1070).
	apiRep := p.st.Start(t, testenv.ReplicaOptions{Name: "api-a", Role: "api"})
	detail := func(who string) map[string]any {
		t.Helper()
		tok := p.admin
		if who != "admin" {
			tok = p.quaderToken[who]
		}
		a := p.st.Do(apiRep, http.MethodGet, "/api/v1/packages/"+id+"/versions/1.0", tok, nil)
		if a.Status != http.StatusOK {
			t.Fatalf("%s reads the version: %d %s", who, a.Status, a.Body)
		}
		return a.JSON(t)["metadata"].(map[string]any)
	}

	md := detail("admin")
	if md["kind"] != "image" || md["description"] != "From the annotation" || md["homepage"] != "https://example.com/app" {
		t.Errorf("the image's facts: kind %v, description %v, homepage %v", md["kind"], md["description"], md["homepage"])
	}
	blobs, _ := md["blobs"].(map[string]any)
	own, _ := blobs[img.digest()].(map[string]any)
	if layers, _ := own["layers"].([]any); len(layers) != 1 || layers[0].(map[string]any)["digest"] != digestOf(layer) {
		t.Errorf("the layers: %v", own)
	}
	configs, _ := md["configs"].(map[string]any)
	c, _ := configs[img.digest()].(map[string]any)
	image, _ := c["image"].(map[string]any)
	env, _ := image["env"].([]any)
	if len(env) != 3 || env[2].(map[string]any)["value"] != "hello world" || image["user"] != "1000:1000" {
		t.Fatalf("the configuration read at the push: %v", c)
	}
	if h, _ := image["history"].([]any); len(h) != 11 {
		t.Errorf("the history has %d lines, want 11", len(h))
	}
	labeled, _ := md["labeled"].(map[string]any)
	if labeled["licenses"] != "Apache-2.0" || labeled["repositoryUrl"] != "https://example.com/quader/fixture" || labeled["description"] != nil {
		t.Errorf("the labels give what the annotations do not: %v", labeled)
	}

	md = detail("noblobs")
	if _, ok := md["configs"]; ok {
		t.Error("a person who may not read the config blob reads the configuration")
	}
	if _, ok := md["labeled"]; ok {
		t.Error("a person who may not read the config blob reads the labels' facts")
	}
	if md["description"] != "From the annotation" || md["blobs"] == nil {
		t.Errorf("the annotations and the layers stand for every reader of the version: %v", md)
	}

	// R-OCI-041: the other tags of the image stand with the version.
	want(t, p.putManifest(p.next(), p.as("admin"), repoLocal, "facts/app", "latest", manifestType, m), http.StatusCreated, "")
	a := p.st.Do(apiRep, http.MethodGet, "/api/v1/packages/"+id+"/versions/1.0", p.admin, nil)
	if aliases, _ := a.JSON(t)["aliases"].([]any); len(aliases) != 1 || aliases[0] != "latest" {
		t.Errorf("the other tags of the image: %v", a.JSON(t)["aliases"])
	}

	list := p.st.Do(apiRep, http.MethodGet, "/api/v1/packages?repository="+url.QueryEscape(project+"/"+repoLocal), p.admin, nil)
	var page struct {
		Items []struct {
			Name        string  `json:"name"`
			Description *string `json:"description"`
		} `json:"items"`
	}
	if list.Status != http.StatusOK || json.Unmarshal(list.Body, &page) != nil {
		t.Fatalf("the package list: %d %s", list.Status, list.Body)
	}
	for _, it := range page.Items {
		if it.Name == "facts/app" && (it.Description == nil || *it.Description != "From the annotation") {
			t.Errorf("the list's description: %v", it.Description)
		}
	}

	// R-OCI-039: the search finds the image by its annotation's description, whatever the case, through the statement OCIFindVersions;
	// a word only a label holds finds nothing (Q-OCI-273).
	search := func(text string) []any {
		t.Helper()
		r := p.st.Do(apiRep, http.MethodGet, "/api/v1/packages?q="+url.QueryEscape(text)+"&repository="+url.QueryEscape(project+"/"+repoLocal), p.admin, nil)
		if r.Status != http.StatusOK {
			t.Fatalf("search %q: %d %s", text, r.Status, r.Body)
		}
		items, _ := r.JSON(t)["items"].([]any)
		return items
	}
	if found := search("FROM THE ANNOT"); len(found) != 1 || found[0].(map[string]any)["name"] != "facts/app" {
		t.Errorf("the search by the description: %v", found)
	}
	if found := search("quader/fixture"); len(found) != 0 {
		t.Errorf("a label was searched: %v", found)
	}
}

// TestR_OCI_040_AConfigurationLeftUnreadIsDescribedFromWhatTheRepositoryHolds: an image whose stored configuration was not read (a
// job oci-describe that ended after its attempts) shows no configuration; the task describe, which a worker queues when it starts,
// queues the job oci-describe for it, which reads the stored configuration and completes the row without a client's request (R-OCI-040,
// Q-OCI-271); a run over the described store queues nothing. Each run is followed through its states until it succeeds, so a loaded
// host waits while the maintenance queue's one slot is taken and a run that errs fails at once (testenv.Stack.WaitJob). The same run
// settles a signature manifest whose stored layers were not read (R-SIG-063). One web replica and one worker, two pushes of a few bytes;
// about 3 s.
func TestR_OCI_040_AConfigurationLeftUnreadIsDescribedFromWhatTheRepositoryHolds(t *testing.T) {
	p := newProto(t, protoOptions{replicas: 1})
	cfg := []byte(`{"architecture":"amd64","os":"linux","config":{"Env":["MODE=old"],"Labels":{"org.opencontainers.image.title":"old"}}}`)
	layer := []byte("a layer stored before")
	m, _ := json.Marshal(map[string]any{
		"schemaVersion": 2, "mediaType": manifestType,
		"config": map[string]any{"mediaType": "application/vnd.oci.image.config.v1+json", "digest": digestOf(cfg), "size": len(cfg)},
		"layers": []any{map[string]any{"mediaType": "application/vnd.oci.image.layer.v1.tar+gzip", "digest": digestOf(layer), "size": len(layer)}},
	})
	img := image{config: cfg, layers: [][]byte{layer}, manifest: m}
	want(t, p.pushImage(p.as("admin"), repoLocal, "facts/old", "1.0", img), http.StatusCreated, "")
	// The row as a configuration the job did not read leaves it.
	p.st.Exec(`UPDATE oci_manifests SET config_facts = NULL WHERE name = 'facts/old'`)

	// A signature manifest whose stored layers were not read.
	payload := []byte(`{"critical":{"type":"cosign container image signature"},"optional":null}`)
	m, _ = json.Marshal(map[string]any{
		"schemaVersion": 2, "mediaType": manifestType,
		"config": map[string]any{"mediaType": "application/vnd.oci.image.config.v1+json", "digest": digestOf([]byte(`{}`)), "size": 2},
		"layers": []any{map[string]any{"mediaType": "application/vnd.dev.cosign.simplesigning.v1+json", "digest": digestOf(payload), "size": len(payload)}},
	})
	want(t, p.pushImage(p.as("admin"), repoLocal, "facts/signature", "1.0", image{config: []byte(`{}`), layers: [][]byte{payload}, manifest: m}), http.StatusCreated, "")
	attachment := func() string {
		return p.st.Text(`SELECT format('%s %s %s', attachment, image, layers_unread) FROM oci_manifests WHERE name = 'facts/signature'`)
	}
	if got := attachment(); got != "t f f" {
		t.Fatalf("the pushed signature manifest is %q as attachment, image, unread, want an attachment", got)
	}
	p.st.Exec(`UPDATE oci_manifests SET attachment = false, image = true, layers_unread = true WHERE name = 'facts/signature'`)

	id := view.ID("oci", "facts/old")
	metadata := func() map[string]any {
		t.Helper()
		a := p.st.Do(p.reps[0], http.MethodGet, "/api/v1/packages/"+id+"/versions/1.0", p.admin, nil)
		if a.Status != http.StatusOK {
			t.Fatalf("the version: %d %s", a.Status, a.Body)
		}
		return a.JSON(t)["metadata"].(map[string]any)
	}
	configs, _ := metadata()["configs"].(map[string]any)
	if c, _ := configs[img.digest()].(map[string]any); c == nil || c["image"] != nil || c["unreadable"] != "not-read" {
		t.Fatalf("a configuration not read: %v", configs)
	}

	revision := func() int64 { return p.st.Number(`SELECT rev_seq FROM packages WHERE name = 'facts/old'`) }
	undescribed := revision()

	// The worker's start queues the run of describe (one row: the kind coalesces), which queues oci-describe for the row.
	p.st.Start(t, testenv.ReplicaOptions{Name: "worker", Role: "worker"})
	if queued := describeRun(t, p.st, p.st.Text(`SELECT id::text FROM job WHERE kind = 'describe' ORDER BY created_at LIMIT 1`)); queued != 2 {
		t.Fatalf("the run at the worker's start queued %d jobs oci-describe, want 2: the configuration and the layers left unread", queued)
	}
	p.st.WaitJobsOfKind(t, "oci-describe")
	if got := attachment(); got != "t f f" {
		t.Errorf("the signature manifest is %q as attachment, image, unread after the run, want an attachment", got)
	}
	configs, _ = metadata()["configs"].(map[string]any)
	c, _ := configs[img.digest()].(map[string]any)
	image, _ := c["image"].(map[string]any)
	if env, _ := image["env"].([]any); len(env) != 1 || env[0].(map[string]any)["value"] != "old" {
		t.Fatalf("the configuration read from the stored blob: %v", c)
	}
	// What was read raised the package's revision, so that the Bastions' catalogue renders it again (bastion.md R-BAS-105).
	if rev := revision(); rev != undescribed+1 {
		t.Errorf("the image's revision is %d after its configuration is read, want %d", rev, undescribed+1)
	}

	// A run over the described store finds nothing left.
	p.st.WaitJobsOfKind(t, "describe")
	before := p.st.Number(`SELECT count(*) FROM job WHERE kind = 'oci-describe'`)
	a := p.st.Do(p.reps[0], http.MethodPost, "/api/v1/system/tasks/describe/run", p.admin, nil)
	if a.Status != http.StatusAccepted {
		t.Fatalf("the run of describe: %d %s", a.Status, a.Body)
	}
	ref, _ := a.JSON(t)["job"].(map[string]any)
	jobID, _ := ref["id"].(string)
	if queued := describeRun(t, p.st, jobID); queued != 0 {
		t.Errorf("a run over the described store queued %d jobs oci-describe", queued)
	}
	if after := p.st.Number(`SELECT count(*) FROM job WHERE kind = 'oci-describe'`); after != before {
		t.Errorf("a run over the described store queued %d jobs", after-before)
	}
}

// describeRun follows the run of the task describe with the job id until it succeeds and returns how many jobs it queued; a run that
// stopped at a bound to continue later (remotedescribe.Result's state "continued") fails the test, since a test's store holds a few rows.
func describeRun(t *testing.T, st *testenv.Stack, jobID string) int {
	t.Helper()
	end := st.WaitJob(t, jobID)
	var res struct {
		State  string `json:"state"`
		Queued int    `json:"queued"`
	}
	if err := json.Unmarshal([]byte(end.Result), &res); err != nil || res.State != "done" {
		t.Fatalf("the run of describe %s: result %q (%v)", jobID, end.Result, err)
	}
	return res.Queued
}
