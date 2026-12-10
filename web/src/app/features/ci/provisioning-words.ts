import { CiCondition, CiMapping, CiMappingInput, CiPickCondition } from '../../api/ci-api';
import { ProfileFacts } from './ci-profiles';

/*
 * The words and the body of a provisioning choice (R-CI-040): what the list and the dialog say of a choice's pipeline, and what the
 * dialog sends. Pure functions, no state.
 */

/** What a row says of a choice's pipeline (R-CI-040): the repository, its branch and its environment, as the pick named them. */
export interface ChoiceWords {
  /** The repository's path the picker labelled its ID with, else the pinned value; the choice's name where nothing is pinned. */
  readonly pipeline: string;
  readonly branch: string | null;
  readonly environment: string | null;
}

/** The value a leaf compares: its `equals`, or the values of its `in`; null for any other leaf. */
function leafValues(leaf: CiCondition): readonly string[] | null {
  if (leaf.equals !== undefined && leaf.equals !== null) return [String(leaf.equals)];
  if (leaf.in) return leaf.in.map((v) => String(v));
  return null;
}

/** Whether a leaf tests the claim of the role (a top-level claim, or a nested one by its path). */
function tests(leaf: CiCondition, claim: readonly string[] | null): boolean {
  if (!claim || claim.length === 0) return false;
  if (claim.length === 1) return leaf.claim === claim[0] && !leaf.path?.length;
  return JSON.stringify(leaf.path ?? []) === JSON.stringify(claim);
}

/**
 * A choice's pipeline in words (R-CI-040, Q-UI-1912): the top-level leaves of its condition read by the roles of the issuer's CI
 * system. The repository is the first pin claim's value with the picker's label (the path beside the immutable ID, R-CI-038), the
 * branch the ref without `refs/heads/`, the environment the environment claim's value. A condition the API wrote without a pin
 * names the choice.
 */
export function choiceWords(m: Pick<CiMapping, 'name' | 'match' | 'labels'>, facts: Pick<ProfileFacts, 'pinClaims' | 'ref' | 'environment'>): ChoiceWords {
  const leaves = m.match.all ?? [m.match];
  const named = (values: readonly string[]): string => values.map((v) => m.labels[v] ?? v).join(', ');
  let pipeline: string | null = null;
  for (const pin of facts.pinClaims) {
    const leaf = leaves.find((l) => l.claim === pin && leafValues(l));
    if (leaf) {
      pipeline = named(leafValues(leaf)!);
      break;
    }
  }
  const valueOf = (claim: readonly string[] | null): string | null => {
    const leaf = leaves.find((l) => tests(l, claim) && leafValues(l));
    return leaf ? named(leafValues(leaf)!) : null;
  };
  const ref = valueOf(facts.ref);
  return {
    pipeline: pipeline ?? m.name,
    branch: ref ? ref.replace(/^refs\/heads\//, '') : null,
    environment: valueOf(facts.environment),
  };
}

/** What the plain form and its More settings hold. */
export interface ChoiceDraft {
  readonly name: string;
  readonly priority: number;
  readonly picked: CiPickCondition;
  /** `all`, or the project keys and patterns the choice administers. */
  readonly projects: 'all' | readonly string[];
  /** The repositories the token also reads (R-CI-040: the installation's Terraform repositories preselected). */
  readonly reads: readonly string[];
  readonly maxTtlSeconds: number | null;
  readonly description: string;
}

/**
 * The body of a new choice (R-CI-040, Q-CI-137): the pick's condition with its labels, what it administers, and a read of the
 * repositories it also reads as its one inline grant; no grant where it reads none, which the tier allows.
 */
export function provisioningInput(d: ChoiceDraft): CiMappingInput {
  return {
    name: d.name,
    description: d.description,
    priority: d.priority,
    enabled: true,
    match: d.picked.match,
    labels: { ...d.picked.labels },
    grants: d.reads.length > 0 ? { inline: [{ repositories: [...d.reads], packages: { include: ['**'] }, actions: ['read'] }] } : {},
    maxTtlSeconds: d.maxTtlSeconds,
    provisioning: { projects: d.projects === 'all' ? 'all' : [...d.projects] },
  };
}

/**
 * The name a choice starts with (Q-CI-137): the picked repository's last part, and its environment where one is pinned, in the
 * characters a mapping's name may hold, unique among the issuer's choices (`-2`, `-3`, …).
 */
export function suggestedName(words: Pick<ChoiceWords, 'pipeline' | 'environment'>, taken: readonly string[]): string {
  const slug = (s: string): string =>
    s
      .toLowerCase()
      .replace(/[^a-z0-9._-]+/g, '-')
      .replace(/^[^a-z0-9]+/, '')
      .replace(/(?<!-)-+$/, '');
  const last = words.pipeline.split('/').filter((p) => p !== '').pop() ?? '';
  let base = [slug(last), words.environment ? slug(words.environment) : ''].filter((p) => p !== '').join('-');
  if (base.length < 2) base = 'provisioning';
  base = base.slice(0, 60).replace(/(?<![^a-z0-9])[^a-z0-9]+$/, '');
  let name = base;
  for (let n = 2; taken.includes(name); n++) name = `${base}-${n}`;
  return name;
}

