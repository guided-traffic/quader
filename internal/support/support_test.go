package support

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/observability"
)

// The credentials of the tests are assembled at run time, so that no literal in the repository has the shape of a real one.
var (
	fakePAT      = "qdr_pat_" + "Zk3v9Q" + "x81LmW2pRt5s"
	fakeHubQdr   = "hf_qdr" + "pat" + "Q2w9e8R7t6Y5u4I3"
	fakeHub      = "hf_" + strings.Repeat("aB3dE5", 6)
	fakeCloud    = "AKIA" + "IOSFODNN7EXAMPLE"
	fakeJWT      = "eyJ" + "hbGciOiJIUzI1NiJ9" + ".eyJ" + "zdWIiOiJxdWFkZXIifQ" + ".c2lnbmF0dXJlLXZhbHVl"
	fakePEM      = "-----BEGIN " + "RSA PRIVATE KEY-----\nMIIEowIBAAKCAQEA" + "q1w2e3r4\n-----END RSA PRIVATE KEY-----"
	fakePassword = "Sommer" + "2026!geheim"
)

// leaked lists every secret value of the tests and the grep of R-OPS-027's acceptance criterion.
func leaked(t *testing.T, where, s string) {
	t.Helper()
	for _, v := range []string{fakePAT, fakeHubQdr, fakeHub, fakeCloud, fakeJWT, "MIIEowIBAAKCAQEA", fakePassword} {
		if strings.Contains(s, v) {
			t.Errorf("%s holds the secret %q:\n%s", where, v[:8], s)
		}
	}
}

// TestR_OPS_013_ABundleRedactsASecretByWhatItIs: everything written into a bundle passes the redaction by what a value is, not only by
// the name of the field that holds it (Q-OPS-489): Quader's tokens in both spellings, a Hub token, a cloud access key, a JSON Web
// Token, a private key in PEM and a password written as key=value in free text; in JSON a member whose name says it holds a secret
// loses its value whatever it looks like, and the ID fields of R-OPS-013 rule 2 and ordinary text stay. Unit, milliseconds, bytes.
func TestR_OPS_013_ABundleRedactsASecretByWhatItIs(t *testing.T) {
	t.Run("R-OPS-013 free text loses every credential and keeps what names it", func(t *testing.T) {
		line := "upload by " + fakePAT + " as " + fakeHubQdr + " fetched with " + fakeHub + " key " + fakeCloud +
			" jwt " + fakeJWT + " " + fakePEM + " db password=" + fakePassword + " token_id=7f3c repo=npm-local"
		out := Text(line)
		leaked(t, "the line", out)
		for _, keep := range []string{"upload by", "repo=npm-local", "token_id=7f3c", "qdr_pat_", "AKIA", "BEGIN RSA PRIVATE KEY"} {
			if !strings.Contains(out, keep) {
				t.Errorf("the redaction removed %q, which names what was there: %s", keep, out)
			}
		}
	})
	t.Run("R-OPS-013 a cut private key is redacted to the end of the text", func(t *testing.T) {
		cut := "-----BEGIN " + "PRIVATE KEY-----\nMIIEowIBAAKCAQEA" + "q1w2"
		if out := Text(cut); strings.Contains(out, "MIIEowIBAAKCAQEA") {
			t.Errorf("a cut key stayed: %s", out)
		}
	})
	t.Run("R-OPS-013 JSON loses a secret member's value and every credential in a string", func(t *testing.T) {
		in := `{"database":{"password":"` + fakePassword + `","host":"pg.internal"},"apiKey":12345,"tokens":[{"token_id":"ab12"}],` +
			`"message":"retry with ` + fakeJWT + `","secretRef":"","enabled":true,"count":3}`
		raw, err := JSON([]byte(in))
		if err != nil {
			t.Fatal(err)
		}
		out := string(raw)
		leaked(t, "the document", out)
		var v map[string]any
		if err := json.Unmarshal(raw, &v); err != nil {
			t.Fatalf("the output is no JSON: %v", err)
		}
		db := v["database"].(map[string]any)
		if db["password"] != observability.RedactedValue || db["host"] != "pg.internal" {
			t.Errorf("database: %v", db)
		}
		if v["apiKey"] != observability.RedactedValue {
			t.Errorf("a number under a secret's name stayed: %v", v["apiKey"])
		}
		if v["count"] != json.Number("3") && v["count"] != float64(3) || v["enabled"] != true || v["secretRef"] != "" {
			t.Errorf("a value that hides nothing changed: %v", v)
		}
		if tok := v["tokens"].([]any)[0].(map[string]any); tok["token_id"] != "ab12" {
			t.Errorf("an ID field of rule 2 was redacted: %v", tok)
		}
	})
}

// TestR_OPS_027_ThePartListSaysWhatEachPartHolds: the plans of the parts name every file with its state; a file the parameters do not
// ask for is excluded, the configuration export is absent with its reason while configuration as code is not built (Q-OPS-490), and
// the slow queries are excluded by default. Unit, microseconds.
func TestR_OPS_027_ThePartListSaysWhatEachPartHolds(t *testing.T) {
	in, err := Request{Name: "case"}.Resolve(60)
	if err != nil {
		t.Fatal(err)
	}
	cluster := states(ClusterPlan(in))
	if got := cluster[itemConfigExport]; got.State != ItemAbsent || got.Reason != ConfigExportAbsent {
		t.Errorf("config-export.json: %+v", got)
	}
	if cluster[itemSlowQueries].State != ItemExcluded || cluster[itemDatabase].State != ItemIncluded || cluster[itemTasks].State != ItemIncluded {
		t.Errorf("cluster part by default: %+v", cluster)
	}
	replica := states(ReplicaPlan(in))
	for _, name := range []string{itemReplica, itemLogs, goroutineItem(1), itemHeap, itemMetrics, itemReadiness, itemPools, itemValkey} {
		if replica[name].State != ItemIncluded {
			t.Errorf("%s by default: %+v", name, replica[name])
		}
	}
	if replica[itemCPU].State != ItemExcluded {
		t.Errorf("cpu.pb.gz without cpuProfileSeconds: %+v", replica[itemCPU])
	}
	off := false
	in, err = Request{Name: "case", Include: IncludeInput{ConfigExport: &off, Logs: &off}}.Resolve(60)
	if err != nil {
		t.Fatal(err)
	}
	if got := states(ClusterPlan(in))[itemConfigExport]; got.State != ItemExcluded {
		t.Errorf("config-export.json not asked for: %+v", got)
	}
	if got := states(ReplicaPlan(in))[itemLogs]; got.State != ItemExcluded {
		t.Errorf("logs.jsonl not asked for: %+v", got)
	}
}

func states(items []Item) map[string]Item {
	out := map[string]Item{}
	for _, it := range items {
		out[it.Name] = it
	}
	return out
}

// TestR_OPS_027_TheParametersTakeTheirDefaultsAndBounds: an absent member takes the value of the example; the name, the description,
// the goroutine dumps, their interval and the CPU profile are bounded, each refusal names its member. Unit, microseconds.
func TestR_OPS_027_TheParametersTakeTheirDefaultsAndBounds(t *testing.T) {
	in, err := Request{Name: "slow-npm-installs"}.Resolve(60)
	if err != nil {
		t.Fatal(err)
	}
	want := Include{
		SystemInfo: true, EffectiveConfig: true, ConfigExport: true, Logs: true, GoroutineDumps: 1, GoroutineDumpInterval: "0s",
		HeapProfile: true, Metrics: true, Database: true, Jobs: true,
	}
	if in != want {
		t.Errorf("defaults:\n got %+v\nwant %+v", in, want)
	}
	dumps, interval, cpu := 11, "11s", 61
	_, err = Request{
		Name: " ", Description: strings.Repeat("x", 1001),
		Include: IncludeInput{GoroutineDumps: &dumps, GoroutineDumpInterval: &interval, CPUProfileSeconds: &cpu},
	}.Resolve(60)
	var e *errs.Error
	if !errors.As(err, &e) || e.Kind != errs.Invalid {
		t.Fatalf("want a validation error, got %v", err)
	}
	got := map[string]bool{}
	for _, f := range e.Fields {
		got[f.Pointer] = true
	}
	for _, p := range []string{"/name", "/description", "/include/goroutineDumps", "/include/goroutineDumpInterval", "/include/cpuProfileSeconds"} {
		if !got[p] {
			t.Errorf("no refusal names %s: %v", p, e.Fields)
		}
	}
}

// TestR_OPS_027_AReplicaPartHoldsItsFilesRedacted: a replica's part is a gzip-compressed tar of the files its plan includes, in that
// order; a token in the ring buffer, in a metric's label or in a source's value does not reach it; a source that fails marks its file
// failed and the part goes on. Unit, milliseconds, kilobytes.
func TestR_OPS_027_AReplicaPartHoldsItsFilesRedacted(t *testing.T) {
	reg := prometheus.NewRegistry()
	g := prometheus.NewGaugeVec(prometheus.GaugeOpts{Name: "quader_test_gauge", Help: "A test gauge."}, []string{"note"})
	g.WithLabelValues("seen " + fakePAT).Set(1)
	reg.MustRegister(g)
	src := ReplicaSources{
		Name: "quader-web-1", Role: "web", Version: "0.0.0", Revision: "abc",
		Logs:      func() []string { return []string{`{"msg":"login","header":"Bearer ` + fakeHub + `"}`, `{"msg":"ok"}`} },
		Metrics:   reg,
		Readiness: func(context.Context) (any, error) { return map[string]any{"state": "ready"}, nil },
		Pools: func(context.Context) (any, error) {
			return nil, errors.New("dial postgres://quader:" + fakePassword + "@pg:5432")
		},
		Valkey: func(context.Context) (any, error) {
			return map[string]any{"primary": "10.0.0.5:6379", "password": fakePassword}, nil
		},
	}
	dumps, interval := 2, "0s"
	in, err := Request{Name: "case", Include: IncludeInput{GoroutineDumps: &dumps, GoroutineDumpInterval: &interval}}.Resolve(60)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	items, err := WriteReplicaPart(context.Background(), &buf, "0190d6f0-0000-7000-8000-000000000001", src, in, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	files := untar(t, &buf)
	var names []string
	for _, f := range files {
		names = append(names, f.name)
		if !strings.HasSuffix(f.name, ".pb.gz") {
			leaked(t, f.name, f.body)
		}
	}
	wantNames := []string{itemReplica, itemLogs, goroutineItem(1), goroutineItem(2), itemHeap, itemMetrics, itemReadiness, itemValkey}
	if strings.Join(names, ",") != strings.Join(wantNames, ",") {
		t.Errorf("files:\n got %v\nwant %v", names, wantNames)
	}
	st := states(items)
	if st[itemPools].State != ItemFailed || strings.Contains(st[itemPools].Reason, fakePassword) {
		t.Errorf("pools.json: %+v", st[itemPools])
	}
	if st[itemCPU].State != ItemExcluded || st[itemLogs].State != ItemIncluded {
		t.Errorf("the part list: %+v", items)
	}
}

type file struct{ name, body string }

func untar(t *testing.T, r io.Reader) []file {
	t.Helper()
	gz, err := gzip.NewReader(r)
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(gz)
	var out []file
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(tr)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, file{h.Name, string(b)})
	}
}

// memBlobs is a blob store of the download's test: Open only.
type memBlobs map[blob.Digest][]byte

func (m memBlobs) Open(_ context.Context, d blob.Digest, _ int64, _ blob.OpenOptions) (io.ReadCloser, error) {
	b, ok := m[d]
	if !ok {
		return nil, errors.New("no such blob")
	}
	return io.NopCloser(bytes.NewReader(b)), nil
}

func (memBlobs) Ingest(context.Context, io.Reader, blob.IngestOptions) (*blob.Spooled, error) {
	return nil, errors.New("not in this test")
}

func (memBlobs) Commit(context.Context, *blob.Spooled, blob.LinkFunc) (blob.CommitResult, error) {
	return blob.CommitResult{}, errors.New("not in this test")
}

// TestR_OPS_027_TheDownloadIsTheManifestAndTheParts: the download is an uncompressed tar of MANIFEST.json first, then one
// <part>.tar.gz per collected part as its blob holds it; the manifest lists every part with its state, a missing part's too, and what a
// bundle never holds. Unit, milliseconds, bytes.
func TestR_OPS_027_TheDownloadIsTheManifestAndTheParts(t *testing.T) {
	clusterPart, replicaPart := []byte("cluster bytes"), []byte("replica bytes")
	blobs := memBlobs{}
	sum := func(b []byte) []byte {
		d := sha256.Sum256(b)
		blobs[blob.Digest(d)] = b
		return d[:]
	}
	now := time.Now().UTC()
	d := &Download{blobs: blobs, installation: "inst-1", bundle: Bundle{
		ID: "0190d6f0-0000-7000-8000-000000000001", Name: "case", State: StatePartial, CreatedAt: now, ExpiresAt: now.Add(7 * 24 * time.Hour),
		Parts: []Part{
			{Name: ClusterPart, State: PartCollected, SizeBytes: int64(len(clusterPart)), SHA256: sum(clusterPart), Items: ClusterPlan(Include{})},
			{Name: ReplicaPart("quader-web-1"), State: PartCollected, SizeBytes: int64(len(replicaPart)), SHA256: sum(replicaPart)},
			{Name: ReplicaPart("quader-worker-1"), State: PartMissing},
		},
	}}
	var buf bytes.Buffer
	if err := d.WriteTo(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(&buf)
	var names []string
	var m manifest
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(tr)
		names = append(names, h.Name)
		switch h.Name {
		case ManifestFile:
			if err := json.Unmarshal(b, &m); err != nil {
				t.Fatal(err)
			}
		case "cluster.tar.gz":
			if !bytes.Equal(b, clusterPart) {
				t.Errorf("cluster.tar.gz: %q", b)
			}
		}
	}
	if want := "MANIFEST.json,cluster.tar.gz,replica/quader-web-1.tar.gz"; strings.Join(names, ",") != want {
		t.Errorf("entries: %v, want %s", names, want)
	}
	if m.Bundle.InstallationID != "inst-1" || m.Bundle.State != StatePartial || len(m.Parts) != 3 || len(m.Never) != len(NeverIncluded()) {
		t.Errorf("manifest: %+v", m)
	}
	if p := m.Parts[2]; p.State != PartMissing || p.File != "" {
		t.Errorf("the missing part: %+v", p)
	}
	if p := m.Parts[0]; p.File != "cluster.tar.gz" || len(p.Items) == 0 || len(p.SHA256) != 64 {
		t.Errorf("the cluster part: %+v", p)
	}
}
