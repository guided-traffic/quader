package maven

import (
	"context"
	"encoding/json"
	"io"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/maven/jar"
	"github.com/guided-traffic/quader/internal/formats/maven/layout"
	"github.com/guided-traffic/quader/internal/formats/maven/pom"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// facts is what a version keeps of its POM (R-MVN-007), the version's attributes: what the screens, the dependencies and the group's
// document read. A snapshot version keeps its newest build's POM, whose number Build holds.
type facts struct {
	Packaging    string       `json:"packaging,omitempty"`
	Name         string       `json:"name,omitempty"`
	Description  string       `json:"description,omitempty"`
	URL          string       `json:"url,omitempty"`
	Parent       *coordinates `json:"parent,omitempty"`
	Licenses     []license    `json:"licenses,omitempty"`
	SCM          *scm         `json:"scm,omitempty"`
	Dependencies []dependency `json:"dependencies,omitempty"`
	Relocation   *relocation  `json:"relocation,omitempty"`
	// Build is the number of the snapshot build whose POM these are; 0 for a release.
	Build int `json:"build,omitempty"`
	// GoalPrefix and PluginName are what the upload read of the main JAR's plugin descriptor (R-MVN-010, Q-MVN-12), PluginBuild the
	// number of the snapshot build whose JAR it was (0 for a release): the group's document names the prefix of its newest version.
	GoalPrefix  string `json:"goalPrefix,omitempty"`
	PluginName  string `json:"pluginName,omitempty"`
	PluginBuild int    `json:"pluginBuild,omitempty"`
}

// pluginFacts is what the upload of a main JAR read of its plugin descriptor `META-INF/maven/plugin.xml` (Q-MVN-12).
type pluginFacts struct {
	prefix, name string
	build        int
}

// maxPrefixBytes bounds a goal prefix a group's document takes.
const maxPrefixBytes = 128

// readPlugin reads the goal prefix of a main JAR's plugin descriptor within lim (R-MVN-010). A JAR the zip reader refuses, one past its
// bounds (H-3427) and one without a descriptor or with a prefix that is not 1 to 128 letters, digits and `._-` name no plugin: the JAR
// is stored as it is, only the prefix is not taken.
func readPlugin(ctx context.Context, sp formats.Spooled, build int, lim untrusted.Limits) *pluginFacts {
	ra, err := sp.ReaderAt()
	if err != nil {
		return nil
	}
	j, err := jar.Open(ctx, ra, sp.Size(), lim)
	if err != nil {
		return nil
	}
	p, ok, err := j.Plugin()
	if err != nil || !ok || p.GoalPrefix == "" || len(p.GoalPrefix) > maxPrefixBytes || !prefixBytes(p.GoalPrefix) {
		return nil
	}
	name := p.Name
	if !documentText(name) {
		name = ""
	}
	return &pluginFacts{prefix: p.GoalPrefix, name: name, build: build}
}

// prefixBytes reports whether a goal prefix is letters, digits and `._-` only, so that it stands in a document as it is.
func prefixBytes(s string) bool {
	for i := range len(s) {
		if !prefixByte(s[i]) {
			return false
		}
	}
	return true
}

func prefixByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == '-'
}

// withPOM is the attributes of a version whose lead a POM becomes: the POM's facts, with the plugin facts the version holds already.
func withPOM(pomFacts []byte, held json.RawMessage) (json.RawMessage, error) {
	var fx, old facts
	if err := json.Unmarshal(pomFacts, &fx); err != nil {
		return nil, err
	}
	if len(held) > 0 && json.Unmarshal(held, &old) == nil {
		fx.GoalPrefix, fx.PluginName, fx.PluginBuild = old.GoalPrefix, old.PluginName, old.PluginBuild
	}
	return json.Marshal(fx)
}

// withPlugin is the attributes of a version a main JAR with a plugin descriptor joins: what the version holds, with the JAR's plugin
// facts when its build is not older than the one the version names; changed is false when they stay.
func withPlugin(held json.RawMessage, p *pluginFacts) (json.RawMessage, bool, error) {
	var fx facts
	if len(held) > 0 {
		if err := json.Unmarshal(held, &fx); err != nil {
			return nil, false, err
		}
	}
	if fx.GoalPrefix != "" && p.build < fx.PluginBuild {
		return nil, false, nil
	}
	fx.GoalPrefix, fx.PluginName, fx.PluginBuild = p.prefix, p.name, p.build
	b, err := json.Marshal(fx)
	return b, err == nil, err
}

type coordinates struct {
	GroupID    string `json:"groupId"`
	ArtifactID string `json:"artifactId"`
	Version    string `json:"version"`
}

type license struct {
	Name string `json:"name,omitempty"`
	URL  string `json:"url,omitempty"`
}

type scm struct {
	Connection          string `json:"connection,omitempty"`
	DeveloperConnection string `json:"developerConnection,omitempty"`
	URL                 string `json:"url,omitempty"`
	Tag                 string `json:"tag,omitempty"`
}

type dependency struct {
	GroupID    string `json:"groupId"`
	ArtifactID string `json:"artifactId"`
	Version    string `json:"version,omitempty"`
	Type       string `json:"type,omitempty"`
	Classifier string `json:"classifier,omitempty"`
	Scope      string `json:"scope,omitempty"`
	Optional   bool   `json:"optional,omitempty"`
}

type relocation struct {
	GroupID    string `json:"groupId,omitempty"`
	ArtifactID string `json:"artifactId,omitempty"`
	Version    string `json:"version,omitempty"`
	Message    string `json:"message,omitempty"`
}

// checkPOM reads the POM of the file f within lim and holds its coordinates to the path's (R-MVN-007, Q-MVN-8): the POM's groupId
// (else its parent's), artifactId and version (else its parent's), each with the POM's properties applied, equal the path's; a snapshot
// build's POM names the snapshot version. A POM that does not read is 400 invalid_pom, another triple 409 pom_coordinates naming both.
// It returns the facts the version keeps.
func checkPOM(ctx context.Context, r io.Reader, f layout.File, lim untrusted.Limits) ([]byte, error) {
	ctx, cancel := lim.Context(ctx)
	defer cancel()
	p, err := pom.Read(readerCtx{ctx, r}, lim)
	if err != nil {
		return nil, refusal(err)
	}
	c, err := p.Coordinates()
	if err != nil {
		return nil, refusal(err)
	}
	if c != f.Coordinates {
		return nil, errs.E(errs.Conflict, errs.CodePOMCoordinates,
			"The POM names "+c.GroupID+":"+c.ArtifactID+":"+c.Version+"; its path is "+f.GroupID+":"+f.ArtifactID+":"+f.Version+".",
			errs.WithExtension("pom", c.GroupID+":"+c.ArtifactID+":"+c.Version),
			errs.WithExtension("path", f.GroupID+":"+f.ArtifactID+":"+f.Version))
	}
	return json.Marshal(factsOf(p, f.Build.Number))
}

// factsOf is what the version keeps of a POM read and checked.
func factsOf(p *pom.Project, build int) facts {
	fx := facts{Packaging: p.Packaging, Name: p.Name, Description: p.Description, URL: p.URL, Build: build}
	if fx.Packaging == "" {
		fx.Packaging = "jar" // Maven's default packaging
	}
	if p.Parent != nil {
		fx.Parent = &coordinates{p.Parent.GroupID, p.Parent.ArtifactID, p.Parent.Version}
	}
	for _, l := range p.Licenses {
		fx.Licenses = append(fx.Licenses, license(l))
	}
	if s := p.SCM; s != nil {
		fx.SCM = &scm{s.Connection, s.DeveloperConnection, s.URL, s.Tag}
	}
	for _, d := range p.Dependencies {
		fx.Dependencies = append(fx.Dependencies, dependency(d))
	}
	if r := p.Relocation; r != nil {
		fx.Relocation = &relocation{r.GroupID, r.ArtifactID, r.Version, r.Message}
	}
	return fx
}

// buildOf reads the build number a version's attributes name, 0 for none.
func buildOf(attrs json.RawMessage) int {
	var fx struct {
		Build int `json:"build"`
	}
	if len(attrs) == 0 || json.Unmarshal(attrs, &fx) != nil {
		return 0
	}
	return fx.Build
}

// readerCtx ends a read when the context of the POM's bounds ends.
type readerCtx struct {
	ctx context.Context
	r   io.Reader
}

func (r readerCtx) Read(b []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(b)
}
