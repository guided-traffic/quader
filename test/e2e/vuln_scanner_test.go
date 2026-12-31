//go:build e2e

package e2e

// The one case of the role scanner in the set vuln (R-VULN-046, R-VULN-057, Q-VULN-205), with the default tool, Grype: the fixture
// database of Grype (internal/vuln/imagescan/testdata/grype/db, an archive of 5 KB and its listing, written by Grype's own writer) is
// uploaded to the generic local repository the profile names, e2e/scanner-db, as an installation without the internet uploads it (the
// archive first, v6/latest.json last), and the task vuln-sync-grype-db records it; the loader of every scanner pod (the container
// database, the kind grype-db) reads it through the scan listener with the pod's certificate and imports it into the volume grype-db. Then
// an image of about a kilobyte (Alpine 3.12 with four packages, two of which the fixture database names), pushed through the registry API
// by the test's own client, is analysed by Syft and detected by Grype in a scanner pod, through quader-grype of the release image. The
// finding shows the whole way over the chart's links - the worker's calls to <fullname>-vuln-scanner-grype and the scanner's pull from
// <fullname>-packages-scan, both mutual TLS with the profile's certificate and admitted by the policies of R-HA-042 - and the live pod's
// spec shows its containers and mounts and no init container (R-HA-065, ADR-373). Every scanner pod of both kinds is listed under its kind
// by its report of itself, an image scanner with the database it holds (R-OPS-048, Q-OPS-225). Trivy's command line is tested on the same
// image below this tier (internal/vuln/imagescan/real_test.go, make test-analysers).

import (
	"archive/tar"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

// scannerDBKey is the generic local repository of the profile's image database (values-vuln.yaml).
const scannerDBKey = "scanner-db"

func TestVuln_R_VULN_041_R_VULN_046_AnImagePushedToALocalRepositoryIsAnalysedAndDetectedByAScannerPod(t *testing.T) {
	v := vulnFx(t)
	database := v.scannerDatabase(t)

	key := "oci-scan-" + v.run
	v.adm.do(http.MethodPost, reposRoute, map[string]any{"key": key, "class": "local", "format": "oci"}).want(t, "create "+key, 201, 409)
	cfg, imgLayer := scannerImageBlobs(t, v.run)
	manifest, err := json.Marshal(map[string]any{
		"schemaVersion": 2, "mediaType": "application/vnd.oci.image.manifest.v1+json",
		"config": map[string]any{"mediaType": "application/vnd.oci.image.config.v1+json", "digest": scannerDigest(cfg), "size": len(cfg)},
		"layers": []any{map[string]any{"mediaType": "application/vnd.oci.image.layer.v1.tar", "digest": scannerDigest(imgLayer), "size": len(imgLayer)}},
	})
	if err != nil {
		t.Fatal(err)
	}
	base := "/v2/" + repoRef(key) + "/app"
	// The new repository reaches every packages replica with its grant index; the first upload is retried until it has.
	waitFor(t, "the repository on the replica that takes the upload", time.Minute, time.Second, func() bool {
		r, err := v.adm.send(http.MethodPost, base+"/blobs/uploads/?digest="+scannerDigest(cfg), cfg, "Content-Type", "application/octet-stream")
		return err == nil && r.Status == http.StatusCreated
	})
	v.adm.do(http.MethodPost, base+"/blobs/uploads/?digest="+scannerDigest(imgLayer), imgLayer, "Content-Type", "application/octet-stream").want(t, "the layer", 201)
	v.adm.do(http.MethodPut, base+"/manifests/1.0", manifest, "Content-Type", "application/vnd.oci.image.manifest.v1+json").want(t, "the manifest", 201)

	started := time.Now()
	v.adm.do(http.MethodPost, "/api/v1/system/tasks/vuln-image-scan/run", nil).want(t, "run the image scan", 202, 409)
	hexDigest := strings.TrimPrefix(scannerDigest(manifest), "sha256:")
	t.Cleanup(func() {
		if t.Failed() {
			// The row says why: not due yet (not_before), put off with a code of the installation, or failed with the image's.
			t.Logf("scan row: %s", sql(t, `SELECT concat_ws(' ', state, attempts, error_code, error_detail, not_before, now(), db_digest) FROM quader.vuln_image_scan WHERE digest = decode('`+hexDigest+`', 'hex')`))
		}
	})
	took := waitFor(t, "the scanner's analysis stored", time.Minute, time.Second, func() bool {
		return sql(t, `SELECT count(*) FROM quader.vuln_image_sbom WHERE digest = decode('`+hexDigest+`', 'hex')`) == "1"
	})
	t.Logf("the analysis was stored %s after the task run (%s after the push)", took, time.Since(started))
	// R-VULN-048: the detection through the scanner pod against the fixture database: the image's two advisories, under the database in use.
	took = waitFor(t, "the image detected under the fixture database", 2*time.Minute, time.Second, func() bool {
		return sql(t, `SELECT concat_ws(' ', state, db_digest) FROM quader.vuln_image_scan WHERE digest = decode('`+hexDigest+`', 'hex')`) == "scanned "+database
	})
	t.Logf("the detection was recorded %s after the analysis (%s after the task run)", took, time.Since(started))
	findings := sql(t, `SELECT string_agg(advisory_id, ',' ORDER BY advisory_id) FROM quader.vuln_finding WHERE ecosystem = 'OCI' AND version = 'sha256:`+hexDigest+`'`)
	if findings != "CVE-2020-28928,CVE-2021-28831" {
		t.Fatalf("the image's findings are %q, want the two advisories of the fixture database", findings)
	}
	if got := sql(t, `SELECT packages FROM quader.vuln_image_scan WHERE digest = decode('`+hexDigest+`', 'hex')`); got != "4" {
		t.Errorf("the image's packages: %s, want the four of its package database", got)
	}

	// R-HA-065, ADR-373: a scanner pod holds the TLS pair and the internal CA, and nothing else of the installation; it has no init
	// container (quader-grype is part of the release image); its container quader mounts the database read-only and its container
	// database writes it. The image has no shell and no ls (distroless), so the running pod's own spec says what the kubelet put where
	// (Q-HA-342).
	pods := livePods(t, "app.kubernetes.io/component=vuln-scanner-grype")
	if len(pods) < 2 {
		t.Fatalf("%d scanner pods are running, the profile runs two", len(pods))
	}
	raw := kn(t, "get", "pod", pods[0].Name, "-o", "json")
	type container struct {
		Name         string   `json:"name"`
		Image        string   `json:"image"`
		Command      []string `json:"command"`
		VolumeMounts []struct {
			Name      string `json:"name"`
			MountPath string `json:"mountPath"`
			ReadOnly  bool   `json:"readOnly"`
		} `json:"volumeMounts"`
	}
	var p struct {
		Spec struct {
			AutomountServiceAccountToken *bool `json:"automountServiceAccountToken"`
			Volumes                      []struct {
				Name   string `json:"name"`
				Secret *struct {
					SecretName string `json:"secretName"`
					Items      []struct {
						Key  string `json:"key"`
						Path string `json:"path"`
					} `json:"items"`
				} `json:"secret"`
				Projected *json.RawMessage `json:"projected"`
			} `json:"volumes"`
			InitContainers []container `json:"initContainers"`
			Containers     []container `json:"containers"`
		} `json:"spec"`
	}
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatal(err)
	}
	if p.Spec.AutomountServiceAccountToken == nil || *p.Spec.AutomountServiceAccountToken {
		t.Errorf("the scanner pod mounts a service account token")
	}
	items := map[string][]string{}
	for _, vol := range p.Spec.Volumes {
		if vol.Projected != nil {
			t.Errorf("the scanner pod has the projected volume %s (a service account token)", vol.Name)
		}
		if vol.Secret != nil {
			// The scanner holds its own kind's pair and no other kind's (R-HA-063, Q-HA-345).
			if vol.Secret.SecretName != "quader-tls-vuln-scanner-grype" {
				t.Errorf("the scanner pod mounts the Secret %s", vol.Secret.SecretName)
			}
			for _, it := range vol.Secret.Items {
				items[vol.Name] = append(items[vol.Name], it.Path)
			}
		}
	}
	if len(p.Spec.InitContainers) != 0 {
		t.Errorf("the scanner pod's init containers %+v, want none: quader-grype is part of the release image", p.Spec.InitContainers)
	}
	var containers []string
	databaseMount := map[string]string{}
	for _, c := range p.Spec.Containers {
		containers = append(containers, c.Name)
		var files []string
		for _, m := range c.VolumeMounts {
			if m.Name == "grype-db" {
				databaseMount[c.Name] = map[bool]string{true: "ro", false: "rw"}[m.ReadOnly] + " " + m.MountPath
			}
			if m.Name == "trivy-bin" {
				t.Errorf("the container %s mounts trivy-bin, which a pod of Grype does not have", c.Name)
			}
			if strings.HasPrefix(m.MountPath, "/var/run/secrets/kubernetes.io") {
				t.Errorf("the container %s mounts %s", c.Name, m.MountPath)
			}
			if !strings.HasPrefix(m.MountPath, "/var/run/secrets/quader/") {
				continue
			}
			for _, f := range items[m.Name] {
				files = append(files, strings.TrimPrefix(m.MountPath, "/var/run/secrets/quader/")+"/"+f)
			}
		}
		sort.Strings(files)
		if want := []string{"tls/ca.crt", "tls/tls.crt", "tls/tls.key"}; strings.Join(files, ",") != strings.Join(want, ",") {
			t.Errorf("below /var/run/secrets/quader/ the container %s holds %v, want %v", c.Name, files, want)
		}
	}
	if strings.Join(containers, ",") != "quader,database" || databaseMount["quader"] != "ro /var/lib/quader/scanner-db" ||
		databaseMount["database"] != "rw /var/lib/quader/scanner-db" {
		t.Errorf("the scanner pod's containers %v mount grype-db as %v, want quader read-only and database read-write", containers, databaseMount)
	}

	// R-OPS-048, Q-OPS-223, Q-OPS-225: every scanner pod of both kinds reports itself to the scan listener with the certificate of its kind,
	// and the API lists it by its pod name under that kind; an image scanner that detected the image is ready, names its libraries' versions
	// and the database its pod holds, with its build time. The malware scanners are listed whatever their state: they wait for a database
	// until the malware case deployed one. The versions are those of cmd/quader-grype/go.mod, which the release image's quader-grype was
	// built with (ADR-373); between them and the revision of the settings stand the eight digits of the readers' fingerprint.
	libraries, settings := grypeVersion(t)
	ownVersion := func(v string) bool {
		return strings.HasPrefix(v, libraries) && strings.HasSuffix(v, settings) && len(v) == len(libraries)+8+len(settings)
	}
	want := map[string]string{}
	for _, p := range pods {
		want[p.Name] = "grype"
	}
	for _, p := range livePods(t, "app.kubernetes.io/component=malware-scanner-clamav") {
		want[p.Name] = "clamav"
	}
	took = waitFor(t, "every scanner pod listed under its kind", time.Minute, 2*time.Second, func() bool {
		var list struct {
			Items []struct {
				Kind, Name, State string
				ToolVersion       *string
				Database          *struct {
					Version string
					BuiltAt *string
				}
			}
		}
		v.adm.do(http.MethodGet, "/api/v1/system/scanners", nil).want(t, "the scanner replicas", 200).JSON(t, &list)
		listed := 0
		for _, r := range list.Items {
			kind, ok := want[r.Name]
			grypeOK := r.State == "ready" && r.ToolVersion != nil && ownVersion(*r.ToolVersion) && r.Database != nil &&
				"sha256:"+r.Database.Version == database && r.Database.BuiltAt != nil
			if ok && r.Kind == kind && (kind != "grype" || grypeOK) {
				listed++
			}
		}
		return listed == len(want)
	})
	t.Logf("every scanner pod reported the database in use %s after the detection", took)
}

// scannerDatabase uploads Grype's fixture database (internal/vuln/imagescan/testdata/grype/db: the archive of 5 KB and its listing) into
// the generic local repository the profile names, e2e/scanner-db, as an operator of an installation without the internet does (the archive
// first, the listing v6/latest.json last, R-VULN-057), runs the task vuln-sync-grype-db and waits for every scanner pod's loader to have
// imported it (Q-VULN-205). It returns the archive's digest, the database in use.
func (e *vulnEnv) scannerDatabase(t *testing.T) string {
	t.Helper()
	e.adm.do(http.MethodPost, reposRoute, map[string]any{"key": scannerDBKey, "class": "local", "format": "generic"}).
		want(t, "create "+scannerDBKey, 201, 409)
	dir := filepath.Join(cfg.repo, "internal", "vuln", "imagescan", "testdata", "grype", "db")
	listing, err := os.ReadFile(filepath.Join(dir, "latest.json")) //nolint:gosec // the repository's fixture
	if err != nil {
		t.Fatal(err)
	}
	var l struct{ Path, Checksum string }
	if err := json.Unmarshal(listing, &l); err != nil {
		t.Fatal(err)
	}
	archive, err := os.ReadFile(filepath.Join(dir, l.Path)) //nolint:gosec // the repository's fixture, named by its listing
	if err != nil {
		t.Fatal(err)
	}
	digest := scannerDigest(archive)
	if digest != l.Checksum {
		t.Fatalf("the fixture archive is %s, its listing names %s", digest, l.Checksum)
	}
	base := filesAddr(scannerDBKey) + "/v6/"
	// The new repository reaches every packages replica with its grant index; the first upload is retried until it has. The archive of
	// a run before is the same file.
	waitFor(t, "the database's repository on the replica that takes the upload", time.Minute, time.Second, func() bool {
		r, err := e.adm.send(http.MethodPut, base+l.Path, archive, "Content-Type", "application/octet-stream")
		return err == nil && (r.Status == http.StatusCreated || r.Status == http.StatusOK)
	})
	e.adm.do(http.MethodPut, base+"latest.json", listing, "Content-Type", "application/json").want(t, "the database's listing", 201, 200)
	started := time.Now()
	e.adm.do(http.MethodPost, "/api/v1/system/tasks/vuln-sync-grype-db/run", nil).want(t, "run the database's task", 202, 409)
	waitFor(t, "the fixture database in use", 2*time.Minute, time.Second, func() bool {
		return sql(t, `SELECT coalesce(etag, '') FROM quader.vuln_source_state WHERE source = 'grype' AND ecosystem = 'OCI' AND state = 'complete'`) == digest
	})
	recorded := time.Since(started)
	// The loaders log each load; every pod's loader reads it within a poll (5 s before its first database) and imports it (Q-VULN-201).
	took := waitFor(t, "every scanner pod's loader to hold the database", 2*time.Minute, 2*time.Second, func() bool {
		pods := livePods(t, "app.kubernetes.io/component=vuln-scanner-grype")
		for _, p := range pods {
			out, err := kubectl("-n", cfg.namespace, "logs", p.Name, "-c", "database")
			if err != nil || !strings.Contains(out, "the image scanner's database is loaded") || !strings.Contains(out, digest) {
				return false
			}
		}
		return len(pods) > 0
	})
	t.Logf("the task recorded the fixture database %s after its run; every loader held it %s later", recorded, took)
	return digest
}

// grypeVersion is the analyser's version around the fingerprint of the readers: the versions of the libraries that cmd/quader-grype/go.mod
// requires before it, and the revision of Quader's settings in its analyse.go behind it (Q-VULN-396, Q-VULN-16600, Q-VULN-64180).
func grypeVersion(t *testing.T) (libraries, settings string) {
	t.Helper()
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join(cfg.repo, "cmd", "quader-grype", name)) //nolint:gosec // a file of the repository
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	versions := map[string]string{}
	for _, line := range strings.Split(read("go.mod"), "\n") {
		if f := strings.Fields(line); len(f) >= 2 {
			versions[f[0]] = strings.TrimPrefix(f[1], "v")
		}
	}
	_, after, _ := strings.Cut(read("analyse.go"), "const analysisRevision = ")
	revision, _, _ := strings.Cut(after, "\n")
	grype, syft := versions["github.com/anchore/grype"], versions["github.com/anchore/syft"]
	stereoscope, rpmdb := versions["github.com/anchore/stereoscope"], versions["github.com/anchore/go-rpmdb"]
	if grype == "" || syft == "" || stereoscope == "" || rpmdb == "" || revision == "" {
		t.Fatalf("cmd/quader-grype requires Grype %q, Syft %q, stereoscope %q, go-rpmdb %q, and its settings are of revision %q", grype, syft, stereoscope, rpmdb, revision)
	}
	return grype + "+syft." + syft + ".stereoscope." + stereoscope + ".rpmdb." + rpmdb + ".readers.", ".settings." + revision
}

// scannerImage is the fixture image of the case: Alpine 3.12 with four packages in its package database, two of which the fixture database
// names (CVE-2020-28928 in musl, CVE-2021-28831 in busybox), and a file that names the run, so every run pushes a new digest.
func scannerImage(run string) map[string]string {
	apk := func(name, version, license string) string {
		return "P:" + name + "\nV:" + version + "\nA:x86_64\nL:" + license + "\no:" + name + "\nT:" + name + " of the end-to-end fixture\n\n"
	}
	return map[string]string{
		"etc/alpine-release": "3.12.0\n",
		"etc/os-release":     "NAME=\"Alpine Linux\"\nID=alpine\nVERSION_ID=3.12.0\nPRETTY_NAME=\"Alpine Linux v3.12\"\nHOME_URL=\"https://alpinelinux.org/\"\n",
		"lib/apk/db/installed": apk("musl", "1.1.24-r9", "MIT") + apk("busybox", "1.31.1-r19", "GPL-2.0-only") + apk("zlib", "1.2.11-r3", "Zlib") +
			apk("alpine-baselayout", "3.2.0-r7", "GPL-2.0-only"),
		"etc/scanner-e2e": "the image of the scanner's e2e case, run " + run + "\n",
	}
}

// scannerImageBlobs are the config and the one layer of the case's image.
func scannerImageBlobs(t *testing.T, run string) (config, layer []byte) {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	files := scannerImage(run)
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		body := []byte(files[name])
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(body); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	layer = buf.Bytes()
	config, err := json.Marshal(map[string]any{
		"architecture": "amd64", "os": "linux", "rootfs": map[string]any{"type": "layers", "diff_ids": []string{scannerDigest(layer)}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return config, layer
}

func scannerDigest(b []byte) string {
	h := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(h[:])
}
