package tfprovider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
)

// TestR_TFP_007_TheProviderSchemaIsValid: the framework accepts the schema the table builds (a write-only argument outside every
// computed object, no member colliding with the resource's own) and the resource and both data sources are served.
func TestR_TFP_007_TheProviderSchemaIsValid(t *testing.T) {
	srv, err := providerserver.NewProtocol6WithError(New("test")())()
	if err != nil {
		t.Fatal(err)
	}
	resp, err := srv.GetProviderSchema(context.Background(), &tfprotov6.GetProviderSchemaRequest{})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range resp.Diagnostics {
		t.Errorf("%s: %s", d.Summary, d.Detail)
	}
	if _, ok := resp.ResourceSchemas["quader_repository"]; !ok {
		t.Error("no resource quader_repository")
	}
	for _, n := range []string{"quader_repository", "quader_repository_defaults"} {
		if _, ok := resp.DataSourceSchemas[n]; !ok {
			t.Errorf("no data source %s", n)
		}
	}
	wo := false
	for _, a := range resp.ResourceSchemas["quader_repository"].Block.Attributes {
		if a.Name == "remote_password_wo" {
			wo = a.WriteOnly && a.Sensitive && !a.Computed
		}
	}
	if !wo {
		t.Error("remote_password_wo is not a sensitive write-only argument")
	}
}

// blockRows are one document per block of the table: every member set, so the row proves the mapping of each. A format adds its
// row here and nothing else (R-TFP-007, Q-TFP-5); the empty name is the top level's members outside a block.
func blockRows() map[string]string {
	return map[string]string{
		"npm": `{"latestGuard": false, "serveRemovedVersions": false, "latestStrategy": "newest-published", "distTagStrategy": "highest-semver", "externalDependencies": ["ext-tarballs"],
			"audit": {"mode": "forward", "providerURL": "https://audit.example.com/", "timeout": "10s", "maxBodySize": "2MiB"}}`,
		"nuget": `{"deleteMode": "delete", "forwardSearch": false, "symbolServerUrl": "https://symbols.nuget.org/download/symbols",
			"vulnerabilityInfo": "off"}`,
		"oci": `{"mirror": {"tags": ["latest", "v*"], "excludeTags": ["*-rc"]}, "platforms": ["linux/amd64"], "untaggedManifestRetentionDays": 14}`,
		"deb": `{"architectures": ["amd64"], "compression": ["xz"], "acceptExpiredKeys": true, "acceptExpiredReleases": true, "origin": "acme", "label": "Acme", "suites": ["stable"], "components": ["main"],
			"upstreamKeys": "-----BEGIN PGP PUBLIC KEY BLOCK-----", "mirror": {"suites": ["bookworm"], "components": ["main"],
			"architectures": ["arm64"], "translations": ["de"], "sources": true}}`,
		"apk":      `{"upstreamKeys": "-----BEGIN PUBLIC KEY-----", "directories": ["v3.25/main/x86_64", "v3.25/main/aarch64"], "mirror": {"directories": ["v3.25/main/x86_64"]}}`,
		"composer": `{"securityAdvisories": "off"}`,
		"vsx":      `{"upstreamKeys": "PEM", "minimumReleaseAge": 3, "minimumReleaseAgeExceptions": ["acme.hello"]}`,
		"hex": `{"upstreamRootKeys": "-----BEGIN PUBLIC KEY-----", "upstreamPublicKey": "-----BEGIN RSA PUBLIC KEY-----",
			"upstreamRepositoryName": "acme"}`,
		"ansible":     `{"authUrl": "https://sso.example.com/token", "clientId": "hub", "fetchDocumentation": false}`,
		"huggingface": `{"downloadFiles": ["*.json", "onnx/**"]}`,
		"maven":       `{"versionPolicy": "releases", "snapshotBuildSweep": true, "snapshotBuildRetentionDays": 7}`,
		"generic":     `{"moduleLayout": "maven", "followChanges": false}`,
		"rpm":         `{"depth": 2, "distribution": "rocky", "acceptExpiredKeys": true, "upstreamKeys": "-----BEGIN PGP PUBLIC KEY BLOCK-----", "paths": ["10/BaseOS/x86_64/os"]}`,
		"go":          `{"checksumDatabase": "sum.golang.org https://sum.example.com/", "privatePaths": "git.example.com/*"}`,
		"local":       `{"packageOwnership": "enforce", "ownershipDomain": "shared", "autoClaim": true}`,
		"remote": `{"url": "https://registry.npmjs.org/", "extraHosts": [{"pattern": "*.npmjs.org", "sendCredentials": true}],
			"authMode": "basic", "username": "ci", "password": {"secretRef": {"file": "registry.npmjs.org/token"}}, "clientCertificate": "partner",
			"forwardAuthOnRedirect": true, "outboundProxy": {"mode": "named", "name": "corp"}, "connectTimeoutMs": 5000, "readTimeoutMs": 20000,
			"headers": [{"name": "X-Tenant", "value": "acme"}, {"name": "X-Api-Key", "sensitive": true, "value": {"set": true}},
				{"name": "X-Partner", "sensitive": true, "value": {"secretRef": {"file": "registry.npmjs.org/partner"}}}],
			"sourceNetwork": "10.0.0.0/24", "privateAddresses": true, "cacheFillAction": "deploy",
			"cache": {"storeArtifacts": true, "metadataTtlSeconds": 600, "metadataRefreshTimeoutSeconds": 30, "notFoundTtlSeconds": 60,
				"maxStaleSeconds": 3600, "unusedRetentionHours": 720},
			"integrity": {"checksumPolicy": "require", "blockUnexpectedContentTypes": false, "allowedContentTypes": ["application/json"]},
			"availability": {"mode": "offline", "failureThreshold": 3, "circuitOpenSeconds": 60},
			"limits": {"maxArtifactBytes": 1073741824, "maxMetadataBytes": 10485760, "maxConcurrentFetches": 16, "maxUpstreamRequestsPerMinute": 600},
			"mode": "mirror", "mirror": {"paused": true, "intervalSeconds": 7200, "fullPassIntervalSeconds": 86400, "discovery": "feed",
				"concurrency": 2, "maxVersionsPerPackage": 5, "includePrereleases": false, "maxBytes": 1073741824, "include": ["@acme/*"]},
			"delivery": {"mode": "onlyAllowed", "examineOnRequest": false, "examinedRetentionDays": 7},
			"syncs": {"intervalSeconds": 600, "paused": true, "maxBytes": 2147483648}, "downloadOnProbe": false,
			"sources": {"ssh": {"privateKey": {"secretRef": {"file": "git.example.com/key"}}, "knownHosts": "git.example.com ssh-ed25519 AAAA",
					"allowedRepositories": ["git.example.com/platform"]},
				"s3": {"accessKeyId": "AKIDEXAMPLE", "secretAccessKey": {"secretRef": {"file": "amazonaws.com/secret"}},
					"allowedBuckets": ["acme-modules"]},
				"gcs": {"serviceAccountKey": {"secretRef": {"file": "googleapis.com/account"}}, "allowedBuckets": ["acme-modules/net"]}}}`,
		"virtual": `{"members": ["npm-local", "npm-remote"], "deployTarget": "npm-local", "mergedMetadataTtlSeconds": 300,
			"pinning": {"rules": [{"packages": ["@acme/*"], "members": ["npm-local"]}]}}`,
		"storage":         `{"maxUploadSize": 1048576, "quota": 1073741824, "downloadLinks": false}`,
		"vulnerabilities": `{"enabled": false, "matchPublicAdvisories": "always", "blockMalicious": false, "onMissingData": "block"}`,
		"malware":         `{"onlyChecked": true}`,
		"signatures":      `{"fetch": false, "onlyVerified": true, "anchors": ["shipped/npm"]}`,
		"visibility":      `{"artifacts": "internal", "wiki": "private"}`,
		"": `{"description": "Builds", "adminNotes": "Ask the platform team", "includePatterns": ["@acme/**"], "excludePatterns": ["**/test"],
			"disabled": true, "priorityMember": true, "hideExistence": "true", "unlisted": true, "bastions": ["edge"]}`,
	}
}

func TestR_TFP_007_EveryFormatBlockMapsBothWays(t *testing.T) {
	ctx := context.Background()
	fs := repositoryFields()
	s := repositorySchema(fs)
	types, _ := s.Type().(interface{ AttributeTypes() map[string]attr.Type })
	rows := blockRows()
	var blocks []string
	for _, f := range fs {
		if f.kind == kindObject {
			blocks = append(blocks, f.name)
		}
		if f.block == blockFormat {
			if _, ok := rows[f.name]; !ok {
				t.Errorf("the format block %s has no row in blockRows", f.name)
			}
		}
	}
	for name, raw := range rows {
		t.Run("block "+name, func(t *testing.T) {
			sel, doc := rowFields(t, fs, name, raw)
			if missing := unset(sel, doc, ""); len(missing) > 0 {
				t.Errorf("the row leaves out %s: a row sets every member", strings.Join(missing, ", "))
			}
			vals := valuesOf(sel, doc, nil, "")
			for n, v := range vals {
				if want := types.AttributeTypes()[n]; !v.Type(ctx).Equal(want) {
					t.Errorf("%s is %s, the schema's type is %s", n, v.Type(ctx), want)
				}
			}
			if got, want := canonical(t, documentOf(sel, vals)), canonical(t, doc); got != want {
				t.Errorf("the document back from the values differs:\n got %s\nwant %s", got, want)
			}
			// The empty state and the values: the patch of a create from nothing is the whole document.
			if got, want := canonical(t, patchOf(sel, map[string]attr.Value{}, vals)), canonical(t, doc); got != want {
				t.Errorf("the patch from nothing differs:\n got %s\nwant %s", got, want)
			}
			for _, ptr := range pointers(sel, doc, "") {
				p, ok := pathOf(fs, ptr)
				if !ok {
					t.Errorf("the pointer %s names no attribute", ptr)
					continue
				}
				if _, d := s.AttributeAtPath(ctx, p); d.HasError() {
					t.Errorf("the pointer %s names %s, which the schema lacks", ptr, p)
				}
			}
		})
	}
	for _, b := range blocks {
		if _, ok := rows[b]; !ok {
			t.Errorf("the block %s has no row in blockRows", b)
		}
	}
}

// TestR_TFP_007_TheReadMapsWhatTheServerWritesItsOwnWay: what a read gives in its own form maps to the configuration's form: a
// Bastion as an object, an upstream URL normalized, a member left out because it is false, a sealed secret as set.
func TestR_TFP_007_TheReadMapsWhatTheServerWritesItsOwnWay(t *testing.T) {
	fs := repositoryFields()
	prior := valuesOf(fs, decodeDoc(t, `{"unlisted": false, "remote": {"url": "HTTPS://Registry.npmjs.org:443", "extraHosts": [{"pattern": "*.NPMjs.org"}]}}`), nil, "")
	read := valuesOf(fs, decodeDoc(t, `{"bastions": [{"name": "edge", "addresses": [], "disabled": false}],
		"remote": {"url": "https://registry.npmjs.org/", "extraHosts": [{"pattern": "*.npmjs.org", "sendCredentials": false}], "password": {"set": true}}}`), prior, "")
	for _, c := range []struct {
		what string
		got  attr.Value
		want string
	}{
		{"a Bastion read as an object", read["bastions"], `["edge"]`},
		{"an absent false kept as configured", read["unlisted"], `false`},
		{"the configured URL in its spelling", objectAttrs(read["remote"])["url"], `"HTTPS://Registry.npmjs.org:443"`},
		{"an element's default left out", objectAttrs(listElems(objectAttrs(read["remote"])["extra_hosts"])[0])["send_credentials"], `<null>`},
		{"the configured pattern in its spelling", objectAttrs(listElems(objectAttrs(read["remote"])["extra_hosts"])[0])["pattern"], `"*.NPMjs.org"`},
		{"a sealed password", objectAttrs(read["remote"])["password_set"], `true`},
		{"no reference", objectAttrs(read["remote"])["password_secret_ref"], `<null>`},
	} {
		if got := c.got.String(); got != c.want {
			t.Errorf("%s: %s, want %s", c.what, got, c.want)
		}
	}
	if doc := documentOf(fs, read); doc["bastions"] == nil || fmt.Sprint(doc["bastions"]) != "[edge]" {
		t.Errorf("a write names the Bastion by name: %v", doc["bastions"])
	}
	if pw := at(documentOf(fs, read), "/remote/password"); pw != nil {
		t.Errorf("a write sends the stored password's marker: %v", pw)
	}
}

// rowFields are the members a row of blockRows covers and its document as the API holds it.
func rowFields(t *testing.T, fs []field, name, raw string) ([]field, map[string]any) {
	t.Helper()
	body := decodeDoc(t, raw)
	if name == "" {
		var sel []field
		for _, f := range fs {
			if f.kind != kindObject {
				sel = append(sel, f)
			}
		}
		return sel, body
	}
	i := slices.IndexFunc(fs, func(f field) bool { return f.name == name })
	if i < 0 {
		t.Fatalf("the table has no block %s", name)
	}
	return []field{fs[i]}, map[string]any{fs[i].json: body}
}

// unset are the members of the table a document leaves out, by pointer; of a list of objects its first element is checked.
func unset(fs []field, doc map[string]any, at string) []string {
	var out []string
	for _, f := range fs {
		raw, ok := doc[f.json]
		if !ok {
			out = append(out, at+"/"+f.json)
			continue
		}
		switch f.kind {
		case kindObject:
			m, _ := raw.(map[string]any)
			out = append(out, unset(f.fields, m, at+"/"+f.json)...)
		case kindObjects:
			if l, _ := raw.([]any); len(l) > 0 {
				m, _ := l[0].(map[string]any)
				out = append(out, unset(f.fields, m, at+"/"+f.json+"/0")...)
			}
		}
	}
	return out
}

// pointers are the pointers of every leaf the document sets.
func pointers(fs []field, doc map[string]any, at string) []string {
	var out []string
	for _, f := range fs {
		raw, ok := doc[f.json]
		if !ok {
			continue
		}
		switch f.kind {
		case kindObject:
			m, _ := raw.(map[string]any)
			out = append(out, pointers(f.fields, m, at+"/"+f.json)...)
		case kindObjects:
			l, _ := raw.([]any)
			for i, e := range l {
				m, _ := e.(map[string]any)
				out = append(out, pointers(f.fields, m, fmt.Sprintf("%s/%s/%d", at, f.json, i))...)
			}
		case kindStrings:
			out = append(out, at+"/"+f.json) // an item is no attribute of its own
		default:
			out = append(out, at+"/"+f.json)
		}
	}
	sort.Strings(out)
	return out
}

func decodeDoc(t *testing.T, raw string) map[string]any {
	t.Helper()
	doc, err := decode([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

// canonical is a document as compact JSON with sorted keys and plain numbers.
func canonical(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var x any
	if err := json.Unmarshal(b, &x); err != nil {
		t.Fatal(err)
	}
	out, _ := json.Marshal(x)
	return string(out)
}

func TestR_TFP_007_ABlockOfAnotherClassOrFormatIsRefusedAtPlan(t *testing.T) {
	fs := repositoryFields()
	ot := func(name string) types.ObjectType {
		i := slices.IndexFunc(fs, func(f field) bool { return f.name == name })
		return objectType(fs[i].fields)
	}
	set := func(name string) attr.Value {
		vals := map[string]attr.Value{}
		for n, at := range ot(name).AttrTypes {
			vals[n] = nullValue(at)
		}
		return types.ObjectValueMust(ot(name).AttrTypes, vals)
	}
	for _, c := range []struct {
		what          string
		class, format attr.Value
		cfg           map[string]attr.Value
		want          []string // the attributes refused
	}{
		{
			"a remote block on a local repository", types.StringValue("local"), types.StringValue("npm"),
			map[string]attr.Value{"remote": set("remote")},
			[]string{"remote"},
		},
		{
			"the block of another format", types.StringValue("local"), types.StringValue("npm"),
			map[string]attr.Value{"nuget": set("nuget"), "npm": set("npm"), "local": set("local")},
			[]string{"nuget"},
		},
		{
			"a password on a virtual repository", types.StringValue("virtual"), types.StringValue("npm"),
			map[string]attr.Value{"remote_password_wo": types.StringValue("s3cret"), "virtual": set("virtual")},
			[]string{"remote_password_wo"},
		},
		{
			"a value and a reference", types.StringValue("remote"), types.StringValue("npm"),
			map[string]attr.Value{"remote_password_wo": types.StringValue("s3cret"), "remote": withAttr(set("remote"), "password_secret_ref",
				types.StringValue("registry.npmjs.org/token"))},
			[]string{"remote_password_wo"},
		},
		{
			"a header on a local repository", types.StringValue("local"), types.StringValue("npm"),
			map[string]attr.Value{"remote_headers_wo": types.MapValueMust(types.StringType, map[string]attr.Value{"X-Api-Key": types.StringValue("s3cret")})},
			[]string{"remote_headers_wo"},
		},
		{
			"a header as a value and a reference, and as a value and a plain header", types.StringValue("remote"), types.StringValue("npm"),
			map[string]attr.Value{
				"remote_headers_wo": types.MapValueMust(types.StringType, map[string]attr.Value{
					"X-Api-Key": types.StringValue("s3cret"), "X-Tenant": types.StringValue("s3cret"), "X-Other": types.StringValue("s3cret"),
				}),
				"remote": withAttr(withAttr(set("remote"), "headers_secret_ref", types.MapValueMust(types.StringType, map[string]attr.Value{
					"x-api-key": types.StringValue("partner.example/key"),
				})), "headers", types.ListValueMust(ot("remote").AttrTypes["headers"].(types.ListType).ElemType, []attr.Value{
					types.ObjectValueMust(ot("remote").AttrTypes["headers"].(types.ListType).ElemType.(types.ObjectType).AttrTypes,
						map[string]attr.Value{"name": types.StringValue("x-tenant"), "value": types.StringValue("acme")}),
				})),
			},
			[]string{`remote_headers_wo["X-Api-Key"]`, `remote_headers_wo["X-Tenant"]`},
		},
		{
			"a class not known at plan", types.StringUnknown(), types.StringValue("npm"),
			map[string]attr.Value{"remote": set("remote")},
			nil,
		},
		{
			"every shared block on any class", types.StringValue("virtual"), types.StringValue("oci"),
			map[string]attr.Value{"storage": set("storage"), "malware": set("malware"), "virtual": set("virtual"), "oci": set("oci")},
			nil,
		},
	} {
		t.Run(c.what, func(t *testing.T) {
			c.cfg[attrClass], c.cfg[attrFormat] = c.class, c.format
			var diags diag.Diagnostics
			validateBlocks(fs, c.cfg, &diags)
			var got []string
			for _, d := range diags {
				if p, ok := d.(diag.DiagnosticWithPath); ok && d.Severity() == diag.SeverityError {
					got = append(got, p.Path().String())
				}
			}
			if fmt.Sprint(got) != fmt.Sprint(c.want) || len(diags) != len(got) {
				t.Errorf("refused %v (%v), want %v", got, diags, c.want)
			}
		})
	}
}

func withAttr(o attr.Value, name string, v attr.Value) attr.Value {
	ob := o.(types.Object)
	m := ob.Attributes()
	m[name] = v
	return types.ObjectValueMust(ob.AttributeTypes(context.Background()), m)
}

// nullValue is the null of a type of the table.
func nullValue(t attr.Type) attr.Value {
	switch x := t.(type) {
	case types.ObjectType:
		return types.ObjectNull(x.AttrTypes)
	case types.ListType:
		return types.ListNull(x.ElemType)
	case types.MapType:
		return types.MapNull(x.ElemType)
	case types.SetType:
		return types.SetNull(x.ElemType)
	}
	return priorOr(nil, t)
}

// TestR_TFP_008_TheWriteOnlyPasswordIsSentOnlyWhenItMust: an update sends the write-only password when its version changes, when
// what receives it changes and when the server holds none, and never otherwise; the body never carries the stored marker.
func TestR_TFP_008_TheWriteOnlyPasswordIsSentOnlyWhenItMust(t *testing.T) {
	fs := repositoryFields()
	r := &repositoryResource{fields: fs}
	stored := `{"remote": {"url": "https://registry.example.com/", "extraHosts": [{"pattern": "cdn.example.com"}], "authMode": "basic",
		"username": "ci", "password": {"set": true}, "connectTimeoutMs": 10000, "forwardAuthOnRedirect": false,
		"sources": {"ssh": {"privateKey": {"set": true}, "knownHosts": "git.example.com ssh-ed25519 AAAA"}}}}`
	state := valuesOf(fs, decodeDoc(t, stored), nil, "")
	state["remote_password_wo_version"] = types.Int64Value(1)
	change := func(edit func(remote map[string]any, top map[string]attr.Value)) map[string]attr.Value {
		doc := decodeDoc(t, stored)
		top := map[string]attr.Value{"remote_password_wo_version": types.Int64Value(1)}
		edit(doc["remote"].(map[string]any), top)
		vals := valuesOf(fs, doc, state, "")
		for k, v := range top {
			vals[k] = v
		}
		return vals
	}
	given := map[string]attr.Value{"remote_password_wo": types.StringValue("s3cret-of-the-test")}
	for _, c := range []struct {
		what  string
		cfg   map[string]attr.Value
		plan  map[string]attr.Value
		state map[string]attr.Value
		want  string // the body; "" for no request
	}{
		{"nothing changed", given, change(func(map[string]any, map[string]attr.Value) {}), state, ""},
		{
			"another member changed", given, change(func(r map[string]any, _ map[string]attr.Value) { r["connectTimeoutMs"] = 5000 }), state,
			`{"remote":{"connectTimeoutMs":5000}}`,
		},
		{"the version raised", given, change(func(_ map[string]any, top map[string]attr.Value) {
			top["remote_password_wo_version"] = types.Int64Value(2)
		}), state, `{"remote":{"password":{"value":"s3cret-of-the-test","version":2}}}`},
		{
			"the upstream URL changed", given, change(func(r map[string]any, _ map[string]attr.Value) { r["url"] = "https://mirror.example.com/" }), state,
			`{"remote":{"password":{"value":"s3cret-of-the-test","version":1},"url":"https://mirror.example.com/"}}`,
		},
		{"a host now receives the credentials", given, change(func(r map[string]any, _ map[string]attr.Value) {
			r["extraHosts"] = []any{map[string]any{"pattern": "cdn.example.com", "sendCredentials": true}}
		}), state, `{"remote":{"extraHosts":[{"pattern":"cdn.example.com","sendCredentials":true}],"password":{"value":"s3cret-of-the-test","version":1}}}`},
		{
			"credentials on redirects", given, change(func(r map[string]any, _ map[string]attr.Value) { r["forwardAuthOnRedirect"] = true }), state,
			`{"remote":{"forwardAuthOnRedirect":true,"password":{"value":"s3cret-of-the-test","version":1}}}`,
		},
		{
			"another SSH host pinned",
			map[string]attr.Value{"remote_sources_ssh_private_key_wo": types.StringValue("key-of-the-test")},
			change(func(r map[string]any, _ map[string]attr.Value) {
				r["sources"].(map[string]any)["ssh"].(map[string]any)["knownHosts"] = "git.example.net ssh-ed25519 AAAA"
			}), state,
			`{"remote":{"sources":{"ssh":{"knownHosts":"git.example.net ssh-ed25519 AAAA","privateKey":{"value":"key-of-the-test"}}}}}`,
		},
		{
			"another list of what the SSH key may read",
			map[string]attr.Value{"remote_sources_ssh_private_key_wo": types.StringValue("key-of-the-test")},
			change(func(r map[string]any, _ map[string]attr.Value) {
				r["sources"].(map[string]any)["ssh"].(map[string]any)["allowedRepositories"] = []any{"git.example.com/platform"}
			}), state,
			`{"remote":{"sources":{"ssh":{"allowedRepositories":["git.example.com/platform"],"privateKey":{"value":"key-of-the-test"}}}}}`,
		},
		{
			"removed in the screen", given, change(func(map[string]any, map[string]attr.Value) {}),
			valuesWith(state, valuesOf(fs, decodeDoc(t, strings.Replace(stored, `"password": {"set": true}, `, "", 1)), nil, "")),
			`{"remote":{"password":{"value":"s3cret-of-the-test","version":1}}}`,
		},
		{"the URL changed without a value given", map[string]attr.Value{}, change(func(r map[string]any, _ map[string]attr.Value) {
			r["url"] = "https://mirror.example.com/"
		}), state, `{"remote":{"url":"https://mirror.example.com/"}}`},
	} {
		t.Run(c.what, func(t *testing.T) {
			body := r.updateBody(c.cfg, c.plan, c.state)
			got := ""
			if len(body) > 0 {
				got = canonical(t, body)
			}
			if got != c.want {
				t.Errorf("the update sends %s, want %s", got, c.want)
			}
			if strings.Contains(got, `"set"`) {
				t.Errorf("the update sends the stored marker: %s", got)
			}
		})
	}
	t.Run("a create sends the value it is given", func(t *testing.T) {
		plan := valuesOf(fs, decodeDoc(t, `{"remote": {"url": "https://registry.example.com/", "authMode": "basic", "username": "ci"}}`), nil, "")
		body := r.createBody(given, plan, "web", "npm-remote", "remote", "npm")
		if pw := at(body, "/remote/password"); canonical(t, pw) != `{"value":"s3cret-of-the-test"}` {
			t.Errorf("the create sends the password %v", pw)
		}
		if pw := at(r.createBody(map[string]attr.Value{}, plan, "web", "npm-remote", "remote", "npm"), "/remote/password"); pw != nil {
			t.Errorf("a create without a value sends %v", pw)
		}
	})
}

// valuesWith is base with the members of over that are not null.
func valuesWith(base, over map[string]attr.Value) map[string]attr.Value {
	out := map[string]attr.Value{}
	for k, v := range base {
		out[k] = v
	}
	for k, v := range over {
		if v != nil && !v.IsNull() {
			out[k] = v
		}
	}
	return out
}

func TestR_TFP_007_ADestroyWaitsForItsJob(t *testing.T) {
	job := "7d1d3b9e-8a43-4f5e-9d2a-1f0c2b3a4d5e"
	accepted := func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		_, _ = fmt.Fprintf(w, `{"job": {"id": %q, "href": "/api/v1/system/jobs/%s", "kind": "repository-delete", "state": "queued"}}`, job, job)
	}
	state := func(s string) func(w http.ResponseWriter, _ *http.Request) {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Retry-After", "2")
			_, _ = fmt.Fprintf(w, `{"id": %q, "kind": "repository-delete", "state": %q, "createdAt": "2026-12-10T10:00:00Z"}`, job, s)
		}
	}
	t.Run("the job ends", func(t *testing.T) {
		s := newServer(t, accepted, state("running"), state("succeeded"))
		a, waits := newTestAPI(t, s, 0)
		var diags diag.Diagnostics
		a.deleteRepository(context.Background(), "web", "npm-local", ptr(true), nil, time.Minute, &diags)
		if diags.HasError() {
			t.Fatal(diags)
		}
		got := s.requests()
		if len(got) != 3 || got[0].method != http.MethodDelete || got[0].idem == "" || got[1].path != "/api/v1/system/jobs/"+job {
			t.Fatalf("requests %+v, want the delete with its key and two reads of the job", got)
		}
		if fmt.Sprint(*waits) != "[2s]" {
			t.Errorf("waits %v, want the job's Retry-After once", *waits)
		}
	})
	// The wait is the resource's timeout. The test does not spend it: the job's read came back running, and the sleep before the next
	// read ends at once, as at the wait's deadline. A deadline of 50 ms had raced the read itself on a loaded host.
	t.Run("the wait ends first", func(t *testing.T) {
		s := newServer(t, accepted, state("running"))
		a, _ := newTestAPI(t, s, 0)
		const wait = 45 * time.Minute // not the default of 20 minutes, so the deadline shows whose it is
		var deadline time.Time
		a.sleep = func(ctx context.Context, d time.Duration) error {
			deadline, _ = ctx.Deadline()
			ended, cancel := context.WithDeadline(ctx, time.Now())
			defer cancel()
			return sleepCtx(ended, d)
		}
		before := time.Now()
		var diags diag.Diagnostics
		a.deleteRepository(context.Background(), "web", "npm-local", nil, nil, wait, &diags)
		if !diags.HasError() || !strings.Contains(diags[0].Summary(), "did not end in time") {
			t.Errorf("diagnostics %v, want the job not ended in time", diags)
		}
		if deadline.Before(before.Add(wait)) || deadline.After(time.Now().Add(wait)) {
			t.Errorf("the job was polled until %v, want the wait of %v from the delete", deadline, wait)
		}
	})
	t.Run("the timeouts block names the wait", func(t *testing.T) {
		vals := map[string]attr.Value{attrTimeouts: types.ObjectValueMust(map[string]attr.Type{attrDelete: types.StringType},
			map[string]attr.Value{attrDelete: types.StringValue("45m")})}
		if d := deleteTimeout(vals); d != 45*time.Minute {
			t.Errorf("timeouts.delete 45m is %v", d)
		}
		if d := deleteTimeout(map[string]attr.Value{}); d != 0 {
			t.Errorf("no timeouts block is %v, want 0 (the default)", d)
		}
	})
}

func TestR_TFP_007_AProblemsPointerNamesTheAttribute(t *testing.T) {
	fs := repositoryFields()
	body := []byte(`{"code": "validation_failed", "errors": [{"pointer": "/remote/extraHosts/1/pattern"}, {"pointer": "/remote/password"},
		{"pointer": "/remote/headers/1/value"},
		{"pointer": "/key"}, {"pointer": "/npm/audit/providerURL"}, {"pointer": "/nothing"}]}`)
	got := problemFields(body, fs, ownFields())
	for ptr, want := range map[string]path.Path{
		"/remote/headers/1/value":      path.Root("remote").AtName("headers"),
		"/remote/extraHosts/1/pattern": path.Root("remote").AtName("extra_hosts").AtListIndex(1).AtName("pattern"),
		"/remote/password":             path.Root("remote_password_wo"),
		"/key":                         path.Root("key"),
		"/npm/audit/providerURL":       path.Root("npm").AtName("audit").AtName("provider_url"),
	} {
		if !got[ptr].Equal(want) {
			t.Errorf("%s names %s, want %s", ptr, got[ptr], want)
		}
	}
	if _, ok := got["/nothing"]; ok {
		t.Error("an unknown pointer names an attribute")
	}
}

// TestR_TFP_008_TheSensitiveHeadersAreAWriteOnlyMap: a remote's headers are the plain list of name and value in the block, the
// references by name and the names of the stored values beside it, and the sensitive values a write-only map at the top level that
// is never computed (Q-TFP-44).
func TestR_TFP_008_TheSensitiveHeadersAreAWriteOnlyMap(t *testing.T) {
	ctx := context.Background()
	s := repositorySchema(repositoryFields())
	for at, want := range map[string]string{
		"remote_headers_wo":          "map write-only sensitive optional",
		"remote_headers_wo_version":  "int optional computed",
		"remote.headers":             "list optional computed",
		"remote.headers_secret_ref":  "map optional computed",
		"remote.headers_set":         "set computed",
		"remote.headers.name":        "string required",
		"remote.headers.value":       "string required",
		"remote.password_secret_ref": "string optional computed",
	} {
		p := path.Empty()
		for i, n := range strings.Split(at, ".") {
			if i == 0 {
				p = path.Root(n)
				continue
			}
			if strings.HasPrefix(at, "remote.headers.") && i == 2 {
				p = p.AtListIndex(0)
			}
			p = p.AtName(n)
		}
		a, d := s.AttributeAtPath(ctx, p)
		if d.HasError() {
			t.Errorf("%s: %v", at, d)
			continue
		}
		var got []string
		switch ty := a.GetType().(type) {
		case types.MapType:
			got = append(got, "map")
		case types.SetType:
			got = append(got, "set")
		case types.ListType:
			got = append(got, "list")
		default:
			if ty.Equal(types.Int64Type) {
				got = append(got, "int")
			} else {
				got = append(got, "string")
			}
		}
		for _, f := range []struct {
			on   bool
			name string
		}{{a.IsWriteOnly(), "write-only"}, {a.IsSensitive(), "sensitive"}, {a.IsRequired(), "required"}, {a.IsOptional(), "optional"}, {a.IsComputed(), "computed"}} {
			if f.on {
				got = append(got, f.name)
			}
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%s is %q, want %q", at, strings.Join(got, " "), want)
		}
	}
}

// TestR_TFP_008_AReadSplitsTheHeaders: a read's headers map to the plain list in the server's order, the references by name and the
// names of the sealed values; a read without headers is three empty collections, and a write sends them back in that form.
func TestR_TFP_008_AReadSplitsTheHeaders(t *testing.T) {
	fs := repositoryFields()
	read := objectAttrs(valuesOf(fs, decodeDoc(t, `{"remote": {"headers": [{"name": "X-Api-Key", "sensitive": true, "value": {"set": true}},
		{"name": "X-Tenant", "value": "acme", "sensitive": false}, {"name": "X-Partner", "sensitive": true,
		"value": {"secretRef": {"file": "partner.example/token"}}}, {"name": "X-Zone", "value": "eu"}]}}`), nil, "")["remote"])
	for _, c := range []struct{ what, got, want string }{
		{"the plain list", read["headers"].String(), `[{"name":"X-Tenant","value":"acme"},{"name":"X-Zone","value":"eu"}]`},
		{"the references", read["headers_secret_ref"].String(), `{"X-Partner":"partner.example/token"}`},
		{"the sealed values", read["headers_set"].String(), `["X-Api-Key"]`},
	} {
		if c.got != c.want {
			t.Errorf("%s: %s, want %s", c.what, c.got, c.want)
		}
	}
	empty := objectAttrs(valuesOf(fs, decodeDoc(t, `{"remote": {"url": "https://registry.example.com/"}}`), nil, "")["remote"])
	if got := fmt.Sprint(empty["headers"], empty["headers_secret_ref"], empty["headers_set"]); got != "[] {} []" {
		t.Errorf("a read without headers is %s, want three empty collections", got)
	}
	if got := canonical(t, at(documentOf(fs, map[string]attr.Value{"remote": types.ObjectValueMust(objectType(remoteFields(fs)).AttrTypes, read)}), "/remote/headers")); got != `[{"name":"X-Tenant","value":"acme"},{"name":"X-Zone","value":"eu"},`+
		`{"name":"X-Api-Key","sensitive":true,"value":{"set":true}},{"name":"X-Partner","sensitive":true,"value":{"secretRef":{"file":"partner.example/token"}}}]` {
		t.Errorf("the write's list is %s", got)
	}
}

// remoteFields are the members of the remote block.
func remoteFields(fs []field) []field {
	return fs[slices.IndexFunc(fs, func(f field) bool { return f.name == "remote" })].fields
}

// TestR_TFP_008_TheSensitiveHeadersAreSentOnlyWhenTheyMust: a sensitive header's value goes on create, when the version changes, when
// what receives it changes and when the server holds none of that name; a header the map drops is removed; any other write of the list
// keeps the stored values with {"set": true}, also when the configuration gives no map (Q-TFP-44, Q-REPO-584).
func TestR_TFP_008_TheSensitiveHeadersAreSentOnlyWhenTheyMust(t *testing.T) {
	fs := repositoryFields()
	r := &repositoryResource{fields: fs}
	headers := secretsOf(fs)[slices.IndexFunc(secretsOf(fs), func(s secretMember) bool { return s.f.kind == kindNamedValues })]
	stored := `{"remote": {"url": "https://registry.example.com/", "authMode": "none", "headers": [{"name": "X-Tenant", "value": "acme"},
		{"name": "X-Api-Key", "sensitive": true, "value": {"set": true}}]}}`
	state := valuesOf(fs, decodeDoc(t, stored), nil, "")
	state["remote_headers_wo_version"] = types.Int64Value(1)
	key := "key-of-the-test-" + "0815"
	wo := func(kv ...string) map[string]attr.Value {
		m := map[string]attr.Value{}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i]] = types.StringValue(kv[i+1])
		}
		return map[string]attr.Value{"remote_headers_wo": types.MapValueMust(types.StringType, m)}
	}
	given := wo("X-Api-Key", key)
	// plan is the stored document edited, with the version and the plan's names of the stored values as ModifyPlan sets them.
	plan := func(cfg map[string]attr.Value, version int64, state map[string]attr.Value, edit func(remote map[string]any)) map[string]attr.Value {
		doc := decodeDoc(t, stored)
		edit(doc["remote"].(map[string]any))
		vals := valuesOf(fs, doc, state, "")
		vals["remote_headers_wo_version"] = types.Int64Value(version)
		vals["remote"] = withAttr(vals["remote"], "headers_set", plannedSealed(headers, cfg, vals, state))
		return vals
	}
	same := func(map[string]any) {}
	removedInScreen := valuesWith(state, valuesOf(fs, decodeDoc(t, strings.Replace(stored, `,
		{"name": "X-Api-Key", "sensitive": true, "value": {"set": true}}`, "", 1)), nil, ""))
	plainTenant := `{"name":"X-Tenant","value":"acme"}`
	for _, c := range []struct {
		what  string
		cfg   map[string]attr.Value
		plan  map[string]attr.Value
		state map[string]attr.Value
		want  string // the body; "" for no request
	}{
		{"nothing changed", given, plan(given, 1, state, same), state, ""},
		{"nothing changed and no map", map[string]attr.Value{}, plan(map[string]attr.Value{}, 1, state, same), state, ""},
		{
			"the version raised", given, plan(given, 2, state, same), state,
			`{"remote":{"headers":[` + plainTenant + `,{"name":"X-Api-Key","sensitive":true,"value":{"value":"` + key + `","version":2}}]}}`,
		},
		{
			"the upstream URL changed", given, plan(given, 1, state, func(r map[string]any) { r["url"] = "https://mirror.example.com/" }), state,
			`{"remote":{"headers":[` + plainTenant + `,{"name":"X-Api-Key","sensitive":true,"value":{"value":"` + key + `","version":1}}],"url":"https://mirror.example.com/"}}`,
		},
		{
			"removed in the screen", given, plan(given, 1, removedInScreen, same), removedInScreen,
			`{"remote":{"headers":[` + plainTenant + `,{"name":"X-Api-Key","sensitive":true,"value":{"value":"` + key + `","version":1}}]}}`,
		},
		{
			"a sensitive header added", wo("X-Api-Key", key, "X-Region-Key", "eu-"+key), plan(wo("X-Api-Key", key, "X-Region-Key", "eu-"+key), 1, state, same), state,
			`{"remote":{"headers":[` + plainTenant + `,{"name":"X-Api-Key","sensitive":true,"value":{"set":true}},` +
				`{"name":"X-Region-Key","sensitive":true,"value":{"value":"eu-` + key + `","version":1}}]}}`,
		},
		{"the sensitive header dropped from the map", wo(), plan(wo(), 1, state, same), state, `{"remote":{"headers":[` + plainTenant + `]}}`},
		{
			"a plain header changed", given, plan(given, 1, state, func(r map[string]any) {
				r["headers"].([]any)[0].(map[string]any)["value"] = "acme-eu"
			}), state,
			`{"remote":{"headers":[{"name":"X-Tenant","value":"acme-eu"},{"name":"X-Api-Key","sensitive":true,"value":{"set":true}}]}}`,
		},
		{
			"a plain header changed and no map",
			map[string]attr.Value{},
			plan(map[string]attr.Value{}, 1, state, func(r map[string]any) {
				r["headers"].([]any)[0].(map[string]any)["value"] = "acme-eu"
			}), state,
			`{"remote":{"headers":[{"name":"X-Tenant","value":"acme-eu"},{"name":"X-Api-Key","sensitive":true,"value":{"set":true}}]}}`,
		},
		{
			"no map and the URL changed",
			map[string]attr.Value{},
			plan(map[string]attr.Value{}, 1, state, func(r map[string]any) { r["url"] = "https://mirror.example.com/" }), state,
			`{"remote":{"url":"https://mirror.example.com/"}}`,
		},
	} {
		t.Run(c.what, func(t *testing.T) {
			body := r.updateBody(c.cfg, c.plan, c.state)
			got := ""
			if len(body) > 0 {
				got = canonical(t, body)
			}
			if got != c.want {
				t.Errorf("the update sends\n %s\nwant\n %s", got, c.want)
			}
		})
	}
	t.Run("a create sends every value it is given", func(t *testing.T) {
		cfg := wo("X-Api-Key", key)
		vals := valuesOf(fs, decodeDoc(t, `{"remote": {"url": "https://registry.example.com/", "headers": [{"name": "X-Tenant", "value": "acme"}]}}`), nil, "")
		vals["remote"] = withAttr(vals["remote"], "headers_set", plannedSealed(headers, cfg, vals, map[string]attr.Value{}))
		body := r.createBody(cfg, vals, "web", "npm-remote", "remote", "npm")
		if got := canonical(t, at(body, "/remote/headers")); got != `[`+plainTenant+`,{"name":"X-Api-Key","sensitive":true,"value":{"value":"`+key+`"}}]` {
			t.Errorf("the create sends the headers %s", got)
		}
		// The remote block left out: the plan does not know it, and the map alone is the list.
		body = r.createBody(cfg, map[string]attr.Value{}, "web", "npm-remote", "remote", "npm")
		if got := canonical(t, at(body, "/remote/headers")); got != `[{"name":"X-Api-Key","sensitive":true,"value":{"value":"`+key+`"}}]` {
			t.Errorf("the create without a remote block sends the headers %s", got)
		}
	})
}

// TestR_TFP_008_TheStoredHeaderNamesArePlanned: with the map the plan's stored names are its names; without it, the stored names
// the plan names neither plain nor by reference; a map not yet known leaves them unknown.
func TestR_TFP_008_TheStoredHeaderNamesArePlanned(t *testing.T) {
	fs := repositoryFields()
	headers := secretsOf(fs)[slices.IndexFunc(secretsOf(fs), func(s secretMember) bool { return s.f.kind == kindNamedValues })]
	state := valuesOf(fs, decodeDoc(t, `{"remote": {"headers": [{"name": "X-Api-Key", "sensitive": true, "value": {"set": true}},
		{"name": "X-Region-Key", "sensitive": true, "value": {"set": true}}]}}`), nil, "")
	plan := func(doc string) map[string]attr.Value { return valuesOf(fs, decodeDoc(t, doc), state, "") }
	for _, c := range []struct {
		what string
		cfg  map[string]attr.Value
		plan map[string]attr.Value
		want string
	}{
		{"the map's names", map[string]attr.Value{"remote_headers_wo": types.MapValueMust(types.StringType, map[string]attr.Value{
			"X-New": types.StringValue("v"),
		})}, plan(`{"remote": {}}`), `["X-New"]`},
		{"no map: the stored names", map[string]attr.Value{}, plan(`{"remote": {}}`), `["X-Api-Key","X-Region-Key"]`},
		{"no map: a name now plain or a reference", map[string]attr.Value{}, plan(`{"remote": {"headers": [{"name": "x-api-key", "value": "plain"},
			{"name": "X-Region-Key", "sensitive": true, "value": {"secretRef": {"file": "partner.example/region"}}}]}}`), `[]`},
		{"a map not yet known", map[string]attr.Value{"remote_headers_wo": types.MapUnknown(types.StringType)}, plan(`{"remote": {}}`), `<unknown>`},
	} {
		if got := plannedSealed(headers, c.cfg, c.plan, state).String(); got != c.want {
			t.Errorf("%s: %s, want %s", c.what, got, c.want)
		}
	}
}
