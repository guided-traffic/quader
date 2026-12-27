package devprofile

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// node is a decoded YAML value; get walks maps by key and lists by index and returns an empty node for a path that is not there.
type node struct{ v any }

func (n node) get(path ...any) node {
	for _, p := range path {
		switch k := p.(type) {
		case string:
			m, _ := n.v.(map[string]any)
			n = node{m[k]}
		case int:
			l, _ := n.v.([]any)
			if k >= len(l) {
				return node{}
			}
			n = node{l[k]}
		}
	}
	return n
}

func (n node) str() string { s, _ := n.v.(string); return s }

func (n node) list() []node {
	l, _ := n.v.([]any)
	out := make([]node, len(l))
	for i, v := range l {
		out[i] = node{v}
	}
	return out
}

// devYAML decodes the documents of a file of deploy/dev.
func devYAML(t *testing.T, name string) []node {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "deploy", "dev", name))
	if err != nil {
		t.Fatal(err)
	}
	var docs []node
	for dec := yaml.NewDecoder(bytes.NewReader(raw)); ; {
		var v any
		if err := dec.Decode(&v); errors.Is(err, io.EOF) {
			return docs
		} else if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		docs = append(docs, node{v})
	}
}

// storeIdentities runs the init container of s3.yaml, which writes the store's identity file, over made-up keys and returns the
// actions of the identity each Secret logs in as.
func storeIdentities(t *testing.T) map[string][]string {
	t.Helper()
	var pod node
	for _, d := range devYAML(t, "s3.yaml") {
		if d.get("kind").str() == "Deployment" {
			pod = d.get("spec", "template", "spec")
		}
	}
	dir := t.TempDir()
	for _, v := range pod.get("volumes").list() {
		for _, src := range v.get("projected", "sources").list() {
			for _, item := range src.get("secret", "items").list() {
				path := filepath.Join(dir, "secrets", item.get("path").str())
				if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(src.get("secret", "name").str()+" "+item.get("key").str()), 0o600); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	if err := os.MkdirAll(filepath.Join(dir, "conf"), 0o700); err != nil {
		t.Fatal(err)
	}
	script := strings.NewReplacer("/secrets/", dir+"/secrets/", "/conf/", dir+"/conf/").Replace(pod.get("initContainers", 0, "command", 2).str())
	if out, err := exec.Command("sh", "-c", script).CombinedOutput(); err != nil { //nolint:gosec // the script of the repository's own manifest
		t.Fatalf("the init container's script: %v\n%s", err, out)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "conf", "s3.json"))
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Identities []struct {
			Credentials []struct{ AccessKey, SecretKey string }
			Actions     []string
		}
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatalf("the identity file is not JSON: %v\n%s", err, raw)
	}
	out := map[string][]string{}
	for _, id := range file.Identities {
		if len(id.Credentials) != 1 {
			t.Fatalf("an identity has %d logins, want one:\n%s", len(id.Credentials), raw)
		}
		secret, ok := strings.CutSuffix(id.Credentials[0].AccessKey, " access-key-id")
		if !ok || id.Credentials[0].SecretKey != secret+" secret-access-key" {
			t.Fatalf("an identity's login is not the pair of one Secret:\n%s", raw)
		}
		out[secret] = id.Actions
	}
	return out
}

// Every role that talks to the dev store has a login of its own (R-BAK-015, R-HA-023), and the store's identity file lets a login write
// to its own bucket alone: the drills would complete with a login that may do more, so only this shows one that was widened.
func TestR_BAK_015_EachRoleOfTheDevStoreHasALoginForItsOwnBucket(t *testing.T) {
	t.Parallel()
	dev, restored, archive := devYAML(t, "values-dev.yaml")[0], devYAML(t, "values-restore.yaml")[0], devYAML(t, "pitr.yaml")[0]
	entry := func(n node, field ...any) string {
		return n.get("secrets", "storageConnections", 0).get(field...).get("existingSecret").str()
	}
	for _, c := range []struct{ role, got, want string }{
		{"the blob store", entry(dev), "quader-s3"},
		{"the backup's source", entry(dev, "backupSource"), "quader-s3-backup-source"},
		{"the backup target's writer", dev.get("secrets", "backupTarget", "existingSecret").str(), "quader-s3-backup-target"},
		{"the backup target's reader", dev.get("secrets", "backupTargetReader", "existingSecret").str(), "quader-s3-backup-reader"},
		{"the restored installation's backup target reader", restored.get("secrets", "backupTargetReader", "existingSecret").str(), "quader-s3-backup-reader"},
		{"the restore's journal reader", entry(restored, "journalReader"), "quader-s3-journal-reader"},
		{"the WAL archive's access key", archive.get("spec", "configuration", "s3Credentials", "accessKeyId", "name").str(), "quader-s3-pg-archive"},
		{"the WAL archive's secret key", archive.get("spec", "configuration", "s3Credentials", "secretAccessKey", "name").str(), "quader-s3-pg-archive"},
	} {
		if c.got != c.want {
			t.Errorf("%s uses the login of Secret %q, want %q", c.role, c.got, c.want)
		}
	}

	identities := storeIdentities(t)
	writes := map[string][]string{
		"quader-s3":                {"quader-blobs"},
		"quader-s3-backup-source":  nil,
		"quader-s3-backup-target":  {"quader-backups"},
		"quader-s3-backup-reader":  nil,
		"quader-s3-journal-reader": nil,
		"quader-s3-pg-archive":     {"quader-pg-archive"},
		"quader-s3-restore":        {"quader-restore-blobs"},
		"quader-s3-bastion":        {"quader-bastion-partners"},
	}
	for secret, want := range writes {
		actions, ok := identities[secret]
		if !ok {
			t.Errorf("the store has no identity for Secret %s", secret)
			continue
		}
		var got []string
		for _, a := range actions {
			action, scope, _ := strings.Cut(a, ":")
			bucket, keys, _ := strings.Cut(scope, "/")
			switch {
			case bucket == "" || strings.Contains(bucket, "*") || action == "Admin":
				t.Errorf("the identity of %s holds %q, which is not bound to one bucket", secret, a)
			case action == "Write" && keys == "":
				// A write action on the bucket itself also changes its versioning and its lifecycle rules (R-HA-023).
				t.Errorf("the identity of %s holds %q, want it bound to keys of the bucket", secret, a)
			case action != "Read" && action != "List":
				got = append(got, bucket)
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("the identity of %s writes to %v, want %v (actions %v)", secret, got, want, actions)
		}
	}
	if len(identities) != len(writes)+1 || !slices.Equal(identities["quader-s3-admin"], []string{"Admin"}) {
		t.Errorf("the store has %d identities, want the %d roles and the administrator of Secret quader-s3-admin", len(identities), len(writes))
	}
}
