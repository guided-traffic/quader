package maven

import (
	"context"
	"encoding/json"
	"io"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/maven/jar"
	"github.com/guided-traffic/quader/internal/formats/maven/pom"
	"github.com/guided-traffic/quader/internal/formats/maven/rows"
	"github.com/guided-traffic/quader/internal/formats/maven2/layout"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// facts is what a version keeps of its POM and its main JAR (R-MVN-007, R-MVN-023), the version's attributes (rows.Facts, whose JSON
// the data port's extractors read too).
type facts = rows.Facts

// jarFacts is what the upload or the fill of a main JAR read of it: the goal prefix of its plugin descriptor `META-INF/maven/plugin.xml`
// (Q-MVN-12) and the Java line its classes need (Q-MVN-20), each "" where the JAR names none, the annotation processors it names, whether it is
// an archetype's (R-MVN-4900), and the number of its snapshot build.
type jarFacts struct {
	prefix, name string
	java         string
	processors   []string
	archetype    bool
	build        int
}

// isArchetype reports the mark of a JAR read; nil is a file that is no main JAR, or a JAR that names nothing.
func (j *jarFacts) isArchetype() bool { return j != nil && j.archetype }

// maxPrefixBytes bounds a goal prefix a group's document takes.
const maxPrefixBytes = 128

// readJAR reads a main JAR's plugin prefix, its Java line, its annotation processors and an archetype's descriptor within jar.Limits of lim
// (R-MVN-010, R-MVN-023, R-MVN-4900). A JAR the zip reader refuses, one past these bounds (Q-MVN-27750), and one with neither a descriptor naming a prefix of
// 1 to 128 letters, digits and `._-` nor a class file nor an annotation processor nor an archetype's descriptor name nothing, and neither
// does one that is not read within the deadline of lim: the JAR is stored as it is, only its facts are not taken. The error is the memory
// guard's alone, which says nothing of the JAR.
func readJAR(ctx context.Context, sp formats.Spooled, build int, lim untrusted.Limits) (*jarFacts, error) {
	ra, err := sp.ReaderAt()
	if err != nil {
		return nil, nil //nolint:nilerr // the commit reads the same spool and reports its failure
	}
	lim = jar.Limits(lim)
	ctx, cancel := lim.Context(ctx)
	defer cancel()
	j, err := jar.Open(ctx, ra, sp.Size(), lim)
	if untrusted.NoRoom(err) {
		return nil, err
	}
	if err != nil {
		return nil, nil //nolint:nilerr // a JAR that does not read names nothing
	}
	defer j.Close()
	out := jarFacts{build: build, archetype: j.Archetype(), processors: j.Processors()}
	if p, ok, err := j.Plugin(); err == nil && ok && p.GoalPrefix != "" && len(p.GoalPrefix) <= maxPrefixBytes && prefixBytes(p.GoalPrefix) {
		out.prefix = p.GoalPrefix
		if documentText(p.Name) {
			out.name = p.Name
		}
	}
	if cv, ok, err := j.ClassVersion(); err == nil && ok && cv.Line() >= 1 {
		out.java = strconv.Itoa(cv.Line())
	}
	if err := untrusted.Ended(ctx); untrusted.NoRoom(err) {
		return nil, err
	} else if err != nil {
		return nil, nil //nolint:nilerr // what an interrupted read found is not the whole of it
	}
	if out.prefix == "" && out.java == "" && len(out.processors) == 0 && !out.archetype {
		return nil, nil
	}
	return &out, nil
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

// withPOM is the attributes of a version whose lead a POM becomes: the POM's facts, with the facts of the main JAR the version holds
// already.
func withPOM(pomFacts []byte, held json.RawMessage) (json.RawMessage, error) {
	var fx, old facts
	if err := json.Unmarshal(pomFacts, &fx); err != nil {
		return nil, err
	}
	if len(held) > 0 && json.Unmarshal(held, &old) == nil {
		fx.GoalPrefix, fx.PluginName, fx.PluginBuild = old.GoalPrefix, old.PluginName, old.PluginBuild
		fx.Java, fx.JavaBuild = old.Java, old.JavaBuild
		fx.Processors, fx.ProcessorsBuild = old.Processors, old.ProcessorsBuild
	}
	return json.Marshal(fx)
}

// withJAR is the attributes of a version a main JAR joins: what the version holds, with the JAR's plugin prefix and Java line, each where
// the JAR names it and its build is not older than the one the version's fact came from, and with its annotation processors, or none of
// them, where its build is not older; changed is false when nothing changes.
func withJAR(held json.RawMessage, j *jarFacts) (json.RawMessage, bool, error) {
	var fx facts
	if len(held) > 0 {
		if err := json.Unmarshal(held, &fx); err != nil {
			return nil, false, err
		}
	}
	changed := false
	if j.prefix != "" && (fx.GoalPrefix == "" || j.build >= fx.PluginBuild) {
		fx.GoalPrefix, fx.PluginName, fx.PluginBuild, changed = j.prefix, j.name, j.build, true
	}
	if j.java != "" && (fx.Java == "" || j.build >= fx.JavaBuild) {
		fx.Java, fx.JavaBuild, changed = j.java, j.build, true
	}
	if takeProcessors(&fx, j.processors, j.build) {
		changed = true
	}
	if !changed {
		return nil, false, nil
	}
	b, err := json.Marshal(fx)
	return b, err == nil, err
}

// takeProcessors gives fx, its Java line merged already, the annotation processors of a main JAR of the snapshot build, or none of them,
// unless fx was read of a newer build's JAR; false when nothing changes.
func takeProcessors(fx *facts, processors []string, build int) bool {
	if len(fx.Processors) == 0 && len(processors) == 0 || build < max(fx.ProcessorsBuild, fx.JavaBuild) {
		return false
	}
	if fx.Processors, fx.ProcessorsBuild = processors, build; len(processors) == 0 {
		fx.ProcessorsBuild = 0
	}
	return true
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
	if err := checkCoordinates(p, f); err != nil {
		return nil, err
	}
	return json.Marshal(factsOf(p, f.Build.Number))
}

// checkCoordinates holds the coordinates of a POM read to those of the path of the file f (checkPOM).
func checkCoordinates(p *pom.Project, f layout.File) error {
	c, err := p.Coordinates()
	if err != nil {
		return refusal(err)
	}
	if c != f.Coordinates {
		return errs.E(errs.Conflict, errs.CodePOMCoordinates,
			"The POM names "+c.GroupID+":"+c.ArtifactID+":"+c.Version+"; its path is "+f.GroupID+":"+f.ArtifactID+":"+f.Version+".",
			errs.WithExtension("pom", c.GroupID+":"+c.ArtifactID+":"+c.Version),
			errs.WithExtension("path", f.GroupID+":"+f.ArtifactID+":"+f.Version))
	}
	return nil
}

// factsOf is what the version keeps of a POM read and checked. A dependency's coordinates are kept with the POM's own properties applied
// (`${project.version}`), as written where they do not resolve from the POM alone (a parent's property).
func factsOf(p *pom.Project, build int) facts {
	fx := facts{Packaging: p.Packaging, Name: p.Name, Description: p.Description, URL: p.URL, Build: build}
	if fx.Packaging == "" {
		fx.Packaging = "jar" // Maven's default packaging
	}
	if p.Parent != nil {
		fx.Parent = &rows.Coordinates{GroupID: p.Parent.GroupID, ArtifactID: p.Parent.ArtifactID, Version: p.Parent.Version}
	}
	for _, l := range p.Licenses {
		fx.Licenses = append(fx.Licenses, rows.License(l))
	}
	if s := p.SCM; s != nil {
		fx.SCM = &rows.SCM{Connection: s.Connection, DeveloperConnection: s.DeveloperConnection, URL: s.URL, Tag: s.Tag}
	}
	for _, d := range p.Dependencies {
		d.GroupID, d.ArtifactID, d.Version = applied(p, d.GroupID), applied(p, d.ArtifactID), applied(p, d.Version)
		fx.Dependencies = append(fx.Dependencies, rows.Dependency(d))
	}
	if r := p.Relocation; r != nil {
		fx.Relocation = &rows.Relocation{GroupID: r.GroupID, ArtifactID: r.ArtifactID, Version: r.Version, Message: r.Message}
	}
	return fx
}

// applied is s with the POM's properties applied, s itself where it names none or one the POM alone does not resolve.
func applied(p *pom.Project, s string) string {
	if !strings.Contains(s, "${") {
		return s
	}
	if r, err := p.Resolve(s); err == nil {
		return r
	}
	return s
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
	if err := untrusted.Ended(r.ctx); err != nil {
		return 0, err
	}
	return r.r.Read(b)
}
