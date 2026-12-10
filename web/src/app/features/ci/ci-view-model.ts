import { CiGrants, CiInlineGrant, CiMapping, CiMappingInput, CiViewGrant, CiViewPin } from '../../api/ci-api';

/**
 * The words and the edits of the CI view (R-CI-036, R-UI-279): what a pipeline is called, what its pins and its grants say, and the
 * body of an in-place edit, which is the mapping's own PUT with the whole representation (Q-CI-75).
 */

/** What a pipeline row shows of a pipeline. */
export interface PipelineLike {
  readonly issuerKind: string;
  readonly pin: CiViewPin;
  readonly name: string | null;
  readonly ref: readonly string[];
}

/** The word a CI system has for the tenant a mapping may pin: a GitLab group, a GitHub organization, a Bitbucket workspace. */
function tenantSentence(kind: string, values: string): string {
  switch (kind) {
    case 'gitlab':
      return $localize`:@@ci.view.tenant-gitlab:Every project of group ${values}:id:`;
    case 'github':
      return $localize`:@@ci.view.tenant-github:Every repository of organization ${values}:id:`;
    case 'bitbucket':
      return $localize`:@@ci.view.tenant-bitbucket:Every repository of workspace ${values}:id:`;
    default:
      return $localize`:@@ci.view.tenant-other:Every repository of tenant ${values}:id:`;
  }
}

/**
 * What a pipeline is called (R-CI-036): the picker's label (R-CI-038), else the path its newest exchange carried, else the pinned values;
 * a tenant pin and no pin say what they reach.
 */
export function pipelineName(p: PipelineLike): string {
  const values = p.pin.values.join(', ');
  switch (p.pin.kind) {
    case 'tenant':
      return tenantSentence(p.issuerKind, p.name ?? values);
    case 'none':
      return $localize`:@@ci.view.unpinned:Every job its condition matches`;
    case 'every-job':
      return $localize`:@@ci.view.every-job:Every job`;
    default:
      return p.name ?? values;
  }
}

/** The second line of a pipeline: the pinned ID where the name is a path, the ref and the environment. Empty when nothing is pinned. */
export function pipelinePins(p: PipelineLike & { readonly environment?: readonly string[] }): string {
  // The every-job mapping reads what it names and, as every token of a private issuer, every internal repository (R-CI-039, H-1052).
  if (p.pin.kind === 'every-job') return $localize`:@@ci.view.every-job-internal:and every internal repository`;
  const parts: string[] = [];
  // The pinned ID where the name is the path of its newest exchange; the claim's name is the issuer's word, not the reader's.
  if ((p.pin.kind === 'repository' || p.pin.kind === 'tenant') && p.name && p.name !== p.pin.values.join(', ')) parts.push($localize`:@@ci.view.id:ID ${p.pin.values.join(', ')}:id:`);
  if (p.ref.length > 0) parts.push($localize`:@@ci.view.ref:ref ${p.ref.join(', ')}:ref:`);
  if ((p.environment ?? []).length > 0) parts.push($localize`:@@ci.view.environment:environment ${p.environment!.join(', ')}:environment:`);
  return parts.join(' · ');
}

/** The actions as one text, in the API's order. */
export function actionsText(actions: readonly string[]): string {
  return actions.join(', ');
}

/** Whether the actions change content. */
export function writesAny(actions: readonly string[]): boolean {
  return actions.some((a) => a === 'deploy' || a === 'overwrite' || a === 'delete');
}

/** The name of a grant's source: the policy, the group and its policy, or the inline grant by its number. */
export function grantSource(g: CiViewGrant): string {
  switch (g.kind) {
    case 'policy':
      return $localize`:@@ci.view.grant-policy:Policy ${g.policy ?? ''}:policy:`;
    case 'group':
      return $localize`:@@ci.view.grant-group:Group ${g.group ?? ''}:group: through ${g.policy ?? ''}:policy:`;
    default:
      return $localize`:@@ci.view.grant-inline:Inline grant ${(g.ordinal ?? 0) + 1}:number:`;
  }
}

/** The repositories a grant reaches, as the row's second line counts them: "3 repositories", "decided per job". */
export function reachText(count: number, templated: boolean): string {
  if (templated && count === 0) return $localize`:@@ci.view.per-job:decided per job`;
  const repos = count === 1 ? $localize`:@@ci.view.one-repository:1\u00a0repository` : $localize`:@@ci.view.repositories:${count}:count:\u00a0repositories`;
  return templated ? $localize`:@@ci.view.repositories-and-job:${repos}:repositories: and more per job` : repos;
}

/** The whole representation of a mapping as its PUT takes it, with a change (Q-CI-75: the view adds no write of its own). */
export function mappingInputOf(m: CiMapping, change: Partial<Pick<CiMappingInput, 'enabled' | 'grants'>> = {}): CiMappingInput {
  const grants = change.grants ?? m.grants;
  return {
    name: m.name,
    description: m.description,
    priority: m.priority,
    enabled: change.enabled ?? m.enabled,
    match: m.match,
    grants: {
      policies: [...(grants.policies ?? [])],
      // A project's mapping lists no group (Q-CI-26).
      ...(m.project ? {} : { groups: [...(grants.groups ?? [])] }),
      inline: (grants.inline ?? []).map((g) => ({ ...g })),
      ...(grants.serviceAccounts?.length && !m.project ? { serviceAccounts: [...grants.serviceAccounts] } : {}),
      // What follows the job's subject (R-CI-024) stays as stored: an edit here changes only what the view shows.
      ...(grants.groupsFromClaim ? { groupsFromClaim: { ...grants.groupsFromClaim, allowed: [...grants.groupsFromClaim.allowed] } } : {}),
      ...(grants.triggeringUser ? { triggeringUser: { ...grants.triggeringUser } } : {}),
    },
    maxTtlSeconds: m.maxTtlSeconds,
    options: { ...m.options },
    // A save replaces the mapping, and an absent member clears its labels: the view changes no condition, so they stay as stored (R-CI-038).
    labels: { ...m.labels },
    // What a provisioning choice administers is required on its replace (R-CI-040) and stays as stored.
    ...(m.provisioning ? { provisioning: m.provisioning } : {}),
  };
}

/**
 * The notes of a mapping whose grants follow the job's subject (R-CI-024): the view resolves policies, groups and inline grants only, so
 * it says what it does not count, and that a bound job does only what its person may do.
 */
export function derivedNotes(g: CiGrants): string[] {
  const out: string[] = [];
  const accounts = g.serviceAccounts ?? [];
  const claim = g.groupsFromClaim?.claim;
  if (accounts.length > 0 && claim) {
    out.push($localize`:@@ci.view.derived-both:Also gives what the service accounts ${accounts.join(', ')}:accounts: may do and what the groups named in the claim ${claim}:claim: may do; not counted here.`);
  } else if (accounts.length > 0) {
    out.push($localize`:@@ci.view.derived-accounts:Also gives what the service accounts ${accounts.join(', ')}:accounts: may do; not counted here.`);
  } else if (claim) {
    out.push($localize`:@@ci.view.derived-claim:Also gives what the groups named in the claim ${claim}:claim: may do; not counted here.`);
  }
  if (g.triggeringUser) out.push($localize`:@@ci.view.derived-bound:A job does only what the person who started it may do.`);
  return out;
}

function inlineOf(m: CiMapping, ordinal: number, f: (g: CiInlineGrant) => CiInlineGrant | null): CiMappingInput {
  const inline = (m.grants.inline ?? []).flatMap((g, n) => {
    if (n !== ordinal) return [g];
    const next = f(g);
    return next ? [next] : [];
  });
  return mappingInputOf(m, { grants: { ...m.grants, inline } });
}

/** The mapping with an inline grant's actions replaced. */
export function withInlineActions(m: CiMapping, ordinal: number, actions: readonly string[]): CiMappingInput {
  return inlineOf(m, ordinal, (g) => ({ ...g, actions: [...actions] as CiInlineGrant['actions'] }));
}

/** The mapping without one repository selector of an inline grant. */
export function withoutSelector(m: CiMapping, ordinal: number, selector: string): CiMappingInput {
  return inlineOf(m, ordinal, (g) => ({ ...g, repositories: g.repositories.filter((r) => r !== selector) }));
}

/**
 * The mapping without one grant: an inline grant by its number, a policy or a group from its lists. A project mapping lists its
 * project's policies by their bare names, the view names them with the project.
 */
export function withoutGrant(m: CiMapping, g: CiViewGrant): CiMappingInput {
  if (g.kind === 'inline') return inlineOf(m, g.ordinal ?? -1, () => null);
  const bare = (name: string): string => (m.project && name.startsWith(`${m.project}/`) ? name.slice(m.project.length + 1) : name);
  if (g.kind === 'policy') {
    return mappingInputOf(m, { grants: { ...m.grants, policies: (m.grants.policies ?? []).filter((p) => p !== bare(g.policy ?? '')) } });
  }
  return mappingInputOf(m, { grants: { ...m.grants, groups: (m.grants.groups ?? []).filter((x) => x !== g.group) } });
}
