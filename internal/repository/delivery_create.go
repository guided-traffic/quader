package repository

import (
	"context"
	"errors"
	"strconv"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/meta"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// The delivery rules a remote repository is created with (R-REPO-062, remote-curation.md R-CUR-006): remote.delivery.allowSections of a
// create, or the sections of the preset whose URL the create names. The document stores the mode alone; each section becomes a rule in
// the create's transaction, and after it the rules are changed through the repository's delivery-rules only.

// fieldAllowSections is the pointer of the create's member.
const fieldAllowSections = "/remote/delivery/allowSections"

// SectionAllower writes the rule `section <pattern> allow` of the repository r, which tx creates, as a write of the rule by c: the
// canonical pattern, the limits, the revision, the change of repo_config and the rule's event are the rule store's (R-CUR-006).
type SectionAllower func(ctx context.Context, tx meta.Tx, c Caller, r Repository, pattern string) error

// BindSectionAllower binds the rule store to the creates; the composition root wires it after the repository area. Without one, a create
// that brings a section fails.
func (s *Service) BindSectionAllower(a SectionAllower) {
	if a != nil {
		s.allowSection.Store(&a)
	}
}

// allowSections resolves the sections a new remote delivers (R-REPO-062): the request's, or, where the request names neither them nor the
// mode, those of the preset whose URL is the remote's, with the mode onlyAllowed. The section of an unsaved test takes them as a create
// does; every other write refuses the member.
func (r *remoteResolver) allowSections(s *RemoteSettings, d deliveryInput) {
	if d.AllowSections == nil {
		preset, ok := r.info.PresetFor(s.URL)
		if r.creating && d.Mode == nil && ok && len(preset.DeliverOnly) > 0 {
			s.Delivery.Mode, r.sections = string(rc.OnlyAllowed), preset.DeliverOnly
		}
		return
	}
	switch {
	case !r.creating:
		r.notApplicable(fieldAllowSections, "only a create takes the member: the rules of a repository are changed at its delivery-rules")
		return
	case s.Delivery.Mode == string(rc.AllExceptBlocked):
		r.v.add(fieldAllowSections, errs.ReasonNeedsOther, "the member needs the mode onlyAllowed at /remote/delivery/mode")
	case len(d.AllowSections) > rules.MaxSections:
		r.v.put(errs.AtMost(fieldAllowSections, rules.MaxSections, errs.UnitEntries))
		return
	}
	seen := map[string]bool{}
	for i, p := range d.AllowSections {
		at := fieldAllowSections + "/" + strconv.Itoa(i)
		ok := true
		if r.info.Names != nil {
			p, ok = r.info.Names.Normalize(p)
		}
		_, err := CompileSection(p, !r.info.PackageNames)
		switch {
		case !ok:
			r.v.add(at, errs.ReasonPattern, "the pattern is no name pattern of the format")
		case err != nil:
			r.v.add(at, errs.ReasonPattern, err.Error())
		case seen[p]:
			r.v.put(errs.Duplicate(at, "the section is named twice"))
		}
		seen[p] = true
		r.sections = append(r.sections, p)
	}
}

// writeSections writes the rules of the sections the create resolved, in its transaction after the repository's own event. A refusal of
// the store rolls the create back; one for the number of rules names the section.
func (s *Service) writeSections(ctx context.Context, tx meta.Tx, c Caller, r Repository, sections []string) error {
	if len(sections) == 0 {
		return nil
	}
	allow := s.allowSection.Load()
	if allow == nil {
		return errors.New("repository: no store of the delivery rules, so a create cannot bring a section")
	}
	for i, p := range sections {
		if err := (*allow)(ctx, tx, c, r, p); err != nil {
			e, ok := errs.As(err)
			if !ok || e.Code != errs.CodeTooManyRules {
				return err
			}
			return errs.E(e.Kind, e.Code, e.Detail, errs.WithFields(errs.Refused(fieldAllowSections+"/"+strconv.Itoa(i), errs.CodeTooManyRules, e.Detail)))
		}
	}
	return nil
}
