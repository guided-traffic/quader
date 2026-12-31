package main

import (
	"fmt"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"
)

// operation is one operation of the management API.
type operation struct {
	method, path, summary, permission string
}

// apiPage is the page of every operation of api/openapi.yaml, by its tag in the order of the document's tags.
func apiPage(raw []byte) ([]byte, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(raw, &root); err != nil {
		return nil, err
	}
	if len(root.Content) != 1 {
		return nil, fmt.Errorf("no document")
	}
	var spec struct {
		Tags []struct {
			Name        string `yaml:"name"`
			Description string `yaml:"description"`
		} `yaml:"tags"`
	}
	if err := root.Content[0].Decode(&spec); err != nil {
		return nil, err
	}
	paths := mapValue(root.Content[0], "paths")
	if paths == nil {
		return nil, fmt.Errorf("no paths")
	}
	byTag := map[string][]operation{}
	for i := 0; i+1 < len(paths.Content); i += 2 {
		path, item := paths.Content[i].Value, paths.Content[i+1]
		for j := 0; j+1 < len(item.Content); j += 2 {
			method := item.Content[j].Value
			if !isMethod(method) {
				continue
			}
			var op struct {
				Summary    string         `yaml:"summary"`
				Tags       []string       `yaml:"tags"`
				Permission map[string]any `yaml:"x-quader-permission"`
				RecentAuth bool           `yaml:"x-quader-recent-auth"`
			}
			if err := item.Content[j+1].Decode(&op); err != nil {
				return nil, fmt.Errorf("%s %s: %w", method, path, err)
			}
			if len(op.Tags) == 0 {
				return nil, fmt.Errorf("%s %s has no tag", method, path)
			}
			perm, err := permissionText(op.Permission)
			if err != nil {
				return nil, fmt.Errorf("%s %s: x-quader-permission: %w", method, path, err)
			}
			if op.RecentAuth {
				perm += "; a recent sign-in"
			}
			byTag[op.Tags[0]] = append(byTag[op.Tags[0]], operation{strings.ToUpper(method), path, op.Summary, perm})
		}
	}

	d := newDoc("Management API",
		"Every operation of the management API of this version, by area, with the permission a caller needs.")
	d.para("The paths are below `/api/v1/`, the raw transfer of files below `/files/`. The OpenAPI document itself is served at `/api/v1/openapi.yaml` and `/api/v1/openapi.json` " +
		"without sign-in; an error is `application/problem+json` with a code of [Error codes](error-codes.md). The package protocols of the " +
		"formats are not part of this API. The search text of a list (`q`) holds at most 256 characters; a longer one is refused. A JSON body holds at most 100,000 values, members and elements together, or as many as the lists of its operation may hold where that is more.")
	d.table([]string{"Permission", "Who may call"}, [][]string{
		{"Anyone", "Every caller, also without a credential"},
		{"Signed in", "Every caller with a valid credential"},
		{"A capability, such as `settings:read`", "A holder of the capability through a role or a permission policy ([Permissions](../administer/permissions.md))"},
		{"… or Owner, … or Reader", "Also a member of the project the request names with at least that role"},
		{"An action on the repository, such as `read`", "A caller allowed that action on the repository, such as a project member through their role"},
		{"Administrator", "An administrator of the installation"},
		{"Bastion", "A registered Bastion with its token"},
		{"a recent sign-in", "A caller with a session must have signed in recently; a token is not asked"},
	})
	seen := map[string]bool{}
	for _, t := range spec.Tags {
		ops := byTag[t.Name]
		seen[t.Name] = true
		if len(ops) == 0 {
			continue
		}
		d.heading(code(t.Name))
		if t.Description != "" {
			d.para(cell(t.Description))
		}
		d.open(count(len(ops), "operation", "operations"))
		rows := make([][]string, 0, len(ops))
		for _, op := range ops {
			rows = append(rows, []string{cell(op.summary), code(op.method) + " " + code(op.path), cell(op.permission)})
		}
		d.table([]string{"Summary", "Operation", "Permission"}, rows)
		d.close()
	}
	var unknown []string
	for tag := range byTag {
		if !seen[tag] {
			unknown = append(unknown, tag)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return nil, fmt.Errorf("operations name tags the document does not list: %s", strings.Join(unknown, ", "))
	}
	return d.done("`api/openapi.yaml`"), nil
}

func mapValue(m *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

func isMethod(s string) bool {
	switch s {
	case "get", "put", "post", "delete", "patch", "head", "options", "trace":
		return true
	}
	return false
}

// permissionText is the declaration x-quader-permission in words. A form this function does not know is an error, so a new form
// is described before the page is written.
func permissionText(p map[string]any) (string, error) {
	keys := make([]string, 0, len(p))
	for k := range p {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	shape := strings.Join(keys, ",")
	s := func(k string) string { return fmt.Sprint(p[k]) }
	switch shape {
	case "public":
		return "Anyone", nil
	case "authenticated":
		return "Signed in", nil
	case "authenticated,publicSwitch":
		return "Signed in; anyone while `" + s("publicSwitch") + "` is on", nil
	case "role":
		if s("role") == "admin" {
			return "Administrator", nil
		}
		return "The role `" + s("role") + "`", nil
	case "permission":
		return "`" + s("permission") + "`", nil
	case "permission,project,projectRole", "permission,projectRole":
		role, err := projectRole(s("projectRole"))
		if err != nil {
			return "", err
		}
		where := "the project"
		if shape == "permission,projectRole" {
			where = "a project"
		}
		return "`" + s("permission") + "`, or " + role + " of " + where, nil
	case "delegatedManager,permission,project,projectRole":
		role, err := projectRole(s("projectRole"))
		if err != nil {
			return "", err
		}
		managed := "a manager of the policy"
		if s("delegatedManager") == "any" {
			managed = "a manager of one of its policies"
		}
		return "`" + s("permission") + "`, or " + role + " of the project, or " + managed, nil
	case "ciDelegation,permission":
		return "`" + s("permission") + "`, or the delegate of the CI delegation", nil
	case "action,project,repository", "action,path,project,repository", "action,package,project,repository":
		return "`" + s("action") + "` on the repository", nil
	case "bastion":
		return "Bastion", nil
	}
	return "", fmt.Errorf("the form {%s} is not described", shape)
}

func projectRole(r string) (string, error) {
	switch r {
	case "reader":
		return "Reader", nil
	case "maintainer":
		return "Maintainer or Owner", nil
	case "owner":
		return "Owner", nil
	}
	return "", fmt.Errorf("the project role %q is not described", r)
}
