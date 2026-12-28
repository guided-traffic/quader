package tools

import (
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

// The filter of R-AGENT-005 goes by the API document's marks, so a secret the document does not mark would pass it. This test reads
// every property and parameter of api/openapi.yaml (in about a quarter of a second, with the document the other tests read) and
// fails one whose name (secretName) or description says it holds a secret and that carries no mark: writeOnly, format password,
// x-quader-secret, or the schema SecretField or RepositorySecretField.

// secretExceptions are the members whose name or description matches and that hold no secret, each with the reason.
var secretExceptions = map[string]string{
	"AuthSettingsScimToken.secretName":                          "the name of the Kubernetes Secret the token comes from, not its value",
	"BastionDeclaration.secretName":                             "the name of the Kubernetes Secret the token comes from, not its value",
	"UpstreamRepositoryAccountConfiguration.secretName":         "the name of the Kubernetes Secret the account comes from, not its value",
	"BastionConfigurationLimits.place.kindRules.technicalToken": "the limit profile the caller kind technicalToken is charged against",
	"BastionPreset.kinds.technicalToken":                        "the limit profile the caller kind technicalToken is charged against",
	"TokenSuggestion.technicalToken":                            "the technical token's name",
	"BastionDownloadsRequest.usage.rows[].credential":           "the presented token's ID (iface.UsageRow.Credential), never its value",
	"BreakGlassSecurityKey.credentialId":                        "a WebAuthn credential ID, which the browser shows to every site that asks",
	"ObjectStoreConnectionFacts.credentialSource":               "where the credential comes from: static, webIdentity, default",
	"StorageConnection.credentialSource":                        "where the credential comes from: static, webIdentity, default",
	"SignatureAnchorPublicKeyEntry.pem":                         "a public key",
}

var secretDesc = regexp.MustCompile(`(?i)private key|passphrase|pkcs|\bthe (token|secret) (value|string)\b|bearer token|\bthe secret\b`)

// secretLike says why a member's name or description makes it a secret, or "".
func secretLike(name, desc string, oauth bool) string {
	// The code of an OAuth token request (RFC 6749) is a credential of one use.
	if secretName(name) || name == "code" && oauth {
		return "its name"
	}
	if secretDesc.MatchString(desc) {
		return "its description"
	}
	return ""
}

// secretMarked is a schema the document marks secret, through a reference or a branch.
func secretMarked(ref *openapi3.SchemaRef, depth int) bool {
	if ref == nil || depth > 16 {
		return false
	}
	if strings.HasSuffix(ref.Ref, "/SecretField") || strings.HasSuffix(ref.Ref, "/RepositorySecretField") {
		return true
	}
	s := ref.Value
	if s == nil {
		return false
	}
	if s.WriteOnly || s.Format == "password" || s.Extensions["x-quader-secret"] == true {
		return true
	}
	for _, list := range []openapi3.SchemaRefs{s.OneOf, s.AnyOf, s.AllOf} {
		for _, b := range list {
			if secretMarked(b, depth+1) {
				return true
			}
		}
	}
	return false
}

// textual is a schema that can hold free text: a string that is no enum, no constant and no ID, time or address.
func textual(ref *openapi3.SchemaRef) bool {
	if ref == nil || ref.Ref != "" || ref.Value == nil {
		return false
	}
	s := ref.Value
	if s.Type != nil && s.Type.Includes("string") {
		switch s.Format {
		case "uuid", "date-time", "date", "uri", "byte", "binary":
			return false
		}
		return len(s.Enum) == 0 && s.Const == nil
	}
	for _, list := range []openapi3.SchemaRefs{s.OneOf, s.AnyOf} {
		for _, b := range list {
			if textual(b) {
				return true
			}
		}
	}
	return false
}

type secretFinding struct{ path, why string }

// walk visits the properties below an inline schema; a reference is walked as its component.
func walkSecrets(ref *openapi3.SchemaRef, path string, out *[]secretFinding) {
	if ref == nil || ref.Ref != "" || ref.Value == nil {
		return
	}
	s := ref.Value
	_, oauth := s.Properties["grant_type"]
	for name, p := range s.Properties {
		at := path + "." + name
		if textual(p) && !secretMarked(p, 0) {
			if why := secretLike(name, p.Value.Description, oauth); why != "" {
				*out = append(*out, secretFinding{at, why})
			}
		}
		walkSecrets(p, at, out)
	}
	for _, list := range []openapi3.SchemaRefs{s.OneOf, s.AnyOf, s.AllOf} {
		for _, b := range list {
			walkSecrets(b, path, out)
		}
	}
	walkSecrets(s.Items, path+"[]", out)
	if s.AdditionalProperties.Schema != nil {
		walkSecrets(s.AdditionalProperties.Schema, path+"{}", out)
	}
}

func unmarkedSecrets(doc *openapi3.T) []secretFinding {
	var out []secretFinding
	for name, ref := range doc.Components.Schemas {
		walkSecrets(ref, name, &out)
	}
	for path, item := range doc.Paths.Map() {
		for method, op := range item.Operations() {
			at := op.OperationID
			if at == "" {
				at = method + " " + path
			}
			if op.RequestBody != nil && op.RequestBody.Value != nil {
				for media, mt := range op.RequestBody.Value.Content {
					walkSecrets(mt.Schema, at+" request "+media, &out)
				}
			}
			for code, res := range op.Responses.Map() {
				if res.Value == nil {
					continue
				}
				for media, mt := range res.Value.Content {
					walkSecrets(mt.Schema, at+" "+code+" "+media, &out)
				}
			}
			for _, p := range append(append(openapi3.Parameters{}, item.Parameters...), op.Parameters...) {
				if p.Value == nil || !textual(p.Value.Schema) || secretMarked(p.Value.Schema, 0) {
					continue
				}
				if why := secretLike(p.Value.Name, p.Value.Description, false); why != "" {
					out = append(out, secretFinding{at + " parameter " + p.Value.Name, why})
				}
			}
		}
	}
	return out
}

// TestR_AGENT_005_EverySecretOfTheAPIDocumentIsMarked: a member whose name or description says it holds a secret is marked, or an
// exception says why it holds none; an exception that names no such member any more fails too.
func TestR_AGENT_005_EverySecretOfTheAPIDocumentIsMarked(t *testing.T) {
	doc := loadDocument(t)
	seen := map[string]bool{}
	var unmarked []string
	for _, f := range unmarkedSecrets(doc) {
		seen[f.path] = true
		if _, ok := secretExceptions[f.path]; !ok {
			unmarked = append(unmarked, f.path+" (by "+f.why+")")
		}
	}
	sort.Strings(unmarked)
	for _, u := range unmarked {
		t.Errorf("%s says it holds a secret and carries no mark: writeOnly: true for an input, x-quader-secret: true for an answer, "+
			"or an exception in secretExceptions with the reason", u)
	}
	for path := range secretExceptions {
		if !seen[path] {
			t.Errorf("the exception %s names no unmarked member that looks secret any more; remove it", path)
		}
	}
}

func TestR_AGENT_005_TheSecretCheckFindsAnUnmarkedSecret(t *testing.T) {
	doc, err := openapi3.NewLoader().LoadFromData([]byte(`
openapi: 3.1.0
info: {title: t, version: "1"}
paths:
  /api/v1/x:
    post:
      operationId: x
      parameters:
        - {name: apiKey, in: query, schema: {type: string}}
      requestBody:
        content:
          application/json:
            schema:
              type: object
              properties:
                grant_type: {type: string}
                code: {type: string}
                nested: {type: object, properties: {clientSecret: {type: string}, pem: {type: string, writeOnly: true}}}
      responses:
        "204": {description: ok}
components:
  schemas:
    Key:
      type: object
      properties:
        name: {type: string}
        privateKey: {type: [string, "null"]}
        material: {type: string, description: One PEM block of PKCS#8.}
        tokenId: {type: string, format: uuid}
        tokens: {type: integer}
        token: {type: string, x-quader-secret: true}
        password: {$ref: "#/components/schemas/SecretField"}
        kind: {type: string, enum: [password, token]}
    SecretField:
      type: object
      properties:
        value: {type: string, writeOnly: true}
`))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range unmarkedSecrets(doc) {
		got = append(got, f.path)
	}
	sort.Strings(got)
	want := []string{
		"Key.material", "Key.privateKey", "x parameter apiKey", "x request application/json.code",
		"x request application/json.nested.clientSecret",
	}
	if strings.Join(got, " | ") != strings.Join(want, " | ") {
		t.Fatalf("found %q, want %q", got, want)
	}
}
