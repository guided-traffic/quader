//go:build integration

package endpoints

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_API_087_ABadgeIsReadOnTheEndpointItNames: two endpoints serve the badges of one public npm repository, and partners exposes no
// version 2: the badge of the newest version is each endpoint's own newest, whichever endpoint was asked first, a refusal on one
// endpoint is none on the other, and the job status-badges reads each kept address on its own endpoint and deletes what an endpoint
// that is not configured left. One replica of the role all, three tarballs of about 150 bytes.
func TestR_API_087_ABadgeIsReadOnTheEndpointItNames(t *testing.T) {
	const partners = `{"partners":{"listen":"127.0.0.1:0","base_url":"https://` + partnersHost + `","surface":["packages","api"],"auth":{"anonymous":true}}}`
	e := newEnv(t, false)
	e.stack.Repository("npm-badges", "local", "npm", "{}")
	e.exec("UPDATE project SET visibility = 'public' WHERE key = 'it'")
	e.exec("UPDATE repositories SET visibility_artifacts = 'public' WHERE key = 'npm-badges'")
	e.exec(`INSERT INTO endpoint_exposure_rule (id, endpoint, name, repo_id, versions)
		SELECT gen_random_uuid(), 'partners', 'first-major', id, '{"include": [], "exclude": [], "range": "<2.0.0"}' FROM repositories WHERE key = 'npm-badges'`)
	r := e.stack.Start(t, testenv.ReplicaOptions{Name: "badges", Role: "all", Endpoints: partners})

	// Version 1 is clean and version 2 infected, so the pictures tell which one a badge read.
	verdict := func(sha, state, signature string) {
		t.Helper()
		e.exec(`INSERT INTO malware_scan (sha256, state, signature, db_version, db_built_at, holder_repo_id, size, due, scanned_at, first_found_at)
			VALUES (decode($1, 'hex'), $2, $3, 'main-62.daily-27841.bytecode-339', now(), 0, 1, false, now(), CASE WHEN $2 = 'infected' THEN now() END)
			ON CONFLICT (sha256) DO UPDATE SET state = EXCLUDED.state, signature = EXCLUDED.signature, db_version = EXCLUDED.db_version,
			        db_built_at = EXCLUDED.db_built_at, due = false, scanned_at = now(), first_found_at = EXCLUDED.first_found_at`, sha, state, signature)
	}
	publish := func(name, version string) string {
		t.Helper()
		tgz := npmTarball(t, name, version)
		s512, s256 := sha512.Sum512(tgz), sha256.Sum256(tgz)
		file := name + "-" + version + ".tgz"
		a := e.stack.Do(r, "PUT", "/api/npm/it/npm-badges/"+name, e.opsPAT, map[string]any{
			"_id": name, "name": name, "dist-tags": map[string]string{"latest": version},
			"versions": map[string]any{version: map[string]any{
				"name": name, "version": version, "_id": name + "@" + version,
				"dist": map[string]any{"integrity": "sha512-" + base64.StdEncoding.EncodeToString(s512[:]), "tarball": "http://x/" + name + "/-/" + file},
			}},
			"_attachments": map[string]any{file: map[string]any{
				"content_type": "application/octet-stream", "data": base64.StdEncoding.EncodeToString(tgz), "length": len(tgz),
			}},
		})
		if a.Status != 201 {
			t.Fatalf("publish %s@%s: %d %s", name, version, a.Status, a.Body)
		}
		return hex.EncodeToString(s256[:])
	}
	verdict(publish("widgets", "1.0.0"), "clean", "")
	verdict(publish("widgets", "2.0.0"), "infected", "Eicar-Test-Signature")
	verdict(publish("gears", "2.0.0"), "infected", "Eicar-Test-Signature")

	badge := func(endpoint, query string) string {
		t.Helper()
		host := map[string]string{"default": testenv.DefaultHost, "partners": partnersHost}[endpoint]
		a := e.send(r.Addr(endpoint), host, "GET", "/api/v1/projects/it/repositories/npm-badges/badges/malware.json?package="+query, "", nil)
		if a.Status != 200 {
			t.Fatalf("the badge of %s on %s: %d %s", query, endpoint, a.Status, a.Body)
		}
		return fmt.Sprint(a.JSON(t)["message"])
	}
	const notFound = "not found"
	pictures := func(t *testing.T) {
		t.Helper()
		clean, infected := badge("partners", "widgets&version=1.0.0"), badge("default", "widgets&version=2.0.0")
		if clean == infected || clean == notFound || infected == notFound {
			t.Fatalf("version 1 reads %q and version 2 %q: the fixture does not tell them apart", clean, infected)
		}
		for _, c := range []struct{ endpoint, query, want string }{
			{"default", "widgets", infected},
			{"partners", "widgets", clean},
			{"default", "widgets&version=1.0.0", clean},
			{"partners", "widgets&version=2.0.0", notFound},
			// No version of gears is exposed on partners, which is asked first.
			{"partners", "gears", notFound},
			{"default", "gears", infected},
		} {
			if got := badge(c.endpoint, c.query); got != c.want {
				t.Errorf("the badge of %s on %s reads %q, want %q", c.query, c.endpoint, got, c.want)
			}
		}
	}
	t.Run("R-API-087 the first request of an address keeps the picture for its endpoint alone", pictures)

	t.Run("R-API-087 the job reads each kept address on its endpoint", func(t *testing.T) {
		e := e.at(t)
		// An endpoint that is not configured any more, and rows whose states moved.
		e.exec(`INSERT INTO status_badge (repository_id, endpoint, subject, subject_sha256, version, fingerprint, pictures)
			SELECT repository_id, 'retired', subject, subject_sha256, version, fingerprint, pictures FROM status_badge WHERE endpoint = 'default' AND version = '' AND subject = 'widgets'`)
		e.exec("UPDATE status_badge SET fingerprint = 'moved'")
		// The publishes may have queued a run already (409 with that job): asked again until a run that began after the change wrote.
		waitFor(t, "the job's rewrite of the kept rows", 30*time.Second, func() bool {
			if a := e.stack.Do(r, "POST", "/api/v1/system/tasks/status-badges/run", e.opsPAT, nil); a.Status != 202 && a.Status != 409 {
				t.Fatalf("the job: %d %s", a.Status, a.Body)
			}
			return e.number("SELECT count(*) FROM status_badge WHERE fingerprint = 'moved'") == 0
		})
		if n := e.number("SELECT count(*) FROM status_badge WHERE endpoint = 'retired'"); n != 0 {
			t.Errorf("%d rows of an endpoint that is not configured are kept", n)
		}
		rows := e.text(`SELECT string_agg(endpoint || ' ' || subject || '@' || version, ', ' ORDER BY endpoint, subject, version) FROM status_badge`)
		if want := "default gears@, default widgets@, default widgets@1.0.0, default widgets@2.0.0, partners widgets@, partners widgets@1.0.0"; rows != want {
			t.Errorf("the kept rows are %q, want %q", rows, want)
		}
		// The newest version's states are the ones of each endpoint's own newest version.
		if n := e.number(`SELECT count(*) FROM status_badge n JOIN status_badge p ON p.fingerprint = n.fingerprint AND p.endpoint = 'default'
			AND p.subject = n.subject AND p.version = CASE n.endpoint WHEN 'default' THEN '2.0.0' ELSE '1.0.0' END
			WHERE n.subject = 'widgets' AND n.version = ''`); n != 2 {
			t.Errorf("the job read the endpoint's own newest version for %d of 2 rows", n)
		}
		pictures(t)
	})
}

// npmTarball is a package of one package.json.
func npmTarball(t *testing.T, name, version string) []byte {
	t.Helper()
	doc := fmt.Sprintf(`{"name":%q,"version":%q}`, name, version)
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: "package/package.json", Mode: 0o644, Size: int64(len(doc))}); err != nil {
		t.Fatal(err)
	}
	if _, err := strings.NewReader(doc).WriteTo(tw); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
