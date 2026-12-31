//go:build integration

package ociremote

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/ocistub"
)

// A probe starts the download (repositories-and-proxy.md R-REPO-065, W-25): a client that asks a remote repository for the manifest of a
// tag, or a HEAD of it, and fetches nothing else, makes the repository download the image of the platforms of oci.platforms in the
// background, as a row of its download queue that a worker runs (remote-curation.md R-CUR-013), as the system's work once step 9a of the
// client admits it (usage-and-limits.md R-LIM-037).

// The repositories of these tests, besides newEnv's: the stub's registry, the platforms linux/amd64 only, but rProbe2.
const (
	rProbe    = "oci-probe"     // the switch on (the default)
	rProbe2   = "oci-probe-2"   // the platforms linux/amd64 and linux/arm64, the default of oci.platforms
	rProbeOff = "oci-probe-off" // downloadOnProbe false
	rProbeX   = "oci-probe-x"   // the delivery rule "package library/nginx block"
	// Virtual repositories over each of them (Q-REPO-367).
	rProbeV    = "oci-probe-v"
	rProbeVOff = "oci-probe-voff"
	rProbeVX   = "oci-probe-vx"
)

// probeEnv is newEnv with the three repositories and one replica of the role all, which runs the jobs of the background downloads.
// It runs on Valkey: step 9a decides on the caller's budget and the remote's ceiling across the replicas, which only Valkey's count is
// (Q-ARCH-1321).
func probeEnv(t *testing.T) (*renv, *testenv.Replica) {
	t.Helper()
	e := newEnv(t, options{valkey: true, env: []string{
		"QUADER_LIMITS_FLUSH_INTERVAL=200ms", "QUADER_LIMITS_USAGE_FLUSH_INTERVAL=1s", "QUADER_JOBS_POLL_INTERVAL=200ms",
	}})
	for key, extra := range map[string]map[string]any{
		rProbe:    {},
		rProbe2:   {},
		rProbeOff: {"downloadOnProbe": false},
		rProbeX:   {},
	} {
		e.probeRepo(key, extra)
	}
	for key, member := range map[string]string{rProbeV: rProbe, rProbeVOff: rProbeOff, rProbeVX: rProbeX} {
		e.st.Repository(key, "virtual", "oci", "{}")
		e.st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
			SELECT v.id, 0, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $2`, key, member)
	}
	reader := testenv.Person{ID: e.st.Text(`SELECT id::text FROM principal WHERE kind = 'user' AND name = 'reader'`), Name: "reader", Kind: "user"}
	e.st.Policy("probe-readers", []string{"read"}, []string{rProbe, rProbe2, rProbeOff, rProbeX, rProbeV, rProbeVOff, rProbeVX}, reader)
	rep := e.st.Start(t, testenv.ReplicaOptions{
		Name: "all-1", Role: "all", DialOverride: e.dial, Env: []string{"QUADER_STORAGE_STATS_FLUSH_INTERVAL=1s"},
	})
	return e, rep
}

// probeRepo creates a remote of the stub's registry whose oci.platforms is linux/amd64 (rProbe2: and linux/arm64), in the canonical form e.repo writes (the row
// is written as stored), with members of the remote section replaced.
func (e *renv) probeRepo(key string, remoteExtra map[string]any) {
	e.t.Helper()
	remote := map[string]any{
		"url": e.run.URL, "authMode": "none", "username": "", "password": nil, "clientCertificate": nil, "headers": []any{},
		"forwardAuthOnRedirect": false, "outboundProxy": map[string]any{"mode": "direct"}, "connectTimeoutMs": 5000, "readTimeoutMs": 15000,
		"sourceNetwork": nil, "cacheFillAction": "read", "downloadOnProbe": true,
		"extraHosts": []any{
			map[string]any{"pattern": ocistub.LoopbackRealmHost, "sendCredentials": false},
			map[string]any{"pattern": ocistub.LoopbackCDNHost, "sendCredentials": false},
		},
		"cache": map[string]any{
			"storeArtifacts": true, "metadataTtlSeconds": 300, "metadataRefreshTimeoutSeconds": 10, "notFoundTtlSeconds": 60,
			"maxStaleSeconds": 0, "unusedRetentionHours": 0,
		},
		"integrity":    map[string]any{"checksumPolicy": "verify-if-available", "blockUnexpectedContentTypes": true, "allowedContentTypes": []any{}},
		"availability": map[string]any{"mode": "online", "failureThreshold": 3, "circuitOpenSeconds": 30},
		"limits":       map[string]any{"maxArtifactBytes": nil, "maxMetadataBytes": nil, "maxConcurrentFetches": 16},
	}
	for k, v := range remoteExtra {
		remote[k] = v
	}
	platforms := []string{"linux/amd64"}
	if key == rProbe2 {
		platforms = append(platforms, "linux/arm64")
	}
	body := map[string]any{"remote": remote, "oci": map[string]any{"platforms": platforms}}
	doc, err := json.Marshal(body)
	if err != nil {
		e.t.Fatal(err)
	}
	e.st.Repository(key, "remote", "oci", string(doc))
	if key == rProbeX {
		e.st.DeliveryRule(key, testenv.PackageRule("library/nginx", "block"))
	}
}

// platformOf finds the child of an index of the stub by its platform, and the attestation of that child.
func platformOf(t *testing.T, idx ocistub.ImageInfo, platform string) (img, attestation ocistub.ImageInfo) {
	t.Helper()
	for _, m := range idx.Manifests {
		if m.Platform == platform {
			img = m
		}
	}
	for _, m := range idx.Manifests {
		if m.AttestationFor != "" && m.AttestationFor == img.Digest {
			attestation = m
		}
	}
	if img.Digest == "" {
		t.Fatalf("the stub's index has no %s: %+v", platform, idx)
	}
	return img, attestation
}

func blobsOf(m ocistub.ImageInfo) []string {
	var out []string
	if m.Config != nil {
		out = append(out, m.Config.Digest)
	}
	for _, l := range m.Layers {
		out = append(out, l.Digest)
	}
	return out
}

// storedPaths counts the items of a repository whose path is one of paths.
func (e *renv) stored(repo string, paths ...string) int64 {
	return e.st.Number(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = $1 AND i.path = ANY($2) AND i.trashed_at IS NULL`, repo, paths)
}

func TestR_REPO_065_AProbeOfATagDownloadsTheImageOfTheListedPlatformsInTheBackground(t *testing.T) {
	e, rep := probeEnv(t)
	idx, err := e.stub.Image("library/alpine", "3.20")
	if err != nil {
		t.Fatal(err)
	}
	amd, amdAtt := platformOf(t, idx, "linux/amd64")
	arm, _ := platformOf(t, idx, "linux/arm64/v8")

	if a := e.get(rep, rProbe, "library/alpine/manifests/3.20"); a.Status != http.StatusOK {
		t.Fatalf("the probe: %d %s", a.Status, a.Body)
	}
	want := []string{"library/alpine/_manifests/" + amd.Digest}
	for _, b := range blobsOf(amd) {
		want = append(want, "library/alpine/_blobs/"+b)
	}
	if amdAtt.Digest != "" {
		want = append(want, "library/alpine/_manifests/"+amdAtt.Digest)
		for _, b := range blobsOf(amdAtt) {
			want = append(want, "library/alpine/_blobs/"+b)
		}
	}
	testenv.WaitFor(t, "the background download of the linux/amd64 image", 60*time.Second, func() bool {
		return e.stored(rProbe, want...) == int64(len(want))
	})
	c := e.stub.Counts()
	if n := c.ManifestGets("library/alpine", arm.Digest); n != 0 {
		t.Errorf("the platform the list leaves out was asked %d times", n)
	}
	for _, b := range blobsOf(arm) {
		if c.BlobFetches(b) != 0 {
			t.Errorf("a blob of linux/arm64 was fetched: %s", b)
		}
	}

	t.Run("R-API-080 R-API-081 the tag is listed with the size of the platform held, partial, and the client's download", func(t *testing.T) {
		e := e.at(t)
		var vs []map[string]any
		testenv.WaitFor(t, "the tag listed with its download", 30*time.Second, func() bool {
			got := e.listing(rep, e.reader, rProbe)["library/alpine"]
			if got == nil {
				return false
			}
			vs = e.tags(rep, e.reader, got["id"].(string), rProbe)
			return len(vs) == 1 && vs[0]["downloadCount"] == float64(1)
		})
		if size, _ := vs[0]["sizeBytes"].(float64); size <= 0 || vs[0]["sizePartial"] != true {
			t.Errorf("the tag lists the size %v (partial %v), want the size of linux/amd64, partial", vs[0]["sizeBytes"], vs[0]["sizePartial"])
		}
	})

	t.Run("R-LIM-037 the background download is the system's: one background download, its upstream requests and the uncached bytes", func(t *testing.T) {
		e := e.at(t)
		reader, system := e.usageOf(rProbe, "user", e.readerID()), e.usageOf(rProbe, "system", "system")
		// The decision's row arrives with the probe; the download's exchanges and bytes with the flushes after the worker read them:
		// one exchange for every file but the tag's manifest, which the probe fetched.
		testenv.WaitFor(t, "the system's usage of the background download", 30*time.Second, func() bool {
			return system("background_fetches") == 1 && system("upstream_requests") >= int64(len(want)-1) && system("uncached_bytes") > 0
		})
		if bg, up := reader("background_fetches"), reader("upstream_requests"); bg != 0 || up >= int64(len(want)-1) {
			t.Errorf("the reader was charged %d background downloads and %d upstream requests, want none and its fetch of the tag", bg, up)
		}
	})

	t.Run("R-CUR-013 the download is a row of origin probe, done with its counters", func(t *testing.T) {
		e := e.at(t)
		testenv.WaitFor(t, "the probe's row done", 30*time.Second, func() bool {
			return e.st.Number(`SELECT count(*) FROM remote_download d JOIN repositories r ON r.id = d.repo_id
				WHERE r.key = $1 AND d.origin = 'probe' AND d.name = 'library/alpine' AND d.version = '3.20' AND d.state = 'done'
				AND d.outcome = 'completed'`, rProbe) == 1
		})
		files := e.st.Number(`SELECT d.files FROM remote_download d JOIN repositories r ON r.id = d.repo_id
			WHERE r.key = $1 AND d.origin = 'probe' AND d.version = '3.20'`, rProbe)
		stored := e.st.Number(`SELECT d.stored + d.present FROM remote_download d JOIN repositories r ON r.id = d.repo_id
			WHERE r.key = $1 AND d.origin = 'probe' AND d.version = '3.20'`, rProbe)
		if files < int64(len(want)) || stored != files {
			t.Errorf("the row counts %d files, %d stored or present; want at least %d, all of them", files, stored, len(want))
		}
	})

	t.Run("a second probe of the stored image starts nothing", func(t *testing.T) {
		e := e.at(t)
		jobs, taken := e.st.Number(`SELECT count(*) FROM remote_download WHERE origin = 'probe'`), e.decisions(rep, rProbe)
		if a := e.get(rep, rProbe, "library/alpine/manifests/3.20"); a.Status != http.StatusOK {
			t.Fatalf("the second probe: %d", a.Status)
		}
		// A row is inserted before its decision is counted.
		testenv.WaitFor(t, "the decision on the second probe", 30*time.Second, func() bool { return e.decisions(rep, rProbe) > taken })
		if n := e.st.Number(`SELECT count(*) FROM remote_download WHERE origin = 'probe'`); n != jobs {
			t.Errorf("%d jobs after the second probe, %d before", n, jobs)
		}
	})
}

func TestR_REPO_065_AHeadOfATagListsItOnceTheBackgroundDownloadStoredTheImage(t *testing.T) {
	e, rep := probeEnv(t)
	if a := e.do(rep, http.MethodHead, rProbe, "acme/a/manifests/1.0"); a.Status != http.StatusOK {
		t.Fatalf("HEAD of the tag: %d %s", a.Status, a.Body)
	}
	var vs []map[string]any
	testenv.WaitFor(t, "the tag listed after its background download", 60*time.Second, func() bool {
		got := e.listing(rep, e.reader, rProbe)["acme/a"]
		if got == nil {
			return false
		}
		vs = e.tags(rep, e.reader, got["id"].(string), rProbe)
		return len(vs) == 1
	})
	if vs[0]["version"] != "1.0" || vs[0]["downloadCount"] != float64(0) || vs[0]["lastDownloadedAt"] != nil {
		t.Errorf("the tag a client only asked about: %v, want 1.0 with no download", vs[0])
	}
	if size, _ := vs[0]["sizeBytes"].(float64); size <= 0 || vs[0]["sizePartial"] == true {
		t.Errorf("an image of one platform lists the size %v (partial %v), want its whole size", vs[0]["sizeBytes"], vs[0]["sizePartial"])
	}
}

// The switch downloadOnProbe off and a delivery rule that refuses the image start no background download (R-REPO-065, R-CUR-003).
func TestR_REPO_065_TheSwitchAndTheRulesStopABackgroundDownload(t *testing.T) {
	e, rep := probeEnv(t)
	busy, err := e.stub.Image("library/busybox", "latest")
	if err != nil {
		t.Fatal(err)
	}
	amd, _ := platformOf(t, busy, "linux/amd64")
	if a := e.get(rep, rProbeOff, "library/busybox/manifests/latest"); a.Status != http.StatusOK {
		t.Fatalf("the probe of the remote without the switch: %d", a.Status)
	}
	if a := e.get(rep, rProbeX, "library/nginx/manifests/latest"); a.Status != http.StatusForbidden {
		t.Fatalf("the blocked image answers %d, want the rule's 403 (R-CUR-004)", a.Status)
	}
	// A row is inserted before its decision is counted; one on the blocked image would have begun before its 403.
	e.awaitDecision(rep, rProbeOff, "off")
	rep.App.FormatHost().WaitProbes()
	if n := e.st.Number(`SELECT count(*) FROM remote_download WHERE origin = 'probe'`); n != 0 {
		t.Errorf("%d background downloads were queued", n)
	}
	for _, b := range blobsOf(amd) {
		if e.stub.Counts().BlobFetches(b) != 0 {
			t.Errorf("a blob of busybox was fetched: %s", b)
		}
	}
	nginx, err := e.stub.Image("library/nginx", "latest")
	if err != nil {
		t.Fatal(err)
	}
	if n := e.stub.Counts().ManifestGets("library/nginx", ""); n != 0 || len(nginx.Manifests) == 0 {
		t.Errorf("the blocked image was asked %d times", n)
	}
}

// R-LIM-022, R-LIM-026, R-LIM-037: with the caller's upstream budget used up, enforce answers the probe from what it can and starts nothing;
// audit starts the download and records that it would have been limited.
func TestR_LIM_037_TheUpstreamBudgetOfTheProbesCallerDecides(t *testing.T) {
	e, rep := probeEnv(t)
	put := func(path string, body any, mt string) {
		t.Helper()
		raw, _ := json.Marshal(body)
		h := []string{"If-Match", "*"}
		if mt != "" {
			h = append(h, "Content-Type", mt)
		}
		method := http.MethodPut
		if mt != "" {
			method = http.MethodPatch
		}
		if a := e.st.Do(rep, method, path, e.admin, raw, h...); a.Status != http.StatusOK {
			t.Fatalf("%s: %d %s", path, a.Status, a.Body)
		}
	}
	// One upstream request an hour: the probe's own fetch of the tag takes it, the decision on the background download finds none.
	put("/api/v1/limits/profiles/standard", map[string]any{"name": "Standard", "description": "test", "figures": map[string]any{"upstreamRequestsPerHour": 1}}, "")
	e.st.AwaitLimits(t)
	other, err := e.stub.Image("other/c", "1.0")
	if err != nil {
		t.Fatal(err)
	}
	a1, err := e.stub.Image("acme/a", "1.1")
	if err != nil {
		t.Fatal(err)
	}
	reader := e.st.Text(`SELECT id::text FROM principal WHERE kind = 'user' AND name = 'reader'`)
	events := func(mode string) int64 {
		return e.st.Number(`SELECT COALESCE(sum(count), 0) FROM usage_limit_event WHERE granularity = '5m' AND subject_ref = $1 AND figure = 'upstreamRequestsPerHour' AND mode = $2`, reader, mode)
	}

	t.Run("enforce: the probe is answered and nothing is downloaded", func(t *testing.T) {
		e := e.at(t)
		limits := e.st.ExpectClusterLimits(t)
		if a := e.get(rep, rProbe, "other/c/manifests/1.0"); a.Status != http.StatusOK {
			t.Fatalf("the probe: %d %s", a.Status, a.Body)
		}
		testenv.WaitFor(t, "the limit the decision met", 30*time.Second, func() bool { return events("enforce") >= 1 })
		limits()
		e.awaitDecision(rep, rProbe, "limited")
		for _, b := range blobsOf(other) {
			if e.stub.Counts().BlobFetches(b) != 0 {
				t.Errorf("a blob was fetched for a caller without upstream budget: %s", b)
			}
		}
		if n := e.st.Number(`SELECT count(*) FROM remote_download WHERE origin = 'probe'`); n != 0 {
			t.Errorf("%d background downloads were queued", n)
		}
	})

	t.Run("audit: the download starts and would have been limited", func(t *testing.T) {
		e := e.at(t)
		put("/api/v1/limits/settings", map[string]any{"mode": "audit"}, "application/merge-patch+json")
		e.st.AwaitLimits(t)
		if a := e.get(rep, rProbe, "acme/a/manifests/1.1"); a.Status != http.StatusOK {
			t.Fatalf("the probe in audit: %d %s", a.Status, a.Body)
		}
		var want []string
		for _, b := range blobsOf(a1) {
			want = append(want, "acme/a/_blobs/"+b)
		}
		testenv.WaitFor(t, "the background download in audit", 60*time.Second, func() bool { return e.stored(rProbe, want...) == int64(len(want)) })
		testenv.WaitFor(t, "the would_limit of the decision", 30*time.Second, func() bool { return events("audit") >= 1 })
	})
}

// awaitDecision waits until the replica took a decision on a probe of the repository with the outcome (quader_remote_downloads_total,
// R-CUR-019): a decision that ended so queued nothing, and nothing of it follows.
func (e *renv) awaitDecision(rep *testenv.Replica, repo, outcome string) {
	e.t.Helper()
	series := `quader_remote_downloads_total{origin="probe",outcome="` + outcome + `",repo="` + testenv.DefaultProject + "/" + repo + `"}`
	testenv.WaitFor(e.t, "the decision "+outcome+" on a probe of "+repo, 30*time.Second, func() bool {
		return testenv.MetricValue(rep.Metrics(e.t), series) >= 1
	})
}

// decisions is how many decisions on probes of the repository the replica took, whatever their outcome; the series completed counts the
// ends of the downloads.
func (e *renv) decisions(rep *testenv.Replica, repo string) (n float64) {
	e.t.Helper()
	text := rep.Metrics(e.t)
	for _, outcome := range []string{"started", "stored", "active", "failed", "limited", "off", "not_admitted", "queue_full", "busy"} {
		series := `quader_remote_downloads_total{origin="probe",outcome="` + outcome + `",repo="` + testenv.DefaultProject + "/" + repo + `"}`
		n += max(0, testenv.MetricValue(text, series))
	}
	return n
}

// readerID is the principal ID of the person reader, the subject_ref of its usage rows.
func (e *renv) readerID() string {
	return e.st.Text(`SELECT id::text FROM principal WHERE kind = 'user' AND name = 'reader'`)
}

// usageOf sums a column of the five-minute usage rows of one subject at the repository key.
func (e *renv) usageOf(key, kind, ref string) func(column string) int64 {
	return func(column string) int64 {
		return e.st.Number(`SELECT COALESCE(sum(b.`+column+`), 0) FROM usage_bucket b JOIN repositories r ON r.id = b.repository_id
			WHERE b.granularity = '5m' AND b.subject_kind = $1 AND b.subject_ref = $2 AND r.key = $3`, kind, ref, key)
	}
}

// R-LIM-037 (revised on 2026-12-04 after the count of R-LIM-042's second table), R-REPO-065: a first pull of a tag whose index names
// linux/amd64 and linux/arm64, through a remote whose oci.platforms lists both, charges the caller for what it fetched, its platform,
// and the system for the download ahead of the other. The remote's ceiling of the caller's class counts both (the owner's answer to
// Q-LIM-315): a ceiling lowered afterwards below the two together refuses the caller's next upstream request, where the caller's own
// bytes alone would have left room. In-process integration, a few seconds, the stub's image of a few kilobytes.
func TestR_LIM_037_AFirstPullChargesTheCallerItsPlatformAndTheSystemTheOthers(t *testing.T) {
	e, rep := probeEnv(t)
	ceiling := func(bytes int64) {
		t.Helper()
		raw, _ := json.Marshal(map[string]any{
			"anonymous": map[string]any{"uncachedBytesPerHour": nil, "upstreamRequestsPerHour": nil},
			"signedIn":  map[string]any{"uncachedBytesPerHour": bytes, "upstreamRequestsPerHour": nil},
		})
		path := "/api/v1/projects/" + testenv.DefaultProject + "/repositories/" + rProbe2 + "/limits/ceilings"
		if a := e.st.Do(rep, http.MethodPut, path, e.admin, raw, "If-Match", "*"); a.Status != http.StatusOK {
			t.Fatalf("the ceiling: %d %s", a.Status, a.Body)
		}
		e.st.AwaitLimits(t)
	}
	ceiling(1 << 30) // a ceiling of the signed-in callers that refuses nothing of the pull, so that its window counts
	idx, err := e.stub.Image("library/alpine", "3.20")
	if err != nil {
		t.Fatal(err)
	}
	amd, _ := platformOf(t, idx, "linux/amd64")
	arm, _ := platformOf(t, idx, "linux/arm64/v8")
	size := func(m ocistub.ImageInfo) int64 {
		n := m.Size
		if m.Config != nil {
			n += m.Config.Size
		}
		for _, l := range m.Layers {
			n += l.Size
		}
		return n
	}
	// The client's pull of linux/amd64: the tag (a probe), the platform's manifest by digest, its config and layers.
	paths := []string{"library/alpine/manifests/3.20", "library/alpine/manifests/" + amd.Digest}
	for _, b := range blobsOf(amd) {
		paths = append(paths, "library/alpine/blobs/"+b)
	}
	for _, p := range paths {
		if a := e.get(rep, rProbe2, p); a.Status != http.StatusOK {
			t.Fatalf("%s: %d %s", p, a.Status, a.Body)
		}
	}
	armPaths := []string{"library/alpine/_manifests/" + arm.Digest}
	for _, b := range blobsOf(arm) {
		armPaths = append(armPaths, "library/alpine/_blobs/"+b)
	}
	testenv.WaitFor(t, "the download ahead of linux/arm64", 60*time.Second, func() bool {
		return e.stored(rProbe2, armPaths...) == int64(len(armPaths))
	})
	reader, system := e.usageOf(rProbe2, "user", e.readerID()), e.usageOf(rProbe2, "system", "system")
	testenv.WaitFor(t, "the system's usage of the download ahead", 30*time.Second, func() bool {
		return system("background_fetches") == 1 && system("uncached_bytes") >= size(arm)
	})
	// The caller's own fetches are at most the index and its platform; the download ahead fetched linux/arm64 and may have fetched a
	// file of linux/amd64 first, which the caller then read from the cache.
	if got, most := reader("uncached_bytes"), idx.Size+size(amd); got > most {
		t.Errorf("the reader was charged %d uncached bytes, more than the index and its platform (%d); linux/arm64 is %d", got, most, size(arm))
	}
	if n := reader("background_fetches"); n != 0 {
		t.Errorf("the reader was charged %d background downloads, want none", n)
	}

	// The ceiling holds the reader's uncached bytes and the system's of the download ahead. Lowered to the reader's and half the
	// system's, it has no room for the reader's next upstream request; counted without the download ahead it would have.
	testenv.WaitFor(t, "the probe's row done", 30*time.Second, func() bool {
		return e.st.Number(`SELECT count(*) FROM remote_download d JOIN repositories r ON r.id = d.repo_id
			WHERE r.key = $1 AND d.origin = 'probe' AND d.state = 'done'`, rProbe2) == 1
	})
	// The client and the download fetched every file of the index once between them: the flush of the last bytes is in the database
	// when the two sums hold them all.
	all, seen := idx.Size, map[string]bool{}
	count := func(digest string, n int64) {
		if !seen[digest] {
			seen[digest] = true
			all += n
		}
	}
	for _, m := range idx.Manifests {
		count(m.Digest, m.Size)
		if m.Config != nil {
			count(m.Config.Digest, m.Config.Size)
		}
		for _, l := range m.Layers {
			count(l.Digest, l.Size)
		}
	}
	testenv.WaitFor(t, "the usage of the last bytes", 30*time.Second, func() bool {
		return reader("uncached_bytes")+system("uncached_bytes") >= all
	})
	own, ahead := reader("uncached_bytes"), system("uncached_bytes")
	ceiling(own + max(1, ahead/2))
	limits := e.st.ExpectClusterLimits(t)
	if a := e.get(rep, rProbe2, "acme/a/manifests/1.0"); a.Status != http.StatusTooManyRequests {
		t.Fatalf("the reader's next upstream request answered %d, want the ceiling's 429 (the reader's %d bytes, the system's %d): %s",
			a.Status, own, ahead, a.Body)
	}
	limits()
	testenv.WaitFor(t, "the ceiling's refusal recorded", 30*time.Second, func() bool {
		return e.st.Number(`SELECT COALESCE(sum(count), 0) FROM usage_limit_event WHERE granularity = '5m' AND subject_ref = $1
			AND figure = 'ceiling.signedIn' AND mode = 'enforce'`, e.readerID()) >= 1
	})
}
