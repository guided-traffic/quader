package observability

import (
	"slices"
	"sync"
)

// The registry of log components (R-OPS-012, Q-OPS-481): every name the code of the binary logs under, the value of the field
// component. A temporary override names components of this list and nothing else, so a typo is refused with 422 whichever replica
// answers, and every replica of every role knows the same list. The archtest CheckLogComponents proves that every constant name the
// code passes after "component" is here; a name computed at run time is added by hand below, with the place that computes it.
var registeredComponents = []string{
	"admin", "agent", "apk-index", "audit", "auth", "authz", "backup", "bastion", "bastion-catalogue", "blob", "budget", "cache", "catalogue", "changes",
	"ci", "ci-exchange", "ci_account", "cleanup", "client-certificates", "conan-sweep", "configuration", "deb-index", "deb-mirror", "deb-remote", "delivery-rules", "docs",
	"download-links", "downloads", "engine", "files", "formathost", "formats", "guard", "gui", "health", "http", "invalidation",
	"jobs", "journal", "leases", "limits", "link", "log-levels", "login", "malware", "malware-database", "malware-model-check",
	"malware-scan-controller", "malware-scanner-clamav", "malware-updater-freshclam", "marker-watch", "markup", "maven-sweep", "metrics", "migrate", "migrate-documents",
	"mirror", "npm-external", "nuget-nuspec-extract", "nuget-symbol-index", "oci-sweep", "ollama-sweep", "outbound",
	"outbound-proxies", "postgres", "property-sets", "proxy", "proxy-view", "quader-docs", "quader-docs-search", "quota", "registry", "registry-token",
	"release-check", "remote-cache-cleanup", "remote-cache-delete", "remote-downloads", "removed-providers", "replay-documents", "repository", "restore-adopt", "restore-items", "routing", "rpm-index",
	"scan-listener", "scrub", "session", "shared", "signals", "signature-fetch", "signature-gate", "signatures-job", "signing", "storage-history",
	"storage-reconcile", "support", "tls", "token", "tokens", "tracing", "ui", "ui-assets", "uploads", "upstream-catalogue", "upstream-downloads",
	"usage-fold", "valkey", "virtual", "vuln-enforce", "vuln-evaluate", "vuln-grade", "vuln-images", "vulnerabilities",
	// Computed at run time: the unit of the image scanner and its database loader (vuln.UnitScanner of the configured tool, the
	// replicas of vuln-scanner-<tool>), and the upstream records of the outbound clients by purpose (componentOf in
	// internal/outbound: proxy, auth, storage, webhooks).
	"vuln-scanner-grype", "vuln-scanner-trivy", "storage", "webhooks",
}

var componentSet = sync.OnceValue(func() map[string]bool {
	m := make(map[string]bool, len(registeredComponents))
	for _, c := range registeredComponents {
		m[c] = true
	}
	return m
})

// Components returns the registered log components of R-OPS-012, sorted.
func Components() []string {
	out := slices.Clone(registeredComponents)
	slices.Sort(out)
	return slices.Compact(out)
}

// RegisteredComponent reports whether name is a registered log component.
func RegisteredComponent(name string) bool { return componentSet()[name] }
