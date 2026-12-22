package config

import "time"

// OCI is the oci section (R-OCI-005, R-OCI-018, R-OCI-019): the lifetime of the registry tokens the token service issues, the grace
// period of the sweep of unreferenced blobs and the retention of untagged manifests. The per-repository settings of the format (oci.mirror) are in the repository
// document, not here. The upload sessions the registry uses are storage.uploads (R-STOR-011).
type OCI struct {
	TokenLifetime             time.Duration `yaml:"token_lifetime" default:"300s" validate:"min=60s,max=3600s" doc:"Lifetime of a registry token (R-OCI-005); never beyond the expiry of the Quader token it was issued for. A longer lifetime widens the window in which a leaked registry token is usable while its Quader token stays valid (H-595). Revoking the Quader token or disabling its owner ends its registry tokens within auth.revocation_bound, and every request is decided again on the current grants."`
	UnreferencedBlobGrace     time.Duration `yaml:"unreferenced_blob_grace" default:"24h" validate:"min=1m" doc:"Age a blob of an image name or of an Ollama model name must have before the sweep removes it for being referenced by no manifest of the name (R-OCI-019, R-OLL-020); must exceed storage.uploads.session_max_age, so a blob pushed before its manifest is never taken."`
	UntaggedManifestRetention time.Duration `yaml:"untagged_manifest_retention" default:"0s" doc:"How long a manifest of a local repository that no tag reaches any more stays, counted from the later of the sweep finding it untagged and its last pull by digest (R-OCI-018); then oci-sweep removes it with what only it references. 0s (the default) declares nothing: the administrator's setting applies (Settings, Storage), 90 days until changed. A value declared here is a whole number of days, 24h to 87600h, wins over the administrator's setting and is read-only in the UI and the API. A repository's own value (oci.untaggedManifestRetentionDays) wins over both. Too short breaks a workload that pulls an image by digest, such as a node replaced after the window."`
}

// MaxUntaggedRetentionDays bounds oci.untagged_manifest_retention and the administrator's and the repository's value: ten years.
const MaxUntaggedRetentionDays = 3650

// validateOCICoupling checks the OCI keys against the storage keys they depend on: the sweep must not take a blob that a
// session still open could be about to reference (R-OCI-019).
func (c *Config) validateOCICoupling(r *Report) {
	if c.OCI.UnreferencedBlobGrace <= c.Storage.Uploads.SessionMaxAge {
		r.Add("oci.unreferenced_blob_grace", "(%s) must exceed storage.uploads.session_max_age (%s) (R-OCI-019)",
			c.OCI.UnreferencedBlobGrace, c.Storage.Uploads.SessionMaxAge)
	}
	if d := c.OCI.UntaggedManifestRetention; d != 0 && (d%(24*time.Hour) != 0 || d < 24*time.Hour || d > MaxUntaggedRetentionDays*24*time.Hour) {
		r.Add("oci.untagged_manifest_retention", "(%s) must be 0s or a whole number of days from 24h to %dh (R-OCI-018)",
			d, MaxUntaggedRetentionDays*24)
	}
}
