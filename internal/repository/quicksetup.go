package repository

import (
	"context"
	"fmt"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/wellknown"
)

// Quick setup of a repository set (R-REPO-015, Q-REPO-579, Q-REPO-580): a local repository, a remote repository and a virtual
// repository over both, of one format, created in one transaction. Each part is the single create (createTx) in a savepoint of
// that transaction, as an entry of batch-create is (ADR-500), so it passes the create's checks and records its audit event and
// change-log row; a refused part fails the set and nothing is created.

// QuickSetup is the request of a quick setup: the format, and per part the body of a create or the refusal the caller found in it.
// An empty Body is the empty document: every member at its default.
type QuickSetup struct {
	Format  string
	Local   BatchCreate
	Remote  BatchCreate
	Virtual BatchCreate
}

// Set is what a quick setup created.
type Set struct {
	Local   Stored
	Remote  Stored
	Virtual Stored
}

// quickParts are the parts of a set in the order they are created, with the pointer of each in the request: the virtual repository
// last, since its members are the other two.
var quickParts = [...]struct {
	class Class
	base  string
}{{Local, "/local"}, {Remote, "/remote"}, {Virtual, "/virtual"}}

// QuickSetupTx creates the set of in in project in tx, all or nothing (R-REPO-015). A part without a key takes the key a create of
// its class would be offered (R-REPO-063, <format>-<class>); the virtual repository's members are the local and the remote
// repository, in that order, and the local one is its deployment target. A refused part fails the set with the status and code of
// the first refused part and errors pointing into each (/remote/remote/url, /virtual/key; Q-API-552).
func (s *Service) QuickSetupTx(ctx context.Context, tx meta.Tx, c Caller, project string, in QuickSetup) (Set, error) {
	if wellknown.IsProject(project) {
		return Set{}, managedByProduct("Nothing is created in the project upstream: its repositories are the ones Quader declares.")
	}
	if err := s.checkSetFormat(in.Format); err != nil {
		return Set{}, err
	}
	fail := batchFailure{total: len(quickParts), verb: "created", bases: make([]string, len(quickParts))}
	var docs [len(quickParts)]Document
	for i, en := range [...]BatchCreate{in.Local, in.Remote, in.Virtual} {
		fail.bases[i] = quickParts[i].base
		var err error
		docs[i], err = setPart(en, quickParts[i].class, in.Format)
		if err := fail.add(i, err); err != nil {
			return Set{}, err
		}
	}
	if err := s.suggestKeys(ctx, tx, project, &docs, &fail); err != nil {
		return Set{}, err
	}
	local, deploy := docs[0].Key, docs[0].Key
	if docs[2].Virtual == nil {
		docs[2].Virtual = &VirtualSettings{}
	}
	docs[2].Virtual.Members = []string{local, docs[1].Key}
	docs[2].Virtual.DeployTarget = &deploy
	var out [len(quickParts)]Stored
	for i := range docs {
		// A virtual repository over a refused part would only report that its member is missing.
		if fail.failed(i) || (quickParts[i].class == Virtual && len(fail.byIdx) > 0) {
			continue
		}
		err := inEntry(ctx, tx, func() error {
			var err error
			out[i], err = s.createTx(ctx, tx, c, project, docs[i], "")
			return keyTaken(err)
		})
		if err := fail.add(i, err); err != nil {
			return Set{}, err
		}
	}
	if err := fail.err(); err != nil {
		return Set{}, err
	}
	return Set{Local: out[0], Remote: out[1], Virtual: out[2]}, nil
}

// checkSetFormat answers 422 at /format for a format that cannot form a set: one the catalog does not hold, a system-only one,
// and one without local, remote or virtual repositories.
func (s *Service) checkSetFormat(format string) error {
	refuse := func(code, detail string) error {
		return errs.E(errs.Invalid, errs.CodeValidation, "1 field is invalid.",
			errs.WithFields(errs.FieldError{Pointer: "/format", Code: code, Detail: detail}))
	}
	info, known := s.cat.Lookup(format)
	switch {
	case !known:
		return refuse(errs.CodeUnknownFormat, fmt.Sprintf("format %q is not in the format catalog", format))
	case info.SystemOnly:
		return refuse(errs.CodeFormatSystemOnly, fmt.Sprintf("the %s format has one repository, which Quader declares in the project upstream", info.ID))
	}
	for _, p := range quickParts {
		if !info.Supports(p.class) {
			return refuse(errs.CodeUnsupportedClass, fmt.Sprintf("the %s format has no %s repositories, so it forms no set", info.ID, p.class))
		}
	}
	return nil
}

// setPart decodes one part of a quick setup: the body of a create whose class and format, where named, are the part's, and
// whose virtual section names no members and no deployment target, which the set decides.
func setPart(en BatchCreate, class Class, format string) (Document, error) {
	if en.Err != nil {
		return Document{}, en.Err
	}
	body := en.Body
	if len(body) == 0 {
		body = []byte("{}")
	}
	d, err := DecodeDocument(body)
	if err != nil {
		return Document{}, err
	}
	v := &validation{}
	if d.Class != "" && d.Class != class {
		v.add("/class", codeImmutable, fmt.Sprintf("this part of the set is the %s repository", class))
	}
	if d.Format != "" && d.Format != format {
		v.add("/format", codeImmutable, "every repository of the set is of the set's format")
	}
	if d.Virtual != nil && (len(d.Virtual.Members) > 0 || d.Virtual.DeployTarget != nil) {
		v.add("/virtual", codeImmutable, "the set's virtual repository lists its local and its remote repository and deploys to the local one")
	}
	d.Class, d.Format = class, format
	return d, v.err()
}

// suggestKeys gives each part without a key the key a create of its class is offered (R-REPO-063): the first free one of
// <format>-<class> and -2 to -9 that no other part names. A part whose ten keys are all taken is refused at its key.
func (s *Service) suggestKeys(ctx context.Context, tx meta.Tx, project string, docs *[len(quickParts)]Document, fail *batchFailure) error {
	qs, err := queries(tx)
	if err != nil {
		return err
	}
	var named []string
	for _, d := range docs {
		if d.Key != "" {
			named = append(named, d.Key)
		}
	}
	for i := range docs {
		if fail.failed(i) || docs[i].Key != "" {
			continue
		}
		key, err := freeKey(ctx, qs, project, suggestionBase(docs[i].Format, docs[i].Class), named...)
		if err != nil {
			return err
		}
		if key == nil {
			_ = fail.add(i, errs.E(errs.Invalid, errs.CodeValidation, "1 field is invalid.", errs.WithFields(errs.FieldError{
				Pointer: "/key", Code: "required", Detail: "the ten suggested keys are taken in the project: name a key",
			})))
			continue
		}
		docs[i].Key = *key
	}
	return nil
}

// keyTaken points the 409 already_exists of a create at the part's key, where the screen shows it.
func keyTaken(err error) error {
	e, ok := errs.As(err)
	if !ok || e.Code != errs.CodeAlreadyExists || len(e.Fields) > 0 {
		return err
	}
	cp := *e
	cp.Fields = []errs.FieldError{{Pointer: "/key", Code: errs.CodeAlreadyExists, Detail: "a repository of the project has this key"}}
	return &cp
}
