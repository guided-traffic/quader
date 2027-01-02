package audit

import (
	"cmp"
	"errors"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/qname"
)

// RefusedChange is the cause of a 403 for a change that the decision point admitted and that is refused for what the stored rows or the
// request say: a name the caller is not told, or a right the change needs besides the one its operation declares. It is what the audit
// records of the refusal (authz.denied, Q-AUTHZ-15550); the answer does not hold it.
type RefusedChange struct {
	// Of is what the change is of: one object, or the registries a request switches on together. Never one the caller is not told of: a
	// change whose only object is one has none, and its event is of the permission alone.
	Of []Changed
	// Permission is the capability, or the role as role:<name>, that the change needs and the caller lacks; empty for a name not told.
	Permission string
}

// Changed is the object of a change as its event names it.
type Changed struct {
	Subject Subject
	// Repository is the qualified name of a change in a repository, Project the key of the project either way, Path the file's path.
	Repository, Project, Path string
}

// OfRepository is a change of a repository, or of what it holds.
func OfRepository(name qname.Repo) Changed {
	return Changed{Subject: Subject{Kind: "repository", Name: name.String()}, Repository: name.String(), Project: name.Project}
}

// OfFile is a change of the file at path of a repository, which the caller reads.
func OfFile(name qname.Repo, path string) Changed {
	c := OfRepository(name)
	c.Path = path
	return c
}

// OfProject is a change of a project.
func OfProject(key string) Changed {
	return Changed{Subject: Subject{Kind: "project", Name: key}, Project: key}
}

// OfPolicy is a change of the permission policy of a project, by the name it is stored with.
func OfPolicy(project, stored string) Changed {
	return Changed{Subject: Subject{Kind: "permission_policy", Name: stored}, Project: project}
}

func (r RefusedChange) Error() string {
	names := make([]string, len(r.Of))
	for i, o := range r.Of {
		names[i] = " " + o.Subject.Kind + " " + o.Subject.Name
	}
	return "refused change" + strings.Join(names, ",") + ", lacking " + cmp.Or(r.Permission, "the name it is for")
}

// Refuse is err with c as its cause where err is a 403 without one; any other error, and nil, comes back as it is.
func Refuse(err error, c RefusedChange) error {
	e, ok := errs.As(err)
	if !ok || e.Kind != errs.Forbidden || e.Err != nil {
		return err
	}
	cp := *e
	cp.Err = c
	return &cp
}

// RefusedBy is the change that err refuses, false for any other error and for nil.
func RefusedBy(err error) (RefusedChange, bool) {
	var c RefusedChange
	ok := errors.As(err, &c)
	return c, ok
}
