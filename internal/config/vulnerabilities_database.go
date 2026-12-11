package config

import (
	"net/url"
	"regexp"
	"time"

	"github.com/guided-traffic/quader/internal/qname"
)

// VulnerabilityImageDatabase names where the analyser's vulnerability database comes from (vulnerability-scanning.md R-VULN-044,
// Q-VULN-171): a local or remote OCI repository of the installation and the image in it. The tag is no setting: it is the schema
// version of the database the release reads (imagescan.DatabaseTag), so no setting can point the analyser at a schema it cannot read.
// What the repository must be (it exists, is of the format oci, is local or remote, is not disabled) is checked at every run of the
// task vuln-sync-trivy-db, because the configuration is read before the repository layer exists.
type VulnerabilityImageDatabase struct {
	Repository     string        `yaml:"repository" default:"" doc:"Empty (the default) is the tool's system repository: upstream/scanner-grype for grype, a generic local repository the task vuln-sync-grype-db writes Grype's published database into (R-VULN-057, ADR-372), or upstream/scanner-trivy for trivy. For grype another value names a generic local repository of an own project that holds v6/latest.json and the archive it names, uploaded by an operator (air-gapped). For trivy: The qualified name <projectKey>/<repoKey> of the OCI repository the database comes from: the system repository upstream/scanner-trivy, a remote of mirror.gcr.io that is always private and only for the scanner, or a local or remote OCI repository of an own project, for an installation without the internet (R-VULN-044). Whoever may push to such a repository decides what the images are compared with."`
	Image          string        `yaml:"image" default:"aquasec/trivy-db" doc:"Trivy only. The image of the database in that repository (R-OCI-002). Only aquasec/trivy-db is accepted while repository is upstream/scanner-trivy, whose include pattern admits that name only; another name is for a repository of an own project, for a registry that publishes the database under another name (ghcr.io: aquasecurity/trivy-db)."`
	URL            string        `yaml:"url" default:"https://grype.anchore.io/databases/v6/latest.json" doc:"Grype only. The listing of Grype's published database, its schema v6 (R-VULN-057); https only. The task vuln-sync-grype-db fetches it and the archive it names (beside it at the same address), checks the archive's SHA-256 against the listing and writes both into repository as v6/latest.json and v6/<archive>. Empty: the task fetches nothing and uses what the repository holds, which an operator uploaded (an installation without the internet). The worker's outbound policy must admit the host: grype.anchore.io:443 by default."`
	MaxArchiveSize ByteSize      `yaml:"max_archive_size" default:"2GiB" validate:"min=1MiB" doc:"Largest database layer accepted: its declared size is checked before it is fetched or read, and a larger one fails the run with archive_too_large. The worker's spool must hold the unpacked database plus headroom."`
	Timeout        time.Duration `yaml:"timeout" default:"15m" validate:"min=10s,max=24h" doc:"Time limit of one run's fetch and check of the database's layer, and of one load of it by the loader of a scanner pod (R-VULN-049)."`
	// The copy of the database in each scanner pod (R-VULN-049, Q-VULN-196): written by the loader of the kind trivy-db, read-only to the
	// scanner of the kind trivy.
	Dir       string   `yaml:"dir" default:"/var/lib/quader/scanner-db" doc:"The directory of the scanner pod's copy of the database: the loader of the kind trivy-db or grype-db writes each database into <dir>/<64 hex digits of its digest> (Trivy's layer's, Grype's archive's), renamed into place only when it is complete, and keeps the newest and the one before it; the scanner of the kind trivy or grype mounts it read-only and detects with the database a call names (R-VULN-049, R-VULN-057). The chart mounts the volume <tool>-db there, grype-db or trivy-db. Read by the role scanner only; the worker reads none of it."`
	DirBudget ByteSize `yaml:"dir_budget" default:"10GiB" validate:"min=1MiB" doc:"The room of the databases' files in dir: the loader of the kind trivy-db holds the sizes of a database's two files from the archive's headers before it writes a byte, the loader of the kind grype-db 20 times the archive's size before its import runs (Q-HA-550), and a database that does not fit beside the newest replaces it (detections answer database_loading meanwhile). The chart sets it to the volume's size, vulnScannerGrype.database.sizeLimit or vulnScannerTrivy.database.sizeLimit (Q-HA-380, Q-HA-550, Q-VULN-209). Read by the loaders of the kinds grype-db and trivy-db only."`
}

// ScannerTrivyRepository and ScannerTrivyImage are the defaults of the setting: wellknown.ScannerTrivy and wellknown.ScannerTrivyImage,
// spelled here because the configuration is in the Bastion's closure and the well-known repositories are not (internal/archtest);
// TestR_VULN_044_TheDefaultsAreTheWellKnownRepositorys in internal/wellknown holds them equal.
const (
	ScannerTrivyRepository = "upstream/scanner-trivy"
	ScannerTrivyImage      = "aquasec/trivy-db"
)

// imageNameRE is the image name grammar of formats/oci.md R-OCI-002, the one of internal/formats/oci (nameRE): components of lower-case
// alphanumeric runs separated by '.', '_', '__' or runs of '-', joined by '/'. The configuration is a leaf and cannot import the format.
var imageNameRE = regexp.MustCompile(`^[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*(?:/[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*)*$`)

// Validate refuses a repository that is no qualified name, an image that is no image name, and an image other than the one the
// well-known repository's include pattern admits while the repository is that one (R-VULN-044, Q-VULN-171).
func (d *VulnerabilityImageDatabase) Validate(r *Report) {
	// An empty repository is derived from the tool once every section is valid (finalizeTool).
	if d.Repository != "" {
		if _, err := qname.ParseRepo(d.Repository); err != nil {
			r.Add("repository", "%q is not a repository's qualified name <projectKey>/<repoKey> (%v)", d.Repository, err)
		}
	}
	if d.URL != "" {
		if u, err := url.Parse(d.URL); err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
			r.Add("url", "%q is not an https URL without user information", d.URL)
		}
	}
	if !imageNameRE.MatchString(d.Image) {
		r.Add("image", "%q is not an image name: lower-case components of letters and digits separated by '.', '_', '__' or '-', joined by '/' (R-OCI-002)", d.Image)
	}
}

// validateTrivyImage refuses an image other than the one upstream/scanner-trivy's include pattern admits while Trivy reads its database
// through that repository, the default for trivy (R-VULN-044, Q-VULN-171). It runs at the root, because the repository's default follows
// vulnerabilities.images.scanner.tool.
func (c *Config) validateTrivyImage(r *Report) {
	images := c.Vulnerabilities.Images
	if images.Scanner.Tool != ScannerToolTrivy {
		return
	}
	repo := images.Database.Repository
	if repo == "" {
		repo = ScannerTrivyRepository
	}
	if name, err := qname.ParseRepo(repo); err == nil && name.String() == ScannerTrivyRepository && images.Database.Image != ScannerTrivyImage {
		r.Add("vulnerabilities.images.database.image", "is %q, but repository is %s, whose include pattern admits %s only: name a remote OCI repository of an own project for a registry that publishes the database under another name (R-VULN-044)",
			images.Database.Image, ScannerTrivyRepository, ScannerTrivyImage)
	}
}

// ReadsThroughScannerTrivy reports whether the image scanning reads its database through upstream/scanner-trivy: the scanning is on, its
// tool is Trivy and the setting names that repository (R-REPO-070, Q-REPO-380). The admin page of the well-known repositories shows it
// as in use.
func (v Vulnerabilities) ReadsThroughScannerTrivy() bool {
	return v.readsThrough(ScannerToolTrivy, ScannerTrivyRepository)
}

// ReadsThroughScannerGrype reports whether the image scanning reads its database through upstream/scanner-grype (R-REPO-070, R-VULN-057).
func (v Vulnerabilities) ReadsThroughScannerGrype() bool {
	return v.readsThrough(ScannerToolGrype, ScannerGrypeRepository)
}

func (v Vulnerabilities) readsThrough(tool, repo string) bool {
	if !v.Enabled || !v.Images.Enabled || v.Images.Scanner.Tool != tool {
		return false
	}
	name, err := qname.ParseRepo(v.Images.Database.Repository)
	return err == nil && name.String() == repo
}
