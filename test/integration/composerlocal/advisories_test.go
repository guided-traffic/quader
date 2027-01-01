//go:build integration

package composerlocal

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// advisories is a public local repository that answers Composer's security advisories from Quader's data and claims acme/*; mirror
// is a public remote that answers them too and whose upstream is never contacted.
const (
	advisories = "composer-advisories"
	mirror     = "composer-mirror"
)

// TestR_COMPOSER_021_TheAdvisoriesAreAnsweredFromQuadersData: three records of Packagist seeded into PostgreSQL. A repository in mode
// local names the advisories' api-url in packages.json and answers a POST of Composer's form with the records of the names asked
// (formats/composer.md R-COMPOSER-021), a Drupal record among them with Drupal's attribution (vulnerability-scanning.md R-VULN-003); a
// name the repository claims is withheld through it and answered through a remote, which reaches no claim holder (R-VULN-010); of a claimed
// name with a version copied from an upstream that version alone is named, not the repository's own beside it; 1,001 names are refused with 413. composer-local leaves the setting out on an
// installation whose OSV source is off: its packages.json names no api-url, and the route answers 404. Bodies under 30 KB; a second
// replica starts after the seed so that it reads the repository and the data's state fresh.
func TestR_COMPOSER_021_TheAdvisoriesAreAnsweredFromQuadersData(t *testing.T) {
	e := newEnv(t)
	e.st.Repository(advisories, "local", "composer", `{"composer":{"securityAdvisories":"local"}}`)
	e.st.Repository(mirror, "remote", "composer", `{"remote":{"url":"https://upstream.invalid/","extraHosts":[],"authMode":"none",`+
		`"username":"","password":null,"clientCertificate":null,"headers":[],"forwardAuthOnRedirect":false,"outboundProxy":{"mode":"direct"},`+
		`"connectTimeoutMs":5000,"readTimeoutMs":15000,"sourceNetwork":null,"cacheFillAction":"read",`+
		`"cache":{"storeArtifacts":true,"metadataTtlSeconds":600,"metadataRefreshTimeoutSeconds":10,"notFoundTtlSeconds":600,`+
		`"maxStaleSeconds":0,"unusedRetentionHours":0},`+
		`"integrity":{"checksumPolicy":"verify-if-available","blockUnexpectedContentTypes":true,"allowedContentTypes":[]},`+
		`"availability":{"mode":"online","failureThreshold":3,"circuitOpenSeconds":30},`+
		`"limits":{"maxArtifactBytes":null,"maxMetadataBytes":null,"maxConcurrentFetches":16}},`+
		`"composer":{"securityAdvisories":"local"}}`)
	e.st.Exec("UPDATE repositories SET visibility_artifacts = 'public' WHERE key IN ($1, $2)", advisories, mirror)
	e.st.Exec(`INSERT INTO namespace_claims (repo_id, pattern, source, scope) SELECT id, 'acme/*', 'manual', 'members' FROM repositories WHERE key = $1`, advisories)
	seed := func(id, name, severity, summary, ranges string) {
		e.st.Exec(`INSERT INTO vuln_advisory (ecosystem, id, canonical_id, modified, published, withdrawn, kind, aliases, summary, severity, severity_source, record_sha256)
			VALUES ('Packagist', $1, $1, now(), '2026-09-01 12:30:00+00', NULL, 'vulnerability', '{}', $2, $3, 'advisory', '\x00')`, id, summary, severity)
		e.st.Exec(`INSERT INTO vuln_affected (ecosystem, advisory_id, ord, name, ranges, versions, every_version)
			VALUES ('Packagist', $1, 0, $2, $3::text::jsonb, '{}', false)`, id, name, ranges)
	}
	ecosystemRange := func(fixed string) string {
		return `[{"type":"ECOSYSTEM","events":[{"introduced":"0"},{"fixed":"` + fixed + `"}]}]`
	}
	seed("GHSA-aaaa-aaaa-0601", "quader-test/composer-vuln", "high", "quader-test/composer-vuln before 1.0.1", ecosystemRange("1.0.1"))
	seed("DRUPAL-CONTRIB-2026-9001", "drupal/quader_test", "unknown", "", ecosystemRange("1.0.1"))
	seed("GHSA-aaaa-aaaa-0602", "acme/internal", "high", "an advisory of a name the repository claims", ecosystemRange("2.0.0"))
	e.st.Exec(`INSERT INTO vuln_affected (ecosystem, advisory_id, ord, name, ranges, versions, every_version)
		VALUES ('Packagist', 'GHSA-aaaa-aaaa-0602', 1, 'acme/copied', $1::text::jsonb, '{}', false)`, ecosystemRange("2.0.0"))
	e.st.Exec(`INSERT INTO packages (repo_id, name, display_name) SELECT id, 'acme/copied', 'acme/copied' FROM repositories WHERE key = $1`, advisories)
	for v, copied := range map[string]bool{"1.0.0.0": true, "1.1.0.0": false} {
		key, pre := e.st.VersionKey("composer", v)
		e.st.Exec(`INSERT INTO package_versions (package_id, version, display_version, sort_key, prerelease, arrived_by, upstream, fetched)
			SELECT id, $1, $1, $2, $3, CASE WHEN $4 THEN 'copy' ELSE 'upload' END, $4, $4 FROM packages WHERE name = 'acme/copied'`, v, key, pre, copied)
	}
	e.st.Exec(`INSERT INTO vuln_source_state (source, ecosystem, state, data_epoch, synced_at) VALUES ('osv', 'Packagist', 'complete', 1, now())
		ON CONFLICT (source, ecosystem) DO UPDATE SET state = 'complete', data_epoch = 1, synced_at = now()`)
	e.r = e.st.Start(t, testenv.ReplicaOptions{Name: "web-2", Role: "web"})

	at := "/api/composer/" + project + "/" + advisories + "/"

	t.Run("packages.json names the api-url", func(t *testing.T) {
		c := e.at(t)
		a := c.send(http.MethodGet, at+"packages.json", "", basic, nil)
		status(t, a, http.StatusOK, "")
		var root struct {
			SecurityAdvisories *struct {
				Metadata *bool  `json:"metadata"`
				APIURL   string `json:"api-url"`
			} `json:"security-advisories"`
		}
		if err := json.Unmarshal(a.Body, &root); err != nil || root.SecurityAdvisories == nil || root.SecurityAdvisories.Metadata == nil ||
			*root.SecurityAdvisories.Metadata || !strings.HasSuffix(root.SecurityAdvisories.APIURL, at+"api/security-advisories") {
			t.Fatalf("packages.json: %v %s", err, a.Body)
		}
	})

	t.Run("a POST answers the names asked and withholds the claimed one", func(t *testing.T) {
		c := e.at(t)
		// Composer's form: http_build_query numbers the fields.
		form := url.Values{
			"packages[0]": {"quader-test/composer-vuln"}, "packages[1]": {"acme/internal"}, "packages[2]": {"drupal/quader_test"},
			"packages[3]": {"nobody/else"}, "packages[4]": {"acme/copied"},
		}.Encode()
		a := c.send(http.MethodPost, at+"api/security-advisories", "", basic, []byte(form), "Content-Type", "application/x-www-form-urlencoded")
		status(t, a, http.StatusOK, "")
		if a.Header.Get("Content-Type") != "application/json" || a.Header.Get("Cache-Control") != "private, max-age=600" {
			t.Errorf("headers: %v", a.Header)
		}
		type adv struct {
			AdvisoryID         string  `json:"advisoryId"`
			PackageName        string  `json:"packageName"`
			Title              string  `json:"title"`
			Link               string  `json:"link"`
			AffectedVersions   string  `json:"affectedVersions"`
			Source             string  `json:"source"`
			ReportedAt         string  `json:"reportedAt"`
			ComposerRepository string  `json:"composerRepository"`
			Severity           *string `json:"severity"`
		}
		var got struct {
			Advisories map[string][]adv `json:"advisories"`
		}
		if err := json.Unmarshal(a.Body, &got); err != nil {
			t.Fatalf("%v: %s", err, a.Body)
		}
		if c := got.Advisories["acme/copied"]; len(c) != 1 || c[0].AffectedVersions != "==1.0.0.0" {
			t.Errorf("the claimed name with an upstream's copy: %+v, want the copy alone", c)
		}
		if len(got.Advisories) != 3 || len(got.Advisories["quader-test/composer-vuln"]) != 1 || len(got.Advisories["drupal/quader_test"]) != 1 {
			t.Fatalf("advisories: %s", a.Body)
		}
		v := got.Advisories["quader-test/composer-vuln"][0]
		if v.AdvisoryID != "GHSA-aaaa-aaaa-0601" || v.PackageName != "quader-test/composer-vuln" || v.AffectedVersions != "<1.0.1" ||
			v.Title != "quader-test/composer-vuln before 1.0.1" || !strings.HasSuffix(v.ComposerRepository, "/api/composer/"+project+"/"+advisories) {
			t.Errorf("the GHSA record: %+v", v)
		}
		if v.ReportedAt != "2026-09-01 12:30:00" {
			t.Errorf("reportedAt = %q, want the published time as Composer reads it", v.ReportedAt)
		}
		d := got.Advisories["drupal/quader_test"][0]
		if d.Source != "Drupal security advisories" || d.Link != "https://osv.dev/vulnerability/DRUPAL-CONTRIB-2026-9001" ||
			d.Title != "DRUPAL-CONTRIB-2026-9001" || d.Severity != nil {
			t.Errorf("the Drupal record: %+v", d)
		}
	})

	t.Run("a remote answers the name the local claims", func(t *testing.T) {
		c := e.at(t)
		a := c.send(http.MethodPost, "/api/composer/"+project+"/"+mirror+"/api/security-advisories", "", basic,
			[]byte("packages%5B0%5D=acme/internal"), "Content-Type", "application/x-www-form-urlencoded")
		status(t, a, http.StatusOK, "")
		if !strings.Contains(string(a.Body), `"advisoryId":"GHSA-aaaa-aaaa-0602"`) {
			t.Errorf("the remote withheld acme/internal: %s", a.Body)
		}
	})

	t.Run("1,001 names are refused", func(t *testing.T) {
		c := e.at(t)
		var b strings.Builder
		for i := range 1001 {
			if i > 0 {
				b.WriteByte('&')
			}
			b.WriteString("packages%5B" + strconv.Itoa(i) + "%5D=quader-test/p" + strconv.Itoa(i))
		}
		a := c.send(http.MethodPost, at+"api/security-advisories", "", basic, []byte(b.String()), "Content-Type", "application/x-www-form-urlencoded")
		status(t, a, http.StatusRequestEntityTooLarge, "payload_too_large")
	})

	t.Run("a repository that leaves the setting out is off while the OSV source is off", func(t *testing.T) {
		c := e.at(t)
		a := c.get(c.tokC, "packages.json")
		status(t, a, http.StatusOK, "")
		if strings.Contains(string(a.Body), "security-advisories") {
			t.Errorf("packages.json of %s names the advisories: %s", repo, a.Body)
		}
		a = c.send(http.MethodPost, base+"api/security-advisories", c.tokC, basic, []byte("packages%5B0%5D=quader-test/composer-vuln"),
			"Content-Type", "application/x-www-form-urlencoded")
		status(t, a, http.StatusNotFound, "")
	})
}
