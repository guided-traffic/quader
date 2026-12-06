package scim

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/auth/principal"
)

// PATCH (RFC 7644 section 3.5.2) as identity providers send it. The operations apply in order to the resource's current state; the
// handler then writes the result as a PUT would. Accepted beside the RFC's form, from Microsoft's and Okta's published guides
// (not tried against a live provider): the operation's name in any case ("Replace"), a boolean as a string ("False"), an operation
// without a path whose value is an object of attributes (dotted names allowed), the e-mail by `emails[type eq "work"].value`, and
// one member removed by `members[value eq "<id>"]`. An attribute Quader does not keep (a title, the enterprise extension) is ignored.

// patchOp is one operation.
type patchOp struct {
	Op    string          `json:"op"`
	Path  string          `json:"path"`
	Value json.RawMessage `json:"value"`
}

// patchRequest is the PatchOp message.
type patchRequest struct {
	Schemas    []string  `json:"schemas"`
	Operations []patchOp `json:"Operations"`
}

// scimError is a refusal with the status and scimType of the SCIM error response.
type scimError struct {
	status   int
	scimType string
	detail   string
}

func (e *scimError) Error() string { return e.detail }

func invalidValue(detail string) error {
	return &scimError{status: 400, scimType: "invalidValue", detail: detail}
}

func invalidSyntax(detail string) error {
	return &scimError{status: 400, scimType: "invalidSyntax", detail: detail}
}

// opKind is add, replace or remove; another name is invalidSyntax.
func opKind(op string) (string, error) {
	k := strings.ToLower(op)
	if k != "add" && k != "replace" && k != "remove" {
		return "", invalidSyntax("The PATCH operation " + op + " is not add, replace or remove.")
	}
	return k, nil
}

// userState is the part of a user that SCIM writes, which the operations of a PATCH change.
type userState struct {
	UserName, ExternalID, Email, DisplayName string
	Active                                   bool
	// given and family are the parts of name a PATCH sent; nameSet says it set the display name itself.
	given, family string
	nameSet       bool
}

func stateOf(u principal.SCIMUserRecord) userState {
	return userState{UserName: u.Name, ExternalID: u.ExternalID, Email: u.Email, DisplayName: u.DisplayName, Active: u.Active}
}

// applyUserPatch applies the operations to st.
func applyUserPatch(st *userState, ops []patchOp) error {
	for _, op := range ops {
		k, err := opKind(op.Op)
		if err != nil {
			return err
		}
		if op.Path == "" {
			var attrs map[string]json.RawMessage
			if json.Unmarshal(op.Value, &attrs) != nil {
				return invalidSyntax("An operation without a path needs an object of attributes as its value.")
			}
			for _, key := range slices.Sorted(maps.Keys(attrs)) {
				if err := applyUserAttr(st, key, attrs[key], k == "remove"); err != nil {
					return err
				}
			}
			continue
		}
		if err := applyUserAttr(st, op.Path, op.Value, k == "remove"); err != nil {
			return err
		}
	}
	if !st.nameSet && (st.given != "" || st.family != "") {
		st.DisplayName = strings.TrimSpace(st.given + " " + st.family)
	}
	return nil
}

// stringValue reads a string value; remove clears it.
func stringValue(path string, raw json.RawMessage, remove bool) (string, error) {
	if remove {
		return "", nil
	}
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return "", invalidValue("The value of " + path + " is not a string.")
	}
	return s, nil
}

// applyUserAttr applies one attribute of a user, by its path.
func applyUserAttr(st *userState, path string, raw json.RawMessage, remove bool) error {
	p := strings.ToLower(strings.TrimSpace(path))
	var err error
	switch {
	case p == "username":
		if remove {
			return invalidValue("userName is required and cannot be removed.")
		}
		st.UserName, err = stringValue(path, raw, false)
	case p == "externalid":
		st.ExternalID, err = stringValue(path, raw, remove)
	case p == "displayname", p == "name.formatted":
		st.DisplayName, err = stringValue(path, raw, remove)
		st.nameSet = true
	case p == "name.givenname":
		st.given, err = stringValue(path, raw, remove)
	case p == "name.familyname":
		st.family, err = stringValue(path, raw, remove)
	case p == "name":
		err = applyName(st, raw, remove)
	case p == "active":
		err = applyActive(st, raw, remove)
	case p == "emails":
		err = applyEmails(st, raw, remove)
	case strings.HasPrefix(p, "emails[") && strings.HasSuffix(p, "].value"):
		st.Email, err = stringValue(path, raw, remove)
	}
	return err
}

func applyName(st *userState, raw json.RawMessage, remove bool) error {
	if remove {
		st.DisplayName, st.nameSet = "", true
		return nil
	}
	var n Name
	if json.Unmarshal(raw, &n) != nil {
		return invalidValue("The value of name is not an object.")
	}
	if n.Formatted != "" {
		st.DisplayName, st.nameSet = n.Formatted, true
		return nil
	}
	st.given, st.family = n.GivenName, n.FamilyName
	return nil
}

func applyActive(st *userState, raw json.RawMessage, remove bool) error {
	if remove {
		return invalidValue("active cannot be removed.")
	}
	b, ok := boolValue(raw)
	if !ok {
		return invalidValue("The value of active is not a boolean.")
	}
	st.Active = b
	return nil
}

func applyEmails(st *userState, raw json.RawMessage, remove bool) error {
	if remove {
		st.Email = ""
		return nil
	}
	var es []Email
	if json.Unmarshal(raw, &es) != nil {
		var one Email
		if json.Unmarshal(raw, &one) != nil {
			return invalidValue("The value of emails is not a list of e-mail addresses.")
		}
		es = []Email{one}
	}
	st.Email = primaryEmail(es)
	return nil
}

// groupPatch is what a PATCH of a group changes.
type groupPatch struct {
	Name, ExternalID *string
	Members          principal.SCIMMembers
}

// add and remove change the members one by one, or the replacing list once one is set.
func (g *groupPatch) add(ids []string) {
	if g.Members.Replace != nil {
		for _, id := range ids {
			if !slices.Contains(*g.Members.Replace, id) {
				*g.Members.Replace = append(*g.Members.Replace, id)
			}
		}
		return
	}
	g.Members.Add = append(g.Members.Add, ids...)
}

func (g *groupPatch) remove(ids []string) {
	if g.Members.Replace != nil {
		*g.Members.Replace = slices.DeleteFunc(*g.Members.Replace, func(id string) bool { return slices.Contains(ids, id) })
		return
	}
	g.Members.Remove = append(g.Members.Remove, ids...)
}

func (g *groupPatch) replace(ids []string) {
	cp := slices.Clone(ids)
	g.Members.Replace, g.Members.Add, g.Members.Remove = &cp, nil, nil
}

// applyGroupPatch reads the operations of a group's PATCH.
func applyGroupPatch(ops []patchOp) (groupPatch, error) {
	var g groupPatch
	for _, op := range ops {
		k, err := opKind(op.Op)
		if err != nil {
			return groupPatch{}, err
		}
		if op.Path == "" {
			var attrs map[string]json.RawMessage
			if json.Unmarshal(op.Value, &attrs) != nil {
				return groupPatch{}, invalidSyntax("An operation without a path needs an object of attributes as its value.")
			}
			for _, key := range slices.Sorted(maps.Keys(attrs)) {
				if err := applyGroupAttr(&g, k, key, attrs[key]); err != nil {
					return groupPatch{}, err
				}
			}
			continue
		}
		if err := applyGroupAttr(&g, k, op.Path, op.Value); err != nil {
			return groupPatch{}, err
		}
	}
	return g, nil
}

// applyGroupAttr applies one attribute of a group; an attribute Quader does not keep is ignored.
func applyGroupAttr(g *groupPatch, kind, path string, raw json.RawMessage) error {
	if id, ok := memberPathValue(path); ok {
		if kind != "remove" {
			return invalidValue("A member filter in a path is accepted to remove that member only.")
		}
		g.remove([]string{id})
		return nil
	}
	switch strings.ToLower(strings.TrimSpace(path)) {
	case "members":
		return applyMembers(g, kind, raw)
	case "displayname":
		if kind == "remove" {
			return invalidValue("displayName is required and cannot be removed.")
		}
		s, err := stringValue(path, raw, false)
		g.Name = &s
		return err
	case "externalid":
		s, err := stringValue(path, raw, kind == "remove")
		g.ExternalID = &s
		return err
	}
	return nil
}

func applyMembers(g *groupPatch, kind string, raw json.RawMessage) error {
	var refs []Ref
	if len(raw) > 0 && string(raw) != "null" && json.Unmarshal(raw, &refs) != nil {
		var one Ref
		if json.Unmarshal(raw, &one) != nil {
			return invalidValue("The value of members is not a list of members.")
		}
		refs = []Ref{one}
	}
	ids := memberIDs(refs)
	switch {
	case kind == "add":
		g.add(ids)
	case kind == "replace":
		g.replace(ids)
	case len(ids) == 0: // remove without a value removes every member
		g.replace(nil)
	default:
		g.remove(ids)
	}
	return nil
}
