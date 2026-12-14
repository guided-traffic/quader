//go:build chart

package chart_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// objectSchemas are the schemas of testdata/schemas (written by its refresh.sh), by apiVersion and kind: the kinds the edge and
// extension values shape, at the oldest Kubernetes (1.34) and Gateway API (v1.2, Standard channel) the chart supports. Every
// schema is strict: a field the version does not know fails, as with kubeconform -strict.
var objectSchemas = map[string]string{
	"apps/v1/Deployment":                     "kubernetes-v1.34.0/deployment-apps-v1.json",
	"v1/Service":                             "kubernetes-v1.34.0/service-v1.json",
	"gateway.networking.k8s.io/v1/Gateway":   "gateway-api-v1.2.0/gateway-gateway.networking.k8s.io-v1.json",
	"gateway.networking.k8s.io/v1/HTTPRoute": "gateway-api-v1.2.0/httproute-gateway.networking.k8s.io-v1.json",
}

var (
	compiledOnce    sync.Once
	compiledSchemas map[string]*jsonschema.Schema
	compileErr      error
)

func schemas(t *testing.T) map[string]*jsonschema.Schema {
	t.Helper()
	compiledOnce.Do(func() {
		compiledSchemas = map[string]*jsonschema.Schema{}
		c := jsonschema.NewCompiler()
		for key, file := range objectSchemas {
			raw, err := os.ReadFile(filepath.Join(repoRoot, "test", "chart", "testdata", "schemas", file))
			if err != nil {
				compileErr = err
				return
			}
			doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
			if err != nil {
				compileErr = err
				return
			}
			if err := c.AddResource(file, doc); err != nil {
				compileErr = err
				return
			}
			if compiledSchemas[key], err = c.Compile(file); err != nil {
				compileErr = err
				return
			}
		}
	})
	if compileErr != nil {
		t.Fatal(compileErr)
	}
	return compiledSchemas
}

// validateObjects checks every rendered object of a kind of objectSchemas against its schema and returns how many it checked.
func validateObjects(t *testing.T, docs []doc) int {
	t.Helper()
	sch := schemas(t)
	n := 0
	for _, d := range docs {
		s, ok := sch[str(d, "apiVersion")+"/"+str(d, "kind")]
		if !ok {
			continue
		}
		raw, err := json.Marshal(d)
		if err != nil {
			t.Fatal(err)
		}
		inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Validate(inst); err != nil {
			t.Errorf("%s %s does not match its schema: %v", str(d, "kind"), str(d, "metadata", "name"), err)
		}
		n++
	}
	return n
}

// TestR_HA_028_RenderedObjectsMatchTheirSchemas (R-HA-028, R-HA-046, R-HA-053): the Deployments, Services, the Gateway and the
// HTTPRoute of every value set match the schemas of the oldest Kubernetes and Gateway API the chart supports. The sets of the
// extension points (ci/extensions.yaml, one of each, R-HA-046), of the Services' edge values (R-HA-044) and of the Gateway the chart
// creates (ci/gateway-create.yaml) are among them.
func TestR_HA_028_RenderedObjectsMatchTheirSchemas(t *testing.T) {
	t.Parallel()
	eachSet(t, func(t *testing.T, file string, _ string, docs []doc) {
		if validateObjects(t, docs) == 0 {
			t.Errorf("%s renders no object of a kind with a schema", base(file))
		}
	})
	t.Run("a field the version does not know fails", func(t *testing.T) {
		t.Parallel()
		_, docs := render(t, []string{gatewayCreateSet()})
		gw := find(docs, "Gateway", "quader-gateway")
		if gw == nil {
			t.Fatal("no Gateway quader-gateway")
		}
		gw["spec"].(map[string]any)["unknownField"] = true
		sch := schemas(t)["gateway.networking.k8s.io/v1/Gateway"]
		raw, _ := json.Marshal(gw)
		inst, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		if sch.Validate(inst) == nil {
			t.Error("a Gateway with an unknown field matches its schema; the schemas are not strict")
		}
	})
}
