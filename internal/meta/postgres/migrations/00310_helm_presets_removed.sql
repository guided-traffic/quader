-- quader:phase expand
--
-- The three Helm presets taken out of the catalog on 2026-12-17 are removed, not kept as tombstones (formats/helm.md Q-HELM-45):
-- upstream/jetstack, upstream/argo and upstream/grafana. The step hands them to the removal the reconcile of the same run performs for
-- a system repository the catalog does not declare (repositories-and-proxy.md R-REPO-067 step 5, Q-REPO-490): it marks their rows of
-- upstream_repository as kind system, and the reconcile deletes each as any repository is deleted, with repository.deleted, its virtual
-- members detached and the deletion job. A row that is not one of the three retired Helm presets of the project upstream is not
-- touched; a database without them changes nothing.
UPDATE upstream_repository u
   SET kind = 'system', first_switched_on_at = NULL
  FROM repositories r
 WHERE r.id = u.repository_id
   AND r.project_id = '00000000-0000-0000-0000-000000000100'
   AND r.format = 'helm'
   AND r.key IN ('jetstack', 'argo', 'grafana')
   AND u.kind = 'preset'
   AND u.retired_at IS NOT NULL;
