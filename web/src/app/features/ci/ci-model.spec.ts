import { describe, expect, it } from 'vitest';
import { CiCondition, CiMapping } from '../../api/ci-api';
import { sampleMapping, sampleProfiles } from '../../api/testing/fakes-ci';
import { factsOf, sampleClaimsOf } from './ci-profiles';
import {
  claimsSatisfying,
  conditionFromNode,
  depthOf,
  editAt,
  emptyMappingForm,
  foldedPins,
  formFromMapping,
  inputFromForm,
  leafCount,
  missingWritePins,
  newGroup,
  newLeaf,
  nextPriority,
  nodeAt,
  nodeFromCondition,
  parseClaimsInput,
  pinsProject,
  requiresProtectedRef,
  summarizeCondition,
  summarizeGrants,
  unprotectedWrite,
  withPin,
  withProtectedRef,
} from './ci-model';

const b64url = (v: unknown): string =>
  btoa(String.fromCharCode(...new TextEncoder().encode(JSON.stringify(v))))
    .replace(/\+/g, '-')
    .replace(/\//g, '_')
    .replace(/(?<!=)=+$/, '');
const jwt = (claims: unknown): string => `${b64url({ alg: 'RS256', typ: 'JWT' })}.${b64url(claims)}.c2lnbmF0dXJl`;

describe('The condition model (R-UI-035, R-CI-010)', () => {
  const tree: CiCondition = {
    all: [
      { claim: 'namespace_id', in: ['4711', '4712'] },
      { claim: 'ref_protected', equals: true },
      { any: [{ claim: 'pipeline_source', equals: 'push' }, { claim: 'pipeline_source', equals: 'web' }] },
      { not: { claim: 'environment_action', in: ['prepare', 'verify'] } },
      { claim: 'project_path', glob: 'acme/**', ignoreCase: true },
      { claim: 'ref', regex: 'v[0-9]+' },
      { claim: 'environment', present: false },
      { path: ['job_config', 'url'], equals: 'x' },
    ],
  };

  it('R-UI-035 a condition survives the trip through the builder model unchanged', () => {
    expect(conditionFromNode(nodeFromCondition(tree))).toEqual(tree);
  });

  it('R-UI-035 the summary reads like the spec examples', () => {
    expect(summarizeCondition({ claim: 'namespace_id', in: ['4711'] })).toBe('namespace_id in [4711]');
    expect(summarizeCondition({ claim: 'ref_protected', equals: true })).toBe('ref_protected = true');
    const s = summarizeCondition(tree);
    expect(s).toContain('namespace_id in [4711, 4712]');
    expect(s).toContain('(pipeline_source = push or pipeline_source = web)');
    expect(s).toContain('not environment_action in [prepare, verify]');
    expect(s).toContain('job_config.url = x');
  });

  it('R-UI-035 a boolean claim is written as a boolean, other claims keep their text', () => {
    const c = conditionFromNode(newGroup('all', [newLeaf('ref_protected', { value: 'true' }), newLeaf('ref', { value: 'true' })]));
    expect(c).toEqual({ all: [{ claim: 'ref_protected', equals: true }, { claim: 'ref', equals: 'true' }] });
  });

  it('R-UI-035 an in list takes lines and commas and drops empty entries', () => {
    expect(conditionFromNode(newLeaf('namespace_id', { operator: 'in', value: '4711, 4712\n\n4713' }))).toEqual({
      claim: 'namespace_id',
      in: ['4711', '4712', '4713'],
    });
  });

  it('R-UI-035 edits by path change one node, remove another and keep the rest', () => {
    const root = nodeFromCondition({ all: [{ claim: 'a', equals: 'x' }, { any: [{ claim: 'b', equals: 'y' }] }] });
    const changed = editAt(root, [1, 0], (n) => ({ ...n, claim: 'c' }) as typeof n)!;
    expect(conditionFromNode(changed)).toEqual({ all: [{ claim: 'a', equals: 'x' }, { any: [{ claim: 'c', equals: 'y' }] }] });
    const removed = editAt(root, [0], () => null)!;
    expect(conditionFromNode(removed)).toEqual({ all: [{ any: [{ claim: 'b', equals: 'y' }] }] });
    expect(nodeAt(root, [1, 0])?.kind).toBe('leaf');
    expect(depthOf(root)).toBe(3);
    expect(leafCount(root)).toBe(2);
  });
});

const gitlab = factsOf(sampleProfiles(), { kind: 'gitlab', publicIssuer: true, pinClaims: ['project_id', 'namespace_id'] });

describe('The rules the editor mirrors (R-CI-011, R-CI-010, R-CI-032)', () => {
  it('R-CI-011 a writing grant without ref_protected = true is flagged, the option or the leaf clears it', () => {
    const m = sampleMapping({ match: { all: [{ claim: 'namespace_id', in: ['4711'] }] } });
    const form = formFromMapping(m);
    expect(unprotectedWrite(form, gitlab)).toBe(true);
    expect(unprotectedWrite({ ...form, allowUnprotectedRefs: true }, gitlab)).toBe(false);
    const fixed = { ...form, match: withProtectedRef(form.match, ['ref_protected']) };
    expect(requiresProtectedRef(fixed.match, ['ref_protected'])).toBe(true);
    expect(unprotectedWrite(fixed, gitlab)).toBe(false);
  });

  it('R-CI-011 a read-only mapping needs no protected ref', () => {
    const m: CiMapping = sampleMapping({ match: { all: [{ claim: 'namespace_id', in: ['1'] }] }, grants: { policies: ['p'] } });
    expect(unprotectedWrite(formFromMapping(m), gitlab)).toBe(false);
  });

  it('R-CI-010 a project is pinned by an equals or in leaf of an ID claim of the issuer in the top-level all', () => {
    expect(pinsProject(nodeFromCondition({ all: [{ claim: 'project_id', equals: '4242' }] }), gitlab.pinClaims)).toBe(true);
    expect(pinsProject(nodeFromCondition({ all: [{ claim: 'project_path', equals: 'a/b' }] }), gitlab.pinClaims)).toBe(false);
    expect(pinsProject(nodeFromCondition({ any: [{ claim: 'project_id', equals: '4242' }] }), gitlab.pinClaims)).toBe(false);
  });

  it('R-CI-010 a leaf that ignores case is no pin: the pin rules skip it, and a one-click ID goes into an exact leaf beside it', () => {
    const folded = nodeFromCondition({ all: [{ claim: 'project_id', equals: '4242', ignoreCase: true }] });
    expect(pinsProject(folded, gitlab.pinClaims)).toBe(false);
    expect(foldedPins(folded, [['project_id'], ['namespace_id']])).toEqual([['project_id']]);
    expect(conditionFromNode(withPin(folded, 'project_id', '4243'))).toEqual({
      all: [
        { claim: 'project_id', in: ['4243'] },
        { claim: 'project_id', equals: '4242', ignoreCase: true },
      ],
    });
    const bitbucket = factsOf(sampleProfiles(), { kind: 'bitbucket', publicIssuer: true });
    const branch = nodeFromCondition({ all: [{ claim: 'repositoryUuid', equals: '{r}' }, { claim: 'branchName', equals: 'main', ignoreCase: true }] });
    expect(missingWritePins({ ...formFromMapping(sampleMapping()), match: branch }, bitbucket)).toEqual([['branchName']]);
    // A glob pins nothing with or without the modifier: the note is for a leaf that would be a pin.
    expect(foldedPins(nodeFromCondition({ all: [{ claim: 'project_id', glob: '42*', ignoreCase: true }] }), [['project_id']])).toEqual([]);
  });

  it('R-CI-032 a write on Bitbucket pins repository and branch with equals; on Kubernetes the namespace and the service account', () => {
    const bitbucket = factsOf(sampleProfiles(), { kind: 'bitbucket', publicIssuer: true });
    expect(bitbucket.unconfirmed).toBe('branch');
    const write = formFromMapping(sampleMapping({ match: { all: [{ claim: 'workspaceUuid', equals: '{w}' }] } }));
    expect(unprotectedWrite(write, bitbucket)).toBe(false);
    expect(missingWritePins(write, bitbucket)).toEqual([['repositoryUuid'], ['branchName']]);
    const pinned = { ...write, match: nodeFromCondition({ all: [{ claim: 'repositoryUuid', equals: '{r}' }, { claim: 'branchName', equals: 'main' }] }) };
    expect(missingWritePins(pinned, bitbucket)).toEqual([]);
    const k8s = factsOf(sampleProfiles(), {
      kind: 'generic',
      recipe: 'kubernetes',
      publicIssuer: false,
      protectionClaim: null,
      repositoryClaim: ['kubernetes.io', 'serviceaccount', 'uid'],
      refClaim: null,
    });
    expect(k8s.unconfirmed).toBe('identity');
    const nsOnly = { ...write, match: nodeFromCondition({ all: [{ path: ['kubernetes.io', 'namespace'], equals: 'ci' }] }) };
    expect(missingWritePins(nsOnly, k8s)).toEqual([['kubernetes.io', 'serviceaccount', 'uid']]);
  });

  it('R-CI-009 the next priority is the next multiple of ten', () => {
    expect(nextPriority([])).toBe(10);
    expect(nextPriority([{ priority: 10 }, { priority: 100 }])).toBe(110);
    expect(nextPriority([{ priority: 105 }])).toBe(110);
  });

  it('R-CI-013 a project mapping sends no groups and the write body carries the resolved options', () => {
    const form = { ...emptyMappingForm(10), groups: ['g'], policies: ['web-read'], name: 'web-x' };
    expect(inputFromForm(form, 'web').grants.groups).toBeUndefined();
    expect(inputFromForm(form, null).grants.groups).toEqual(['g']);
    expect(inputFromForm(form, null).options).toEqual({ allowUnprotectedRefs: false });
    expect('subjectKinds' in inputFromForm(form, null)).toBe(false);
  });

  it('R-UI-035 the grants summary names policies, groups and inline grants', () => {
    const lines = summarizeGrants(sampleMapping().grants);
    expect(lines[0]).toContain('ci-read-internal');
    expect(lines[1]).toBe('read, deploy: npm-internal · @team-a/*');
  });
});

describe('The claim input of the tester (R-UI-036)', () => {
  const now = 1_800_000_000;

  it('R-UI-036 a JSON object is taken as claims', () => {
    expect(parseClaimsInput('{"ref":"main"}', now)).toEqual({ kind: 'claims', claims: { ref: 'main' } });
  });

  it('R-UI-036 a compact token is decoded to its claims, header and payload only, and says whether exp lies ahead', () => {
    const live = parseClaimsInput(jwt({ ref: 'main', exp: now + 60 }), now);
    expect(live).toEqual({ kind: 'jwt', claims: { ref: 'main', exp: now + 60 }, stillValid: true });
    const dead = parseClaimsInput(jwt({ ref: 'main', exp: now - 60 }), now);
    expect(dead).toMatchObject({ kind: 'jwt', stillValid: false });
    const none = parseClaimsInput(jwt({ ref: 'main' }), now);
    expect(none).toMatchObject({ kind: 'jwt', stillValid: false });
  });

  it('R-UI-036 the claims of a token keep their unicode text', () => {
    expect(parseClaimsInput(jwt({ user_login: 'ünïcode' }), now)).toMatchObject({ claims: { user_login: 'ünïcode' } });
  });

  it('R-UI-036 other input is refused with a reason', () => {
    expect(parseClaimsInput('  ', now)).toEqual({ kind: 'error', reason: 'empty' });
    expect(parseClaimsInput('not json', now)).toEqual({ kind: 'error', reason: 'not-json' });
    expect(parseClaimsInput('[1]', now)).toEqual({ kind: 'error', reason: 'not-object' });
    expect(parseClaimsInput('aaa.bbb.ccc', now)).toEqual({ kind: 'error', reason: 'bad-token' });
  });

  it('R-UI-036 the sample is the token of the issuer profile and starts out matching the mapping it is opened from', () => {
    const base = sampleClaimsOf(sampleProfiles()[0]!, 'https://gitlab.example.com', 'https://quader.example.com', now)!;
    for (const claim of ['iss', 'aud', 'sub', 'namespace_id', 'project_id', 'project_path', 'ref', 'ref_type', 'ref_protected', 'pipeline_source', 'job_id', 'iat', 'nbf', 'exp']) {
      expect(base, claim).toHaveProperty(claim);
    }
    const tuned = claimsSatisfying(base, { all: [{ claim: 'namespace_id', in: ['9000'] }, { claim: 'ref_protected', equals: true }, { claim: 'ref', glob: 'v*' }] });
    expect(tuned['namespace_id']).toBe('9000');
    expect(tuned['ref_protected']).toBe('true');
    expect(tuned['ref']).toBe('main');
  });
});
