package maven

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/maven/pom"
	"github.com/guided-traffic/quader/internal/formats/maven/rows"
	"github.com/guided-traffic/quader/internal/formats/maven2/layout"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// A remote's file is recorded as a local's is (R-MVN-014): its row in maven_files, its build's row for a snapshot build, its version with
// the POM as the lead. A fetched POM is read for the version's facts and never refused (R-MVN-007, Q-MVN-17): one that does not read is
// stored and served as fetched, its version without facts; one a deploy would refuse carries the property maven.unread, for which a copy of
// its version out of the remote is refused (storage.md Q-STOR-2210). A fetched main JAR is read for its plugin prefix and its Java as a deployed
// one is (R-MVN-023). The main JAR streams to the client that leads the fetch while it arrives and the hook reads the spooled whole
// before the engine's withheld tail (the last 64 KiB) goes out; a POM is held until the hook took it (Q-MVN-63).
//
//	upstream ─▶ spool ─┬─▶ leader's client: every byte of a main JAR but the last 64 KiB as it arrives
//	                   └─▶ end of the body: the .sha1, InspectFill (readJAR), the gate of its digest ─▶ the commit, then the tail

var (
	_ formats.FillInspector     = remoteAdapter{}
	_ formats.FillStreamer      = remoteAdapter{}
	_ formats.LeadFillInspector = remoteAdapter{}
)

// propUnread marks a remote's POM that a deploy at its path would refuse, with the deploy's code (formats.PropertyUnread).
const propUnread = "maven." + formats.PropertyUnread

// fillPOM is the payload of a POM's fill: the facts the version keeps (R-MVN-007), and the code of a deploy's refusal, "" for none.
type fillPOM struct {
	facts  []byte
	unread string
}

// fillJAR is the payload of a main JAR's fill: what it names of its plugin and its Java, nil for none.
type fillJAR struct{ jar *jarFacts }

// InspectsFill declares the hook for a version's POM and its main JAR; any other file is recorded from its path alone.
func (remoteAdapter) InspectsFill(p formats.Path) bool {
	_, ok := fillAt(p.Path)
	return ok
}

// StreamsFill: a main JAR may be hundreds of megabytes and its hook refuses nothing, so it reaches the client that leads the fetch while
// it arrives (Q-MVN-63). Its plugin prefix and Java are read from the spooled whole, a zip's central directory at its end naming its
// entries. A POM stays held: it is small, and a build reads it whole before it asks for anything else.
func (remoteAdapter) StreamsFill(p formats.Path) bool {
	lp, err := layout.Parse(p.Path)
	return err == nil && isMainJAR(lp)
}

// LeadsFill names the POM the lead file of the two the hook reads (Q-MVN-24): a virtual repository counts a remote member's version as
// cached by its POM, which every resolve reads, and not by a main JAR stored without it (R-MVN-016).
func (remoteAdapter) LeadsFill(p formats.Path) bool {
	lp, err := layout.Parse(p.Path)
	return err == nil && isPOM(lp)
}

// fillAt reads a path of the layout that is a version's POM or its main JAR; ok is false for anything else.
func fillAt(p string) (layout.Path, bool) {
	lp, err := layout.Parse(p)
	return lp, err == nil && (isPOM(lp) || isMainJAR(lp))
}

// InspectFill reads a fetched POM for its facts, and a fetched main JAR for its plugin prefix and Java, within the format's bounds. It
// refuses nothing: a POM the reader does not take yields the facts of its build alone, a JAR it does not take none. A POM a deploy would
// refuse, unread or of other coordinates than its path's (checkCoordinates), or not read within the reader's deadline, carries the code. A
// failure of the spool fails the fill.
func (a remoteAdapter) InspectFill(ctx context.Context, _ formats.RemoteContext, p formats.Path, sp formats.Spooled) (*formats.Inspection, error) {
	lp, ok := fillAt(p.Path)
	switch {
	case !ok:
		return nil, nil
	case isMainJAR(lp):
		j := readJAR(ctx, sp, lp.File.Build.Number, a.f.limits())
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return &formats.Inspection{Package: lp.File.Package(), Version: lp.File.Version, Properties: properties(lp.File), Payload: &fillJAR{jar: j}}, nil
	}
	file := lp.File
	fx := facts{Build: file.Build.Number}
	r, err := sp.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	lim := a.f.limits()
	rctx, cancel := lim.Context(ctx)
	defer cancel()
	project, err := pom.Read(readerCtx{rctx, r}, lim)
	if err == nil {
		fx = factsOf(project, file.Build.Number)
		err = checkCoordinates(project, file)
	}
	var unread string
	switch {
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case errors.Is(err, context.DeadlineExceeded):
		unread = errs.CodeInvalidPOM
	case err != nil:
		var ok bool
		if unread, ok = untrusted.UnreadCode(refusal(err)); !ok {
			return nil, err
		}
	}
	b, err := json.Marshal(fx)
	if err != nil {
		return nil, err
	}
	return &formats.Inspection{Package: file.Package(), Version: file.Version, Properties: properties(file), Payload: &fillPOM{facts: b, unread: unread}}, nil
}

// commitFill records a file a remote stored (R-MVN-014), so that the documents, the screens and the cleanup rules see a remote's versions
// as a local's: the version with its first stored file, the POM its lead with its facts when it is the newest build's (R-MVN-008), a main
// JAR's facts, the rows of the runtime and the dependencies (R-MVN-023), the file's properties and row, its build's row, and the
// package's revision. A remote claims nothing and records no publish: a fill is no
// deploy. A document and a checksum file the engine stores are none of the format's rows.
func (f *Format) commitFill(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	lp, ok := fileOf(c.Path.Path)
	if !ok {
		return nil
	}
	st, err := portOf(c.Data)
	if err != nil {
		return err
	}
	file, up := lp.File, &upload{file: lp}
	props := properties(file)
	if c.Inspection != nil {
		switch fp := c.Inspection.Payload.(type) {
		case *fillPOM:
			up.facts = fp.facts
			if fp.unread != "" {
				props[propUnread] = fp.unread
			}
		case *fillJAR:
			up.jar = fp.jar
		}
	}
	if isPOM(lp) && up.facts == nil {
		if up.facts, err = json.Marshal(facts{Build: file.Build.Number}); err != nil {
			return err
		}
	}
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, file.Package(), file.Package())
	if err != nil {
		return err
	}
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	if i := slices.IndexFunc(live, func(r formats.VersionRow) bool { return r.Version == file.Version }); i >= 0 {
		err = joinLive(ctx, tx, st, c, &live[i], up)
	} else {
		err = newVersion(ctx, tx, st, c, pkg, up)
	}
	if err != nil {
		return err
	}
	if _, _, err := c.Packages.BumpRevision(ctx, pkg); err != nil {
		return err
	}
	if err := c.Packages.SetProperties(ctx, c.Item, props); err != nil {
		return err
	}
	ext := file.Extension
	if lp.Signature {
		ext += ".asc"
	}
	row := rows.File{
		RepoID: c.Repo.ID, Path: lp.String(), GroupID: file.GroupID, ArtifactID: file.ArtifactID, Version: file.Version,
		BuildNumber: file.Build.Number, BuildTime: file.Build.Time, Classifier: file.Classifier, Extension: ext, SHA256: sum32(c.Digests.SHA256),
		Archetype: up.jar.isArchetype(),
	}
	if err := st.PutFile(ctx, tx, row); err != nil {
		return err
	}
	if file.Build.IsZero() {
		return nil
	}
	return st.PutBuild(ctx, tx, rows.Build{
		RepoID: c.Repo.ID, GroupID: file.GroupID, ArtifactID: file.ArtifactID, Version: file.Version,
		Number: file.Build.Number, Time: file.Build.Time, Uploader: c.Actor,
	})
}
