import { CiCondition, CiGrants, CiInlineGrant, CiMapping, CiMappingInput, CiTriggeringUser } from '../../api/ci-api';
import { ClaimPath, ProfileFacts } from './ci-profiles';

/*
 * The model behind the CI screens (R-UI-035, R-UI-036): the condition tree of R-CI-010 as an editable
 * structure, the summaries of conditions and grants, the form of a mapping and its conversion to the
 * wire form, the client-side hints that mirror the save-time rules (the server decides), and the
 * claim input of the tester. Everything here is pure.
 */

/** Claims whose value is a boolean in the condition (GitLab sends them as strings; comparison normalizes). */
const BOOLEAN_CLAIMS: ReadonlySet<string> = new Set(['ref_protected', 'environment_protected', 'oidc.circleci.com/ssh-rerun']);

export type Operator = 'equals' | 'in' | 'glob' | 'regex' | 'present';
export const OPERATORS: readonly Operator[] = ['equals', 'in', 'glob', 'regex', 'present'];

export const INLINE_ACTIONS: readonly string[] = ['read', 'annotate', 'deploy', 'overwrite', 'delete'];
const WRITE_ACTIONS: ReadonlySet<string> = new Set(['deploy', 'overwrite', 'delete']);

let nextNodeId = 1;
/** A fresh identity for a node or row, so that a list keeps its focus and state while it is edited. */
export const newId = (): number => nextNodeId++;

export interface LeafNode {
  readonly kind: 'leaf';
  readonly id: number;
  readonly claim: string;
  /** A nested value (`path`): shown read-only, kept as it is. */
  readonly path: readonly string[] | null;
  readonly operator: Operator;
  /** The literal for `equals`, `glob` and `regex`; the values for `in`, one per line or separated by commas. */
  readonly value: string;
  /** For `present`: `true` requires the claim, `false` requires it to be absent. */
  readonly present: boolean;
  readonly ignoreCase: boolean;
}
export interface GroupNode {
  readonly kind: 'all' | 'any';
  readonly id: number;
  readonly children: readonly CondNode[];
}
export interface NotNode {
  readonly kind: 'not';
  readonly id: number;
  readonly child: CondNode;
}
export type CondNode = LeafNode | GroupNode | NotNode;

export function newLeaf(claim = '', over: Partial<LeafNode> = {}): LeafNode {
  return { kind: 'leaf', id: newId(), claim, path: null, operator: 'equals', value: '', present: true, ignoreCase: false, ...over };
}
export function newGroup(kind: 'all' | 'any', children: readonly CondNode[] = []): GroupNode {
  return { kind, id: newId(), children };
}

/** The empty condition of a new mapping: an `all` with one leaf on the issuer's first pin claim for the user to fill. */
export const emptyCondition = (claim = ''): GroupNode => newGroup('all', [newLeaf(claim, { operator: 'in' })]);

export function nodeFromCondition(c: CiCondition): CondNode {
  if (c.all) return newGroup('all', c.all.map(nodeFromCondition));
  if (c.any) return newGroup('any', c.any.map(nodeFromCondition));
  if (c.not) return { kind: 'not', id: newId(), child: nodeFromCondition(c.not) };
  const base = { path: c.path ?? null, claim: c.claim ?? '', ignoreCase: c.ignoreCase === true };
  if (c.in !== undefined) return newLeaf('', { ...base, operator: 'in', value: c.in.map(String).join('\n') });
  if (c.glob !== undefined) return newLeaf('', { ...base, operator: 'glob', value: c.glob });
  if (c.regex !== undefined) return newLeaf('', { ...base, operator: 'regex', value: c.regex });
  if (c.present !== undefined) return newLeaf('', { ...base, operator: 'present', present: c.present });
  return newLeaf('', { ...base, operator: 'equals', value: c.equals === undefined ? '' : String(c.equals) });
}

/** The values of an `in` entry: one per line or separated by commas, empty entries dropped. */
export function splitValues(text: string): string[] {
  return text
    .split(/[\n,]/)
    .map((v) => v.trim())
    .filter((v) => v !== '');
}

function literal(claim: string, text: string): string | boolean {
  if (BOOLEAN_CLAIMS.has(claim) && (text === 'true' || text === 'false')) return text === 'true';
  return text;
}

export function conditionFromNode(n: CondNode): CiCondition {
  switch (n.kind) {
    case 'all':
      return { all: n.children.map(conditionFromNode) };
    case 'any':
      return { any: n.children.map(conditionFromNode) };
    case 'not':
      return { not: conditionFromNode(n.child) };
    case 'leaf': {
      const subject: CiCondition = n.path ? { path: [...n.path] } : { claim: n.claim.trim() };
      const text = n.value.trim();
      switch (n.operator) {
        case 'equals':
          return { ...subject, equals: literal(n.claim, text), ...(n.ignoreCase ? { ignoreCase: true } : {}) };
        case 'in':
          return { ...subject, in: splitValues(n.value).map((v) => literal(n.claim, v)), ...(n.ignoreCase ? { ignoreCase: true } : {}) };
        case 'glob':
          return { ...subject, glob: text, ...(n.ignoreCase ? { ignoreCase: true } : {}) };
        case 'regex':
          return { ...subject, regex: text, ...(n.ignoreCase ? { ignoreCase: true } : {}) };
        case 'present':
          return { ...subject, present: n.present };
      }
    }
  }
}

/** A readable one-line form of a condition: `namespace_id in [4711] and ref_protected = true`. */
export function summarizeCondition(c: CiCondition, top = true, labels: Readonly<Record<string, string>> = {}): string {
  const wrap = (s: string): string => (top ? s : `(${s})`);
  if (c.everyJob) return EVERY_JOB;
  if (c.all) return wrap(c.all.map((x) => summarizeCondition(x, false, labels)).join(` ${AND} `));
  if (c.any) return wrap(c.any.map((x) => summarizeCondition(x, false, labels)).join(` ${OR} `));
  if (c.not) return `${NOT} ${summarizeCondition(c.not, false, labels)}`;
  const subject = c.path ? c.path.join('.') : (c.claim ?? '');
  const fold = c.ignoreCase ? ` ${IGNORE_CASE}` : '';
  if (c.in !== undefined) return `${subject} in [${c.in.map(String).join(', ')}]${fold}`;
  if (c.glob !== undefined) return `${subject} ${GLOB} "${c.glob}"${fold}`;
  if (c.regex !== undefined) return `${subject} ${MATCHES} /${c.regex}/${fold}`;
  if (c.present !== undefined) return `${subject} ${c.present ? PRESENT : ABSENT}`;
  const label = labels[String(c.equals)];
  return `${subject} = ${String(c.equals)}${label ? ` (${label})` : ''}${fold}`;
}
const EVERY_JOB = $localize`:@@ci.summary.every-job:every job of the issuer`;
const AND = $localize`:@@ci.summary.and:and`;
const OR = $localize`:@@ci.summary.or:or`;
const NOT = $localize`:@@ci.summary.not:not`;
const GLOB = $localize`:@@ci.summary.glob:matches glob`;
const MATCHES = $localize`:@@ci.summary.regex:matches`;
const PRESENT = $localize`:@@ci.summary.present:is present`;
const ABSENT = $localize`:@@ci.summary.absent:is absent`;
const IGNORE_CASE = $localize`:@@ci.summary.ignore-case:(ignoring case)`;

/**
 * The grants of a mapping as short lines for a list: policies, groups, each inline grant, and what follows the job's subject
 * (R-CI-024): the service accounts, the groups a claim names and the bound by the person who started the job.
 */
export function summarizeGrants(g: CiGrants): string[] {
  const out: string[] = [];
  for (const p of g.policies ?? []) out.push($localize`:@@ci.grant.policy:Policy ${p}:policy:`);
  for (const group of g.groups ?? []) out.push($localize`:@@ci.grant.group:Group ${group}:group:`);
  for (const i of g.inline ?? []) {
    const patterns = i.packages ?? i.paths;
    const include = (patterns?.include ?? []).join(', ') || '*';
    out.push(`${i.actions.join(', ')}: ${i.repositories.join(', ')} · ${include}`);
  }
  for (const a of g.serviceAccounts ?? []) out.push($localize`:@@ci.grant.service-account:Service account ${a}:account:`);
  if (g.groupsFromClaim) {
    out.push($localize`:@@ci.grant.claim-groups:Groups named in the claim ${g.groupsFromClaim.claim}:claim:, within ${g.groupsFromClaim.allowed.join(', ')}:patterns:`);
  }
  if (g.triggeringUser) out.push($localize`:@@ci.grant.triggering-user:Only what the person who started the job may do`);
  return out;
}

export function tierLabel(tier: string): string {
  if (tier === 'system') return $localize`:@@ci.tier.system:System`;
  if (tier === 'every-job') return $localize`:@@ci.tier.every-job:Every job`;
  if (tier === 'provisioning') return $localize`:@@ci.tier.provisioning:Provisioning`;
  if (tier.startsWith('project:')) return $localize`:@@ci.tier.project:Project ${tier.slice('project:'.length)}:project:`;
  if (tier.startsWith('delegation:')) return $localize`:@@ci.tier.delegation:Delegation`;
  return tier;
}

/** The priority a new mapping of the list's tier starts with: the next multiple of ten above the highest. */
export function nextPriority(mappings: readonly Pick<CiMapping, 'priority'>[]): number {
  const highest = mappings.reduce((m, x) => Math.max(m, x.priority), 0);
  return (Math.floor(highest / 10) + 1) * 10;
}

/* ---- the mapping form ---- */

export interface InlineRow {
  readonly id: number;
  /** One repository key, pattern or template per line. */
  readonly repositories: string;
  readonly kind: 'packages' | 'paths';
  readonly include: string;
  readonly exclude: string;
  readonly actions: readonly string[];
  /** Empty: the server resolves it (`bind_project` when the actions write, else `none`, Q-CI-6). */
  readonly ownership: '' | 'bind_project' | 'none';
}

/**
 * The groups a claim of the job names (R-CI-024, Q-CI-102): off unless ticked; the fields keep what they hold while it is off, so a
 * tick back restores them.
 */
export interface ClaimGroupsForm {
  readonly on: boolean;
  readonly claim: string;
  readonly template: string;
  /** One glob per line. */
  readonly allowed: string;
}

/** The bound by the person who started the job (R-CI-024, Q-CI-103): off unless ticked. */
export interface TriggeringUserForm {
  readonly on: boolean;
  /** An ID of `auth.oidc.providers`. */
  readonly loginProvider: string;
  readonly ifUnknown: NonNullable<CiTriggeringUser['ifUnknown']>;
}

export const NO_CLAIM_GROUPS: ClaimGroupsForm = { on: false, claim: '', template: '', allowed: '' };
export const NO_TRIGGERING_USER: TriggeringUserForm = { on: false, loginProvider: '', ifUnknown: 'deny' };

export interface MappingForm {
  readonly name: string;
  readonly description: string;
  readonly priority: string;
  readonly enabled: boolean;
  readonly match: CondNode;
  readonly policies: readonly string[];
  readonly groups: readonly string[];
  readonly inline: readonly InlineRow[];
  /** The grants that follow the job's subject (R-CI-024): service accounts by name, the groups of a claim, the person's bound. */
  readonly serviceAccounts: readonly string[];
  readonly claimGroups: ClaimGroupsForm;
  readonly triggeringUser: TriggeringUserForm;
  readonly maxTtlSeconds: string;
  readonly allowUnprotectedRefs: boolean;
  /** The picker's display texts of the values the condition compares (R-CI-038): a repository's ID → its path. */
  readonly labels: Readonly<Record<string, string>>;
}

export function newInlineRow(over: Partial<InlineRow> = {}): InlineRow {
  return { id: newId(), repositories: '', kind: 'packages', include: '', exclude: '', actions: ['read'], ownership: '', ...over };
}

const lines = (text: string): string[] =>
  text
    .split('\n')
    .map((l) => l.trim())
    .filter((l) => l !== '');

export function inlineFromGrant(g: CiInlineGrant): InlineRow {
  const kind = g.paths ? 'paths' : 'packages';
  const set = g.paths ?? g.packages;
  return newInlineRow({
    repositories: g.repositories.join('\n'),
    kind,
    include: (set?.include ?? []).join('\n'),
    exclude: (set?.exclude ?? []).join('\n'),
    actions: g.actions,
    ownership: g.ownership ?? '',
  });
}

export function grantFromInline(r: InlineRow): CiInlineGrant {
  const set = { include: lines(r.include), ...(lines(r.exclude).length > 0 ? { exclude: lines(r.exclude) } : {}) };
  return {
    repositories: lines(r.repositories),
    [r.kind]: set,
    actions: INLINE_ACTIONS.filter((a) => r.actions.includes(a)) as CiInlineGrant['actions'],
    ...(r.ownership ? { ownership: r.ownership } : {}),
  };
}

export function emptyMappingForm(priority: number, firstClaim = ''): MappingForm {
  return {
    name: '',
    description: '',
    priority: String(priority),
    enabled: true,
    match: emptyCondition(firstClaim),
    policies: [],
    groups: [],
    inline: [],
    serviceAccounts: [],
    claimGroups: NO_CLAIM_GROUPS,
    triggeringUser: NO_TRIGGERING_USER,
    maxTtlSeconds: '',
    allowUnprotectedRefs: false,
    labels: {},
  };
}

export function formFromMapping(m: CiMapping): MappingForm {
  return {
    name: m.name,
    description: m.description,
    priority: String(m.priority),
    enabled: m.enabled,
    match: nodeFromCondition(m.match),
    policies: m.grants.policies ?? [],
    groups: m.grants.groups ?? [],
    inline: (m.grants.inline ?? []).map(inlineFromGrant),
    serviceAccounts: m.grants.serviceAccounts ?? [],
    claimGroups: m.grants.groupsFromClaim
      ? { on: true, claim: m.grants.groupsFromClaim.claim, template: m.grants.groupsFromClaim.template, allowed: m.grants.groupsFromClaim.allowed.join('\n') }
      : NO_CLAIM_GROUPS,
    triggeringUser: m.grants.triggeringUser
      ? { on: true, loginProvider: m.grants.triggeringUser.loginProvider, ifUnknown: m.grants.triggeringUser.ifUnknown ?? 'deny' }
      : NO_TRIGGERING_USER,
    maxTtlSeconds: m.maxTtlSeconds ? String(m.maxTtlSeconds) : '',
    allowUnprotectedRefs: m.options.allowUnprotectedRefs === true,
    labels: m.labels ?? {},
  };
}

/**
 * The write body of a mapping. A project's mapping sends no groups and no service accounts (they are refused there, Q-CI-26,
 * Q-CI-99); the groups of a claim and the person's bound go only while ticked.
 */
export function inputFromForm(f: MappingForm, project: string | null): CiMappingInput {
  const priority = Number.parseInt(f.priority, 10);
  const ttl = Number.parseInt(f.maxTtlSeconds, 10);
  const cg = f.claimGroups;
  const tu = f.triggeringUser;
  return {
    name: f.name.trim(),
    description: f.description.trim(),
    priority: Number.isFinite(priority) ? priority : 0,
    enabled: f.enabled,
    match: conditionFromNode(f.match),
    grants: {
      policies: [...f.policies],
      ...(project ? {} : { groups: [...f.groups] }),
      inline: f.inline.map(grantFromInline),
      // Sent only when set, as the server answers it: an untouched mapping then compares equal to the stored one.
      ...(f.serviceAccounts.length > 0 && !project ? { serviceAccounts: [...f.serviceAccounts] } : {}),
      ...(cg.on && !project ? { groupsFromClaim: { claim: cg.claim.trim(), template: cg.template.trim(), allowed: lines(cg.allowed) } } : {}),
      ...(tu.on ? { triggeringUser: { loginProvider: tu.loginProvider, ifUnknown: tu.ifUnknown } } : {}),
    },
    maxTtlSeconds: Number.isFinite(ttl) && ttl > 0 ? ttl : null,
    options: { allowUnprotectedRefs: f.allowUnprotectedRefs },
    labels: labelsInUse(f.match, f.labels),
  };
}

/** The literals of the condition's equals and in leaves. */
function literals(n: CondNode): string[] {
  const c = conditionFromNode(n);
  const out: string[] = [];
  const walk = (x: CiCondition): void => {
    x.all?.forEach(walk);
    x.any?.forEach(walk);
    if (x.not) walk(x.not);
    if (x.equals !== undefined) out.push(String(x.equals));
    x.in?.forEach((v) => out.push(String(v)));
  };
  walk(c);
  return out;
}

/** The labels of the values the condition still compares: an edit that removes a pin drops its label (R-CI-038). */
export function labelsInUse(match: CondNode, labels: Readonly<Record<string, string>>): Record<string, string> {
  const used = new Set(literals(match));
  return Object.fromEntries(Object.entries(labels).filter(([k]) => used.has(k)));
}

/** Whether the form holds a grant that follows the job's subject (R-CI-024): its disclosure opens then (Q-UI-1862). */
export function followsSubject(f: Pick<MappingForm, 'serviceAccounts' | 'claimGroups' | 'triggeringUser'>): boolean {
  return f.serviceAccounts.length > 0 || f.claimGroups.on || f.triggeringUser.on;
}

/**
 * What a new tick of **Add the groups a claim names** puts in the fields, each a value in the field (Q-UI-1862): GitLab's
 * `groups_direct`, and the issuer's name as the prefix that the template gives every group and the one allowed glob holds, so that
 * the claim names groups of this issuer's prefix only (H-2858's reserved prefix).
 */
export function claimGroupsDefaults(issuer: string, kind: string | undefined): ClaimGroupsForm {
  return { on: true, claim: kind === 'gitlab' ? 'groups_direct' : '', template: `${issuer}-{{ value | slug }}`, allowed: `${issuer}-*` };
}

/* ---- the hints that mirror the save-time rules (the server decides) ---- */

/** True when a grant of the form can write (R-CI-011): an inline grant with deploy, overwrite or delete. */
export function writes(f: Pick<MappingForm, 'inline'>): boolean {
  return f.inline.some((r) => r.actions.some((a) => WRITE_ACTIONS.has(a)));
}

/** True when a leaf reads exactly the claim path (a one-member path is the claim itself). */
function readsPath(n: LeafNode, p: ClaimPath): boolean {
  if (n.path) return n.path.length === p.length && n.path.every((m, i) => m === p[i]);
  return p.length === 1 && n.claim.trim() === p[0];
}

function topLeaves(root: CondNode): LeafNode[] {
  if (root.kind === 'leaf') return [root];
  return root.kind === 'all' ? root.children.filter((n): n is LeafNode => n.kind === 'leaf') : [];
}

/** True when the top-level `all` of the condition holds `<protection claim> = true` (R-CI-011). */
export function requiresProtectedRef(root: CondNode, protection: ClaimPath | null): boolean {
  return !!protection && topLeaves(root).some((n) => readsPath(n, protection) && n.operator === 'equals' && n.value.trim() === 'true');
}

/** True when a leaf compares with whole values and nothing else, as a pin does: `equals` or `in` without "Ignore case" (Q-CI-850). */
const exact = (n: LeafNode): boolean => (n.operator === 'equals' || n.operator === 'in') && !n.ignoreCase;

/** True when the top-level `all` pins an ID claim with an exact `equals` or `in` (R-CI-010 pins, R-CI-011 `unpinned_write`). */
export function pinsProject(root: CondNode, pinClaims: readonly string[]): boolean {
  return topLeaves(root).some((n) => !n.path && pinClaims.includes(n.claim.trim()) && exact(n) && n.value.trim() !== '');
}

/** Whether a write without protected refs would be refused: it is unless the option allows it, where the system confirms protection. */
export function unprotectedWrite(f: MappingForm, facts: ProfileFacts): boolean {
  return !!facts.protection && writes(f) && !f.allowUnprotectedRefs && !requiresProtectedRef(f.match, facts.protection);
}

/**
 * The claims a write still has to pin with an exact `equals` where the CI system confirms no protection (R-CI-032): the repository, the
 * branch and the environment, or the identity; empty when the mapping does not write or pins them all.
 */
export function missingWritePins(f: MappingForm, facts: ProfileFacts): readonly ClaimPath[] {
  if (!facts.unconfirmed || !writes(f)) return [];
  const leaves = topLeaves(f.match);
  return facts.writePins.filter((p) => !leaves.some((n) => readsPath(n, p) && n.operator === 'equals' && exact(n) && n.value.trim() !== ''));
}

/** The claims of `pins` a top-level `equals` or `in` leaf reads with "Ignore case" on: the leaf looks like a pin and is none (Q-CI-850). */
export function foldedPins(root: CondNode, pins: readonly ClaimPath[]): readonly ClaimPath[] {
  const folded = topLeaves(root).filter((n) => n.ignoreCase && (n.operator === 'equals' || n.operator === 'in'));
  return pins.filter((p) => folded.some((n) => readsPath(n, p)));
}

/** The tree with `<protection claim> = true` added to its top-level `all` (the tree is wrapped when it is not one). */
export function withProtectedRef(root: CondNode, protection: ClaimPath): CondNode {
  const leaf = protection.length === 1 ? newLeaf(protection[0], { value: 'true' }) : newLeaf('', { path: [...protection], value: 'true' });
  return root.kind === 'all' ? { ...root, children: [...root.children, leaf] } : newGroup('all', [root, leaf]);
}

/**
 * The condition with `id` among the values of its top-level pin on `claim` (R-CI-023): the exact `in` or `equals` leaf at the top of
 * the root `all` that reads the claim takes the ID beside its values; without one, an `in` leaf on the claim is put first, and a leaf
 * that ignores case stays as the user set it. A delegated mapping's pin is such a leaf whose values are all its delegation's IDs.
 */
export function withPin(root: CondNode, claim: string, id: string): CondNode {
  const top = root.kind === 'all' ? root.children : [root];
  const pin = top.find((n): n is LeafNode => n.kind === 'leaf' && n.path === null && n.claim.trim() === claim && exact(n));
  if (pin) {
    const values = pin.operator === 'in' ? splitValues(pin.value) : pin.value.trim() === '' ? [] : [pin.value.trim()];
    if (values.includes(id)) return root;
    const next: LeafNode = { ...pin, operator: 'in', value: [...values, id].join('\n') };
    return root.kind === 'all' ? { ...root, children: root.children.map((c) => (c === pin ? next : c)) } : next;
  }
  // An empty leaf of a new mapping on the claim (the editor's first condition) takes the ID; otherwise a leaf goes first.
  const leaf = newLeaf(claim, { operator: 'in', value: id });
  if (root.kind !== 'all') return newGroup('all', [leaf, root]);
  const blank = root.children.find((n) => n.kind === 'leaf' && n.path === null && n.value.trim() === '' && n.operator !== 'present');
  return blank
    ? { ...root, children: root.children.map((c) => (c === blank ? { ...leaf, id: c.id } : c)) }
    : { ...root, children: [leaf, ...root.children] };
}

/* ---- tree edits by path ---- */

/** Applies `fn` to the node at `path` (child indices from the root); `fn` returns null to remove it. */
export function editAt(root: CondNode, path: readonly number[], fn: (n: CondNode) => CondNode | null): CondNode | null {
  if (path.length === 0) return fn(root);
  const [head, ...rest] = path as [number, ...number[]];
  if (root.kind === 'not') {
    if (head !== 0) return root;
    const child = editAt(root.child, rest, fn);
    return child === null ? null : { ...root, child };
  }
  if (root.kind === 'leaf') return root;
  const children = root.children.flatMap((c, i) => {
    if (i !== head) return [c];
    const next = editAt(c, rest, fn);
    return next === null ? [] : [next];
  });
  return { ...root, children };
}

export function nodeAt(root: CondNode, path: readonly number[]): CondNode | null {
  let n: CondNode = root;
  for (const i of path) {
    if (n.kind === 'not') n = n.child;
    else if (n.kind === 'leaf') return null;
    else {
      const c: CondNode | undefined = n.children[i];
      if (!c) return null;
      n = c;
    }
  }
  return n;
}

/** The deepest nesting of the tree; the server refuses more than 4 levels (R-CI-010). */
export function depthOf(n: CondNode): number {
  if (n.kind === 'leaf') return 1;
  if (n.kind === 'not') return 1 + depthOf(n.child);
  return 1 + n.children.reduce((m, c) => Math.max(m, depthOf(c)), 0);
}

export function leafCount(n: CondNode): number {
  if (n.kind === 'leaf') return 1;
  if (n.kind === 'not') return leafCount(n.child);
  return n.children.reduce((s, c) => s + leafCount(c), 0);
}

/* ---- the claim tester ---- */

/**
 * The sample with the values a mapping's condition asks for: for each `equals`, `in` and positive
 * `present` leaf of its top-level `all` (and the `all` groups inside it), the first literal. The tester
 * opens with it, so a mapping starts out matching and the user changes one claim to see a leaf fail.
 */
export function claimsSatisfying(base: Record<string, unknown>, c: CiCondition): Record<string, unknown> {
  const out = { ...base };
  const walk = (n: CiCondition): void => {
    if (n.all) {
      n.all.forEach(walk);
      return;
    }
    if (!n.claim || n.any || n.not) return;
    if (n.equals !== undefined) out[n.claim] = String(n.equals);
    else if (n.in !== undefined && n.in.length > 0) out[n.claim] = String(n.in[0]);
    else if (n.present === true && out[n.claim] === undefined) out[n.claim] = 'x';
  };
  walk(c);
  return out;
}

export type ClaimsInput =
  | { readonly kind: 'claims'; readonly claims: Record<string, unknown> }
  | { readonly kind: 'jwt'; readonly claims: Record<string, unknown>; readonly stillValid: boolean }
  | { readonly kind: 'error'; readonly reason: 'empty' | 'not-json' | 'not-object' | 'bad-token' };

const COMPACT_JWT = /^[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]*$/;

function decodeSegment(segment: string): unknown {
  const padded = segment.replace(/-/g, '+').replace(/_/g, '/').padEnd(Math.ceil(segment.length / 4) * 4, '=');
  const bytes = Uint8Array.from(atob(padded), (c) => c.charCodeAt(0));
  return JSON.parse(new TextDecoder().decode(bytes));
}

const isObject = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null && !Array.isArray(v);

/**
 * Reads the text of the tester (R-UI-036): a JSON object, or a compact JWT whose header and payload
 * are decoded here without any signature check. The signature segment is never looked at and never
 * leaves this function: the caller keeps the claims and discards the token. `stillValid` is true when
 * `exp` lies after `nowSeconds`, so the user is told the pasted token is still a credential.
 */
export function parseClaimsInput(text: string, nowSeconds: number): ClaimsInput {
  const trimmed = text.trim();
  if (trimmed === '') return { kind: 'error', reason: 'empty' };
  if (COMPACT_JWT.test(trimmed)) {
    try {
      const [header, payload] = trimmed.split('.') as [string, string, string];
      if (!isObject(decodeSegment(header))) return { kind: 'error', reason: 'bad-token' };
      const claims = decodeSegment(payload);
      if (!isObject(claims)) return { kind: 'error', reason: 'bad-token' };
      const exp = claims['exp'];
      return { kind: 'jwt', claims, stillValid: typeof exp === 'number' && exp > nowSeconds };
    } catch {
      return { kind: 'error', reason: 'bad-token' };
    }
  }
  let parsed: unknown;
  try {
    parsed = JSON.parse(trimmed);
  } catch {
    return { kind: 'error', reason: 'not-json' };
  }
  return isObject(parsed) ? { kind: 'claims', claims: parsed } : { kind: 'error', reason: 'not-object' };
}
