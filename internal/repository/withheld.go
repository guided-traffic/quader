package repository

import (
	"context"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/qname"
)

// Withheld search terms (R-REPO-023, R-NUGET-016): a format that forwards a free-text search to a
// remote repository must not leak, through the query, a name the configuration keeps away from
// that repository. KeepsAway answers it for one term from the replica's in-memory indices alone. A pin rule
// or a claim keeps a name whether or not a pattern would refuse it as well.

// stemSeparators are the characters a name prefix usually ends in: `Acme.*` protects the term
// `acme` as well as the names below it.
const stemSeparators = ".-_"

// KeepsAway reports whether the configuration in effect keeps a search term away from a member.
//
// The term is a package name as the format folds names. It is kept away when
//   - an exclude pattern of the member matches it (for a format whose patterns match names; an
//     include pattern restricts what a repository serves and protects nothing),
//   - the delivery rules of a remote member keep it away (rules.Set.KeepsAway, R-CUR-002),
//   - through a virtual repository (via), its pin rule for the name does not list the member, or,
//     without a pin rule, a claim in effect in that repository covers the name and the member is
//     not one of the claimants (R-REPO-019 step 3), whatever a pattern says of the name and in the
//     member's names,
//   - through a virtual repository, an exclude pattern of it or of a nested one on the member's
//     chain matches the name, in the member's names (R-REPO-005, R-REPO-018),
//   - on a remote repository addressed directly (via is nil), a global claim covers the name and
//     the remote refusal is on (R-REPO-023),
//   - or the term is the literal stem of a prefix pattern of one of those sources: the literal
//     part of the pattern, with or without one trailing `.`, `-` or `_`.
//
// A term that is no name of the format keeps nothing away: no package has it. The call reads the
// claim index of the replica and the compiled patterns and runs no database query.
func (rt *Routing) KeepsAway(ctx context.Context, via *Repository, member Repository, term string) (bool, error) {
	idx, err := rt.index(ctx)
	if err != nil {
		return false, err
	}
	return keepsAway(rt, idx, via, member, term, true), nil
}

// KeepsPackage reports whether the configuration in effect in the virtual repository keeps the package of exactly this name away from a
// member: the patterns on the way to the member refuse the name, an include list among them (Repository.AdmitsThrough), or KeepsAway keeps
// it, without the stems of a protected prefix (`acme` of `acme-*`), which protect a typed word only. The member's delivery rules and the
// name's own route decide those, as they decide the package's request. A build of a merged index, which has no request, asks it; a request
// asks searchguard.KeepsPackage (remote-curation.md Q-CUR-2660).
func (rt *Routing) KeepsPackage(ctx context.Context, via, member Repository, name string) (bool, error) {
	idx, err := rt.index(ctx)
	if err != nil {
		return false, err
	}
	return keepsPackage(rt, idx, via, member, name), nil
}

// keepsPackage is KeepsPackage on the claim index.
func keepsPackage(rt *Routing, idx *claimIndex, via, member Repository, name string) bool {
	if n, ok := rt.cat.NormalizeName(member.Format, name); ok && !via.AdmitsThrough(member.Name, n) {
		return true
	}
	if !keepsAway(rt, idx, &via, member, name, true) {
		return false
	}
	if !member.delivery.Package(name).Delivered {
		return true
	}
	r := routeOf(rt.cat, idx, rt.refusal(), func(int64) qname.Repo { return qname.Repo{} }, via, RouteRequest{Name: name})
	return !r.Admitted || !slices.ContainsFunc(r.Members, func(m Repository) bool { return m.Name == member.Name })
}

// Protects reports whether the configuration in effect protects a search term from a remote's upstream: the decision of KeepsAway on
// the repository addressed directly, without the allow list of mode onlyAllowed. The upstream catalogue's search asks it
// (remote-curation.md R-CUR-008): the catalogue is where a person finds what no rule allows yet, and its lookup by exact name sends any
// name, so an allow list protects no name there; an exclude pattern, a blocking rule, their stems and a global claim do.
//
// It also protects a namespace whose every name a block, an exclude pattern or a global claim covers (remote-curation.md Q-CUR-278):
// `acme` of `acme/*`, and npm's scope `@acme` and its word `acme` of `@acme/*`, so that neither a search for the namespace nor the
// listing of its level sends it to the upstream.
func (rt *Routing) Protects(ctx context.Context, member Repository, term string) (bool, error) {
	idx, err := rt.index(ctx)
	if err != nil {
		return false, err
	}
	return keepsAway(rt, idx, nil, member, term, false) || namespaceKept(rt, idx, member, term), nil
}

// ProtectsSome reports whether the configuration in effect can protect any term from a remote's upstream: a blocking package or
// section rule, an exclude pattern, or, under the remote refusal, a global claim of the format. The upstream catalogue's links to a
// provider's own site carry the typed text only where it cannot (remote-curation.md Q-CUR-279): the text goes from the person's browser
// and the search guard cannot see it.
func (rt *Routing) ProtectsSome(ctx context.Context, member Repository) (bool, error) {
	idx, err := rt.index(ctx)
	if err != nil {
		return false, err
	}
	return protectsSome(rt, idx, member), nil
}

// protectsSome is ProtectsSome on the claim index.
func protectsSome(rt *Routing, idx *claimIndex, member Repository) bool {
	if member.delivery.HasBlock() {
		return true
	}
	if info, ok := rt.cat.Lookup(member.Format); ok && info.PatternSubject == SubjectName && member.adm != nil && len(member.adm.exclude) > 0 {
		return true
	}
	return member.Class == Remote && rt.refusal() && idx.anyGlobal(member.Format)
}

// namespaceKept reports whether the term names a namespace whose every name is protected from the member (Q-CUR-278): a block, an
// exclude pattern or, under the remote refusal, a global claim matches the namespace followed by `/` and nothing else, which only a
// pattern of the namespace's whole (`acme/*`, `acme/**`) does. The term need not be a name of the format: npm's scope `@acme` is none.
// For a namespace without `@` npm's scope of the same word counts, and for a scope the word without it, since a search for either
// tells the upstream the word.
func namespaceKept(rt *Routing, idx *claimIndex, member Repository, term string) bool {
	ns := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(term)), "/")
	if ns == "" || strings.HasSuffix(ns, "/") {
		return false
	}
	word := strings.TrimPrefix(ns, "@")
	cands := []string{word + "/", "@" + word + "/"}
	if set := member.delivery; set != nil && slices.ContainsFunc(cands, set.Blocks) {
		return true
	}
	if info, ok := rt.cat.Lookup(member.Format); ok && info.PatternSubject == SubjectName && slices.ContainsFunc(cands, member.adm.excludes) {
		return true
	}
	if member.Class != Remote || !rt.refusal() {
		return false
	}
	for _, h := range idx.stems(member.Format, cands) {
		if h.scope == ScopeGlobal {
			return true
		}
	}
	return false
}

// keepsAway is KeepsAway; the allow list of mode onlyAllowed keeps a term away only when allowList is set (Protects leaves it out).
func keepsAway(rt *Routing, idx *claimIndex, via *Repository, member Repository, term string, allowList bool) bool {
	name, ok := rt.cat.NormalizeName(member.Format, term)
	if !ok || name == "" {
		return false
	}
	info, known := rt.cat.Lookup(member.Format)
	if !known {
		return false
	}
	stems := stemCandidates(name)
	if info.PatternSubject == SubjectName && member.keepsWord(member, name) {
		return true
	}
	// A remote's delivery rules (remote-curation.md R-CUR-002 "The search guard"): a term a blocking rule matches, or the stem of a
	// blocked prefix, and in mode onlyAllowed a term no allowing rule covers (the allow list), is not sent to its upstream.
	if set := member.delivery; set != nil {
		if slices.ContainsFunc(stems, set.Blocks) || allowList && set.KeepsAway(name) {
			return true
		}
	}
	// The claims and pin rules cover a name in both its spellings in the member, so a word is their stem in either.
	if second, ok := member.spelled(name); ok {
		stems = append(stems, stemCandidates(second.second)...)
	}
	if via != nil && via.virt != nil {
		return keptFromMember(rt, idx, via, member, name, stems)
	}
	if member.Class == Remote && rt.refusal() {
		if remoteRefused(rt.cat, idx, member, name, nil) {
			return true
		}
		for _, h := range idx.stems(member.Format, stems) {
			if h.scope == ScopeGlobal {
				return true
			}
		}
	}
	return false
}

// keptFromMember is the part of KeepsAway that depends on the virtual repository: its pin rules, the claims in effect in it and the
// exclude patterns on the way to the member. An include list keeps no word: it says what is delivered, not what is secret.
func keptFromMember(rt *Routing, idx *claimIndex, via *Repository, member Repository, name string, stems []string) bool {
	r := routeOf(rt.cat, idx, rt.refusal(), func(int64) qname.Repo { return qname.Repo{} }, *via, RouteRequest{Name: name})
	if _, kept := r.keptOut[member.Name]; kept {
		return true
	}
	for _, h := range inEffect(idx.stems(member.Format, stems), via.virt) {
		if h.repoID != member.rid {
			return true
		}
	}
	// The exclude patterns of the virtual repository and of every nested one on the member's chain keep a name and its stems from the
	// member, in the member's names (R-REPO-018, Q-REPO-588).
	path := slices.Concat([]Repository{*via}, via.virt.chainOf(member.Name))
	if info, ok := rt.cat.Lookup(member.Format); ok && info.PatternSubject == SubjectName {
		if slices.ContainsFunc(path, func(w Repository) bool { return w.keepsWord(member, name) }) {
			return true
		}
	}
	// The pin rules of the virtual repository and of every nested one on the member's chain: a rule that lists neither the next
	// repository on the chain nor the member keeps its stems from the member.
	for i, w := range path {
		if w.virt == nil {
			continue
		}
		next := nextOnChain(path[i+1:], member)
		for _, rule := range w.virt.pins.rules {
			if slices.Contains(rule.Members, MemberRef(w.Name.Project, next)) || slices.Contains(rule.Members, MemberRef(w.Name.Project, member.Name)) {
				continue
			}
			for _, raw := range rule.Packages {
				if folded, ok := rt.cat.NormalizeName(w.Format, raw); ok && patternHasStem(folded, stems) {
					return true
				}
			}
		}
	}
	return false
}

// stemCandidates are the literals a prefix pattern has when a term is its stem: the term itself,
// and the term with one separator.
func stemCandidates(name string) []string {
	out := make([]string, 0, 1+len(stemSeparators))
	out = append(out, name)
	for _, s := range stemSeparators {
		out = append(out, name+string(s))
	}
	return out
}

// excludes reports whether an exclude pattern matches s.
func (a *Admission) excludes(s string) bool {
	if a == nil {
		return false
	}
	for _, p := range a.exclude {
		if p.Match(s) {
			return true
		}
	}
	return false
}

// keepsWord reports whether an exclude pattern matches the name or has it as its stem.
func (a *Admission) keepsWord(name string) bool {
	return a.excludes(name) || a.hasStem(stemCandidates(name))
}

// keepsWord reports whether an exclude pattern of the repository keeps the word, in either of the names it has in the member.
func (r Repository) keepsWord(member Repository, name string) bool {
	canonical, other := member.Spellings(name)
	return r.adm.keepsWord(canonical) || other != "" && r.adm.keepsWord(other)
}

// hasStem reports whether an exclude pattern is a prefix pattern whose literal is one of the
// candidates.
func (a *Admission) hasStem(stems []string) bool {
	if a == nil {
		return false
	}
	for _, p := range a.exclude {
		if lit, ok := p.prefixLiteral(); ok && slices.Contains(stems, strings.ToLower(lit)) {
			return true
		}
	}
	return false
}

// prefixLiteral returns the literal of a name pattern that is a literal followed by one trailing
// `*` or `**`.
func (p *Pattern) prefixLiteral() (string, bool) {
	if p.subject != SubjectName || len(p.segs) != 1 || p.segs[0].globstar {
		return "", false
	}
	toks := p.segs[0].toks
	if len(toks) == 0 {
		return "", false
	}
	if last := toks[len(toks)-1]; last.kind != tokStar && last.kind != tokAny {
		return "", false
	}
	var b strings.Builder
	for _, t := range toks[:len(toks)-1] {
		if t.kind != tokLit {
			return "", false
		}
		b.WriteRune(t.r)
	}
	return b.String(), true
}

// patternHasStem reports whether a folded claim or pin-rule pattern is a prefix pattern whose
// literal is one of the candidates.
func patternHasStem(folded string, stems []string) bool {
	cp, err := ParseClaimPattern(folded)
	return err == nil && cp.kind != claimExact && slices.Contains(stems, cp.literal)
}

// stems returns the prefix claims of the format whose literal is one of the candidates.
func (x *claimIndex) stems(format string, stems []string) []claimHit {
	t := x.byFormat[format]
	if t == nil {
		return nil
	}
	var out []claimHit
	for _, s := range stems {
		for _, e := range t.at(s) {
			if e.pat.kind != claimExact {
				out = append(out, claimHit{claimRef: e.val, pattern: e.pat})
			}
		}
	}
	return out
}

// anyGlobal reports whether a global claim of the format is in the index.
func (x *claimIndex) anyGlobal(format string) bool {
	t := x.byFormat[format]
	return t != nil && t.any(func(c claimRef) bool { return c.scope == ScopeGlobal })
}
