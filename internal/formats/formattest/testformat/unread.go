package testformat

import (
	"context"
	"encoding/json"
	"io"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// MarksUnread lets the remote store a tarball its reader refuses and mark it with the property tf.unread, as the formats do whose fills take
// what an upload refuses (formats.Descriptor.MarksUnread); the other fills are checked as before.
const MarksUnread Option = "marks-unread"

// The defects of that mark, each of which fails check 39 (Q-STOR-8750).
const (
	// RereadKeepsFacts lets the hook of a second read leave the attributes of the version as the first one wrote them.
	RereadKeepsFacts Defect = "reread-keeps-facts"
	// RereadDropsVersion lets the hook of a second read name another version than the file's, as a reader that parses a name anew may.
	RereadDropsVersion Defect = "reread-names-another-version"
	// MarkUndeclared writes the mark without the declaration, so that no job would read the file again.
	MarkUndeclared Defect = "mark-undeclared"
)

// UnreadBody are bytes the reader of a remote with [MarksUnread] stores and marks.
func UnreadBody() []byte { return []byte("no tarball") }

func (f Format) marksUnread() bool { return f.has(string(MarksUnread)) }

// inspectMarked reads a fetched tarball: the first bytes of a gzip stream are what the reader takes.
func (f Format) inspectMarked(p formats.Path, sp formats.Spooled) (*formats.Inspection, error) {
	rc, err := sp.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	head := make([]byte, 2)
	_, err = io.ReadFull(rc, head)
	info := f.Classify(p)
	ins := &formats.Inspection{Package: info.Package, Version: info.Version, Properties: map[string]string{"tf.version": info.Version}}
	if err != nil || head[0] != 0x1f || head[1] != 0x8b {
		ins.Properties["tf."+formats.PropertyUnread] = errs.CodeInvalid
	}
	return ins, nil
}

// commitMarked records a file inspectMarked read: its version, whose attributes say whether the file was read, and its properties.
func (f Format) commitMarked(ctx context.Context, c formats.CommitEvent) error {
	pkg, _, err := c.Packages.EnsureLocked(ctx, c.Repo, c.Inspection.Package, c.Inspection.Package)
	if err != nil {
		return err
	}
	live, err := c.Packages.Versions(ctx, pkg)
	if err != nil {
		return err
	}
	attrs := json.RawMessage(`{"read":true}`)
	if c.Inspection.Properties["tf."+formats.PropertyUnread] != "" {
		attrs = json.RawMessage(`{"read":false}`)
	}
	version := c.Inspection.Version
	if c.Reread && f.has(string(RereadDropsVersion)) {
		version += "-again"
	}
	var held formats.VersionID
	for _, v := range live {
		if v.Version == version {
			held = v.ID
		}
	}
	switch {
	case held == 0:
		_, err = c.Packages.InsertVersion(ctx, pkg, formats.NewVersion{Version: version, LeadItem: &c.Item, Attributes: attrs})
	case !f.has(string(RereadKeepsFacts)):
		err = c.Packages.SetVersionAttributes(ctx, held, attrs)
	}
	if err != nil {
		return err
	}
	return c.Packages.SetProperties(ctx, c.Item, c.Inspection.Properties)
}
