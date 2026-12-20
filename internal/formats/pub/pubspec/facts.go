package pubspec

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
)

// The facts of a version that the package screens, the search and the dependencies read (formats/pub.md R-PUB-021, R-PUB-026): read from
// the pubspec as the listing carries it (Pubspec.JSON), so that a local's publish, a remote's fill and the task describe read one text
// alike. A member of another type than pub reads is left out; the reader never fails.
//
//	description, homepage, repository, issue_tracker, documentation   strings
//	topics                                                             strings
//	environment.sdk, environment.flutter                               constraints as written
//	dependencies, dev_dependencies                                     name ─▶ one of the four kinds of source:
//	  foo:                     hosted, no constraint (pub's any)
//	  foo: ^1.0.0              hosted, the constraint
//	  foo: {version: ^1.0.0}   hosted, the constraint
//	  foo: {hosted: <url>, version: …} or {hosted: {name, url}}   hosted on another repository
//	  foo: {git: <url>} or {git: {url, ref, path}}                git
//	  foo: {path: ../foo}      path
//	  foo: {sdk: flutter}      sdk

// The sources of a dependency (pub's dependency kinds).
const (
	SourceHosted = "hosted"
	SourceGit    = "git"
	SourcePath   = "path"
	SourceSDK    = "sdk"
	// SourceOther is a member of a form pub does not read (a list, a number): the client refuses the pubspec rather than resolve it.
	SourceOther = "other"
)

// Dependency is one member of dependencies or dev_dependencies.
type Dependency struct {
	// Name is the package's name as written.
	Name string
	// Source is one of SourceHosted, SourceGit, SourcePath, SourceSDK and SourceOther.
	Source string
	// Constraint is the version constraint as written, "" where the member names none (pub reads it as any).
	Constraint string
	// Hosted is the URL of another hosted repository, "" for the repository the client resolves against.
	Hosted string
	// URL, Ref and Path are a git dependency's repository, reference and path in it; Path alone is a path dependency's directory.
	URL, Ref, Path string
	// SDK is the SDK an sdk dependency names (flutter).
	SDK string
}

// Default reports a dependency on the repository the client resolves against: hosted, without a hosted URL of its own. Only such a
// dependency names a package of the repository; the others are shown and matched to none (R-PUB-021).
func (d Dependency) Default() bool { return d.Source == SourceHosted && d.Hosted == "" }

// Facts is what the screens and the dependencies read of a pubspec.
type Facts struct {
	Description, Homepage, Repository, IssueTracker, Documentation string
	Topics                                                         []string
	SDK, Flutter                                                   string
	// Dependencies and DevDependencies are the members of dependencies and dev_dependencies, in the document's order.
	Dependencies, DevDependencies []Dependency
}

// ReadFacts reads the facts of a pubspec as the listing carries it. A text that is no JSON object reads as no facts.
func ReadFacts(raw []byte) Facts {
	top, ok := members(raw)
	if !ok {
		return Facts{}
	}
	var f Facts
	for _, m := range top {
		switch m.key {
		case "description":
			f.Description = stringOf(m.value)
		case "homepage":
			f.Homepage = stringOf(m.value)
		case "repository":
			f.Repository = stringOf(m.value)
		case "issue_tracker":
			f.IssueTracker = stringOf(m.value)
		case "documentation":
			f.Documentation = stringOf(m.value)
		case "topics":
			f.Topics = stringsOf(m.value)
		case "environment":
			env, _ := members(m.value)
			for _, e := range env {
				switch e.key {
				case "sdk":
					f.SDK = stringOf(e.value)
				case "flutter":
					f.Flutter = stringOf(e.value)
				}
			}
		case "dependencies":
			f.Dependencies = dependenciesOf(m.value)
		case "dev_dependencies":
			f.DevDependencies = dependenciesOf(m.value)
		}
	}
	return f
}

// dependenciesOf reads a map of dependencies in its order.
func dependenciesOf(raw json.RawMessage) []Dependency {
	ms, ok := members(raw)
	if !ok {
		return nil
	}
	out := make([]Dependency, 0, len(ms))
	for _, m := range ms {
		out = append(out, dependencyOf(m.key, m.value))
	}
	return out
}

// dependencyOf reads one dependency: a string is a hosted constraint, null names none, a map names its source, anything else is of no
// source pub reads.
func dependencyOf(name string, raw json.RawMessage) Dependency {
	d := Dependency{Name: name, Source: SourceHosted}
	if s, ok := stringValue(raw); ok {
		d.Constraint = s
		return d
	}
	ms, ok := members(raw)
	if !ok {
		if t := bytes.TrimSpace(raw); !bytes.Equal(t, []byte("null")) {
			d.Source = SourceOther
		}
		return d
	}
	for _, m := range ms {
		switch m.key {
		case "version":
			d.Constraint = stringOf(m.value)
		case "hosted":
			d.Hosted = hostedURL(m.value)
		case "git":
			d.Source = SourceGit
			if s, ok := stringValue(m.value); ok {
				d.URL = s
				continue
			}
			git, _ := members(m.value)
			for _, g := range git {
				switch g.key {
				case "url":
					d.URL = stringOf(g.value)
				case "ref":
					d.Ref = stringOf(g.value)
				case "path":
					d.Path = stringOf(g.value)
				}
			}
		case "path":
			d.Source, d.Path = SourcePath, stringOf(m.value)
		case "sdk":
			d.Source, d.SDK = SourceSDK, stringOf(m.value)
		}
	}
	if d.Source != SourceHosted {
		d.Hosted = ""
	}
	return d
}

// hostedURL is the URL of a hosted member: the string, or the url of the older map form {name, url}; a hosted member that names no URL
// names the repository the client resolves against.
func hostedURL(raw json.RawMessage) string {
	if s, ok := stringValue(raw); ok {
		return s
	}
	ms, _ := members(raw)
	for _, m := range ms {
		if m.key == "url" {
			return stringOf(m.value)
		}
	}
	return ""
}

// member is one member of a JSON object.
type member struct {
	key   string
	value json.RawMessage
}

// members reads a JSON object's members in their order; ok is false for a text that is no object.
func members(raw json.RawMessage) ([]member, bool) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || raw[0] != '{' {
		return nil, false
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	if _, err := dec.Token(); err != nil {
		return nil, false
	}
	var out []member
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return nil, false
		}
		key, ok := t.(string)
		if !ok {
			return nil, false
		}
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return nil, false
		}
		out = append(out, member{key: key, value: v})
	}
	if _, err := dec.Token(); err != nil && err != io.EOF {
		return nil, false
	}
	return out, true
}

// stringValue reads a JSON string; ok is false for any other value.
func stringValue(raw json.RawMessage) (string, bool) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || raw[0] != '"' {
		return "", false
	}
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return "", false
	}
	return s, true
}

// stringOf is a JSON string's value without the white space around it, "" for any other value.
func stringOf(raw json.RawMessage) string {
	s, _ := stringValue(raw)
	return strings.TrimSpace(s)
}

// stringsOf is the non-empty strings of a JSON array, nil for any other value.
func stringsOf(raw json.RawMessage) []string {
	var vs []json.RawMessage
	if json.Unmarshal(raw, &vs) != nil {
		return nil
	}
	var out []string
	for _, v := range vs {
		if s := stringOf(v); s != "" {
			out = append(out, s)
		}
	}
	return out
}
