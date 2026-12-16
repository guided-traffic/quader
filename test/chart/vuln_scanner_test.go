//go:build chart

package chart_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// The image scanning's scanner, vuln-scanner-grype by default and vuln-scanner-trivy with the tool trivy (R-VULN-057), and the links of the image scanning in the chart (R-HA-065, R-HA-066, ADR-212, Q-HA-372):
// what only the rendered manifests can show - the scanner pod's volumes and environment, its Services and the ingress rules of the links.

// scannerPod is the pod of the image scanning's one scanner unit, whichever tool the render chose (R-VULN-057).
func scannerPod(t *testing.T, docs []doc) any {
	t.Helper()
	grype, trivy := find(docs, "Deployment", "quader-vuln-scanner-grype"), find(docs, "Deployment", "quader-vuln-scanner-trivy")
	if (grype == nil) == (trivy == nil) {
		t.Fatalf("Deployments of the image scanner: grype %v, trivy %v; want exactly one", grype != nil, trivy != nil)
	}
	if grype != nil {
		return at(grype, "spec", "template", "spec")
	}
	return at(trivy, "spec", "template", "spec")
}

func volumeNames(pod any) []string {
	var out []string
	for _, v := range list(pod, "volumes") {
		out = append(out, str(v, "name"))
	}
	slices.Sort(out)
	return out
}

func renderedConfig(t *testing.T, docs []doc) map[string]any {
	t.Helper()
	var cfg map[string]any
	if err := yaml.Unmarshal([]byte(str(find(docs, "ConfigMap", "quader-config"), "data", "quader.yaml")), &cfg); err != nil {
		t.Fatal(err)
	}
	return cfg
}

// unitAccount checks that a scanner unit's pod runs under an account of its own that holds nothing: no token, no annotation (not
// even commonAnnotations, which the renders of the callers do not set and TestR_HA_065_AScannerUnitsAccountTakesNoCommonAnnotation
// sets), so nothing a cluster binds to the namespace's default account reaches it (Q-HA-343).
func unitAccount(t *testing.T, docs []doc, pod any, unit string) {
	t.Helper()
	name := "quader-" + unit
	if got := str(pod, "serviceAccountName"); got != name {
		t.Fatalf("the %s pod runs under the account %q, want %q", unit, got, name)
	}
	sa := find(docs, "ServiceAccount", name)
	if sa == nil || at(sa, "automountServiceAccountToken") != false || at(sa, "metadata", "annotations") != nil || at(sa, "secrets") != nil {
		t.Fatalf("the account of %s: %v", unit, sa)
	}
}

// TestR_HA_065_AScannerUnitsAccountTakesNoCommonAnnotation: commonAnnotations, which may carry a workload identity, never reach the
// account of a scanner unit, while the chart's own account takes them.
func TestR_HA_065_AScannerUnitsAccountTakesNoCommonAnnotation(t *testing.T) {
	t.Parallel()
	_, docs := render(t, required(), "commonAnnotations.iam\\.example/role=arn")
	for _, unit := range []string{"vuln-scanner-grype", "malware-scanner-clamav", "malware-updater-freshclam"} {
		sa := find(docs, "ServiceAccount", "quader-"+unit)
		if sa == nil {
			t.Fatalf("no account of %s", unit)
		}
		if at(sa, "metadata", "annotations") != nil {
			t.Errorf("the account of %s carries %v", unit, at(sa, "metadata", "annotations"))
		}
	}
	if str(find(docs, "ServiceAccount", "quader"), "metadata", "annotations", "iam.example/role") != "arn" {
		t.Fatal("the chart's own account lost the common annotation: the test does not render what it checks")
	}
}

func TestR_HA_065_TheScannerHoldsNoSecretOfTheInstallation(t *testing.T) {
	t.Parallel()
	_, docs := render(t, required(), "extraEnv[0].name=SHARED", "extraEnv[0].value=x",
		"extraEnvFrom[0].secretRef.name=quader-db-app", "extraVolumes[0].name=shared", "extraVolumes[0].secret.secretName=quader-valkey",
		"extraVolumeMounts[0].name=shared", "extraVolumeMounts[0].mountPath=/var/run/secrets/shared")
	pod := scannerPod(t, docs)
	if got := containerArgs(pod); !slices.Equal(got, []string{"serve", "--role", "scanner"}) {
		t.Fatalf("args %v", got)
	}
	// The four volumes of R-HA-065, and the database volume and the loader's /tmp of R-HA-070; Grype's analyser is a binary of the
	// release image (R-VULN-057), so no volume carries it.
	if got := volumeNames(pod); !slices.Equal(got, []string{"config", "database-tmp", "grype-db", "secret-tls", "spool", "tmp"}) {
		t.Fatalf("the scanner mounts %v, the volumes of R-HA-065 and R-HA-070 only", got)
	}
	if at(pod, "automountServiceAccountToken") != false || at(pod, "shareProcessNamespace") != nil {
		t.Fatalf("automount %v, shareProcessNamespace %v", at(pod, "automountServiceAccountToken"), at(pod, "shareProcessNamespace"))
	}
	unitAccount(t, docs, pod, "vuln-scanner-grype")
	if len(list(pod, "initContainers")) != 0 || len(list(pod, "containers")) != 2 || str(pod, "containers", "0", "name") != "quader" {
		t.Fatal("the scanner is not the first process of its container quader, beside the loader database")
	}
	secrets := secretVolumes(pod)
	if secrets["secret-tls"] != "quader-tls-vuln-scanner-grype" || len(secrets) != 1 {
		t.Fatalf("secret volumes %v, want the scanner's own Secret only", secrets)
	}
	items := func(name string) []string {
		var out []string
		for _, v := range list(pod, "volumes") {
			if str(v, "name") == name {
				for _, it := range list(v, "secret", "items") {
					out = append(out, str(it, "path"))
				}
			}
		}
		return out
	}
	if got := items("secret-tls"); !slices.Equal(got, []string{"tls.crt", "tls.key", "ca.crt"}) {
		t.Fatalf("the files of the scanner's Secret %v, want its pair and the CA", got)
	}
	c := at(pod, "containers", "0")
	if list(c, "envFrom") != nil {
		t.Fatal("a shared envFrom reaches the scanner")
	}
	for name, e := range envByName(pod) {
		if name == "SHARED" || at(e, "valueFrom", "secretKeyRef") != nil {
			t.Errorf("the scanner's environment carries %s", name)
		}
	}
	if list(at(pod, "containers", "1"), "envFrom") != nil {
		t.Fatal("a shared envFrom reaches the loader")
	}
	for _, p := range mountPaths(pod) {
		if strings.HasPrefix(p, "/var/run/secrets/") && p != "/var/run/secrets/quader/tls" {
			t.Errorf("the scanner mounts %s", p)
		}
	}
	if str(c, "securityContext", "readOnlyRootFilesystem") != "" || at(c, "securityContext", "readOnlyRootFilesystem") != true ||
		at(c, "securityContext", "allowPrivilegeEscalation") != false {
		t.Fatalf("security context %v", at(c, "securityContext"))
	}
	if str(c, "resources", "limits", "memory") != "2Gi" || str(c, "resources", "requests", "cpu") != "500m" || at(c, "resources", "limits", "cpu") != nil {
		t.Fatalf("resources %v", at(c, "resources"))
	}
	if d := find(docs, "Deployment", "quader-vuln-scanner-grype"); at(d, "spec", "replicas") != 2 || at(pod, "terminationGracePeriodSeconds") != 60 {
		t.Fatalf("replicas %v, grace %v", at(d, "spec", "replicas"), at(pod, "terminationGracePeriodSeconds"))
	}
	if find(docs, "PodDisruptionBudget", "quader-vuln-scanner-grype") == nil {
		t.Fatal("no PodDisruptionBudget of the scanner")
	}
	// With named Secrets the scanner mounts its own and no other kind's (Q-HA-347).
	_, docs = render(t, required(), "tls.certManager.issuerRef.name=", "tls.existingSecrets.api=a", "tls.existingSecrets.packages=p",
		"tls.existingSecrets.worker=w", "tls.existingSecrets.vuln-scanner-grype=s", "tls.existingSecrets.malware-scanner-clamav=m", "tls.existingSecrets.malware-updater-freshclam=u")
	if got := secretVolumes(scannerPod(t, docs)); got["secret-tls"] != "s" || len(got) != 1 {
		t.Fatalf("with tls.existingSecrets the scanner's secret volumes are %v", got)
	}
	// R-HA-061: the spool follows spool.type like every role's.
	_, docs = render(t, required(), "spool.type=ephemeral", "spool.ephemeral.size=20Gi")
	for _, v := range list(scannerPod(t, docs), "volumes") {
		if str(v, "name") == "spool" && at(v, "ephemeral", "volumeClaimTemplate") == nil {
			t.Fatalf("with spool.type ephemeral the scanner's spool is %v", v)
		}
	}
}

func TestR_HA_065_TheImageScanningOffRendersNoScanner(t *testing.T) {
	t.Parallel()
	// Both scannings off: the malware scanning reads through the scan listener too (R-HA-068), its own off case is in malware_test.go.
	_, docs := render(t, required(), "config.vulnerabilities.images.enabled=false", "config.malware.enabled=false")
	for _, d := range docs {
		if name := str(d, "metadata", "name"); strings.Contains(name, "scanner") || strings.HasSuffix(name, "packages-scan") {
			t.Errorf("%s %s rendered", str(d, "kind"), name)
		}
	}
	for name, pod := range podSpecs(docs) {
		if envByName(pod)["QUADER_SERVER_SCAN_LISTEN"] != nil || slices.Contains(tlsItems(pod), "ca.crt") {
			t.Errorf("%s has the scan listener or the internal CA", name)
		}
	}
	if cfg := renderedConfig(t, docs); at(cfg, "vulnerabilities", "images", "scanner") != nil || at(cfg, "server", "internal_tls") != nil {
		t.Fatal("the links are configured without a scanner")
	}
}

func TestR_HA_035_TheSpoolsAreCheckedAgainstWhatTheyHold(t *testing.T) {
	t.Parallel()
	t.Run("the scanner's budget holds every slot's largest image plus 64 MiB", func(t *testing.T) {
		t.Parallel()
		renderFails(t, required(), []string{"vulnScannerGrype.spool.sizeLimit=4Gi"}, "vulnScannerGrype.spool.sizeLimit", "spool.headroom", "max_image_size")
		renderFails(t, required(), []string{"config.vulnerabilities.images.scanner.slots=5"}, "vulnScannerGrype.spool.sizeLimit", "slots")
		// 16Gi less the 2 GiB of headroom holds four slots of 3 GiB and 64 MiB, the default spool of Grype's unit (Q-HA-550).
		render(t, required(), "config.vulnerabilities.images.scanner.slots=4")
		render(t, required(), "config.vulnerabilities.images.scanner.slots=2", "vulnScannerGrype.spool.sizeLimit=9Gi")
		// The sum is exact: 3 GiB + 64 MiB + the 2 GiB of headroom is 5184 MiB; a MiB less does not hold it.
		render(t, required(), "vulnScannerGrype.spool.sizeLimit=5184Mi")
		renderFails(t, required(), []string{"vulnScannerGrype.spool.sizeLimit=5183Mi"}, "vulnScannerGrype.spool.sizeLimit")
		renderFails(t, required(), []string{"config.vulnerabilities.images.max_image_size=14GiB"}, "max_image_size (14GiB)")
	})
	t.Run("R-HA-035 the worker of the queue vuln holds nothing of the image scanning, so its spool is not checked for it", func(t *testing.T) {
		t.Parallel()
		// ADR-229: the detection runs in the scanner; the worker writes nothing of a scan to its disk. A spool that holds the largest
		// advisory archive (R-VULN-025) is all the worker of vuln needs.
		render(t, required(), "worker.spool.sizeLimit=4Gi")
		pool := []string{"worker.pools[0].name=v", "worker.pools[0].queues={vuln}", "worker.pools[0].replicaCount=2"}
		render(t, required(), append(pool, "worker.pools[0].spool.sizeLimit=4Gi")...)
		// The image limit is the scanner's: a larger one raises the scanner's spool, not the worker's.
		render(t, required(), "config.vulnerabilities.images.max_image_size=6GiB", "vulnScannerGrype.spool.sizeLimit=9Gi")
	})
	t.Run("the scanning of images off, or the scanning off, is not checked", func(t *testing.T) {
		t.Parallel()
		render(t, required(), "worker.spool.sizeLimit=3Gi", "vulnScannerGrype.spool.sizeLimit=1Gi", "config.vulnerabilities.images.enabled=false")
		render(t, required(), "worker.spool.sizeLimit=3Gi", "vulnScannerGrype.spool.sizeLimit=1Gi", "config.vulnerabilities.enabled=false")
	})
	t.Run("R-HA-029 the scanner's replicas, and a Secret of its own with named Secrets", func(t *testing.T) {
		t.Parallel()
		renderFails(t, required(), []string{"vulnScannerGrype.replicaCount=0"}, "vulnScannerGrype.replicaCount")
		renderFails(t, required(), []string{"config.vulnerabilities.images.scanner.tool=trivy", "vulnScannerTrivy.replicaCount=0"}, "vulnScannerTrivy.replicaCount")
		// The block of the tool not chosen renders nothing and is not checked.
		render(t, required(), "vulnScannerTrivy.replicaCount=0", "vulnScannerTrivy.spool.sizeLimit=1Gi")
		renderFails(t, required(), []string{
			"tls.certManager.issuerRef.name=", "tls.existingSecrets.api=a", "tls.existingSecrets.packages=p",
			"tls.existingSecrets.worker=w",
		}, "tls.existingSecrets.vuln-scanner-grype")
	})
}

func TestR_HA_066_TheLinksOfTheImageScanning(t *testing.T) {
	t.Parallel()
	_, docs := render(t, required(), "service.type=LoadBalancer")
	t.Run("two ClusterIP Services of their own, whatever the client Services are", func(t *testing.T) {
		t.Parallel()
		for name, want := range map[string]struct {
			port      int
			component string
		}{"quader-vuln-scanner-grype": {8080, "vuln-scanner-grype"}, "quader-packages-scan": {8082, "packages"}} {
			s := find(docs, "Service", name)
			if s == nil {
				t.Fatalf("no Service %s", name)
			}
			if str(s, "spec", "type") != "ClusterIP" || str(s, "spec", "sessionAffinity") != "None" || at(s, "spec", "ports", "0", "port") != want.port ||
				str(s, "spec", "ports", "0", "appProtocol") != "https" || str(s, "spec", "selector", "app.kubernetes.io/component") != want.component {
				t.Errorf("%s: %v", name, at(s, "spec"))
			}
		}
		if at(find(docs, "Service", "quader-packages-scan"), "spec", "selector", "quader/pool") != "" {
			t.Fatal("the scan Service selects a pool")
		}
	})
	t.Run("the scan listener on the main packages Deployment only, and the internal CA where a link ends", func(t *testing.T) {
		t.Parallel()
		_, docs := render(t, required(), "packages.pools[0].name=npm", "packages.pools[0].paths[0]=/api/npm",
			"worker.pools[0].name=vuln", "worker.pools[0].queues[0]=vuln")
		for name, pod := range podSpecs(docs) {
			scan := envByName(pod)["QUADER_SERVER_SCAN_LISTEN"]
			if (scan != nil) != (name == "quader-packages") || (scan != nil && str(scan, "value") != ":8082") {
				t.Errorf("%s: QUADER_SERVER_SCAN_LISTEN %v", name, scan)
			}
			ca := slices.Contains(tlsItems(pod), "ca.crt")
			wantCA := name == "quader-packages" || name == "quader-vuln-scanner-grype" || name == "quader-malware-scanner-clamav" || name == "quader-malware-updater-freshclam" || strings.HasPrefix(name, "quader-worker")
			if ca != wantCA {
				t.Errorf("%s: internal CA mounted %v", name, ca)
			}
			if strings.HasPrefix(name, "quader-worker") && secretVolumes(pod)["secret-tls"] != "quader-tls-worker" {
				t.Errorf("%s does not have the worker's pair, which it presents to the scanner", name)
			}
		}
	})
	t.Run("the chart-managed keys of the links", func(t *testing.T) {
		t.Parallel()
		cfg := renderedConfig(t, docs)
		for path, want := range map[string]string{
			"vulnerabilities.images.scanner.url":          "https://quader-vuln-scanner-grype.default.svc:8080",
			"vulnerabilities.images.scanner.server_name":  "quader-vuln-scanner-grype.default.svc",
			"vulnerabilities.images.scanner.client_name":  "quader-worker.default.svc",
			"vulnerabilities.images.registry.url":         "https://quader-packages-scan.default.svc:8082",
			"vulnerabilities.images.registry.server_name": "quader-packages.default.svc",
			// The name by which the scan listener records the image scanner's report of itself (R-OPS-048, Q-OPS-223).
			"vulnerabilities.images.registry.client_name": "quader-vuln-scanner-grype.default.svc",
			"server.internal_tls.ca_file":                 "/var/run/secrets/quader/tls/ca.crt",
		} {
			if got := str(cfg, strings.Split(path, ".")...); got != want {
				t.Errorf("%s = %q, want %q", path, got, want)
			}
		}
		renderFails(t, required(), []string{"config.vulnerabilities.images.scanner.url=https://evil.example.com"}, "config.vulnerabilities.images.scanner.url is managed by the chart")
		renderFails(t, required(), []string{"config.server.scan_listen=:9999"}, "config.server.scan_listen is managed by the chart")
		renderFails(t, required(), []string{"config.vulnerabilities.images.scanner.client_name=x"}, "config.vulnerabilities.images.scanner.client_name is managed by the chart")
		renderFails(t, required(), []string{"config.vulnerabilities.images.registry.client_name=x"}, "config.vulnerabilities.images.registry.client_name is managed by the chart")
		// The scan listener admits every kind of scanner the release renders, one entry each (quader.tlsKindTable).
		if got := toStr(at(cfg, "server", "scan_clients")); got != "- quader-vuln-scanner-grype.default.svc\n- quader-malware-scanner-clamav.default.svc\n- quader-malware-updater-freshclam.default.svc\n" {
			t.Errorf("server.scan_clients = %q, want the names of the scanners", got)
		}
		// With the tool trivy the links and the admitted name follow the unit vuln-scanner-trivy (R-VULN-057).
		_, trivy := render(t, required(), "config.vulnerabilities.images.scanner.tool=trivy")
		tc := renderedConfig(t, trivy)
		if str(tc, "vulnerabilities", "images", "scanner", "url") != "https://quader-vuln-scanner-trivy.default.svc:8080" ||
			str(tc, "vulnerabilities", "images", "registry", "client_name") != "quader-vuln-scanner-trivy.default.svc" ||
			!strings.HasPrefix(toStr(at(tc, "server", "scan_clients")), "- quader-vuln-scanner-trivy.default.svc\n") {
			t.Errorf("with the tool trivy: %v, scan_clients %v", at(tc, "vulnerabilities", "images"), at(tc, "server", "scan_clients"))
		}
		renderFails(t, required(), []string{"config.server.scan_clients[0]=x"}, "config.server.scan_clients is managed by the chart")
	})
	t.Run("without TLS the links are plain and nothing of TLS mounts", func(t *testing.T) {
		t.Parallel()
		_, docs := render(t, required(), "tls.enabled=false", "tls.certManager.issuerRef.name=")
		cfg := renderedConfig(t, docs)
		if str(cfg, "vulnerabilities", "images", "scanner", "url") != "http://quader-vuln-scanner-grype.default.svc:8080" || at(cfg, "server", "internal_tls") != nil {
			t.Fatalf("%v", at(cfg, "vulnerabilities"))
		}
		if got := volumeNames(scannerPod(t, docs)); !slices.Equal(got, []string{"config", "database-tmp", "grype-db", "spool", "tmp"}) {
			t.Fatalf("volumes %v", got)
		}
	})
}

// R-HA-070, Q-HA-378, Q-HA-379, Q-HA-380, Q-HA-381, Q-VULN-196: with the tool trivy (R-VULN-057) the init container trivy runs trivy.image, which equals TRIVY_IMAGE of
// tools/versions.env, copies the binary with the image's cp under the restricted security context and mounts the one volume trivy-bin,
// read-write; the loader is a container of the Quader image of the kind trivy-db with its operations listener on :8083, a liveness probe
// and no readiness probe; it mounts trivy-db read-write, the scanner's Secret and a /tmp of its own; the container quader mounts trivy-bin
// and trivy-db read-only and requests the copy's room; the database volume follows spool.type at vulnScannerTrivy.database.sizeLimit, which
// the chart refuses below 4Gi and hands the loader as its budget; global.imagePullSecrets reaches the pod; no other pod carries any of it.
func TestR_HA_070_TheLoaderWritesTheDatabaseThatTheScannerReadsReadOnly(t *testing.T) {
	t.Parallel()
	const trivy = "config.vulnerabilities.images.scanner.tool=trivy"
	_, docs := render(t, required(), trivy)
	pod := scannerPod(t, docs)
	byName := map[string]any{}
	for _, c := range list(pod, "containers") {
		byName[str(c, "name")] = c
	}
	quader, loader := byName["quader"], byName["database"]
	if quader == nil || loader == nil || len(byName) != 2 {
		t.Fatalf("containers %v", byName)
	}
	mounts := func(c any) map[string]string {
		out := map[string]string{}
		for _, m := range list(c, "volumeMounts") {
			ro := "rw"
			if at(m, "readOnly") == true {
				ro = "ro"
			}
			out[str(m, "name")] = str(m, "mountPath") + " " + ro
		}
		return out
	}
	if got := mounts(quader)["trivy-db"]; got != "/var/lib/quader/scanner-db ro" {
		t.Fatalf("quader mounts trivy-db as %q, want read-only", got)
	}
	// The analyser from its own image (Q-HA-378): the copy by the image's cp into trivy-bin, read-only where quader runs it.
	if got := mounts(quader)["trivy-bin"]; got != "/opt/trivy ro" {
		t.Fatalf("quader mounts trivy-bin as %q, want read-only at /opt/trivy", got)
	}
	inits := list(pod, "initContainers")
	if len(inits) != 1 || str(inits[0], "name") != "trivy" {
		t.Fatalf("init containers %v, want trivy alone", inits)
	}
	cp := inits[0]
	if str(cp, "image") != versionsPin(t, "TRIVY_IMAGE") || str(cp, "imagePullPolicy") != "IfNotPresent" {
		t.Fatalf("Q-HA-381 the init container's image %q (%s) is not TRIVY_IMAGE %q", str(cp, "image"), str(cp, "imagePullPolicy"), versionsPin(t, "TRIVY_IMAGE"))
	}
	var command []string
	for _, a := range list(cp, "command") {
		command = append(command, a.(string))
	}
	if !slices.Equal(command, []string{"cp", "/usr/local/bin/trivy", "/opt/trivy/trivy"}) || list(cp, "args") != nil {
		t.Fatalf("the init container runs %v %v, want the image's cp of its binary into trivy-bin", command, list(cp, "args"))
	}
	if got := mounts(cp); len(got) != 1 || got["trivy-bin"] != "/opt/trivy rw" {
		t.Fatalf("the init container mounts %v, want trivy-bin read-write and nothing else", got)
	}
	if list(cp, "env") != nil || list(cp, "envFrom") != nil || at(cp, "ports") != nil {
		t.Fatalf("the init container has an environment or ports: %v", cp)
	}
	sc := at(cp, "securityContext")
	if at(sc, "readOnlyRootFilesystem") != true || at(sc, "allowPrivilegeEscalation") != false || at(sc, "runAsNonRoot") != true ||
		!slices.Equal(list(sc, "capabilities", "drop"), []any{"ALL"}) || str(sc, "seccompProfile", "type") != "RuntimeDefault" ||
		at(pod, "securityContext", "runAsUser") != 65532 {
		t.Fatalf("the init container's security context %v (pod %v)", sc, at(pod, "securityContext"))
	}
	if str(cp, "resources", "requests", "cpu") != "10m" || str(cp, "resources", "requests", "memory") != "32Mi" ||
		str(cp, "resources", "limits", "memory") != "128Mi" {
		t.Fatalf("the init container's resources %v", at(cp, "resources"))
	}
	if str(quader, "resources", "requests", "ephemeral-storage") != "1280Mi" {
		t.Fatalf("quader requests %v of ephemeral storage, want 1 GiB and the copy's 256 MiB", at(quader, "resources", "requests"))
	}
	want := map[string]string{
		"config": "/etc/quader/quader.yaml ro", "trivy-db": "/var/lib/quader/scanner-db rw", "database-tmp": "/tmp rw", "secret-tls": "/var/run/secrets/quader/tls ro",
	}
	if got := mounts(loader); len(got) != len(want) {
		t.Fatalf("the loader mounts %v, want %v", got, want)
	} else {
		for k, v := range want {
			if got[k] != v {
				t.Fatalf("the loader mounts %v, want %v", got, want)
			}
		}
	}
	env := map[string]any{}
	for _, e := range list(loader, "env") {
		env[str(e, "name")] = e
	}
	if str(env["QUADER_PROCESS_SCANNER_KIND"], "value") != "trivy-db" || str(env["QUADER_SERVER_OPS_LISTEN"], "value") != ":8083" ||
		str(env["QUADER_VULNERABILITIES_IMAGES_DATABASE_DIR_BUDGET"], "value") != "5368709120" {
		t.Fatalf("the loader's environment %v", env)
	}
	var args []string
	for _, a := range list(loader, "args") {
		args = append(args, a.(string))
	}
	if !slices.Equal(args, []string{"serve", "--role", "scanner"}) {
		t.Fatalf("the loader's args %v", args)
	}
	if str(loader, "image") != str(quader, "image") || at(loader, "readinessProbe") != nil || at(loader, "startupProbe") != nil ||
		str(loader, "livenessProbe", "httpGet", "port") != "db-ops" || at(loader, "ports", "0", "containerPort") != 8083 {
		t.Fatalf("the loader's image, probes or port: %v", loader)
	}
	if at(loader, "securityContext", "readOnlyRootFilesystem") != true || at(loader, "securityContext", "allowPrivilegeEscalation") != false {
		t.Fatalf("the loader's security context %v", at(loader, "securityContext"))
	}
	if str(loader, "resources", "requests", "ephemeral-storage") != "2Gi" || str(loader, "resources", "limits", "memory") != "256Mi" {
		t.Fatalf("the loader's resources %v", at(loader, "resources"))
	}
	for _, v := range list(pod, "volumes") {
		if str(v, "name") == "trivy-db" && str(v, "emptyDir", "sizeLimit") != "5Gi" {
			t.Fatalf("trivy-db %v", v)
		}
		if str(v, "name") == "trivy-bin" && (str(v, "emptyDir", "sizeLimit") != "256Mi" || str(v, "emptyDir", "medium") != "") {
			t.Fatalf("trivy-bin %v, want an emptyDir on the node's disk of 256Mi", v)
		}
	}
	// A mirror changes the image and keeps the digest; the pull secrets of the release reach the init container with the pod (Q-HA-383).
	_, mirrored := render(t, required(), trivy, "trivy.image=registry.example.com/mirror/aquasec/trivy:0.77.0@sha256:"+strings.Repeat("a", 64),
		"trivy.pullPolicy=Always", "global.imagePullSecrets[0].name=registry-pull")
	mp := scannerPod(t, mirrored)
	if str(mp, "initContainers", "0", "image") != "registry.example.com/mirror/aquasec/trivy:0.77.0@sha256:"+strings.Repeat("a", 64) ||
		str(mp, "initContainers", "0", "imagePullPolicy") != "Always" || str(mp, "imagePullSecrets", "0", "name") != "registry-pull" {
		t.Fatalf("with a mirror the init container is %v and the pull secrets %v", at(mp, "initContainers", "0"), at(mp, "imagePullSecrets"))
	}
	renderFails(t, required(), []string{trivy, "trivy.image=aquasec/trivy@sha256:" + strings.Repeat("a", 64)}, "trivy")
	// R-HA-061: the volume follows spool.type like the spool.
	_, eph := render(t, required(), trivy, "spool.type=ephemeral", "spool.ephemeral.size=20Gi", "vulnScannerTrivy.database.sizeLimit=6Gi")
	for _, v := range list(scannerPod(t, eph), "volumes") {
		if str(v, "name") == "trivy-db" && str(v, "ephemeral", "volumeClaimTemplate", "spec", "resources", "requests", "storage") != "6Gi" {
			t.Fatalf("with spool.type ephemeral trivy-db is %v", v)
		}
	}
	renderFails(t, required(), []string{trivy, "vulnScannerTrivy.database.sizeLimit=3Gi"}, "vulnScannerTrivy.database.sizeLimit", "4Gi")
	render(t, required(), trivy, "vulnScannerTrivy.database.sizeLimit=4Gi")
	for name, p := range podSpecs(docs) {
		if name == "quader-vuln-scanner-trivy" {
			continue
		}
		if len(list(p, "initContainers")) != 0 {
			t.Errorf("%s has an init container", name)
		}
		for _, v := range list(p, "volumes") {
			if str(v, "name") == "trivy-db" || str(v, "name") == "trivy-bin" {
				t.Errorf("%s carries %s", name, str(v, "name"))
			}
		}
	}
	_, off := render(t, required(), trivy, "config.vulnerabilities.images.enabled=false", "vulnScannerTrivy.database.sizeLimit=1Gi")
	if find(off, "Deployment", "quader-vuln-scanner-trivy") != nil {
		t.Fatal("the image scanning off renders the scanner and its loader")
	}
	if find(docs, "Deployment", "quader-vuln-scanner-grype") != nil || find(docs, "Service", "quader-vuln-scanner-grype") != nil {
		t.Fatal("the tool trivy also renders the unit of Grype")
	}
}

// R-VULN-057, R-HA-070, Q-HA-380, Q-HA-550: the image scanning's tool is one per installation, Grype unless
// config.vulnerabilities.images.scanner.tool says trivy; only the chosen tool's unit renders, named after it. Grype's unit has no init
// container and no binary volume (quader-grype is a binary of the release image), its loader is of the kind grype-db and writes grype-db
// at /var/lib/quader/scanner-db, which quader reads read-only; the volume is vulnScannerGrype.database.sizeLimit, 10Gi by default, which
// the chart refuses below 8Gi, two imported databases of 3.78 GB measured; a value other than grype or trivy is refused.
func TestR_VULN_057_OneScannerToolPerInstallationGrypeByDefault(t *testing.T) {
	t.Parallel()
	_, docs := render(t, required())
	if find(docs, "Deployment", "quader-vuln-scanner-trivy") != nil || find(docs, "Service", "quader-vuln-scanner-trivy") != nil ||
		find(docs, "ServiceAccount", "quader-vuln-scanner-trivy") != nil {
		t.Fatal("the default renders the unit of Trivy beside Grype's")
	}
	pod := scannerPod(t, docs)
	if list(pod, "initContainers") != nil {
		t.Fatalf("Grype's unit has init containers %v", list(pod, "initContainers"))
	}
	byName := map[string]any{}
	for _, c := range list(pod, "containers") {
		byName[str(c, "name")] = c
	}
	quader, loader := byName["quader"], byName["database"]
	if quader == nil || loader == nil || len(byName) != 2 {
		t.Fatalf("containers %v", byName)
	}
	mount := func(c any, name string) string {
		for _, m := range list(c, "volumeMounts") {
			if str(m, "name") == name {
				if at(m, "readOnly") == true {
					return str(m, "mountPath") + " ro"
				}
				return str(m, "mountPath") + " rw"
			}
		}
		return ""
	}
	if mount(quader, "grype-db") != "/var/lib/quader/scanner-db ro" || mount(loader, "grype-db") != "/var/lib/quader/scanner-db rw" {
		t.Fatalf("grype-db mounted by quader as %q and by the loader as %q", mount(quader, "grype-db"), mount(loader, "grype-db"))
	}
	env := func(c any) map[string]string {
		out := map[string]string{}
		for _, e := range list(c, "env") {
			out[str(e, "name")] = str(e, "value")
		}
		return out
	}
	if k := env(quader)["QUADER_PROCESS_SCANNER_KIND"]; k != "grype" {
		t.Fatalf("the scanner's kind %q, want grype", k)
	}
	if e := env(loader); e["QUADER_PROCESS_SCANNER_KIND"] != "grype-db" || e["QUADER_VULNERABILITIES_IMAGES_DATABASE_DIR_BUDGET"] != "10737418240" {
		t.Fatalf("the loader's environment %v", e)
	}
	for _, v := range list(pod, "volumes") {
		if str(v, "name") == "grype-db" && str(v, "emptyDir", "sizeLimit") != "10Gi" {
			t.Fatalf("grype-db %v, want 10Gi", v)
		}
	}
	// The sizes hold Grype's measured footprint on a cluster without extra values (Q-HA-550).
	if str(quader, "resources", "requests", "ephemeral-storage") != "4Gi" || str(quader, "resources", "limits", "memory") != "2Gi" ||
		str(loader, "resources", "requests", "memory") != "1Gi" || str(loader, "resources", "limits", "memory") != "1536Mi" {
		t.Fatalf("resources: quader %v, loader %v", at(quader, "resources"), at(loader, "resources"))
	}
	for name, p := range podSpecs(docs) {
		for _, v := range list(p, "volumes") {
			if n := str(v, "name"); n == "trivy-db" || n == "trivy-bin" || (n == "grype-db" && name != "quader-vuln-scanner-grype") {
				t.Errorf("%s carries %s", name, n)
			}
		}
	}
	renderFails(t, required(), []string{"vulnScannerGrype.database.sizeLimit=7Gi"}, "vulnScannerGrype.database.sizeLimit", "8Gi")
	render(t, required(), "vulnScannerGrype.database.sizeLimit=8Gi")
	renderFails(t, required(), []string{"config.vulnerabilities.images.scanner.tool=clair"}, "config.vulnerabilities.images.scanner.tool", "grype or trivy")
}

// tlsItems lists the files the pod projects from its kind's Secret at /var/run/secrets/quader/tls.
func tlsItems(pod any) []string {
	var out []string
	for _, v := range list(pod, "volumes") {
		if str(v, "name") == "secret-tls" {
			for _, it := range list(v, "secret", "items") {
				out = append(out, str(it, "path"))
			}
		}
	}
	return out
}

// R-HA-042, ADR-154, Q-HA-320: the scanner admits 8080 from the worker Deployment that claims the queue vuln, the policy of the main
// packages pods admits 8082 from the scanner's pods (one rule more of it), and no policy of the links has an egress rule.
func TestR_HA_042_TheLinksAdmitTheirOneSender(t *testing.T) {
	t.Parallel()
	from := func(t *testing.T, docs []doc, policy string, port int) map[string]any {
		t.Helper()
		p := find(docs, "NetworkPolicy", policy)
		if p == nil {
			t.Fatalf("no NetworkPolicy %s", policy)
		}
		if at(p, "spec", "egress") != nil || slices.Contains(list(p, "spec", "policyTypes"), any("Egress")) {
			t.Fatalf("%s has an egress rule", policy)
		}
		for _, rule := range list(p, "spec", "ingress") {
			ports, peers, _ := portsOf(rule)
			if slices.Equal(ports, []int{port}) && len(peers) == 1 {
				m, _ := at(peers[0], "podSelector", "matchLabels").(map[string]any)
				return m
			}
		}
		t.Fatalf("%s has no rule of one peer for %d", policy, port)
		return nil
	}
	_, docs := render(t, required(), "config.malware.enabled=false")
	if m := from(t, docs, "quader-vuln-scanner-grype", 8080); m["app.kubernetes.io/component"] != "worker" || m["quader/pool"] != "" {
		t.Fatalf("the scanner admits %v", m)
	}
	if m := from(t, docs, "quader-packages", 8082); m["app.kubernetes.io/component"] != "vuln-scanner-grype" {
		t.Fatalf("the scan listener admits %v", m)
	}
	_, docs = render(t, required(), "worker.pools[0].name=vuln", "worker.pools[0].queues[0]=vuln",
		"packages.pools[0].name=npm", "packages.pools[0].paths[0]=/api/npm")
	if m := from(t, docs, "quader-vuln-scanner-grype", 8080); m["quader/pool"] != "vuln" {
		t.Fatalf("with a pool of the queue vuln the scanner admits %v", m)
	}
	// The scan listener opens on the main packages Deployment only: neither a pool's policy nor the policy of a render with both
	// scannings off admits 8082.
	_, off := render(t, required(), "config.vulnerabilities.images.enabled=false", "config.malware.enabled=false")
	for _, p := range []doc{find(docs, "NetworkPolicy", "quader-packages-npm"), find(off, "NetworkPolicy", "quader-packages")} {
		for _, rule := range list(p, "spec", "ingress") {
			if ports, _, _ := portsOf(rule); slices.Contains(ports, 8082) {
				t.Errorf("%s admits 8082", str(p, "metadata", "name"))
			}
		}
	}
}

// Q-VULN-185, Q-HA-347: the dev profile lets the chart issue its pairs, and the manual names a Secret per kind and says which name each
// kind's pair carries and that the worker and the scanners allow client authentication, which the links check.
func TestR_HA_066_TheDocumentedPairsAllowTheLinksOfEachKind(t *testing.T) {
	t.Parallel()
	read := func(t *testing.T, path string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(repoRoot, path))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	if pki := read(t, "deploy/dev/pki.yaml"); strings.Contains(pki, "name: quader-tls\n") {
		t.Fatal("the dev profile still issues a pair for all kinds")
	}
	if dev := read(t, "deploy/dev/values-dev.yaml"); !strings.Contains(dev, "    issuerRef:\n      name: quader-dev-ca\n      kind: Issuer\n") {
		t.Fatal("the dev profile does not let the chart issue its pairs from the dev CA")
	}
	manual := read(t, "docs/manual/operate/tls-and-certificates.md")
	for _, kind := range []string{"worker", "vuln-scanner-grype", "vuln-scanner-trivy", "malware-scanner-clamav", "malware-updater-freshclam"} {
		if !strings.Contains(manual, "    "+kind+": quader-tls-"+kind+" ") {
			t.Errorf("the manual's example of named Secrets lacks the Secret of %s", kind)
		}
	}
	prose := strings.Join(strings.Fields(manual), " ")
	if !strings.Contains(prose, "A pair names `<fullname>-<kind>.<namespace>.svc`") {
		t.Error("the manual does not say which name each kind's pair carries, which the links check")
	}
	if !strings.Contains(prose, "those of the worker and the scanners also allow `client auth`") {
		t.Error("the manual does not give the worker and the scanners client authentication, which their links need")
	}
}
