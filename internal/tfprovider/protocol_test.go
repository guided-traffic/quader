package tfprovider

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// The provider behind Terraform's protocol, in process: a refresh, a plan and an apply of one resource pass the schema, the plan
// modifiers and the private state as in a run of the CLI, against an object a test holds (object). Nothing waits and nothing is
// written to disk.

// object is the one object a stub server holds: its document, its ETag and what the server does with the next write.
type object struct {
	mu    sync.Mutex
	doc   string
	etag  int
	next  []string // the document after each write
	marks bool     // the token's writes mark it
	lose  int      // so many writes take effect and are not answered
	after string   // after a lost answer, another writer's document
	read  func(doc string) string
	wrote func(r *http.Request, doc string) string
	got   []seen
	srv   *httptest.Server
}

func newObject(t *testing.T, o *object) *object {
	t.Helper()
	o.etag = 1
	o.srv = httptest.NewServer(o)
	t.Cleanup(o.srv.Close)
	return o
}

func (o *object) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	o.mu.Lock()
	defer o.mu.Unlock()
	o.got = append(o.got, seen{method: r.Method, path: r.URL.Path, body: string(body)})
	w.Header().Set("Content-Type", "application/json")
	if o.marks && r.Header.Get(headerManagedBy) == managedByValue {
		w.Header().Set(headerManagedBy, "ci:gitlab/provisioning:platform")
	}
	answer, code := o.doc, http.StatusOK
	if r.Method == http.MethodPost {
		code = http.StatusCreated
	}
	if r.Method == http.MethodGet {
		if o.read != nil {
			answer = o.read(o.doc)
		}
	} else {
		if m := r.Header.Get("If-Match"); m != "" && m != strconv.Quote(strconv.Itoa(o.etag)) {
			problem(http.StatusPreconditionFailed, "precondition_failed", fmt.Sprintf(`,"currentEtag":"\"%d\""`, o.etag))(w, r)
			return
		}
		o.etag++
		o.doc, o.next = o.next[0], o.next[1:]
		if o.lose > 0 {
			o.lose--
			if o.after != "" {
				o.doc, o.etag = o.after, o.etag+1
			}
			dropConnection(w, r)
			return
		}
		answer = o.doc
		if o.wrote != nil {
			answer = o.wrote(r, o.doc)
		}
	}
	w.Header().Set("ETag", strconv.Quote(strconv.Itoa(o.etag)))
	w.WriteHeader(code)
	_, _ = io.WriteString(w, answer)
}

// writes are the requests that were no read, as "METHOD path body"; reads counts the others.
func (o *object) writes() (out []string, reads int) {
	o.mu.Lock()
	defer o.mu.Unlock()
	for _, r := range o.got {
		if r.method == http.MethodGet {
			reads++
			continue
		}
		out = append(out, strings.TrimSpace(r.method+" "+r.path+" "+r.body))
	}
	o.got = nil
	return out, reads
}

// testProvider is the provider with a client that does not wait between two attempts.
type testProvider struct {
	*quaderProvider
	api *api
}

func (p *testProvider) Configure(_ context.Context, _ provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	resp.ResourceData, resp.DataSourceData = p.api, p.api
}

// run is one resource of the provider and its state, as Terraform holds them between two steps.
type run struct {
	t       *testing.T
	srv     tfprotov6.ProviderServer
	name    string
	schema  *tfprotov6.Schema
	ty      tftypes.Type
	state   tftypes.Value
	private []byte
}

func newRun(t *testing.T, o *object, name string) *run {
	t.Helper()
	u, err := url.Parse(o.srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	a, err := newAPI(apiConfig{Endpoint: u, Token: "qdr_pat_test", RequestTimeout: 5 * time.Second, Retries: 2, UserAgent: "test"})
	if err != nil {
		t.Fatal(err)
	}
	a.sleep = func(ctx context.Context, _ time.Duration) error { return ctx.Err() }
	srv, err := providerserver.NewProtocol6WithError(&testProvider{quaderProvider: &quaderProvider{version: "test"}, api: a})()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	schemas, err := srv.GetProviderSchema(ctx, &tfprotov6.GetProviderSchemaRequest{})
	if err != nil {
		t.Fatal(err)
	}
	pt := schemas.Provider.ValueType()
	pv, err := tfprotov6.NewDynamicValue(pt, tfValue(t, pt, map[string]any{}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := srv.ConfigureProvider(ctx, &tfprotov6.ConfigureProviderRequest{Config: &pv}); err != nil {
		t.Fatal(err)
	}
	s := schemas.ResourceSchemas[name]
	return &run{t: t, srv: srv, name: name, schema: s, ty: s.ValueType(), state: tftypes.NewValue(s.ValueType(), nil)}
}

func (r *run) dynamic(v tftypes.Value) *tfprotov6.DynamicValue {
	r.t.Helper()
	d, err := tfprotov6.NewDynamicValue(r.ty, v)
	if err != nil {
		r.t.Fatal(err)
	}
	return &d
}

func (r *run) value(d *tfprotov6.DynamicValue) tftypes.Value {
	r.t.Helper()
	v, err := d.Unmarshal(r.ty)
	if err != nil {
		r.t.Fatal(err)
	}
	return v
}

func (r *run) clean(what string, ds []*tfprotov6.Diagnostic) {
	r.t.Helper()
	if s := failures(ds); s != "" {
		r.t.Fatalf("%s: %s", what, s)
	}
}

// failures are the errors of a step, "" for none.
func failures(ds []*tfprotov6.Diagnostic) string {
	var out []string
	for _, d := range ds {
		if d.Severity == tfprotov6.DiagnosticSeverityError {
			out = append(out, d.Summary+": "+d.Detail)
		}
	}
	return strings.Join(out, "; ")
}

// adopt imports the object by its ID and reads it.
func (r *run) adopt(id string) {
	r.t.Helper()
	res, err := r.srv.ImportResourceState(context.Background(), &tfprotov6.ImportResourceStateRequest{TypeName: r.name, ID: id})
	if err != nil {
		r.t.Fatal(err)
	}
	r.clean("import", res.Diagnostics)
	r.state, r.private = r.value(res.ImportedResources[0].State), res.ImportedResources[0].Private
	r.refresh()
}

func (r *run) refresh() {
	r.t.Helper()
	res, err := r.srv.ReadResource(context.Background(), &tfprotov6.ReadResourceRequest{TypeName: r.name, CurrentState: r.dynamic(r.state), Private: r.private})
	if err != nil {
		r.t.Fatal(err)
	}
	r.clean("refresh", res.Diagnostics)
	r.state, r.private = r.value(res.NewState), res.Private
}

// validate checks the configuration as a plan does first, and returns the errors.
func (r *run) validate(config map[string]any) string {
	r.t.Helper()
	res, err := r.srv.ValidateResourceConfig(context.Background(), &tfprotov6.ValidateResourceConfigRequest{
		TypeName: r.name, Config: r.dynamic(tfValue(r.t, r.ty, config)),
		ClientCapabilities: &tfprotov6.ValidateResourceConfigClientCapabilities{WriteOnlyAttributesAllowed: true},
	})
	if err != nil {
		r.t.Fatal(err)
	}
	return failures(res.Diagnostics)
}

// planned is what a plan of the configuration answered.
type planned struct {
	config, value tftypes.Value
	private       []byte
	changes       bool
}

// plan plans the configuration, written as the attributes it sets.
func (r *run) plan(config map[string]any) planned {
	r.t.Helper()
	cfg := tfValue(r.t, r.ty, config)
	proposed := propose(r.t, r.schema.Block.Attributes, r.ty, cfg, r.state)
	res, err := r.srv.PlanResourceChange(context.Background(), &tfprotov6.PlanResourceChangeRequest{
		TypeName: r.name, PriorState: r.dynamic(r.state), ProposedNewState: r.dynamic(proposed), Config: r.dynamic(cfg), PriorPrivate: r.private,
	})
	if err != nil {
		r.t.Fatal(err)
	}
	r.clean("plan", res.Diagnostics)
	if len(res.RequiresReplace) > 0 {
		r.t.Fatalf("the plan replaces the object for %v", res.RequiresReplace)
	}
	v := r.value(res.PlannedState)
	return planned{config: cfg, value: v, private: res.PlannedPrivate, changes: !v.Equal(r.state)}
}

// apply applies a plan and returns the errors; it holds the new state to the plan as Terraform does.
func (r *run) apply(p planned) string {
	r.t.Helper()
	res, err := r.srv.ApplyResourceChange(context.Background(), &tfprotov6.ApplyResourceChangeRequest{
		TypeName: r.name, PriorState: r.dynamic(r.state), PlannedState: r.dynamic(p.value), Config: r.dynamic(p.config), PlannedPrivate: p.private,
	})
	if err != nil {
		r.t.Fatal(err)
	}
	if s := failures(res.Diagnostics); s != "" {
		return s
	}
	r.state, r.private = r.value(res.NewState), res.Private
	if p.value.IsFullyKnown() && !p.value.Equal(r.state) {
		diffs, _ := p.value.Diff(r.state)
		r.t.Fatalf("the apply is not as planned: %v", diffs)
	}
	return ""
}

// settled fails when the configuration still plans a change after a refresh.
func (r *run) settled(config map[string]any) {
	r.t.Helper()
	r.refresh()
	if p := r.plan(config); p.changes {
		diffs, _ := p.value.Diff(r.state)
		r.t.Errorf("the next plan still changes %v", diffs)
	}
}

// attribute is the value at the path of names in v as Go prints it, "null" and "unknown" for those.
func attribute(t *testing.T, v tftypes.Value, names ...string) string {
	t.Helper()
	for _, n := range names {
		var m map[string]tftypes.Value
		if v.IsNull() {
			return "null"
		}
		if err := v.As(&m); err != nil {
			t.Fatal(err)
		}
		v = m[n]
	}
	switch {
	case !v.IsKnown():
		return "unknown"
	case v.IsNull():
		return "null"
	}
	var s string
	if v.As(&s) == nil {
		return s
	}
	var b bool
	if v.As(&b) == nil {
		return strconv.FormatBool(b)
	}
	var n *big.Float
	if v.As(&n) == nil {
		return n.String()
	}
	return v.String()
}

// propose is the state Terraform proposes to the provider: the configuration's values, and the prior one of a computed attribute it
// leaves out; a write-only argument is in no state.
func propose(t *testing.T, attrs []*tfprotov6.SchemaAttribute, ty tftypes.Type, cfg, prior tftypes.Value) tftypes.Value {
	t.Helper()
	obj := ty.(tftypes.Object)
	c, p := members(t, cfg), members(t, prior)
	out := make(map[string]tftypes.Value, len(obj.AttributeTypes))
	for n, at := range obj.AttributeTypes {
		out[n] = tftypes.NewValue(at, nil)
		if v, ok := c[n]; ok {
			out[n] = v
		}
	}
	for _, a := range attrs {
		at := obj.AttributeTypes[a.Name]
		before, had := p[a.Name]
		switch {
		case a.WriteOnly:
			out[a.Name] = tftypes.NewValue(at, nil)
		case out[a.Name].IsNull() && a.Computed && had:
			out[a.Name] = before
		case !out[a.Name].IsNull() && a.NestedType != nil && a.NestedType.Nesting == tfprotov6.SchemaObjectNestingModeSingle:
			if !had {
				before = tftypes.NewValue(at, nil)
			}
			out[a.Name] = propose(t, a.NestedType.Attributes, at, out[a.Name], before)
		}
	}
	return tftypes.NewValue(ty, out)
}

func members(t *testing.T, v tftypes.Value) map[string]tftypes.Value {
	t.Helper()
	m := map[string]tftypes.Value{}
	if v.IsNull() || !v.IsKnown() {
		return m
	}
	if err := v.As(&m); err != nil {
		t.Fatal(err)
	}
	return m
}

// tfValue is a Go value of maps, lists, strings, numbers and booleans as a value of the type; what it leaves out is null.
func tfValue(t *testing.T, ty tftypes.Type, v any) tftypes.Value {
	t.Helper()
	if v == nil {
		return tftypes.NewValue(ty, nil)
	}
	list := func(el tftypes.Type) []tftypes.Value {
		out := []tftypes.Value{}
		for _, x := range v.([]any) {
			out = append(out, tfValue(t, el, x))
		}
		return out
	}
	switch x := ty.(type) {
	case tftypes.Object:
		out := map[string]tftypes.Value{}
		for n, at := range x.AttributeTypes {
			out[n] = tfValue(t, at, v.(map[string]any)[n])
		}
		for n := range v.(map[string]any) {
			if _, ok := x.AttributeTypes[n]; !ok {
				t.Fatalf("no attribute %s", n)
			}
		}
		return tftypes.NewValue(ty, out)
	case tftypes.Map:
		out := map[string]tftypes.Value{}
		for n, e := range v.(map[string]any) {
			out[n] = tfValue(t, x.ElementType, e)
		}
		return tftypes.NewValue(ty, out)
	case tftypes.List:
		return tftypes.NewValue(ty, list(x.ElementType))
	case tftypes.Set:
		return tftypes.NewValue(ty, list(x.ElementType))
	}
	return tftypes.NewValue(ty, v)
}

// with is a JSON document with a member at the pointer set, or removed for nil.
func with(t *testing.T, doc, pointer string, v any) string {
	t.Helper()
	m := decodeDoc(t, doc)
	segs := strings.Split(strings.TrimPrefix(pointer, "/"), "/")
	in := m
	for _, s := range segs[:len(segs)-1] {
		in = in[s].(map[string]any)
	}
	if last := segs[len(segs)-1]; v == nil {
		delete(in, last)
	} else {
		in[last] = v
	}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
