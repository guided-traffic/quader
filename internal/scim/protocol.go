// Package scim is the SCIM 2.0 service provider of R-AUTH-039 (RFC 7643, RFC 7644): the subset an identity provider needs to keep
// Quader's users and groups in step with its directory. The routes live below /api/v1/scim/v2/ and accept only a token of the SCIM
// connector, the service account quader migrate marks; every write goes through principal.Manager with a caller of source scim. This
// file holds the protocol's documents and their reading; filter.go and patch.go the two small grammars; service.go the routes.
package scim

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/auth/principal"
)

// The schema URNs of RFC 7643 and RFC 7644.
const (
	SchemaUser         = "urn:ietf:params:scim:schemas:core:2.0:User"
	SchemaGroup        = "urn:ietf:params:scim:schemas:core:2.0:Group"
	SchemaListResponse = "urn:ietf:params:scim:api:messages:2.0:ListResponse"
	SchemaPatchOp      = "urn:ietf:params:scim:api:messages:2.0:PatchOp"
	SchemaError        = "urn:ietf:params:scim:api:messages:2.0:Error"
	SchemaSPConfig     = "urn:ietf:params:scim:schemas:core:2.0:ServiceProviderConfig"
	SchemaResourceType = "urn:ietf:params:scim:schemas:core:2.0:ResourceType"
	SchemaSchema       = "urn:ietf:params:scim:schemas:core:2.0:Schema"
)

// MediaType is the SCIM media type; application/json is accepted and answered alike.
const MediaType = "application/scim+json"

// MaxCount is the largest count of one list page (R-AUTH-039).
const MaxCount = 1000

// defaultCount is the count of a list that names none.
const defaultCount = 100

// Meta is the meta attribute of a resource.
type Meta struct {
	ResourceType string `json:"resourceType"`
	Created      string `json:"created"`
	Location     string `json:"location"`
	Version      string `json:"version"`
}

// Name is the complex name attribute of a user.
type Name struct {
	Formatted  string `json:"formatted,omitempty"`
	GivenName  string `json:"givenName,omitempty"`
	FamilyName string `json:"familyName,omitempty"`
}

// Email is one value of a user's emails.
type Email struct {
	Value   string `json:"value"`
	Type    string `json:"type,omitempty"`
	Primary bool   `json:"primary,omitempty"`
}

// Ref is a member of a group or a group of a user.
type Ref struct {
	Value   string `json:"value"`
	Display string `json:"display,omitempty"`
	Ref     string `json:"$ref,omitempty"`
}

// User is the User resource as Quader answers it.
type User struct {
	Schemas     []string `json:"schemas"`
	ID          string   `json:"id"`
	ExternalID  string   `json:"externalId,omitempty"`
	UserName    string   `json:"userName"`
	Name        *Name    `json:"name,omitempty"`
	DisplayName string   `json:"displayName,omitempty"`
	Emails      []Email  `json:"emails,omitempty"`
	Active      bool     `json:"active"`
	Groups      []Ref    `json:"groups"`
	Meta        Meta     `json:"meta"`
}

// Group is the Group resource as Quader answers it; Members is left out when the caller excluded it.
type Group struct {
	Schemas     []string `json:"schemas"`
	ID          string   `json:"id"`
	ExternalID  string   `json:"externalId,omitempty"`
	DisplayName string   `json:"displayName"`
	Members     *[]Ref   `json:"members,omitempty"`
	Meta        Meta     `json:"meta"`
}

// ListResponse is a page of a list.
type ListResponse struct {
	Schemas      []string `json:"schemas"`
	TotalResults int      `json:"totalResults"`
	StartIndex   int      `json:"startIndex"`
	ItemsPerPage int      `json:"itemsPerPage"`
	Resources    []any    `json:"Resources"`
}

// Error is the SCIM error response (RFC 7644 section 3.12).
type Error struct {
	Schemas  []string `json:"schemas"`
	Status   string   `json:"status"`
	ScimType string   `json:"scimType,omitempty"`
	Detail   string   `json:"detail"`
}

func rfc3339(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func version(rev int64) string {
	b, _ := json.Marshal(rev)
	return `W/"` + string(b) + `"`
}

// userDoc renders a user; base is the URL of /api/v1/scim/v2.
func userDoc(u principal.SCIMUserRecord, base string) User {
	out := User{
		Schemas: []string{SchemaUser}, ID: u.ID, ExternalID: u.ExternalID, UserName: u.Name, DisplayName: u.DisplayName, Active: u.Active,
		Groups: make([]Ref, 0, len(u.Groups)),
		Meta:   Meta{ResourceType: "User", Created: rfc3339(u.CreatedAt), Location: base + "/Users/" + u.ID, Version: version(u.Revision)},
	}
	if u.DisplayName != "" {
		out.Name = &Name{Formatted: u.DisplayName}
	}
	if u.Email != "" {
		out.Emails = []Email{{Value: u.Email, Type: "work", Primary: true}}
	}
	for _, g := range u.Groups {
		out.Groups = append(out.Groups, Ref{Value: g.ID, Display: g.Name, Ref: base + "/Groups/" + g.ID})
	}
	return out
}

// groupDoc renders a group; members says whether its members are part of it.
func groupDoc(g principal.SCIMGroupRecord, base string, members bool) Group {
	out := Group{
		Schemas: []string{SchemaGroup}, ID: g.ID, ExternalID: g.ExternalID, DisplayName: g.Name,
		Meta: Meta{ResourceType: "Group", Created: rfc3339(g.CreatedAt), Location: base + "/Groups/" + g.ID, Version: version(g.Revision)},
	}
	if members {
		ms := make([]Ref, 0, len(g.Members))
		for _, m := range g.Members {
			ms = append(ms, Ref{Value: m.ID, Display: m.Name, Ref: base + "/Users/" + m.ID})
		}
		out.Members = &ms
	}
	return out
}

// userIn is a User resource as an identity provider sends it. active is raw: some providers send "True" or "False" as a string.
type userIn struct {
	UserName    string          `json:"userName"`
	ExternalID  string          `json:"externalId"`
	DisplayName string          `json:"displayName"`
	Name        Name            `json:"name"`
	Emails      []Email         `json:"emails"`
	Active      json.RawMessage `json:"active"`
}

// boolValue reads a boolean that some providers send as a string ("True", "false").
func boolValue(raw json.RawMessage) (bool, bool) {
	var b bool
	if json.Unmarshal(raw, &b) == nil {
		return b, true
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		switch strings.ToLower(s) {
		case "true":
			return true, true
		case "false":
			return false, true
		}
	}
	return false, false
}

// displayName is the mapping of R-AUTH-039: displayName, or name.formatted, or the given and the family name.
func (u userIn) displayName() string {
	switch {
	case u.DisplayName != "":
		return u.DisplayName
	case u.Name.Formatted != "":
		return u.Name.Formatted
	}
	return strings.TrimSpace(u.Name.GivenName + " " + u.Name.FamilyName)
}

// primaryEmail is the primary value of emails, else the one of type work, else the first.
func primaryEmail(es []Email) string {
	for _, e := range es {
		if e.Primary {
			return e.Value
		}
	}
	for _, e := range es {
		if strings.EqualFold(e.Type, "work") {
			return e.Value
		}
	}
	if len(es) > 0 {
		return es[0].Value
	}
	return ""
}

// groupIn is a Group resource as an identity provider sends it.
type groupIn struct {
	DisplayName string `json:"displayName"`
	ExternalID  string `json:"externalId"`
	Members     *[]Ref `json:"members"`
}

// memberIDs are the values of a member list.
func memberIDs(rs []Ref) []string {
	out := make([]string, 0, len(rs))
	for _, r := range rs {
		out = append(out, r.Value)
	}
	return out
}
