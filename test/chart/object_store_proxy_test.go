//go:build chart

package chart_test

import "testing"

// TestR_STOR_034_TheObjectStoresProxyCredential: secrets.objectStoreProxy mounts its key as credentials into every pod that opens a
// connection (the roles and the backup pod) and none other, and renders storage.object_store.http.proxy_credentials_file; without
// config's proxy_url, and with the key set in config, the chart refuses to render.
func TestR_STOR_034_TheObjectStoresProxyCredential(t *testing.T) {
	t.Parallel()
	sets := backupSets("config.storage.object_store.http.proxy_url=http://egress.corp.example:3128",
		"secrets.objectStoreProxy.existingSecret=quader-s3-proxy", "secrets.objectStoreProxy.key=auth")
	_, docs := render(t, required(), sets...)
	if got := at(configOf(t, docs), "storage", "object_store", "http", "proxy_credentials_file"); got != "/var/run/secrets/quader/object-store-proxy/credentials" {
		t.Errorf("proxy_credentials_file = %v", got)
	}
	if got := at(configOf(t, docs), "storage", "object_store", "http", "proxy_url"); got != "http://egress.corp.example:3128" {
		t.Errorf("proxy_url = %v: the operator's keys beside the managed one are lost", got)
	}
	pods := map[string]any{"backup": cronJobPod(docs)}
	for _, role := range []string{"api", "packages", "worker"} {
		pods[role] = at(find(docs, "Deployment", "quader-"+role), "spec", "template", "spec")
	}
	for name, pod := range pods {
		v := storageVolume(pod, "secret-object-store-proxy")
		if str(v, "secret", "secretName") != "quader-s3-proxy" {
			t.Fatalf("%s: volume %v", name, v)
		}
		m := mountOf(pod, v)
		if got := itemsOf(v); len(got) != 1 || got["auth"] != "credentials" || str(m, "mountPath") != "/var/run/secrets/quader/object-store-proxy" || at(m, "subPath") != nil {
			t.Errorf("%s: items %v, mount %v", name, got, m)
		}
	}
	if v := storageVolume(podSpecs(docs)["quader-migrate"], "secret-object-store-proxy"); v != nil {
		t.Errorf("the migration Job mounts %v", v)
	}

	_, docs = render(t, required())
	if got := at(configOf(t, docs), "storage", "object_store"); got != nil {
		t.Errorf("without the Secret storage.object_store = %v", got)
	}
	renderFails(t, required(), []string{"secrets.objectStoreProxy.existingSecret=quader-s3-proxy"}, "secrets.objectStoreProxy needs config.storage.object_store.http.proxy_url")
	renderFails(t, required(), []string{"config.storage.object_store.http.proxy_credentials_file=/x"}, "config.storage.object_store.http.proxy_credentials_file is managed by the chart")
}
