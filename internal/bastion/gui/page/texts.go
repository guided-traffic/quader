package page

import (
	"maps"
	"strconv"
	"strings"
	"time"
)

// Texts are the few fixed words of what this package writes, in both languages of the application (W-35's B.11): the titles are the
// application's own (web/src/bastion/app.routes.ts and messages.de.xlf), so the head a crawler reads and the title the application
// sets after its start say the same.
type Texts struct {
	Projects, Packages, Versions, Imprint, Privacy, NotFound, NotFoundText string
	LatestVersion, Published, Licenses, Keywords, Documentation, Package   string
	// SetupClient is the title of a repository's page Set up client (R-BAS-129).
	SetupClient string
	// Files heads a folder's entries; FilesSentence is the description of a generic repository's folders and files (R-UI-229).
	Files         string
	FilesSentence string
	// Repositories heads a project's repositories and is the way's step to them, Images what an image repository holds (R-BAS-132).
	Repositories, Images string
	// PackagesIn is a project's list ("Packages in web"), RepositoriesIn its repositories ("Repositories in web"), VersionsOf a
	// package's versions ("Versions of ui").
	PackagesIn, RepositoriesIn, VersionsOf func(string) string
	// The page of a refusal of the class gui (R-BAS-123).
	TooManyText, BlockedText func(seconds int64) string
	TooManyHeading, Again    string
	// The page of a disabled Bastion (R-BAS-133): it names no administrator's act, as an outage would read.
	UnavailableHeading, UnavailableText string
	// PackageWithheld is what the page of a package says whose documents the catalogue withholds (Q-BAS-182335), the application's
	// sentence.
	PackageWithheld string
	// UpstreamDescription is the project upstream's description and WellKnown the names of the repositories the product declares in
	// it, by key, in the application's words (R-UI-272): the stored texts are the product's English, as the main installation stores
	// them (R-REPO-066), and the application words them by key (web/src/app/core/upstream-project.ts).
	UpstreamDescription string
	WellKnown           map[string]string
	// The words that name a model's commit (CommitName): the application's commitName of web/src/app/views/packages/commit-name.ts.
	Formerly, CommitOf, CommitStored func(string) string
	Commit                           string
}

// Ref is a branch or a tag that resolves to a model's commit, as a row of the main installation's list carries it
// (formats/huggingface.md R-HF-014): kind is branch, tag, revision or former.
type Ref struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
}

// stampLayout writes a commit's time to the minute, as the application's stamp does; in UTC, which it names, since a page the server
// writes knows no reader's zone, and always as the date, never the application's word for today (api-and-ui.md Q-UI-2419): the page is
// read on another day than it was written, so CommitOf is the application's unit of a day, pkg.commit.of.
const stampLayout = "2006-01-02 15:04 UTC"

// CommitName names a model's commit as the application's commitName does, never by its hash (R-UI-283): the branches and tags that
// name it now, else the ref it was stored through ("formerly main"), else the upstream's date of it, else when it was stored.
func (t Texts) CommitName(refs []Ref, committedAt, storedAt time.Time) string {
	var current []string
	former := ""
	for _, r := range refs {
		switch {
		case r.Kind != "former":
			current = append(current, r.Name)
		case former == "":
			former = r.Name
		}
	}
	switch {
	case len(current) > 0:
		return strings.Join(current, ", ")
	case former != "":
		return t.Formerly(former)
	case !committedAt.IsZero():
		return t.CommitOf(committedAt.UTC().Format(stampLayout))
	case !storedAt.IsZero():
		return t.CommitStored(storedAt.UTC().Format(stampLayout))
	}
	return t.Commit
}

// UpstreamProject is the key of the built-in project of the product's well-known repositories (R-REPO-066), the same in every
// installation; a page recognises it by this key, as the application does.
const UpstreamProject = "upstream"

// ProjectDescription is a project's description as a page shows it (R-UI-272): the project upstream's in the reader's words, every
// other project's as its author wrote it.
func (t Texts) ProjectDescription(project, stored string) string {
	if project == UpstreamProject {
		return t.UpstreamDescription
	}
	return stored
}

// RepositoryDescription is a repository's description as a page shows it (R-UI-272): a repository the product declares in the
// project upstream by its key in the reader's words, every other one as its author wrote it.
func (t Texts) RepositoryDescription(project, key, stored string) string {
	if w, ok := t.WellKnown[key]; ok && project == UpstreamProject {
		return w
	}
	return stored
}

// properNames are the names of the repositories the product declares that are proper names: the same word in both languages. A
// function, not a package variable (R-ARCH-032): every caller gets its own table.
func properNames() map[string]string {
	return map[string]string{
		"docker-hub": "Docker Hub", "quay": "Quay", "ghcr": "GitHub (ghcr.io)", "gitlab": "GitLab", "nuget-org": "nuget.org",
		"powershell-gallery": "PowerShell Gallery", "chocolatey": "Chocolatey community",
		"galaxy": "Ansible Galaxy", "debian": "Debian", "ubuntu": "Ubuntu", "terraform-registry": "Terraform Registry",
		"opentofu-registry": "OpenTofu Registry", "huggingface": "Hugging Face", "ollama": "Ollama",
		"huggingface-gguf": "Hugging Face GGUF", "pypi": "PyPI", "prometheus-community": "Prometheus Community",
		"maven-central": "Maven Central", "google": "Google Maven", "gradle-plugins": "Gradle Plugin Portal", "alpine": "Alpine Linux",
		"conda-forge": "conda-forge", "bioconda": "bioconda", "anaconda-main": "Anaconda main", "anaconda-r": "Anaconda R",
		"anaconda-msys2": "Anaconda MSYS2",
		"crates-io":      "crates.io",
		"packagist":      "Packagist", "drupal": "Drupal",
		"rocky": "Rocky Linux", "almalinux": "AlmaLinux", "centos-stream": "CentOS Stream", "fedora": "Fedora", "epel": "EPEL",
		"opensuse":    "openSUSE",
		"openwrt":     "OpenWrt",
		"rubygems":    "rubygems.org",
		"hex-pm":      "hex.pm",
		"pub-dev":     "pub.dev",
		"conancenter": "ConanCenter",
		"open-vsx":    "Open VSX",
		"flutter-sdk": "Flutter SDK",
		// CRAN's presets (formats/cran.md R-CRAN-019): the names Bioconductor gives its repositories.
		"cran": "CRAN", "bioconductor": "Bioconductor", "bioconductor-annotation": "Bioconductor annotation",
		"bioconductor-experiment": "Bioconductor experiment",
	}
}

// wellKnown is the table of one language: its descriptive names and the proper names.
func wellKnown(descriptive map[string]string) map[string]string {
	out := properNames()
	maps.Copy(out, descriptive)
	return out
}

func wellKnownEN() map[string]string {
	return wellKnown(map[string]string{
		"debian-security": "Debian security updates", "ubuntu-security": "Ubuntu security updates", "ubuntu-ports": "Ubuntu ports",
		"debian-archive": "Debian archive (old releases)", "ubuntu-old-releases": "Ubuntu old releases",
		"github": "GitHub releases", "npmjs": "npm public registry", "scanner-trivy": "Image scanning database (Trivy)", "scanner-grype": "Image scanning database (Grype)", "clamav": "ClamAV definitions",
		"golang": "Go module mirror",
	})
}

func wellKnownDE() map[string]string {
	return wellKnown(map[string]string{
		"debian-security": "Debian-Sicherheitsupdates", "ubuntu-security": "Ubuntu-Sicherheitsupdates", "ubuntu-ports": "Ubuntu-Ports",
		"debian-archive": "Debian-Archiv (alte Releases)", "ubuntu-old-releases": "Alte Ubuntu-Releases",
		"github": "GitHub-Releases", "npmjs": "Öffentliche npm-Registry", "scanner-trivy": "Datenbank der Image-Analyse (Trivy)", "scanner-grype": "Datenbank der Image-Analyse (Grype)", "clamav": "ClamAV-Definitionen",
		"golang": "Go-Modul-Mirror",
	})
}

func TextsOf(locale string) Texts {
	if locale == "de" {
		return Texts{
			Projects: "Projekte", Packages: "Pakete", Versions: "Versionen", Imprint: "Impressum", Privacy: "Datenschutzhinweise",
			NotFound: "Seite nicht gefunden", NotFoundText: "Unter dieser Adresse wird nichts angeboten.",
			LatestVersion: "Neueste Version", Published: "Veröffentlicht", Licenses: "Lizenzen", Keywords: "Schlagwörter",
			Documentation: "Dokumentation", Package: "Paket", SetupClient: "Client einrichten",
			Files: "Dateien", FilesSentence: "Die Dateien, die in diesem Repository veröffentlicht sind.",
			Repositories: "Repositories", Images: "Images",
			PackagesIn:     func(p string) string { return "Pakete in " + p },
			RepositoriesIn: func(p string) string { return "Repositories in " + p },
			VersionsOf:     func(n string) string { return "Versionen von " + n },
			TooManyText: func(s int64) string {
				return "Von Ihrer Adresse kamen zu viele Anfragen. Versuchen Sie es in " + seconds(s, "einer Sekunde", "Sekunden") + " erneut."
			},
			BlockedText: func(s int64) string {
				return "Anfragen von Ihrer Adresse werden nach zu vielen abgewiesenen Anfragen eine Weile abgewiesen. Versuchen Sie es in " +
					seconds(s, "einer Sekunde", "Sekunden") + " erneut."
			},
			TooManyHeading:      "Zu viele Anfragen",
			Again:               "Die Seite versucht es von selbst erneut.",
			PackageWithheld:     "Die Seite dieses Pakets ist im Moment nicht verfügbar. Downloads sind davon nicht betroffen.",
			UnavailableHeading:  "Nicht verfügbar",
			UnavailableText:     "Zurzeit nicht verfügbar. Versuchen Sie es später noch einmal.",
			UpstreamDescription: "Die öffentlichen Registrys, die diese Installation jedem Projekt anbietet.",
			WellKnown:           wellKnownDE(),
			Formerly:            func(r string) string { return "früher " + r },
			CommitOf:            func(d string) string { return "Commit vom " + d },
			CommitStored:        func(d string) string { return "Commit gespeichert " + d },
			Commit:              "Commit",
		}
	}
	return Texts{
		Projects: "Projects", Packages: "Packages", Versions: "Versions", Imprint: "Imprint", Privacy: "Privacy notice",
		NotFound: "Page not found", NotFoundText: "Nothing is offered at this address.",
		LatestVersion: "Latest version", Published: "Published", Licenses: "Licenses", Keywords: "Keywords",
		Documentation: "Documentation", Package: "Package", SetupClient: "Set up client",
		Files: "Files", FilesSentence: "The files published in this repository.",
		Repositories: "Repositories", Images: "Images",
		PackagesIn:     func(p string) string { return "Packages in " + p },
		RepositoriesIn: func(p string) string { return "Repositories in " + p },
		VersionsOf:     func(n string) string { return "Versions of " + n },
		TooManyText: func(s int64) string {
			return "Too many requests came from your address. Try again in " + seconds(s, "one second", "seconds") + "."
		},
		BlockedText: func(s int64) string {
			return "Requests from your address are refused for a while after too many refused requests. Try again in " +
				seconds(s, "one second", "seconds") + "."
		},
		TooManyHeading:      "Too many requests",
		Again:               "The page tries again by itself.",
		PackageWithheld:     "This package's page is not available at the moment. Downloads are not affected.",
		UnavailableHeading:  "Not available",
		UnavailableText:     "Not available at the moment. Try again later.",
		UpstreamDescription: "The public registries this installation offers to every project.",
		WellKnown:           wellKnownEN(),
		Formerly:            func(r string) string { return "formerly " + r },
		CommitOf:            func(d string) string { return "Commit from " + d },
		CommitStored:        func(d string) string { return "Commit stored " + d },
		Commit:              "Commit",
	}
}

// seconds writes a wait: "one second" for one, "<n> seconds" otherwise, the number and its unit on one line (a no-break space).
func seconds(n int64, one, many string) string {
	if n == 1 {
		return one
	}
	return strconv.FormatInt(n, 10) + " " + many
}

// TitleSuffix ends every title with the Bastion's name (Q-UI-1617), as the application's title strategy writes it
// (web/src/app/core/title-strategy.ts with the Bastion's TITLE_SUFFIX of web/src/bastion/app.config.ts).
const TitleSuffix = "Bastion by Quader"

// FullTitle is a page's title as the application writes it: "<own> – Bastion by Quader", or "Bastion by Quader" alone.
func FullTitle(own string) string {
	if own == "" {
		return TitleSuffix
	}
	return own + " – " + TitleSuffix
}
