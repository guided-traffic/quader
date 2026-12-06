//go:build e2e

package e2e

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// TestOCIQuota_R_STOR_029_WhatDockerShowsAtAFullRepository is the registry's one case of the storage quotas (storage.md R-STOR-029, the
// plan of W-68, P18): the host refuses a push into a repository at its quota before the body, OCI answers 413 SIZE_INVALID with the
// quota's sentence as the message (R-OCI-008), and docker does not retry a 4xx: it exits 1 and prints the sentence. The admission, the
// figures and every other format's answer are the unit and integration tiers'. One image of a few hundred bytes; the repository is
// filled with a row of storage_usage_deltas, as an upload's trigger writes it.
func TestOCIQuota_R_STOR_029_WhatDockerShowsAtAFullRepository(t *testing.T) {
	fx := ociFx(t)
	host := ociRegistryHost(t)
	key := "oci-quota-" + fx.run
	fx.adm.do(http.MethodPost, reposRoute, map[string]any{
		"key": key, "class": "local", "format": "oci", "storage": map[string]any{"quota": 1 << 20},
	}).want(t, "create "+key, 201)
	t.Cleanup(func() { deleteRepository(t, fx.adm, key) })
	ensurePolicy(t, fx.adm, key, []string{key}, [2]any{"sa:" + ociPublisher, []string{"read", "deploy"}})
	ociReadableOnEveryReplica(t, fx.token, key)
	sql(t, fmt.Sprintf(`INSERT INTO storage_usage_deltas (repo_id, logical_bytes) SELECT id, 1048576 FROM repositories WHERE key = '%s'`, key))

	c := fx.client(t, 0, ociDocker, "quota")
	c.login(host)
	ref := fx.image(t, key, "tiny", "1")
	c.build(ref, "quota "+fx.run)
	out, err := c.try("push", ref)
	if code := exitOf(err); code != 1 || !strings.Contains(out, "storage quota of the repository") {
		t.Errorf("docker push into a full repository exited %d, want 1 with the quota's sentence:\n%s", code, tailLines(out, 20))
	}
	t.Logf("docker printed: %s", firstLineWith(out, "storage quota"))
	c.exec("rmi", ref)
}
