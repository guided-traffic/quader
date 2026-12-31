import type {
  ExplainAction,
  ExplainRequest,
  ExplanationSource,
  ExplanationStep,
  ExplanationSubject,
  PermissionExplanation,
} from '../../api/explain-api';
import { ValueText, plainText, valueText } from '../../shared/value-list';

/*
 * The words of an explanation (R-UI-028, R-AUTHZ-024): each step of the evaluator's trace as a sentence of the reader's language, built
 * from the step's codes and values, never from its English `detail` (which the copy as JSON keeps). A value (a repository, a level, a
 * pattern) is marked as one (Q-UI-1213). A step the words do not know yet says the server's sentence, so a new check never shows an
 * empty line.
 */

/** The action as R-AUTHZ-006 names it; an action is a word of the API, shown as code. */
export function actionWord(a: ExplainAction | string): string {
  return a;
}

/** "Allowed" or "Denied", the decision's word beside its icon (never colour alone, R-UI-028). */
export function decisionWord(x: Pick<PermissionExplanation, 'decision'>): string {
  return x.decision === 'allow' ? $localize`:@@why.allowed:Allowed` : $localize`:@@why.denied:Denied`;
}

/** The name of a principal reference without its kind: `user:priya` → `priya`, `ci:gitlab/web/tags` → `gitlab/web/tags`. */
export function refName(ref: string): string {
  const at = ref.indexOf(':');
  return at < 0 ? ref : ref.slice(at + 1);
}

/** Who was asked about, as a phrase: a person, a group's member, an account, a mapping, a visitor, a token (its ID is a fact of its own). */
export function subjectPhrase(x: PermissionExplanation): ValueText {
  const s = x.subject;
  const name = refName(s.principal);
  if (s.token) return valueText((o) => $localize`:@@why.subject.token:A token of ${o}:owner:`, name);
  switch (s.kind) {
    case 'anonymous':
      return valueText(() => $localize`:@@why.subject.anonymous:An anonymous visitor`);
    case 'group':
      return valueText((g) => $localize`:@@why.subject.group:A member of the group ${g}:group:`, name);
    case 'service_account':
      return valueText((a) => $localize`:@@why.subject.account:The service account ${a}:account:`, name);
    case 'ci_mapping':
      return valueText((m) => $localize`:@@why.subject.mapping:The CI mapping ${m}:mapping:`, name);
    case 'user':
      return valueText((u) => $localize`:@@why.subject.user:The user ${u}:user:`, name);
    default:
      return valueText((p) => $localize`:@@why.subject.other:The subject ${p}:principal:`, s.principal);
  }
}

/** Where the question was asked: the repository, and the package or path in it. */
export function wherePhrase(x: PermissionExplanation): ValueText {
  const c = x.coordinate;
  if (c.package) return valueText((p, r) => $localize`:@@why.where.package:${p}:package: in ${r}:repository:`, c.package, c.repository);
  if (c.path) return valueText((p, r) => $localize`:@@why.where.path:${p}:path: in ${r}:repository:`, c.path, c.repository);
  return valueText((r) => $localize`:@@why.where.repository:${r}:repository:`, c.repository);
}

/**
 * The one line of the answer: "The user priya can deploy @acme/ui in web/npm-internal."; `self`, the reader's own: "You can deploy …",
 * or for its token "Your token can deploy …".
 */
export function summary(x: PermissionExplanation, self = false): ValueText {
  const what = x.coordinate.actions.join(', ');
  const where = wherePhrase(x);
  if (self && x.subject.token) {
    return x.decision === 'allow'
      ? valueText((a, p) => $localize`:@@why.summary.token-allow:Your token can ${a}:actions: ${p}:where:.`, what, where)
      : valueText((a, p) => $localize`:@@why.summary.token-deny:Your token cannot ${a}:actions: ${p}:where:.`, what, where);
  }
  if (self) {
    return x.decision === 'allow'
      ? valueText((a, p) => $localize`:@@why.summary.self-allow:You can ${a}:actions: ${p}:where:.`, what, where)
      : valueText((a, p) => $localize`:@@why.summary.self-deny:You cannot ${a}:actions: ${p}:where:.`, what, where);
  }
  const who = subjectPhrase(x);
  if (x.decision === 'allow') return valueText((w, a, p) => $localize`:@@why.summary.allow:${w}:who: can ${a}:actions: ${p}:where:.`, who, what, where);
  if (x.conditional) {
    return valueText((w, a, p) => $localize`:@@why.summary.conditional:${w}:who: can ${a}:actions: ${p}:where: only in some of its jobs.`, who, what, where);
  }
  return valueText((w, a, p) => $localize`:@@why.summary.deny:${w}:who: cannot ${a}:actions: ${p}:where:.`, who, what, where);
}

/** The steps that decided: for a refusal the one refused, for an allow the one per action that allowed it. */
export function decidingSteps(x: PermissionExplanation): readonly ExplanationStep[] {
  return x.steps.filter((s) => s.decides);
}

/**
 * Whether the endpoint the question was asked on decided it, which hides the package or the path (Q-AUTHZ-472), and the question names no
 * endpoint of its own.
 */
export function hiddenWhereAsked(x: PermissionExplanation): boolean {
  return x.coordinate.endpoint === null && x.steps.some((s) => s.check === 'exposure' && s.endpoint === null);
}

/** The step as one sentence of the reader's language. `x` gives the subject (a token, a visitor) and the coordinate. */
export function stepSentence(s: ExplanationStep, x: PermissionExplanation): ValueText {
  const a = s.action ?? '';
  const plain = (text: string): ValueText => valueText(() => text);
  switch (s.check) {
    case 'principal':
      if (s.result === 'deny') return plain($localize`:@@why.step.principal-inactive:The principal is disabled or locked: it holds no working credential.`);
      if (x.subject.kind === 'anonymous') return plain($localize`:@@why.step.principal-anonymous:An anonymous visitor: a request without a credential.`);
      return plain($localize`:@@why.step.principal-active:The principal is active.`);
    case 'credential':
      if (s.result === 'deny') return plain($localize`:@@why.step.credential-ended:The token was revoked or has expired: it holds no working credential.`);
      if (x.subject.token) return plain($localize`:@@why.step.credential-token:The token is valid. Its scope is a ceiling over what its owner holds.`);
      return plain($localize`:@@why.step.credential-own:Your own sign-in, as it asked this question.`);
    case 'exposure':
      if (s.result === 'allow') return valueText((e) => $localize`:@@why.step.exposure-allow:It is exposed through the endpoint ${e}:endpoint:.`, s.endpoint ?? '');
      if (s.reason === 'deny.endpoint_read_only') {
        return valueText((e) => $localize`:@@why.step.exposure-read-only:The endpoint ${e}:endpoint: serves content under exposure rules and takes no write.`, s.endpoint ?? '');
      }
      if (!s.endpoint) return plain($localize`:@@why.step.exposure-asked:The endpoint you ask on does not expose it.`);
      return valueText((e) => $localize`:@@why.step.exposure-deny:The endpoint ${e}:endpoint: does not expose it: no enabled rule admits it.`, s.endpoint ?? '');
    case 'repository':
      return plain($localize`:@@why.step.repository:No repository of this name is known.`);
    case 'anonymous-virtual':
      return plain($localize`:@@why.step.anonymous-virtual:An anonymous visitor reads through a virtual repository only where it and every member have public artifacts.`);
    case 'virtual-gate':
      return s.result === 'deny'
        ? plain($localize`:@@why.step.gate-deny:Without read on the virtual repository nothing passes through it.`)
        : plain($localize`:@@why.step.gate-allow:Read on the virtual repository opens it; the content is decided on the member that holds it.`);
    case 'deploy-target':
      if (s.exposure === 'hidden') return plain($localize`:@@why.step.target-hidden:A write is decided on the deployment target, which this endpoint does not show.`);
      return s.result === 'deny'
        ? plain($localize`:@@why.step.target-none:The virtual repository has no deployment target, so it takes no write.`)
        : valueText((r) => $localize`:@@why.step.target:A write is decided on the deployment target ${r}:repository:.`, s.repository ?? '');
    case 'bypass':
      return valueText((c) => $localize`:@@why.step.bypass:A system role holds ${c}:capability:, which passes every check.`, 'content:bypass');
    case 'level':
      return levelSentence(s, x);
    case 'metadata-read':
      return valueText((c) => $localize`:@@why.step.metadata-read:With ${c}:capability:, the metadata of every repository is read, never an artifact.`, 'content:metadata-read');
    case 'grant':
      if (s.result === 'allow') {
        return s.sources.length === 1
          ? valueText((v) => $localize`:@@why.step.grant-one:${v}:action: is granted by one source:`, a)
          : valueText((v, n) => $localize`:@@why.step.grant-many:${v}:action: is granted by ${n}:count:\u00a0sources:`, a, String(s.sources.length));
      }
      if (s.result === 'conditional') {
        return valueText((v) => $localize`:@@why.step.grant-conditional:${v}:action: is granted only to a CI job whose claims render to this coordinate:`, a);
      }
      if (s.reason === 'deny.unlisted') return plain($localize`:@@why.step.grant-unlisted:The repository is unlisted: its level reads no listing, and no grant gives it.`);
      if (s.reason === 'deny.triggering-user') {
        return valueText((v) => $localize`:@@why.step.grant-triggering-user:The CI mappings that give ${v}:action: here are bound to the person who started the job, who may not do it.`, a);
      }
      return valueText((v) => $localize`:@@why.step.grant-none:No policy, project role or account grant gives ${v}:action: here.`, a);
    case 'scope':
      return s.result === 'deny'
        ? valueText((v) => $localize`:@@why.step.scope-deny:The token's scope does not admit ${v}:action: here: a scope is a ceiling over what its owner holds.`, a)
        : plain($localize`:@@why.step.scope-allow:The token's scope admits it.`);
    case 'ci-caps':
      return a === 'manage'
        ? valueText((v) => $localize`:@@why.step.caps-manage:A CI token never holds ${v}:action:.`, 'manage')
        : plain($localize`:@@why.step.caps:The CI mapping's cap keeps what it grants to reading.`);
    case 'ownership':
      return ownershipSentence(s);
    case 'shadowing':
      return valueText(
        (v) => $localize`:@@why.step.shadowing:Not checked here: the first version of a name that a remote member of a virtual repository serves needs ${v}:action: or a covering claim.`,
        'manage',
      );
    case 'populate':
      return s.cacheFillAction
        ? valueText((v) => $localize`:@@why.step.populate:A read the cache cannot answer fetches from the upstream, which needs ${v}:action:.`, s.cacheFillAction)
        : plain($localize`:@@why.step.populate-plain:A read the cache cannot answer fetches from the upstream.`);
    default:
      return plain(s.detail);
  }
}

function levelSentence(s: ExplanationStep, x: PermissionExplanation): ValueText {
  const level = s.level ?? '';
  if (s.result === 'allow') return valueText((l) => $localize`:@@why.step.level-allow:The visibility level is ${l}:level:, which admits this subject.`, level);
  if (s.result === 'info') {
    return valueText((l) => $localize`:@@why.step.level-unlisted:The level is ${l}:level:: it admits the repository's files by their paths, never a listing of it.`, level);
  }
  if (level === 'internal' && !x.subject.internal && x.subject.kind === 'ci_mapping') {
    return valueText(
      (l) => $localize`:@@why.step.level-ci:The level is ${l}:level:: it admits internal subjects only, and this CI token is not one: its CI is public, or an external user wrote its mapping or started its job.`,
      level,
    );
  }
  if (level === 'internal' && !x.subject.internal) {
    return valueText((l) => $localize`:@@why.step.level-external:The level is ${l}:level:: it admits internal users only, and this subject is external.`, level);
  }
  if (level === 'private') return valueText((l) => $localize`:@@why.step.level-private:The level is ${l}:level:: it admits no one beyond the grants.`, level);
  return valueText((l) => $localize`:@@why.step.level-none:The level is ${l}:level:: it admits nothing more for this subject.`, level);
}

function ownershipSentence(s: ExplanationStep): ValueText {
  const o = s.ownership;
  const plain = (text: string): ValueText => valueText(() => text);
  if (!o) return plain(s.detail);
  if (s.result === 'conditional') {
    return plain($localize`:@@why.step.ownership-conditional:Only a job of the project that claims the name publishes it; a token of the job answers for one job.`);
  }
  switch (o.verdict) {
    case 'bypass':
      return valueText((c) => $localize`:@@why.step.ownership-bypass:With ${c}:capability:, any name is published, whoever owns it.`, 'content:bypass');
    case 'owner':
      return o.owners && o.owners.length > 0
        ? plain($localize`:@@why.step.ownership-owner:An owner of the name publishes its next version. Its owners:`)
        : o.reservation
          ? valueText((p) => $localize`:@@why.step.ownership-owner-reserved:Under the reservation ${p}:pattern:, its owners publish a new name.`, o.reservation.pattern)
          : plain($localize`:@@why.step.ownership-owner-plain:An owner of the name publishes its next version.`);
    case 'manage':
      return valueText((v) => $localize`:@@why.step.ownership-manage:With ${v}:action:, a name is published whatever its owners.`, 'manage');
    case 'free':
      return plain($localize`:@@why.step.ownership-free:Nobody owns or reserves the name: whoever may deploy publishes it.`);
    default:
      if (o.owners === null) return plain($localize`:@@why.step.ownership-others-hidden:The name is owned by others.`);
      if (o.owners.length > 0) return plain($localize`:@@why.step.ownership-others:The name belongs to other owners:`);
      if (o.reservation) {
        return valueText((p) => $localize`:@@why.step.ownership-reserved:The name lies under the reservation ${p}:pattern:, which other owners hold:`, o.reservation.pattern);
      }
      return valueText((v) => $localize`:@@why.step.ownership-versions:Nobody owns the name and it holds versions: its next version needs ${v}:action:.`, 'manage');
  }
}

/** A source as a phrase: "policy team-web-publish of web, through group:team-web". */
export function sourceText(src: ExplanationSource): ValueText {
  const base = sourceBase(src);
  return src.via ? valueText((b, v) => $localize`:@@why.source.via:${b}:source:, through ${v}:via:`, base, src.via) : base;
}

function sourceBase(src: ExplanationSource): ValueText {
  switch (src.kind) {
    case 'policy':
      return src.project
        ? valueText((n, p) => $localize`:@@why.source.project-policy:The policy ${n}:policy: of the project ${p}:project:`, src.name ?? '', src.project)
        : valueText((n) => $localize`:@@why.source.policy:The global policy ${n}:policy:`, src.name ?? '');
    case 'role':
      return valueText((r, p) => $localize`:@@why.source.role:The role ${r}:role: in the project ${p}:project:`, src.role ?? '', src.project ?? '');
    case 'account':
      return valueText((n) => $localize`:@@why.source.account:The repository's own service account ${n}:account:`, src.name ?? '');
    case 'system-role':
      return valueText((r) => $localize`:@@why.source.system-role:The system role ${r}:role:`, src.role ?? '');
    case 'capability':
      return valueText((c) => $localize`:@@why.source.capability:The capability ${c}:capability:`, src.name ?? '');
    case 'visibility':
      return valueText((l) => $localize`:@@why.source.visibility:The visibility level ${l}:level:`, src.name ?? '');
    case 'ci-inline':
      // Counted from 1, as the mapping's editor and the table of who may publish count its grants.
      return src.template && src.template.length > 0
        ? valueText(
            (n, t) => $localize`:@@why.source.ci-inline-template:Inline grant ${n}:ordinal: of the CI mapping, rendered from a job's claims: ${t}:template:`,
            String((src.ordinal ?? 0) + 1),
            src.template.join(', '),
          )
        : valueText((n) => $localize`:@@why.source.ci-inline:Inline grant ${n}:ordinal: of the CI mapping`, String((src.ordinal ?? 0) + 1));
    case 'ownership':
      return valueText(() => $localize`:@@why.source.ownership:An owner of the name or its reservation`);
  }
}

/** Where a source leads on the screens, or null where it names nothing with a page. `can` says what the reader may open. */
export function sourceLink(src: ExplanationSource, can: LinkRights): readonly string[] | null {
  switch (src.kind) {
    case 'policy':
      if (!src.name) return null;
      if (src.project) return can.projectPolicies(src.project) ? ['/projects', src.project, 'policies', src.name] : null;
      return can.policies ? ['/admin/permissions', src.name] : null;
    case 'role':
      return src.project ? ['/projects', src.project, 'members'] : null;
    case 'account': {
      const parts = (src.name ?? '').split('/');
      return parts.length === 3 ? ['/projects', parts[0]!, 'repositories', parts[1]!, 'service-accounts', parts[2]!] : null;
    }
    case 'system-role':
      return can.roles ? ['/admin/roles'] : null;
    case 'ci-inline':
      return src.via ? mappingLink(src.via, can) : null;
    default:
      return null;
  }
}

/** The page of a principal the reader may open: a user's, a group's or a service account's in the admin area, a CI mapping's. */
export function principalLink(ref: string, can: LinkRights): readonly string[] | null {
  const name = refName(ref);
  if (ref.startsWith('ci:')) return mappingLink(ref, can);
  if (!can.identities) return null;
  if (ref.startsWith('user:')) return ['/admin/users', name];
  if (ref.startsWith('group:')) return ['/admin/groups', name];
  if (ref.startsWith('sa:') && !name.includes('/')) return ['/admin/service-accounts', name];
  if (ref.startsWith('sa:')) {
    const [project, ...rest] = name.split('/');
    return rest.length === 1 ? ['/projects', project!, 'service-accounts', rest[0]!] : null;
  }
  return null;
}

function mappingLink(ref: string, can: LinkRights): readonly string[] | null {
  const m = /^ci:([^/]+)\/(?:([^/]+)\/)?([^/]+)$/.exec(ref);
  if (!m) return null;
  const [, issuer, project, mapping] = m;
  if (project) return can.projectCi(project) ? ['/projects', project, 'ci', 'mappings', mapping!] : null;
  return can.ci ? ['/admin/ci', issuer!, 'mappings', mapping!] : null;
}

/** What a reader may open of the pages an explanation names: the session decides, the API refuses a page anyway. */
export interface LinkRights {
  readonly policies: boolean;
  readonly identities: boolean;
  readonly roles: boolean;
  readonly ci: boolean;
  readonly projectPolicies: (project: string) => boolean;
  readonly projectCi: (project: string) => boolean;
}

/** The whole answer as plain text, for a support ticket: the decision, who, where, then each step with its sources. */
export function explanationText(x: PermissionExplanation): string {
  const lines: string[] = [];
  const decision = x.status === 200 ? `${decisionWord(x)} · ${x.reason}` : `${decisionWord(x)} · ${x.reason} (${x.status})`;
  lines.push(decision);
  lines.push(plainText(summary(x)));
  lines.push($localize`:@@why.text.principals:Principals: ${x.subject.principals.join(', ') || '—'}:list:`);
  if (x.subject.projectRole) {
    const r = x.subject.projectRole;
    lines.push($localize`:@@why.text.role:Project role: ${r.role}:role: in ${r.project}:project: through ${r.via.join(', ')}:via:`);
  }
  if (hiddenWhereAsked(x)) lines.push($localize`:@@why.text.asked-endpoint:Endpoint: the one you ask on.`);
  else if (x.coordinate.endpoint === null) lines.push($localize`:@@why.text.no-endpoint:Endpoint: none, so the decision applies no exposure rule.`);
  else lines.push($localize`:@@why.text.endpoint:Endpoint: ${x.coordinate.endpoint}:endpoint:`);
  x.steps.forEach((s, i) => {
    const mark = s.decides ? ` [${$localize`:@@why.text.decides:decides`}]` : '';
    const action = x.coordinate.actions.length > 1 && s.action ? `${s.action}: ` : '';
    lines.push(`${i + 1}. ${action}${plainText(stepSentence(s, x))} (${s.check}, ${s.result}${s.reason ? `, ${s.reason}` : ''})${mark}`);
    for (const src of s.sources) lines.push(`   - ${plainText(sourceText(src))}`);
    for (const o of s.ownership?.owners ?? []) lines.push(`   - ${o.owner}`);
    for (const o of s.ownership?.reservation?.owners ?? []) lines.push(`   - ${o.owner}`);
  });
  lines.push($localize`:@@why.text.epoch:Answered at epoch ${x.epoch}:epoch:.`);
  return lines.join('\n');
}

/** The question an explanation answers, as the address of the admin area's explainer carries it (R-UI-003). */
export interface ExplainParams {
  readonly principal?: string;
  readonly token?: string;
  readonly repository?: string;
  readonly package?: string;
  readonly path?: string;
  readonly action?: string;
  readonly endpoint?: string;
}

/** The request of the question an address carries; null while it names no repository or no action. */
export function requestOf(p: ExplainParams): ExplainRequest | null {
  if (!p.repository || !p.action) return null;
  const actions = p.action.split(',').filter((a): a is ExplainAction => ['read', 'annotate', 'deploy', 'overwrite', 'delete', 'manage'].includes(a));
  if (actions.length === 0) return null;
  return {
    repository: p.repository,
    actions,
    ...(p.principal ? { principal: p.principal } : p.token ? { token: p.token } : {}),
    ...(p.package ? { package: p.package } : p.path ? { path: p.path } : {}),
    ...(p.endpoint ? { endpoint: p.endpoint } : {}),
  };
}

/** The address of the explainer for a question (R-UI-003): what an entry point links to. */
export function explainRoute(p: ExplainParams): { readonly commands: readonly string[]; readonly queryParams: ExplainParams } {
  const queryParams: Record<string, string> = {};
  for (const [k, v] of Object.entries(p)) if (v) queryParams[k] = v;
  return { commands: ['/admin/permissions/explain'], queryParams };
}

/** A token's scope as the explanation names it (R-AUTH-024): the words of the token lists (Q-UI-332). */
export function scopeText(s: NonNullable<ExplanationSubject['scope']>): string {
  const parts: string[] = [];
  if (s.admin) parts.push($localize`:@@token-table.scope.admin:Administrator: everything on this installation`);
  else if (s.inherit) parts.push($localize`:@@token-table.scope.inherit:All repository permissions of the owner, without administration`);
  else if (s.grants === 0) parts.push($localize`:@@token-table.scope.none:No repository access`);
  else parts.push($localize`:@@why.scope.grants:Repository grants:\u00a0${s.grants}:count:`);
  if (s.system.length > 0) parts.push($localize`:@@why.scope.system:system: ${s.system.join(', ')}:list:`);
  return parts.join('; ');
}
