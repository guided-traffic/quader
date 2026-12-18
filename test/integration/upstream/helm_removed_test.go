//go:build integration

package upstream

import (
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/wellknown"
)

// TestR_REPO_067_TheHelmPresetsTakenOutOfTheCatalogAreRemoved: the step *_helm_presets_removed hands upstream/jetstack,
// upstream/argo and upstream/grafana, retired Helm presets of an earlier release, to the removal of step 5 (formats/helm.md Q-HELM-45,
// Q-REPO-490): the reconcile of the same run deletes each as any repository is deleted, its member row in a virtual repository goes with
// it, and nothing else changes: not upstream/prometheus-community, not the virtual repository's other member, not a retired Helm preset
// of another key. The data are rows.
func TestR_REPO_067_TheHelmPresetsTakenOutOfTheCatalogAreRemoved(t *testing.T) {
	f := newFixture(t)
	removed := []string{"jetstack", "argo", "grafana"}
	// The tombstones as the reconcile of 2026-12-17 left them: a copy of the declared preset's row with its own key, switched off,
	// retired and purged; argo had been switched on once. bitnami stands for a retired Helm preset the step does not name.
	for _, key := range append(slices.Clone(removed), "bitnami") {
		f.e.Exec(`WITH r AS (
				INSERT INTO repositories (key, class, format, config, project_id, visibility_artifacts, visibility_wiki)
				SELECT $1, class, format, jsonb_set(jsonb_set(config, '{description}', to_jsonb($1::text)), '{remote,url}',
				       to_jsonb('https://' || $1 || '.example.org/charts/')), project_id, visibility_artifacts, visibility_wiki
				  FROM repositories WHERE project_id = $2::uuid AND key = 'prometheus-community'
				RETURNING id)
			INSERT INTO upstream_repository (repository_id, kind, first_switched_on_at, retired_at)
			SELECT id, 'preset', CASE WHEN $1 = 'argo' THEN now() END, now() FROM r`, key, wellknown.ProjectID)
	}
	f.e.RepoIn("web", "charts-all", "virtual", "helm")
	f.e.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
	          SELECT v.id, m.position, r.id FROM repositories v, repositories r
	            JOIN (VALUES ('jetstack', 0), ('prometheus-community', 1)) AS m (key, position) ON m.key = r.key
	           WHERE v.key = 'charts-all' AND r.project_id = $1::uuid`, wellknown.ProjectID)
	virtual := f.e.Number("SELECT id FROM repositories WHERE key = 'charts-all'")
	prom := f.id("prometheus-community")
	promRow := func() string {
		return f.e.Text(`SELECT r.config_version || ' ' || r.config::text || ' ' || u.kind || ' ' || coalesce(u.retired_at::text, '-')
		                 FROM repositories r JOIN upstream_repository u ON u.repository_id = r.id WHERE r.id = $1`, prom)
	}
	before := promRow()

	steps, err := postgres.EmbeddedSteps()
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(steps, func(s postgres.Step) bool { return strings.HasSuffix(s.Name, "_helm_presets_removed") })
	if i < 0 {
		t.Fatal("no migration step removes the Helm presets")
	}
	f.e.Exec(steps[i].SQL)
	if err := reconcile(t, f.e, nil); err != nil {
		t.Fatal(err)
	}

	t.Run("each of the three is deleted as any repository is, with its event and its deletion job", func(t *testing.T) {
		f := f.at(t)
		for _, key := range removed {
			if f.e.Text("SELECT lifecycle FROM repositories WHERE id = $1", f.id(key)) != "deleting" ||
				f.detail("repository.deleted", key, "phase") != "started" || f.detail("repository.deleted", key, "reason") != "retired" {
				t.Errorf("%s: lifecycle %s, repository.deleted %s %s", key, f.e.Text("SELECT lifecycle FROM repositories WHERE id = $1", f.id(key)),
					f.detail("repository.deleted", key, "phase"), f.detail("repository.deleted", key, "reason"))
			}
			if f.e.Number("SELECT count(*) FROM job WHERE kind = 'repository-delete' AND target_key = $1", "upstream/"+key) != 1 {
				t.Errorf("%s: no deletion job was queued", key)
			}
		}
		if n := f.e.Number("SELECT count(*) FROM revocation_outbox WHERE event = 'repository.deleted'"); n != int64(len(removed)) {
			t.Errorf("R-AUTHZ-031 %d deletions journaled, want %d", n, len(removed))
		}
	})
	t.Run("the virtual repository keeps its other member, prometheus-community and the other tombstone stay as they were", func(t *testing.T) {
		f := f.at(t)
		if got := f.e.Text(`SELECT string_agg(r.key, ',' ORDER BY m.position) FROM virtual_members m JOIN repositories r ON r.id = m.member_id
		                    WHERE m.virtual_id = $1`, virtual); got != "prometheus-community" {
			t.Errorf("charts-all lists %s", got)
		}
		if got := promRow(); got != before {
			t.Errorf("prometheus-community %s, was %s", got, before)
		}
		if f.e.Text("SELECT kind || ' ' || (retired_at IS NOT NULL) FROM upstream_repository WHERE repository_id = $1", f.id("bitnami")) != "preset true" ||
			f.e.Text("SELECT lifecycle FROM repositories WHERE id = $1", f.id("bitnami")) != "active" {
			t.Error("the retired preset bitnami was not left as a tombstone")
		}
	})
	t.Run("the list of the upstream registries holds no Helm repository but prometheus-community and the other tombstone", func(t *testing.T) {
		f := f.at(t)
		f.start()
		r := f.do(f.admin, "GET", items, nil)
		wantStatus(t, r, 200, "")
		var helm []string
		for _, it := range r.Items(t) {
			if it["format"] == "helm" {
				helm = append(helm, it["key"].(string))
			}
		}
		if !slices.Equal(helm, []string{"prometheus-community", "bitnami"}) {
			t.Errorf("Helm items %v", helm)
		}
	})
	t.Run("the deletion job's last transaction removes the rows, and the next run creates none of them again", func(t *testing.T) {
		f := f.at(t)
		for _, key := range removed {
			id := f.id(key)
			// finishDelete: the restricting row of upstream_repository first, then the repository; no member row holds it back.
			f.e.Exec("DELETE FROM upstream_repository WHERE repository_id = $1", id)
			f.e.Exec("DELETE FROM repositories WHERE id = $1 AND lifecycle = 'deleting'", id)
		}
		if err := reconcile(t, f.e, nil); err != nil {
			t.Fatal(err)
		}
		if n := f.e.Number("SELECT count(*) FROM repositories WHERE project_id = $1::uuid AND key IN ('jetstack', 'argo', 'grafana')", wellknown.ProjectID); n != 0 {
			t.Fatalf("%d of the three are in the project upstream", n)
		}
	})
}
