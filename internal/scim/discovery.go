package scim

import (
	"context"
	"strings"

	"github.com/guided-traffic/quader/internal/httpserver"
)

// The discovery documents (RFC 7643 sections 5 to 7): what Quader supports, advertised so that an identity provider does not try
// what it does not (bulk, sort, ETag, change of password).

type supported struct {
	Supported bool `json:"supported"`
}

type filterSupport struct {
	Supported  bool `json:"supported"`
	MaxResults int  `json:"maxResults"`
}

type authScheme struct {
	Type        string `json:"type"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Primary     bool   `json:"primary"`
}

type serviceProviderConfig struct {
	Schemas               []string      `json:"schemas"`
	DocumentationURI      string        `json:"documentationUri,omitempty"`
	Patch                 supported     `json:"patch"`
	Bulk                  bulkSupport   `json:"bulk"`
	Filter                filterSupport `json:"filter"`
	ChangePassword        supported     `json:"changePassword"`
	Sort                  supported     `json:"sort"`
	ETag                  supported     `json:"etag"`
	AuthenticationSchemes []authScheme  `json:"authenticationSchemes"`
	Meta                  Meta          `json:"meta"`
}

type bulkSupport struct {
	Supported      bool `json:"supported"`
	MaxOperations  int  `json:"maxOperations"`
	MaxPayloadSize int  `json:"maxPayloadSize"`
}

// documentation is the address of the embedded documentation on the origin of the web interface (Q-EP-112); "" on an endpoint whose
// answers name no page.
func documentation(ctx context.Context) string {
	info := httpserver.InfoFrom(ctx)
	if info.NoPageLinks || info.UIBaseURL == "" {
		return ""
	}
	return strings.TrimSuffix(info.UIBaseURL, "/") + "/docs/"
}

func serviceProviderConfigOf(ctx context.Context) serviceProviderConfig {
	return serviceProviderConfig{
		Schemas:          []string{SchemaSPConfig},
		DocumentationURI: documentation(ctx),
		Patch:            supported{Supported: true},
		Filter:           filterSupport{Supported: true, MaxResults: MaxCount},
		AuthenticationSchemes: []authScheme{{
			Type: "oauthbearertoken", Name: "OAuth Bearer Token", Primary: true,
			Description: "The token of the SCIM connector (qdr_sat_), from the settings page or auth.scim.token_file.",
		}},
		Meta: Meta{ResourceType: "ServiceProviderConfig", Location: base(ctx) + "/ServiceProviderConfig"},
	}
}

type resourceType struct {
	Schemas  []string `json:"schemas"`
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Endpoint string   `json:"endpoint"`
	Schema   string   `json:"schema"`
	Meta     Meta     `json:"meta"`
}

func resourceTypes(ctx context.Context) ListResponse {
	items := []any{
		resourceType{
			Schemas: []string{SchemaResourceType}, ID: "User", Name: "User", Endpoint: "/Users", Schema: SchemaUser,
			Meta: Meta{ResourceType: "ResourceType", Location: base(ctx) + "/ResourceTypes/User"},
		},
		resourceType{
			Schemas: []string{SchemaResourceType}, ID: "Group", Name: "Group", Endpoint: "/Groups", Schema: SchemaGroup,
			Meta: Meta{ResourceType: "ResourceType", Location: base(ctx) + "/ResourceTypes/Group"},
		},
	}
	return list(len(items), 1, items)
}

type attribute struct {
	Name          string      `json:"name"`
	Type          string      `json:"type"`
	MultiValued   bool        `json:"multiValued"`
	Required      bool        `json:"required"`
	Mutability    string      `json:"mutability"`
	Uniqueness    string      `json:"uniqueness,omitempty"`
	SubAttributes []attribute `json:"subAttributes,omitempty"`
}

type schemaDoc struct {
	Schemas    []string    `json:"schemas"`
	ID         string      `json:"id"`
	Name       string      `json:"name"`
	Attributes []attribute `json:"attributes"`
}

func attr(name, typ string, required bool) attribute {
	return attribute{Name: name, Type: typ, Required: required, Mutability: "readWrite"}
}

// schemas lists the attributes Quader keeps of a user and a group; the others an identity provider sends are ignored.
func schemas() ListResponse {
	user := schemaDoc{Schemas: []string{SchemaSchema}, ID: SchemaUser, Name: "User", Attributes: []attribute{
		{Name: "userName", Type: "string", Required: true, Mutability: "readWrite", Uniqueness: "server"},
		attr("externalId", "string", false),
		attr("displayName", "string", false),
		{Name: "name", Type: "complex", Mutability: "readWrite", SubAttributes: []attribute{
			attr("formatted", "string", false), attr("givenName", "string", false), attr("familyName", "string", false),
		}},
		{Name: "emails", Type: "complex", MultiValued: true, Mutability: "readWrite", SubAttributes: []attribute{
			attr("value", "string", false), attr("type", "string", false), attr("primary", "boolean", false),
		}},
		attr("active", "boolean", false),
		{Name: "groups", Type: "complex", MultiValued: true, Mutability: "readOnly"},
	}}
	group := schemaDoc{Schemas: []string{SchemaSchema}, ID: SchemaGroup, Name: "Group", Attributes: []attribute{
		{Name: "displayName", Type: "string", Required: true, Mutability: "readWrite", Uniqueness: "server"},
		attr("externalId", "string", false),
		{Name: "members", Type: "complex", MultiValued: true, Mutability: "readWrite", SubAttributes: []attribute{
			attr("value", "string", false), {Name: "display", Type: "string", Mutability: "readOnly"},
		}},
	}}
	return list(2, 1, []any{user, group})
}
