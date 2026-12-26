package ansible

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ansible/collection"
	"github.com/guided-traffic/quader/internal/formats/ansible/galaxydoc"
	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
)

// An Ansible Galaxy collection is deprecated as a whole (R-ANS-060): the member deprecated of its collection document, which Galaxy's
// own pages show as "This collection has been deprecated." and which no release of ansible-galaxy reads, so a client installs a
// deprecated collection as any other and warns of nothing. Galaxy carries no message and no version of a deprecation; Quader keeps a
// message for its own screens.

var (
	_ formats.DeprecationFinder = (*Format)(nil)
	_ formats.Deprecator        = (*Format)(nil)
)

// DeprecationSubject is the collection.
func (*Format) DeprecationSubject() formats.DeprecationSubject { return formats.DeprecatePackage }

// DeprecatedVersions returns the stored versions of the repositories whose collection is deprecated (R-ANS-060).
func (*Format) DeprecatedVersions(ctx context.Context, ports formats.DataPorts, repos []string, limit int) ([]formats.VersionID, error) {
	p, err := viewOf(ports)
	if err != nil {
		return nil, err
	}
	ids, err := p.ViewDeprecated(ctx, repos, limit+1)
	return versionIDs(ids), err
}

// collectionDeprecation checks what a deprecation of a collection can hold: no version, no reasons, no alternate package, and a message
// of at most 1,024 characters for Quader's screens.
func collectionDeprecation(c formats.DeprecationChange, by string) (*rows.CollectionDeprecation, error) {
	if c.Version != "" {
		return nil, errs.RefusedField(errs.InvalidValue(c.VersionAt(), errs.ReasonNotForKind,
			"Ansible Galaxy deprecates a whole collection, every version of it; name no version."))
	}
	d := c.Deprecation
	if d == nil {
		return nil, nil
	}
	if f := d.Uncarried("reasons", "alternatePackage"); len(f) > 0 {
		return nil, errs.E(errs.Unprocessable, errs.CodeValidation,
			"Ansible Galaxy carries whether a collection is deprecated and nothing else; reasons and an alternate package are NuGet's.", errs.WithFields(f...))
	}
	msg := strings.TrimSpace(d.Message)
	if utf8.RuneCountInString(msg) > formats.MaxDeprecationMessage {
		return nil, errs.RefusedField(errs.AtMost("/message", formats.MaxDeprecationMessage, errs.UnitCharacters).Saying(
			"The message is longer than 1,024 characters."))
	}
	return &rows.CollectionDeprecation{By: by, Message: msg}, nil
}

// Deprecate sets, changes or clears the deprecation of a collection of a local repository (R-ANS-060), decided as a publish into the
// collection is: deploy on the collection and its ownership, the package's lock, a collection none of whose versions the caller may read
// answered as a missing one, the row, the package's revision (the collection document's validator) and package.metadata_changed, in one
// transaction.
func (f *Format) Deprecate(ctx context.Context, rq *formats.Request, c formats.DeprecationChange) (*formats.Deprecation, bool, error) {
	dep, err := collectionDeprecation(c, rq.Subject.ID)
	if err != nil {
		return nil, false, err
	}
	name := strings.ToLower(c.Package)
	ns, n, ok := collection.SplitName(name)
	if !ok {
		return nil, false, errNoCollection(c.Package)
	}
	target := formats.Target{Package: name, Path: CollectionDocumentPath(ns, n), Actions: []formats.Action{formats.ActionDeploy}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return nil, false, err
	}
	st, err := storeOf(rq.Host.FormatData(ID))
	if err != nil {
		return nil, false, err
	}
	repo := rq.RepoRef()
	if _, found, err := rq.Host.Packages().Package(ctx, repo, name); err != nil {
		return nil, false, err
	} else if !found {
		return nil, false, errNoCollection(name)
	}
	audit := auditOf(rq)
	changed := false
	err = rq.Host.Write(ctx, rq, func(tx formats.Tx, pw formats.PackageWriter) error {
		changed = false
		pkg, _, err := pw.EnsureLocked(ctx, repo, name, name)
		if err != nil {
			return err
		}
		if err := pw.Claim(ctx, target, formats.OwnershipWrite{}); err != nil {
			return err
		}
		live, err := pw.Versions(ctx, pkg)
		if err != nil {
			return err
		}
		if len(live) == 0 {
			return errNoCollection(name)
		}
		if changed, err = st.SetCollectionDeprecation(ctx, tx, repo.ID, name, dep, audit); err != nil || !changed {
			return err
		}
		_, _, err = pw.BumpRevision(ctx, pkg)
		return err
	})
	if err != nil || dep == nil {
		return nil, changed, err
	}
	return &formats.Deprecation{Package: true, Message: dep.Message}, changed, nil
}

// maxPatchBody bounds the body of Galaxy's PATCH of a collection document: one member, or the whole document a client sends back.
const maxPatchBody = 64 << 10

// handleCollectionPatch is Galaxy's PATCH v3/collections/{ns}/{name}/ with {"deprecated": true} or {"deprecated": false} (R-ANS-060,
// Q-ANS-161), the write pulp_ansible's collection view takes and galaxy_ng's clients send: R-API-085's deprecation of the collection, decided
// and written by Deprecate. Galaxy carries no message, so true keeps the message of a collection deprecated already and false clears the
// deprecation with its message. The answer is pulp_ansible's 202 with the address of a task, which such a client polls to its end; the change
// is made when the answer is sent, so the task is completed at its first read (handleChangeTask, Q-ANS-5393).
func (f *Format) handleCollectionPatch(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	name, err := collectionOf(rq)
	if err != nil {
		return err
	}
	deprecated, err := readDeprecated(rq.Body)
	if err != nil {
		return err
	}
	ns, n := split(name)
	target := formats.Target{Package: name, Path: CollectionDocumentPath(ns, n), Actions: []formats.Action{formats.ActionDeploy}}
	if err := rq.Host.Authorize(ctx, rq, target); err != nil {
		return err
	}
	st, err := storeOf(rq.Host.FormatData(ID))
	if err != nil {
		return err
	}
	sum, found, err := st.Collection(ctx, rq.RepoRef().ID, name)
	if err != nil {
		return err
	}
	if !found {
		return errNoCollection(name)
	}
	if deprecated != sum.Deprecated {
		change := formats.DeprecationChange{Package: name}
		if deprecated {
			change.Deprecation = &formats.Deprecation{Package: true}
		}
		if _, _, err := f.Deprecate(ctx, rq, change); err != nil {
			return err
		}
	}
	return taskNamed(w, addrOf(rq).ChangeTask(ns, n, sum.CollectionID))
}

// handleChangeTask is GET v3/collections/{ns}/{name}/tasks/{id}/ (R-ANS-060, Q-ANS-5393): the task Galaxy's PATCH names. A change of a
// collection is made in its request, so the collection has one task, always completed, under the collection's own id, and nothing is
// stored for it. It is read as the collection document is.
func (f *Format) handleChangeTask(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	name, err := collectionOf(rq)
	if err != nil {
		return err
	}
	v, err := f.open(ctx, rq, name)
	if err != nil {
		return err
	}
	sum, found, err := v.st.Collection(ctx, v.repo.ID, name)
	if err != nil {
		return err
	}
	if !found {
		return errNoCollection(name)
	}
	if rq.Params.Get(paramID) != sum.CollectionID {
		return errs.NotFoundBecause("the collection " + name + " has no such task in this repository")
	}
	return reply(w, rq, galaxydoc.RenderChangeTask(sum))
}

// readDeprecated reads the member deprecated of a PATCH's JSON object, a boolean; the document's other members are read-only in
// pulp_ansible's serializer and ignored here as there.
func readDeprecated(body io.Reader) (bool, error) {
	raw, err := io.ReadAll(io.LimitReader(body, maxPatchBody+1))
	if err != nil {
		return false, err
	}
	if len(raw) > maxPatchBody {
		return false, invalidRequest("The body is larger than 64 KiB; send {\"deprecated\": true} or {\"deprecated\": false}.")
	}
	var doc map[string]json.RawMessage
	if json.Unmarshal(raw, &doc) != nil {
		return false, invalidRequest("The body is no JSON object; send {\"deprecated\": true} or {\"deprecated\": false}.")
	}
	var deprecated bool
	if v, ok := doc["deprecated"]; !ok || json.Unmarshal(v, &deprecated) != nil || string(v) == "null" {
		return false, invalidRequest("The member deprecated is missing or no boolean; send {\"deprecated\": true} or {\"deprecated\": false}.")
	}
	return deprecated, nil
}
