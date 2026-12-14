package config

import "time"

// NPM is the npm section (R-NPM-007, R-NPM-011, R-NPM-013, R-NPM-022): the limits of a
// publish, the cache headers of package documents and the trusted-publishing exchange.
// The per-repository settings of the format (latestGuard, serveRemovedVersions, the
// virtual strategies, the audit forward of R-NPM-038) are in the repository document,
// not here.
type NPM struct {
	Publish           NPMPublish           `yaml:"publish"`
	TrustedPublishing NPMTrustedPublishing `yaml:"trusted_publishing"`

	AbbreviatedTime bool          `yaml:"abbreviated_time" default:"true" doc:"Add the time map to abbreviated package documents, which pnpm and Yarn need for release-age policies (R-NPM-011)."`
	DocumentMaxAge  time.Duration `yaml:"document_max_age" default:"0s" validate:"min=0s,max=24h" doc:"max-age of the Cache-Control header of package documents; 0 makes clients revalidate every time, which a 304 makes cheap (R-NPM-013)."`
}

// NPMPublish bounds one npm publish (R-NPM-007).
type NPMPublish struct {
	MaxTarballSize      ByteSize      `yaml:"max_tarball_size" default:"256MiB" validate:"min=1KiB" doc:"Largest tarball of a publish; at most storage.upload.max_size."`
	MaxUnpackedSize     ByteSize      `yaml:"max_unpacked_size" default:"2GiB" validate:"min=1KiB" doc:"Largest sum of the unpacked entry sizes of a tarball."`
	MaxTarEntries       int           `yaml:"max_tar_entries" default:"100000" validate:"min=1,max=10000000" doc:"Most entries in one tarball."`
	ManifestConsistency string        `yaml:"manifest_consistency" default:"reject" validate:"oneof=reject|warn" doc:"A request manifest that differs from the tarball's package.json: reject answers 400 npm_manifest_mismatch, warn audits the difference, accepts the publish and stores the request's manifest."`
	RetryWindow         time.Duration `yaml:"retry_window" default:"10m" validate:"min=0s,max=24h" doc:"How long a repeated publish of identical bytes is acknowledged as the first one (Q-NPM-11); 0s turns the acknowledgement off."`
}

// NPMTrustedPublishing is the exchange of npm's, pnpm's and Yarn's native trusted publishing (R-NPM-022): a CI job's ID token
// posted to /-/npm/v1/oidc/token/exchange/package/<name> becomes a CI token for that one package, through the validation and the
// identity mappings of the CI exchange (ci.exchange.enabled switches both off).
type NPMTrustedPublishing struct {
	Enabled  bool          `yaml:"enabled" default:"true" doc:"Serve the trusted-publishing exchange at the host root and below every npm registry URL; false answers it as an endpoint quader does not implement."`
	TokenTTL time.Duration `yaml:"token_ttl" default:"15m" validate:"min=1s,max=6h" doc:"Requested lifetime of the package-bound CI token; the bounds of the CI token lifetime (R-CI-016) still cut it, and it must not be below ci.token.min_ttl."`
}

// validateNPMCoupling checks the npm limits against the storage limits they sit
// inside: a tarball larger than an upload may be could never be spooled. A
// trusted-publishing lifetime below ci.token.min_ttl would refuse every exchange.
func (c *Config) validateNPMCoupling(r *Report) {
	if c.NPM.Publish.MaxTarballSize > c.Storage.Upload.MaxSize {
		r.Add("npm.publish.max_tarball_size", "(%s) must not exceed storage.upload.max_size (%s): the storage limit refuses the upload first",
			c.NPM.Publish.MaxTarballSize, c.Storage.Upload.MaxSize)
	}
	if c.NPM.TrustedPublishing.TokenTTL < c.CI.Token.MinTTL {
		r.Add("npm.trusted_publishing.token_ttl", "(%s) must not be below ci.token.min_ttl (%s): the exchange would refuse every request as ttl_below_minimum",
			c.NPM.TrustedPublishing.TokenTTL, c.CI.Token.MinTTL)
	}
}
