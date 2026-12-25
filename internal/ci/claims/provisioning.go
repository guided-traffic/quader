package claims

import (
	"bytes"
	"encoding/json"
	"errors"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/ci/reason"
)

// The provisioning tier (ci-federation.md R-CI-040, Q-CI-120): the mappings an administrator chooses as the pipelines that
// provision the installation. A choice is a mapping of its own tier whose token, when the exchange asks for `admin`, carries the
// bundle of authorization.md Q-AUTHZ-445 within the projects it names. Its principal is "<issuer>/provisioning:<name>": a
// mapping's name holds no ":", so the principal is never a system mapping's, a project's or a delegation's.

// TierProvisioning is the tier of the provisioning choices, and ProvisioningPrefix the part of their principal's name before
// the mapping's own name.
const (
	TierProvisioning   = "provisioning"
	ProvisioningPrefix = "provisioning:"
)

// MaxProvisioningProjects is the most project keys and patterns one choice names.
const MaxProvisioningProjects = 64

// projectPatternRE is a project key or a pattern of one: the key's characters with * and ? (R-PROJ-001's grammar, lowercase
// letters, digits and hyphens, up to 32 characters).
var projectPatternRE = regexp.MustCompile(`^[a-z0-9*?-]{1,32}$`)

// Provisioning is what a provisioning choice administers (R-CI-040, Q-AUTHZ-445): everything of the installation the bundle
// reaches (All), or only the projects whose keys match Projects. Its JSON form is {"projects": "all"} or
// {"projects": ["web", "team-*"]}, the stored form inside the mapping's options and the wire form of the API.
type Provisioning struct {
	All      bool
	Projects []string
}

type provisioningJSON struct {
	Projects json.RawMessage `json:"projects"`
}

// MarshalJSON writes {"projects": "all"} or the list.
func (p Provisioning) MarshalJSON() ([]byte, error) {
	if p.All {
		return []byte(`{"projects":"all"}`), nil
	}
	list := p.Projects
	if list == nil {
		list = []string{}
	}
	b, err := json.Marshal(list)
	if err != nil {
		return nil, err
	}
	return json.Marshal(provisioningJSON{Projects: b})
}

// UnmarshalJSON reads {"projects": "all"} or {"projects": [...]}; any other shape is an error.
func (p *Provisioning) UnmarshalJSON(b []byte) error {
	var raw provisioningJSON
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&raw); err != nil {
		return errors.New(`provisioning is {"projects": "all"} or {"projects": [<project keys and patterns>]}`)
	}
	var all string
	if json.Unmarshal(raw.Projects, &all) == nil {
		if all != "all" {
			return errors.New(`provisioning.projects is "all" or a list of project keys and patterns`)
		}
		*p = Provisioning{All: true}
		return nil
	}
	var list []string
	if err := json.Unmarshal(raw.Projects, &list); err != nil || list == nil {
		return errors.New(`provisioning.projects is "all" or a list of project keys and patterns`)
	}
	*p = Provisioning{Projects: list}
	return nil
}

// Check refuses a list that is empty or too long, and an entry that is no project key or pattern of one; ptr is the pointer of
// the member that holds the value.
func (p Provisioning) Check(ptr string) error {
	if p.All {
		return nil
	}
	if len(p.Projects) == 0 {
		return refuse(reason.InvalidValue, ptr+"/projects", `a provisioning choice administers "all" or at least one project`)
	}
	if len(p.Projects) > MaxProvisioningProjects {
		return refuse(reason.InvalidValue, ptr+"/projects", "a provisioning choice names at most "+strconv.Itoa(MaxProvisioningProjects)+" projects and patterns")
	}
	for i, s := range p.Projects {
		if !projectPatternRE.MatchString(s) {
			return refuse(reason.InvalidPattern, ptr+"/projects/"+strconv.Itoa(i), "a project key or a pattern of one: lowercase letters, digits, hyphens, * and ?, at most 32 characters")
		}
	}
	return nil
}

// Covers reports whether the choice administers the project: every project under All, otherwise a project whose key matches
// one of the patterns. The empty key, an operation that names no project, is covered under All only (Q-AUTHZ-445).
func (p Provisioning) Covers(project string) bool {
	if p.All {
		return true
	}
	if project == "" {
		return false
	}
	return slices.ContainsFunc(p.Projects, func(pattern string) bool {
		ok, err := path.Match(pattern, project)
		return err == nil && ok
	})
}

// Union is what two choices administer together: All when either does, otherwise both lists, each entry once.
func (p Provisioning) Union(o Provisioning) Provisioning {
	if p.All || o.All {
		return Provisioning{All: true}
	}
	out := slices.Clone(p.Projects)
	for _, s := range o.Projects {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return Provisioning{Projects: out}
}

// checkProvisioning is the rule of a provisioning choice (R-CI-040, Q-CI-122): it is pinned as a write is, whatever its ordinary
// grants are: an immutable ID claim of the issuer at the top level of its condition (pin_required), never from an unprotected ref
// (unprotected_write; options.allowUnprotectedRefs is refused), and, where the CI system confirms no protection, the exact pins of
// R-CI-032 (unconfirmed_write_unpinned). The fork guard of R-CI-012 refuses a fork's pipeline before any mapping.
func checkProvisioning(f IssuerFacts, in SaveInput) error {
	if in.Options.Provisioning == nil {
		return refuse(reason.InvalidValue, "/provisioning", "a provisioning choice names what it administers: {\"projects\": \"all\"} or a list of projects")
	}
	if err := in.Options.Provisioning.Check("/provisioning"); err != nil {
		return err
	}
	if !pinnedBy(f, in.Match) {
		return refuse(reason.PinRequired, "/match", "a provisioning pipeline is pinned on its repository: the condition needs an equals or in leaf without ignoreCase on one of "+strings.Join(f.PinClaims, ", ")+" at the top level of its all (the picker writes it)")
	}
	if in.Options.AllowUnprotectedRefs {
		return refuse(reason.UnprotectedWrite, "/options/allowUnprotectedRefs", "a provisioning pipeline runs from a protected branch only: unprotected refs cannot be allowed")
	}
	return checkProtection(f, in)
}

// provisioningWarning is provisioning_without_environment: a choice whose condition tests no environment on an issuer whose CI
// system names one (Q-CI-122) lets every job of the pinned branch provision when it asks for admin.
func provisioningWarning(f IssuerFacts, in SaveInput) *Warning {
	env := f.Roles.Environment.Top()
	if !f.Provisioning || env == "" || in.Match.TestsClaim(env) {
		return nil
	}
	return &Warning{
		Code: reason.WarnProvisioningWithoutEnvironment, Pointer: "/match", Names: []string{env},
		Detail: "the choice pins no environment: every job of the branch provisions when it asks for admin; pin the deployment job's environment (" + env + "), whose approval the CI system can require",
	}
}
