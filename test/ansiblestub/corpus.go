package ansiblestub

import (
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/guided-traffic/quader/test/ansiblestub/ansiblegen"
)

// The corpus: collections and roles that the stub serves. Archives are generated on first use and kept; a version document needs
// the digest of its archive, so the first request for a version builds it.

// versionDef is one collection version.
type versionDef struct {
	version         string
	requiresAnsible string
	deps            map[string]string
	signed          bool
	// links are the symbolic links of the version's archive (ansiblegen.Spec.Links).
	links map[string]string
	// changelog gives the archive a changelogs/changelog.yaml of two releases (R-ANS-053) and a documentation fragment (R-ANS-063).
	changelog bool
	// seq orders the creation times: version n was created n days after the start of the corpus.
	seq int
}

// collectionDef is one collection with its versions in ascending semantic-version order. A value is never changed after the
// server holds it; AddVersion and DropVersion replace it.
type collectionDef struct {
	ns, name string
	versions []*versionDef
}

func (c *collectionDef) fullName() string { return c.ns + "." + c.name }

func (c *collectionDef) find(version string) *versionDef {
	for _, v := range c.versions {
		if v.version == version {
			return v
		}
	}
	return nil
}

// highest is the newest stable version, or the newest one when every version is a pre-release.
func (c *collectionDef) highest() *versionDef {
	var best *versionDef
	for _, v := range c.versions {
		if sv, err := parseSemver(v.version); err == nil && len(sv.pre) > 0 {
			continue
		}
		best = v // ascending order
	}
	if best == nil && len(c.versions) > 0 {
		best = c.versions[len(c.versions)-1]
	}
	return best
}

func (c *collectionDef) clone() *collectionDef {
	n := *c
	n.versions = append([]*versionDef(nil), c.versions...)
	return &n
}

// roleVersion is a tag of a role; Host is the name of the host its download_url points to (a Config host name field: "github" or
// "unlisted").
type roleVersion struct {
	name string
	site string
}

// roleDef is one role of the v1 API.
type roleDef struct {
	id                int
	owner, name       string
	user, repo        string
	branch, summaryTx string
	versions          []roleVersion
	// tags, downloads and readme are what the role's document and its content document name (R-ANS-056); a role without a readme has
	// a content document whose readme_html is empty.
	tags      []string
	downloads int
	readme    string
}

func (r *roleDef) find(tag string) (roleVersion, bool) {
	for _, v := range r.versions {
		if v.name == tag {
			return v, true
		}
	}
	return roleVersion{}, false
}

// corpusStart is the creation time of version 0.
var corpusStart = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func (v *versionDef) created() time.Time { return corpusStart.AddDate(0, 0, v.seq) }

// defaultCorpus builds the collections and roles of the stub. fillers adds that many one-version collections "filler.c0000" and on,
// to make the index longer than a page.
func defaultCorpus(fillers int) ([]*collectionDef, []*roleDef) {
	mk := func(ns, name string, versions ...*versionDef) *collectionDef {
		for i, v := range versions {
			v.seq = i
			if v.requiresAnsible == "" {
				v.requiresAnsible = ">=2.14.0"
			}
		}
		c := &collectionDef{ns: ns, name: name, versions: versions}
		sort.SliceStable(c.versions, func(i, j int) bool { return compareVersions(c.versions[i].version, c.versions[j].version) < 0 })
		return c
	}
	ver := func(v string) *versionDef { return &versionDef{version: v} }

	many := make([]*versionDef, 0, 250)
	for i := range 250 {
		many = append(many, ver(fmt.Sprintf("1.%d.0", i)))
	}
	cols := []*collectionDef{
		mk("acme", "base", ver("1.0.0"), ver("1.2.0")),
		mk("acme", "tools", ver("1.0.0"), ver("1.1.0"),
			&versionDef{version: "2.0.0", requiresAnsible: ">=2.15.0", deps: map[string]string{"acme.base": ">=1.0.0"}, changelog: true},
			ver("2.1.0-rc.1")),
		mk("acme", "signed", &versionDef{version: "1.0.0", signed: true}),
		mk("other", "stuff", ver("1.0.0")),
		mk("many", "versions", many...),
	}
	for i := range fillers {
		cols = append(cols, mk("filler", fmt.Sprintf("c%04d", i), ver("1.0.0")))
	}
	sort.Slice(cols, func(i, j int) bool { return cols[i].fullName() < cols[j].fullName() })

	roleVersions := func(site string, names ...string) []roleVersion {
		out := make([]roleVersion, 0, len(names))
		for _, n := range names {
			out = append(out, roleVersion{name: n, site: site})
		}
		return out
	}
	manyTags := make([]string, 0, 60)
	for i := range 60 {
		manyTags = append(manyTags, fmt.Sprintf("1.%d.0", i))
	}
	roles := []*roleDef{
		{
			id: 16, owner: "geerlingguy", name: "pip", user: "geerlingguy", repo: "ansible-role-pip", branch: "master",
			summaryTx: "Pip (Python package manager) for Linux.", versions: roleVersions(siteGitHub, "1.0.0", "1.1.0", "2.0.0"),
			tags: []string{"python", "pip", "development"}, downloads: 1234, readme: pipReadme,
		},
		// 0.9.0 points to a host that is no GitHub host: a remote must drop that version from its list.
		{
			id: 17, owner: "acme", name: "rolex", user: "acme", repo: "ansible-role-rolex", branch: "main",
			summaryTx: "A role with a version on an unlisted host.", versions: append(roleVersions(siteUnlisted, "0.9.0"), roleVersions(siteGitHub, "1.0.0")...),
		},
		{
			id: 18, owner: "many", name: "tags", user: "many", repo: "ansible-role-tags", branch: "main",
			summaryTx: "A role with 60 tags (two pages of versions).", versions: roleVersions(siteGitHub, manyTags...),
		},
	}
	return cols, roles
}

// pipReadme is the README the stub's role geerlingguy.pip has, as the Galaxy renders one: HTML with a heading, a table and a code block,
// and two things a sanitizer must remove (R-ANS-039).
const pipReadme = `<h1>Ansible Role: Pip</h1>
<p>An Ansible Role that installs <a href="https://pip.pypa.io/">Pip</a> on Linux.</p>
<h2>Role Variables</h2>
<table><thead><tr><th>Variable</th><th>Default</th></tr></thead><tbody><tr><td><code>pip_package</code></td><td><code>python3-pip</code></td></tr></tbody></table>
<pre><code class="language-yaml">- hosts: all
  roles:
    - geerlingguy.pip
</code></pre>
<script>alert("readme")</script><img src="x" onerror="alert(1)">
`

// archiveKey names a generated archive.
type archiveKey struct {
	ns, name, version string
	kind              archiveKind
}

// archiveKind says which archive of a version the stub builds: the original, a second one with another file (the digest modes), or
// the archive of another collection that declares itself as that other collection (the identity mode).
type archiveKind uint8

const (
	kindOriginal archiveKind = iota
	kindVariant
	kindSwapped
)

// archiveCache keeps the generated archives; a version's two archives (the original and the variant of the digest modes) are
// different files.
type archiveCache struct {
	mu    sync.Mutex
	items map[archiveKey]ansiblegen.Archive
	roles map[string][]byte
}

func (c *archiveCache) collection(def *collectionDef, v *versionDef, kind archiveKind) (ansiblegen.Archive, error) {
	key := archiveKey{def.ns, def.name, v.version, kind}
	c.mu.Lock()
	defer c.mu.Unlock()
	if a, ok := c.items[key]; ok {
		return a, nil
	}
	spec := ansiblegen.Spec{Namespace: def.ns, Name: def.name, Version: v.version, Dependencies: v.deps, RequiresAnsible: v.requiresAnsible, Links: v.links}
	if v.changelog {
		spec.Extra = map[string]string{
			"changelogs/changelog.yaml": "releases:\n  1.0.0:\n    changes:\n      release_summary: First release.\n" +
				"  " + v.version + ":\n    changes:\n      major_changes:\n      - Needs ansible-core 2.15.\n",
			"plugins/doc_fragments/conn.py": "class ModuleDocFragment:\n    DOCUMENTATION = '''\noptions:\n  url: {type: str}\n'''\n",
			// The roles the documentation lists (galaxy.go), whose argument specs the documentation does not carry; broker's are no YAML.
			"roles/webserver/meta/argument_specs.yml": "---\nargument_specs:\n  main:\n    short_description: Run a web server\n    options:\n" +
				"      listen_port:\n        type: int\n        default: 8080\n        description: The port the web server listens on.\n",
			"roles/broker/meta/argument_specs.yml": "argument_specs: [\n",
		}
	}
	switch kind {
	case kindVariant:
		spec.Extra = map[string]string{"variant.txt": "the second archive of this version\n"}
	case kindSwapped:
		// The archive declares another collection than the path names, with the version of the path.
		spec.Namespace, spec.Name = "swapped", "other"
	}
	a, err := ansiblegen.Collection(spec)
	if err != nil {
		return ansiblegen.Archive{}, err
	}
	if c.items == nil {
		c.items = map[archiveKey]ansiblegen.Archive{}
	}
	c.items[key] = a
	return a, nil
}

// BareRoleTag is the version of every role whose archive names no fact of it (ansiblegen.RoleSpec.Bare); the archives of the others name a
// licence, a minimum Ansible version, two platforms and an entry point.
const BareRoleTag = "1.0.0"

func (c *archiveCache) role(user, repo, tag string) ([]byte, error) {
	key := user + "/" + repo + "@" + tag
	c.mu.Lock()
	defer c.mu.Unlock()
	if b, ok := c.roles[key]; ok {
		return b, nil
	}
	b, err := ansiblegen.Role(ansiblegen.RoleSpec{User: user, Repo: repo, Tag: tag, Bare: tag == BareRoleTag})
	if err != nil {
		return nil, err
	}
	if c.roles == nil {
		c.roles = map[string][]byte{}
	}
	c.roles[key] = b
	return b, nil
}
