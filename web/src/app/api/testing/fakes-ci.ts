import { Injectable, Provider } from '@angular/core';
import {
  CiApi,
  CiCondition,
  CiDelegation,
  CiDelegationInput,
  CiEvaluateRequest,
  CiEvaluateResult,
  CiGrants,
  CiInlineGrant,
  CiIssuance,
  CiIssuanceDetail,
  CiIssuer,
  CiIssuerChoice,
  CiIssuerCreate,
  CiIssuerInput,
  CiKeyStatus,
  CiLeafResult,
  CiMapping,
  CiMappingInput,
  CiProfile,
  CiPick,
  CiPickCondition,
  CiRevokeRequest,
  CiTraceEntry,
  CiViewFilters,
  CiViewGrant,
  CiViewPipeline,
  CiViewRepository,
  CiViewRepositoryFact,
  CiWarning,
  IssuanceFilters,
  SnippetFormat,
} from '../ci-api';
import { ConnectionTestResult, ConnectionTestRun, ConnectionTestStage } from '../connection-test';
import { Page, PageFetcher } from '../pagination';
import { ApiError, FieldProblem } from '../problem';
import { Schema } from '../types';
import { Versioned } from '../repositories-api';

/*
 * In-memory fake of the CI service (R-UI-035, R-UI-036, R-UI-047 component tier), written against the
 * contract of docs/developer/ci-federation.md. It models what the screens
 * depend on: the `ETag` of a replace (412), a configuration issuer that refuses writes, the
 * validation codes of an issuer, the save-time rules and warnings of a mapping, a priority that is
 * taken (409), the bounds of a project's mapping, a dry run that evaluates the stored mappings in
 * tier and priority order with the leaves of each, the issuances with their filters and the bulk
 * revoke.
 */

const problem = (status: number, code: string, extra: Record<string, unknown> = {}): ApiError =>
  new ApiError(status, { code, ...extra }, 'req-1');

/** A member refused by a rule the specification names by its own code (R-CI-009 to R-CI-013): that code answers the 422 as well. */
const refused = (pointer: string, code: string): ApiError =>
  new ApiError(422, { code, errors: [{ pointer, code: 'invalid_value', reason: 'refused', problem: code, detail: code }] }, 'req-1');

/** A member that breaks the rule `reason` of the API's field errors (R-API-009). */
const invalid = (pointer: string, reason: Schema<'FieldReason'>): ApiError =>
  new ApiError(422, { code: 'validation_failed', errors: [{ pointer, code: 'invalid_value', reason, detail: reason }] }, 'req-1');

/** A member that is missing (R-API-009). */
const required = (pointer: string): ApiError =>
  new ApiError(422, { code: 'validation_failed', errors: [{ pointer, code: 'required', detail: 'is required' }] }, 'req-1');

export function sampleIssuer(over: Partial<CiIssuer> = {}): CiIssuer {
  return {
    name: 'gitlab-com',
    kind: 'gitlab',
    issuer: 'https://gitlab.example.com',
    description: 'The company GitLab',
    enabled: true,
    discoveryUrl: null,
    jwksUri: null,
    allowedAudiences: ['https://quader.example.com', 'npm:quader.example.com'],
    exclusiveAudience: true,
    allowedAlgorithms: ['RS256'],
    allowedTyp: ['JWT'],
    allowMissingTyp: true,
    clockSkewSeconds: 60,
    requiredClaims: ['project_id', 'namespace_id', 'ref_protected'],
    publicIssuer: false,
    pinClaims: ['project_id', 'namespace_id'],
    singleUseSubjectTokens: false,
    maxTtlSeconds: null,
    caBundleRef: null,
    useOutboundProxy: false,
    availableToProjects: true,
    browseProvider: null,
    recipe: null,
    protectionClaim: null,
    repositoryClaim: null,
    refClaim: null,
    environmentClaim: null,
    toleratedAudiences: [],
    unconfirmedProtection: null,
    source: 'api',
    removedFromConfiguration: false,
    mappingCount: 0,
    keys: { usable: 2, ignored: 0, fetchedAt: '2026-11-02T08:00:00Z', lastError: null, lastErrorAt: null },
    version: 1,
    createdAt: '2026-11-01T08:00:00Z',
    updatedAt: '2026-11-01T08:00:00Z',
    ...over,
  };
}

export function sampleMapping(over: Partial<CiMapping> = {}): CiMapping {
  return {
    name: 'team-a-release',
    description: 'Protected tags of team-a publish',
    priority: 100,
    enabled: true,
    unconfirmedProtection: null,
    match: {
      all: [
        { claim: 'namespace_id', in: ['4711'] },
        { claim: 'ref_protected', equals: true },
      ],
    },
    grants: {
      policies: ['ci-read-internal'],
      groups: [],
      inline: [
        {
          repositories: ['npm-internal'],
          packages: { include: ['@team-a/*'] },
          actions: ['read', 'deploy'],
          ownership: 'bind_project',
        },
      ],
    },
    maxTtlSeconds: 1800,
    options: { allowUnprotectedRefs: false },
    labels: {},
    tier: 'system',
    issuer: 'gitlab-com',
    version: 1,
    createdBy: 'user:alice',
    createdAt: '2026-11-01T09:00:00Z',
    updatedAt: '2026-11-01T09:00:00Z',
    ...over,
  };
}

/** A delegation of the sample issuer's mappings (R-CI-023): GitLab project 4242 of team A publishes on web/npm-team-*. */
export function sampleDelegation(over: Partial<CiDelegation> = {}): CiDelegation {
  const id = over.id ?? '0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1d21';
  return {
    id,
    issuer: 'gitlab-com',
    tier: `delegation:${id}`,
    delegate: 'group:team-a',
    allowedRepositoryIds: ['4242'],
    allowedTenantIds: [],
    allowedRepositories: ['web/npm-team-*'],
    allowedActions: ['read', 'deploy'],
    maxTtlSeconds: 900,
    description: 'Team A publishes its packages from its own pipelines.',
    mappingCount: 0,
    version: 1,
    createdBy: 'user:alice',
    createdAt: '2026-12-07T09:00:00Z',
    updatedAt: '2026-12-07T09:00:00Z',
    issuerProfile: {
      name: 'gitlab-com',
      kind: 'gitlab',
      issuer: 'https://gitlab.example.com',
      publicIssuer: false,
      recipe: null,
      pinClaims: ['project_id', 'namespace_id'],
      protectionClaim: null,
      repositoryClaim: null,
      refClaim: null,
      environmentClaim: null,
      browseProvider: null,
    },
    ...over,
  };
}

/** The pins, repositories, actions and lifetime of a delegated mapping outside its delegation, as the server finds them (Q-CI-95). */
export function outsideDelegation(d: CiDelegation, input: CiMappingInput): FieldProblem[] {
  const out: FieldProblem[] = [];
  const add = (pointer: string, detail: string): void => void out.push({ pointer, code: 'invalid_value', reason: 'refused', problem: 'outside_delegation', detail });
  const g = input.grants;
  if ((g.policies ?? []).length > 0) add('/grants/policies', 'a delegated mapping grants inline only: it names no policy');
  if ((g.groups ?? []).length > 0) add('/grants/groups', 'a delegated mapping grants inline only: it names no group');
  const top = input.match.all ?? [input.match];
  const pins = (claim: string, ids: readonly string[]): boolean =>
    ids.length > 0 &&
    top.some((n) => n.claim === claim && (n.equals !== undefined || n.in !== undefined) && [...(n.in ?? [n.equals])].every((v) => ids.includes(String(v))));
  if (!pins('project_id', d.allowedRepositoryIds) && !pins('namespace_id', d.allowedTenantIds)) {
    add('/match', "the condition pins none of the delegation's IDs");
  }
  const covers = (sel: string): boolean =>
    d.allowedRepositories.some((b) => b === sel || b === '@any' || (b.endsWith('*') && !sel.includes('*') && sel.startsWith(b.slice(0, -1))));
  (g.inline ?? []).forEach((row, i) => {
    row.repositories.forEach((r, j) => {
      if (!covers(r)) add(`/grants/inline/${i}/repositories/${j}`, `the delegation grants on ${d.allowedRepositories.join(', ')}`);
    });
    row.actions.forEach((a, j) => {
      if (!(d.allowedActions as string[]).includes(a)) add(`/grants/inline/${i}/actions/${j}`, `the delegation allows the actions ${d.allowedActions.join(', ')}`);
    });
  });
  if (d.maxTtlSeconds !== null && (input.maxTtlSeconds == null || input.maxTtlSeconds > d.maxTtlSeconds)) {
    add('/maxTtlSeconds', `the delegation bounds a token's lifetime to ${d.maxTtlSeconds} seconds`);
  }
  return out;
}

export function sampleIssuance(over: Partial<CiIssuance> = {}): CiIssuance {
  return {
    tokenId: '11111111-1111-4111-8111-111111111111',
    issuer: 'gitlab-com',
    mappingNames: ['team-a-release'],
    jti: 'jti-1',
    repositoryId: '4242',
    repositoryPath: 'team-a/app',
    tenantId: '4711',
    runId: '555',
    jobId: '98765',
    ref: 'v1.0.0',
    refType: 'tag',
    refProtected: true,
    event: 'push',
    environment: null,
    sha: 'abc123',
    actorId: '7',
    actorLogin: 'alice',
    claims: { project_path: 'team-a/app', ref: 'v1.0.0' },
    grants: { inline: [{ repositories: ['npm-internal'], actions: ['read', 'deploy'] }] },
    groups: [],
    derived: { triggeringUserBound: false, serviceAccounts: [] },
    requestedScope: null,
    grantedScope: 'read deploy:npm-internal',
    issuedAt: '2026-11-02T08:00:00Z',
    expiresAt: '2026-11-02T08:15:00Z',
    revokedAt: null,
    active: true,
    state: 'active',
    clientIp: '203.0.113.9',
    userAgent: 'curl/8',
    ...over,
  };
}

const WRITES = new Set(['deploy', 'overwrite', 'delete']);

function stringify(v: unknown): string {
  return typeof v === 'string' ? v : JSON.stringify(v);
}

function globRegex(glob: string): RegExp {
  const escaped = glob
    .replace(/[.+^${}()|[\]\\]/g, '\\$&')
    .replace(/\*\*/g, '\uE000')
    .replace(/\*/g, '[^/]*')
    .replace(/\uE000/g, '.*')
    .replace(/\?/g, '[^/]');
  return new RegExp(`^${escaped}$`);
}

/** A leaf of a condition, evaluated against claims: the trace entry of the dry run (R-CI-019). */
function leaf(c: CiCondition, claims: Record<string, unknown>, pointer: string): CiLeafResult {
  const claim = c.claim ?? (c.path ?? []).join('.');
  const raw = c.path ? undefined : claims[claim];
  const absent = raw === undefined || raw === null;
  const actual = absent ? [] : [stringify(raw)];
  const fold = (s: string): string => (c.ignoreCase ? s.toLowerCase() : s);
  let operator = 'equals';
  let expected: string[];
  let passed: boolean;
  if (c.in !== undefined) {
    operator = 'in';
    expected = c.in.map(stringify);
    passed = !absent && expected.some((e) => fold(e) === fold(actual[0]!));
  } else if (c.glob !== undefined) {
    operator = 'glob';
    expected = [c.glob];
    passed = !absent && new RegExp(globRegex(fold(c.glob)).source).test(fold(actual[0]!));
  } else if (c.regex !== undefined) {
    operator = 'regex';
    expected = [c.regex];
    passed = !absent && new RegExp(`^(?:${c.regex})$`, c.ignoreCase ? 'i' : '').test(actual[0]!);
  } else if (c.present !== undefined) {
    operator = 'present';
    expected = [String(c.present)];
    passed = c.present ? !absent : absent;
  } else {
    expected = [stringify(c.equals)];
    passed = !absent && fold(expected[0]!) === fold(actual[0]!);
  }
  return { pointer, claim, operator, expected, actual, absent, passed };
}

/** The truth of a condition and the leaves it looked at, in order. */
function truth(c: CiCondition, claims: Record<string, unknown>, pointer: string, leaves: CiLeafResult[]): boolean {
  if (c.everyJob) return true;
  if (c.all) return c.all.map((x, i) => truth(x, claims, `${pointer}/all/${i}`, leaves)).every(Boolean);
  if (c.any) return c.any.map((x, i) => truth(x, claims, `${pointer}/any/${i}`, leaves)).some(Boolean);
  if (c.not) {
    const sub: CiLeafResult[] = [];
    const inner = truth(c.not, claims, `${pointer}/not`, sub);
    leaves.push(...sub.map((l) => ({ ...l, passed: !l.passed })));
    return !inner;
  }
  const result = leaf(c, claims, pointer);
  leaves.push(result);
  return result.passed;
}

function render(template: string, claims: Record<string, unknown>): string {
  return template.replace(/\{\{\s*([a-z_][a-z0-9_]*)(?:\s*\|\s*(slug|lower))?\s*\}\}/g, (_m, name: string, filter?: string) => {
    const value = String(claims[name] ?? '');
    if (filter === 'slug') return value.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '');
    return filter === 'lower' ? value.toLowerCase() : value;
  });
}

/** A profile as GET /api/v1/ci/profiles answers it (R-CI-031), trimmed to what the screens read. */
export function sampleProfile(over: Partial<CiProfile> = {}): CiProfile {
  return {
    id: 'gitlab',
    kind: 'gitlab',
    title: 'GitLab',
    hosts: [
      { id: 'gitlab.com', template: 'https://gitlab.com', public: true },
      { id: 'self-managed', template: 'https://{host}', param: 'host' },
    ],
    roles: {
      tenantId: ['namespace_id'],
      repositoryId: ['project_id'],
      repositoryPath: ['project_path'],
      ref: ['ref'],
      protection: ['ref_protected'],
      environment: ['environment'],
      event: ['pipeline_source'],
    },
    pinClaims: ['project_id', 'namespace_id', 'job_project_id', 'job_namespace_id'],
    requiredClaims: ['iss', 'aud', 'exp', 'sub', 'project_id'],
    singleUseSubjectTokens: false,
    publicIssuer: true,
    toleratedAudiences: [],
    audienceRequired: false,
    refFormat: 'bare',
    unconfirmedProtection: null,
    snippet: 'gitlab-ci',
    suggestions: [
      { claim: 'project_id', help: "The project's immutable ID." },
      { claim: 'namespace_id', help: "The group's immutable ID." },
      { claim: 'ref_protected', help: 'true on a protected branch or tag.' },
      { claim: 'pipeline_source', help: 'What started the pipeline.' },
    ],
    fixture: {
      source: 'recorded 2026-11-02 on GitLab 19.0.1-ee',
      claims: {
        sub: 'project_path:team-a/app:ref_type:branch:ref:main',
        namespace_id: '4711',
        namespace_path: 'team-a',
        project_id: '4242',
        project_path: 'team-a/app',
        ref: 'main',
        ref_type: 'branch',
        ref_protected: 'true',
        pipeline_source: 'push',
        environment: 'production',
        user_login: 'alice',
        job_id: '98765',
      },
    },
    ...over,
  };
}

/** The profiles the fake answers: GitLab, GitHub, Bitbucket and two recipes, enough for every case of the screens. */
export function sampleProfiles(): CiProfile[] {
  return [
    sampleProfile(),
    sampleProfile({
      id: 'github',
      kind: 'github',
      title: 'GitHub Actions',
      hosts: [
        { id: 'github.com', template: 'https://token.actions.githubusercontent.com', public: true },
        { id: 'enterprise-cloud', template: 'https://token.actions.githubusercontent.com/{slug}', param: 'slug' },
        { id: 'ghe.com', template: 'https://token.actions.{subdomain}.ghe.com', param: 'subdomain' },
        { id: 'enterprise-server', template: 'https://{host}/_services/token', param: 'host' },
      ],
      roles: { tenantId: ['repository_owner_id'], repositoryId: ['repository_id'], repositoryPath: ['repository'], ref: ['ref'], protection: ['ref_protected'], environment: ['environment'], event: ['event_name'] },
      pinClaims: ['repository_id', 'repository_owner_id', 'enterprise_id'],
      singleUseSubjectTokens: true,
      refFormat: 'full',
      snippet: 'github-actions',
      suggestions: [
        { claim: 'repository_id', help: "The repository's immutable ID." },
        { claim: 'ref', help: 'The full ref.' },
        { claim: 'event_name', help: 'What started the workflow.' },
      ],
      fixture: { source: 'documented https://docs.github.com/en/actions/reference/security/oidc', claims: { repository_id: '74', repository_owner_id: '65', repository: 'octo-org/octo-repo', ref: 'refs/heads/main', ref_protected: 'true', event_name: 'push' } },
    }),
    sampleProfile({
      id: 'bitbucket',
      kind: 'bitbucket',
      title: 'Bitbucket Pipelines',
      hosts: [{ id: 'bitbucket.org', template: 'https://api.bitbucket.org/2.0/workspaces/{workspace}/pipelines-config/identity/oidc', param: 'workspace' }],
      roles: { tenantId: ['workspaceUuid'], repositoryId: ['repositoryUuid'], ref: ['branchName'] },
      pinClaims: ['repositoryUuid', 'workspaceUuid'],
      toleratedAudiences: ['ari:cloud:bitbucket::workspace/*'],
      unconfirmedProtection: 'branch',
      snippet: 'bitbucket-pipelines',
      suggestions: [{ claim: 'repositoryUuid', help: "The repository's immutable UUID." }, { claim: 'branchName', help: 'The branch.' }],
      fixture: { source: 'documented https://docs.openfaas.com/openfaas-pro/iam/bitbucket-federation/', claims: { repositoryUuid: '{r}', workspaceUuid: '{w}', branchName: 'main' } },
    }),
    sampleProfile({
      id: 'jenkins',
      kind: 'generic',
      title: 'Jenkins',
      hosts: [{ id: 'self-managed', template: 'https://{host}/oidc', param: 'host' }],
      roles: { repositoryId: ['sub'], ref: ['branch'] },
      pinClaims: [],
      publicIssuer: false,
      unconfirmedProtection: 'branch',
      snippet: undefined,
      suggestions: [{ claim: 'branch', help: 'The branch.' }],
      fixture: { source: 'documented https://plugins.jenkins.io/oidc-provider/', claims: { sub: 'https://jenkins.example.com/job/app/', branch: 'main' } },
    }),
    sampleProfile({
      id: 'kubernetes',
      kind: 'generic',
      title: 'Kubernetes service accounts (Tekton, Argo Workflows)',
      hosts: [{ id: 'cluster', template: 'https://{host}', param: 'host' }],
      roles: { tenantId: ['kubernetes.io', 'namespace'], repositoryId: ['kubernetes.io', 'serviceaccount', 'uid'], identity: [['kubernetes.io', 'namespace'], ['kubernetes.io', 'serviceaccount', 'uid']] },
      pinClaims: [],
      publicIssuer: false,
      unconfirmedProtection: 'identity',
      snippet: undefined,
      suggestions: [{ claim: 'kubernetes.io', help: 'The namespace and the service account, as a path.' }],
      fixture: { source: 'documented https://kubernetes.io/docs/reference/access-authn-authz/service-accounts-admin/', claims: { sub: 'system:serviceaccount:ci:publisher', 'kubernetes.io': { namespace: 'ci', serviceaccount: { name: 'publisher', uid: '14ee3fa4' } } } },
    }),
    sampleProfile({
      id: 'entra',
      kind: 'generic',
      title: 'Azure DevOps via Microsoft Entra',
      hosts: [{ id: 'login.microsoftonline.com', template: 'https://login.microsoftonline.com/{tenant}/v2.0', param: 'tenant' }],
      roles: { tenantId: ['tid'], repositoryId: ['oid'], identity: [['oid']] },
      pinClaims: ['oid', 'azp', 'tid'],
      audienceRequired: true,
      unconfirmedProtection: 'identity',
      snippet: undefined,
      suggestions: [{ claim: 'oid', help: "The service principal's immutable object ID." }],
      fixture: { source: 'documented https://learn.microsoft.com/en-us/entra/identity-platform/access-token-claims-reference', claims: { aud: '8a1b2c3d-4e5f-4a6b-8c7d-9e0f1a2b3c4d', oid: '5c6d', tid: '72f9' } },
    }),
  ];
}

/**
 * The test of an issuer at `url` over https (R-CI-002, R-UI-288): every stage passed with one RSA key, or, with `failure`, Discovery
 * failed with that reason and Keys not reached.
 */
export function issuerTest(url: string, failure: string | null = null): ConnectionTestResult {
  const host = new URL(url).hostname;
  const stage = (name: string, facts: Record<string, string>, over: Partial<ConnectionTestStage> = {}): ConnectionTestStage => ({
    name,
    state: 'passed',
    reason: null,
    detail: null,
    facts: Object.entries(facts).map(([n, value]) => ({ name: n, value })),
    durationMs: 4,
    exchange: null,
    ...over,
  });
  const discovery = `${url.replace(/\/$/, '')}/.well-known/openid-configuration`;
  return {
    passed: failure === null,
    durationMs: 41,
    stages: [
      stage('address', { url: discovery, allowed: '203.0.113.9', proxy: 'none' }),
      stage('dns', { name: host, addresses: '203.0.113.9' }),
      stage('tcp', { address: '203.0.113.9:443' }),
      stage('tls', { version: 'TLS 1.3', names: host, verifiedBy: 'system' }),
      failure === null
        ? stage('discovery', { request: `GET ${discovery}`, status: '200 OK', issuerStated: url, jwksUri: `${url}/oauth/discovery/keys` })
        : stage(
            'discovery',
            { request: `GET ${discovery}`, status: '200 OK', issuerStated: `${url}/`, issuerEntered: url },
            { state: 'failed', reason: failure, detail: 'the document names another issuer' },
          ),
      failure === null
        ? stage('keys', { request: `GET ${url}/oauth/discovery/keys`, status: '200 OK', keys: '1', usableKeys: '1', keyAlgorithms: 'RS256' })
        : stage('keys', {}, { state: 'not_reached', durationMs: 0 }),
    ],
  };
}

@Injectable()
export class FakeCiApi extends CiApi {
  /** Every mutating call, for assertions. */
  readonly calls: string[] = [];
  /** The body of every dry run, to prove what leaves the browser (R-UI-036). */
  readonly evaluations: { issuer: string; project: string | null; delegation?: string | null; request: CiEvaluateRequest }[] = [];
  /** The filters of every issuance list read, in order. */
  readonly listFilters: IssuanceFilters[] = [];
  /** `ETag` of every replace, in order. */
  readonly ifMatch: string[] = [];
  /** Rejects the next call once. */
  failure: ApiError | null = null;
  issuers: CiIssuer[] = [
    sampleIssuer({ mappingCount: 1 }),
    sampleIssuer({
      name: 'corp-gitlab',
      issuer: 'https://git.corp.example.com',
      description: 'Declared in the Helm values',
      source: 'configuration',
      mappingCount: 0,
      keys: { usable: 0, ignored: 1, fetchedAt: null, lastError: 'http_status status=502 host=git.corp.example.com', lastErrorAt: '2026-11-02T07:00:00Z' },
    }),
  ];
  mappings: CiMapping[] = [sampleMapping()];
  issuances: CiIssuance[] = [sampleIssuance()];
  /** The delegations of R-CI-023; none until a spec adds one. */
  delegations: CiDelegation[] = [];
  /** The repositories of each project, for the bound of a project's inline grants. */
  projectRepositories: Record<string, readonly string[]> = { web: ['generic-local'] };
  projectPolicies: Record<string, readonly string[]> = { web: ['web-read'] };
  systemPolicies: readonly string[] = ['ci-read-internal', 'team-web-publish'];
  /** The codes `createIssuer` refuses with while `validate` is on, by issuer URL. */
  discoveryFailures: Record<string, string> = {};
  snippets = new Map<string, string>();
  profileList: CiProfile[] = sampleProfiles();
  /** The issuer URLs whose test fails its stage Discovery, with the reason. */
  testFailures: Record<string, string> = {};
  /** The service accounts a mapping may name (R-CI-024, Q-CI-101); another name is `unknown_service_account`. */
  serviceAccountNames: readonly string[] = ['deploy-bot', 'web/publisher'];
  /**
   * The repositories whose clients need an index of the whole repository (Debian, RPM, apk), by the selector a grant names them with:
   * an inline grant that reads one by package saves with package_patterns_hide_index (authorization.md R-AUTHZ-045).
   */
  wholeIndexRepositories: readonly string[] = ['deb-internal'];
  /** The issuer of each configured login provider (Q-CI-103); one not listed is `unknown_login_provider`. */
  loginIssuers: Record<string, string> = { corp: 'https://gitlab.example.com' };
  /** The groups that exist, for the dry run's claim groups (Q-CI-108). */
  groupNames: readonly string[] = ['gitlab-com-web', 'gitlab-com-ops'];
  usage: CiIssuanceDetail['usage'] = { auditedRequests: 12, lastAuditedAt: '2026-11-02T08:10:00Z', packagesDeployed: ['@team-a/ui@1.0.0'] };

  private gate(): void {
    if (this.failure) {
      const e = this.failure;
      this.failure = null;
      throw e;
    }
  }

  private issuer(name: string): CiIssuer {
    const found = this.issuers.find((i) => i.name === name);
    if (!found) throw problem(404, 'not_found');
    return found;
  }

  private withCount(i: CiIssuer): CiIssuer {
    return { ...i, mappingCount: this.mappings.filter((m) => m.issuer === i.name).length };
  }

  override async listIssuers(): Promise<readonly CiIssuer[]> {
    this.gate();
    return [...this.issuers].sort((a, b) => a.name.localeCompare(b.name)).map((i) => this.withCount(i));
  }

  override async getIssuer(name: string): Promise<Versioned<CiIssuer>> {
    this.gate();
    const i = this.withCount(this.issuer(name));
    return { value: i, etag: `"${i.version}"` };
  }

  override async profiles(): Promise<readonly CiProfile[]> {
    this.gate();
    return this.profileList;
  }

  /** Hands the stages of `issuerTest` to `progress` one by one, as the stream does, then answers the result. */
  override async testIssuer(input: CiIssuerInput, progress: (run: ConnectionTestRun) => void): Promise<ConnectionTestResult> {
    this.gate();
    this.calls.push(`testIssuer ${input.issuer}`);
    const result = issuerTest(input.issuer, this.testFailures[input.issuer] ?? null);
    let run: ConnectionTestRun = { planned: result.stages.map((s) => s.name), stages: [], result: null };
    progress(run);
    for (const stage of result.stages.filter((s) => s.state !== 'not_reached')) {
      run = { ...run, stages: [...run.stages, stage] };
      progress(run);
    }
    return result;
  }

  override async createIssuer(input: CiIssuerCreate): Promise<Versioned<CiIssuer>> {
    this.gate();
    this.calls.push(`createIssuer ${input.name}`);
    if (this.issuers.some((i) => i.name === input.name || i.issuer === input.issuer)) throw problem(409, 'already_exists');
    if (input.validate !== false && this.discoveryFailures[input.issuer]) {
      throw new ApiError(422, { code: this.discoveryFailures[input.issuer]! }, 'req-1');
    }
    const created = sampleIssuer({
      ...(input as Partial<CiIssuer>),
      source: 'api',
      mappingCount: 0,
      version: 1,
      allowedAudiences: input.allowedAudiences ?? ['https://quader.example.com'],
    });
    this.issuers = [...this.issuers, created];
    return { value: created, etag: '"1"' };
  }

  override async replaceIssuer(name: string, input: CiIssuerInput, etag: string): Promise<Versioned<CiIssuer>> {
    this.gate();
    this.calls.push(`replaceIssuer ${name}`);
    this.ifMatch.push(etag);
    const current = this.issuer(name);
    if (current.source === 'configuration') throw problem(409, 'issuer_managed_by_configuration');
    if (etag !== `"${current.version}"`) throw problem(412, 'precondition_failed', { currentEtag: `"${current.version}"` });
    const next: CiIssuer = { ...current, ...(input as Partial<CiIssuer>), name: current.name, version: current.version + 1 };
    this.issuers = this.issuers.map((i) => (i.name === name ? next : i));
    return { value: next, etag: `"${next.version}"` };
  }

  override async deleteIssuer(name: string, cascade: boolean): Promise<void> {
    this.gate();
    this.calls.push(`deleteIssuer ${name}${cascade ? ' cascade' : ''}`);
    this.issuer(name);
    if (!cascade && this.mappings.some((m) => m.issuer === name)) throw problem(409, 'conflict');
    this.issuers = this.issuers.filter((i) => i.name !== name);
    this.mappings = this.mappings.filter((m) => m.issuer !== name);
  }

  private status(i: CiIssuer): CiKeyStatus {
    return {
      issuer: i.name,
      jwksUri: `${i.issuer}/oauth/discovery/keys`,
      keys: Array.from({ length: i.keys?.usable ?? 0 }, (_v, n) => ({ kid: `kid-${n + 1}`, kty: 'RSA', alg: 'RS256', ignored: false })).concat(
        Array.from({ length: i.keys?.ignored ?? 0 }, (_v, n) => ({ kid: `weak-${n + 1}`, kty: 'RSA', alg: 'RS256', ignored: true, ignoredReason: 'key_too_small' }) as never),
      ),
      fetchedAt: i.keys?.fetchedAt ?? null,
      nextRefreshAt: '2026-11-02T08:30:00Z',
      lastError: i.keys?.lastError ?? null,
      lastErrorAt: i.keys?.lastErrorAt ?? null,
    };
  }

  override async keys(name: string): Promise<CiKeyStatus> {
    this.gate();
    return this.status(this.issuer(name));
  }

  override async refreshKeys(name: string): Promise<CiKeyStatus> {
    this.gate();
    this.calls.push(`refreshKeys ${name}`);
    const i = this.issuer(name);
    if (this.discoveryFailures[i.issuer]) throw problem(502, 'upstream_error');
    const next = { ...i, keys: { usable: 2, ignored: 0, fetchedAt: '2026-11-02T09:00:00Z', lastError: null, lastErrorAt: null } };
    this.issuers = this.issuers.map((x) => (x.name === name ? next : x));
    return this.status(next);
  }

  override async projectIssuers(project: string): Promise<readonly CiIssuerChoice[]> {
    this.gate();
    if (!this.projectRepositories[project]) throw problem(404, 'not_found');
    // As the server's Choices (R-CI-035): the enabled issuers available to projects.
    return this.issuers
      .filter((i) => i.enabled && i.availableToProjects)
      .map((i) => ({
        name: i.name,
        kind: i.kind,
        issuer: i.issuer,
        publicIssuer: i.publicIssuer,
        recipe: i.recipe ?? null,
        pinClaims: i.pinClaims,
        protectionClaim: i.protectionClaim ?? null,
        repositoryClaim: i.repositoryClaim ?? null,
        refClaim: i.refClaim ?? null,
        environmentClaim: i.environmentClaim ?? null,
        browseProvider: i.browseProvider ?? null,
      }));
  }

  private tierOf(project: string | null, delegation: string | null = null): string {
    return project ? `project:${project}` : delegation ? `delegation:${delegation}` : 'system';
  }

  private delegation(issuer: string, id: string): CiDelegation {
    const d = this.delegations.find((x) => x.issuer === issuer && x.id === id);
    if (!d) throw problem(404, 'not_found');
    return { ...d, mappingCount: this.mappings.filter((m) => m.tier === d.tier).length };
  }

  override async listMappings(issuer: string, project: string | null, delegation: string | null = null): Promise<readonly CiMapping[]> {
    this.gate();
    if (delegation) {
      const tier = this.delegation(issuer, delegation).tier;
      return this.mappings.filter((m) => m.tier === tier).sort((a, b) => a.priority - b.priority);
    }
    if (!project) this.issuer(issuer);
    // An issuer's list holds every tier of the issuer, the system tier first (R-CI-019); a project's holds its own tier.
    const rank = (m: CiMapping): string => (m.tier === 'system' ? '' : m.tier);
    return this.mappings
      .filter((m) => (project ? m.tier === this.tierOf(project) && !m.provisioning && (!issuer || m.issuer === issuer) : m.issuer === issuer))
      .sort((a, b) => rank(a).localeCompare(rank(b)) || a.priority - b.priority);
  }

  override async getMapping(issuer: string, name: string, project: string | null, delegation: string | null = null): Promise<Versioned<CiMapping>> {
    this.gate();
    const m = this.mappings.find((x) => x.issuer === issuer && x.name === name && x.tier === this.tierOf(project, delegation));
    if (!m) throw problem(404, 'not_found');
    return { value: m, etag: `"${m.version}"` };
  }

  /** The save-time rules of R-CI-009 to R-CI-013 and the bounds of Q-CI-26, as far as the screens depend on them. */
  private check(input: CiMappingInput, project: string | null, own?: string, delegation: string | null = null, issuer = ''): { warnings: CiWarning[] } {
    const warnings: CiWarning[] = [];
    if (delegation) {
      // The bounds of the delegation answer 403 with every member outside (R-CI-023); the save-time rules below still apply.
      const outside = outsideDelegation(this.delegation(issuer, delegation), input);
      if (outside.length > 0) throw new ApiError(403, { code: 'outside_delegation', errors: outside }, 'req-1');
    }
    const g = input.grants;
    if (project && (g.groups ?? []).length > 0) throw refused('/grants/groups', 'groups_not_allowed_in_project');
    const policies = project ? this.projectPolicies[project] ?? [] : this.systemPolicies;
    (g.policies ?? []).forEach((p, i) => {
      if (!policies.includes(p)) throw refused(`/grants/policies/${i}`, project ? 'policy_outside_project' : 'unknown_policy');
    });
    const inline = g.inline ?? [];
    this.checkDerived(g, project === null && delegation === null, issuer);
    if ((g.policies ?? []).length + (g.groups ?? []).length + inline.length + (g.serviceAccounts ?? []).length + (g.groupsFromClaim ? 1 : 0) === 0) {
      throw refused('/grants', 'empty_grant');
    }
    inline.forEach((row: CiInlineGrant, i) => {
      if ((row.actions as string[]).includes('manage')) throw refused(`/grants/inline/${i}/actions`, 'action_not_allowed');
      if (project) {
        row.repositories.forEach((r, n) => {
          if (r !== '@any' && !(this.projectRepositories[project] ?? []).includes(r) && !r.includes('{{')) {
            throw refused(`/grants/inline/${i}/repositories/${n}`, 'repository_outside_project');
          }
        });
      }
      if (row.repositories.some((r) => /^\{\{[^}]*\}\}$/.test(r.trim()))) throw refused(`/grants/inline/${i}/repositories`, 'template_unanchored');
      if (row.ownership === 'none' && row.actions.some((a) => WRITES.has(a))) {
        warnings.push({ code: 'shared_ownership', pointer: `/grants/inline/${i}/ownership`, detail: 'Every project this mapping matches co-owns the package names it claims.' });
      }
      const narrows = (row.packages?.include?.length ?? 0) + (row.packages?.exclude?.length ?? 0) > 0;
      if (narrows && row.actions.includes('read') && row.repositories.some((r) => this.wholeIndexRepositories.includes(r))) {
        warnings.push({ code: 'package_patterns_hide_index', pointer: `/grants/inline/${i}/packages`, detail: 'the grant narrows by package the read of a Debian, RPM or apk repository' });
      }
    });
    const writes = inline.some((r) => r.actions.some((a) => WRITES.has(a)));
    const top = input.match.all ?? [];
    const protectedRef = top.some((n) => n.claim === 'ref_protected' && (n.equals === true || n.equals === 'true'));
    if (writes && !protectedRef) {
      if (!input.options?.allowUnprotectedRefs) throw refused('/match', 'unprotected_write');
      warnings.push({ code: 'unprotected_refs_allowed', pointer: '/options/allowUnprotectedRefs', detail: 'Any ref can use the write grants.' });
    }
    if (writes && !top.some((n) => n.claim === 'pipeline_source')) {
      warnings.push({ code: 'write_without_event_condition', pointer: '/match', names: ['pipeline_source'], detail: 'Add a pipeline_source condition such as push, web or schedule.' });
    }
    if (input.match.all?.length === 0) throw refused('/match/all', 'condition_invalid');
    if (this.mappings.some((m) => m.tier === this.tierOf(project, delegation) && m.priority === input.priority && m.name !== own)) {
      throw problem(409, 'priority_taken');
    }
    return { warnings };
  }

  /** The save rules of the grants that follow the job's subject (R-CI-024, Q-CI-99 to Q-CI-103), as far as the screens show them. */
  private checkDerived(g: CiGrants, system: boolean, issuer: string): void {
    const accounts = g.serviceAccounts ?? [];
    if (accounts.length > 0 && !system) throw refused('/grants/serviceAccounts', 'derived_grant_not_allowed_in_tier');
    accounts.forEach((a, i) => {
      if (!this.serviceAccountNames.includes(a)) throw refused(`/grants/serviceAccounts/${i}`, 'unknown_service_account');
    });
    const cg = g.groupsFromClaim;
    if (cg) {
      if (!system) throw refused('/grants/groupsFromClaim', 'derived_grant_not_allowed_in_tier');
      if (this.issuers.find((i) => i.name === issuer)?.publicIssuer) throw refused('/grants/groupsFromClaim', 'claim_groups_on_public_issuer');
      cg.allowed.forEach((glob, i) => {
        if (!/[^*?]/.test(glob)) throw refused(`/grants/groupsFromClaim/allowed/${i}`, 'claim_groups_allowed_unanchored');
      });
    }
    const tu = g.triggeringUser;
    if (tu) {
      const login = this.loginIssuers[tu.loginProvider];
      if (login === undefined) throw refused('/grants/triggeringUser/loginProvider', 'unknown_login_provider');
      if (login !== this.issuers.find((i) => i.name === issuer)?.issuer) throw refused('/grants/triggeringUser/loginProvider', 'login_provider_issuer_mismatch');
    }
  }

  override async createMapping(issuer: string, input: CiMappingInput, project: string | null, delegation: string | null = null): Promise<Versioned<CiMapping>> {
    this.gate();
    this.calls.push(`createMapping ${this.tierOf(project, delegation).replace(/^project:/, '')} ${issuer}/${input.name}`);
    this.issuer(issuer);
    if (this.mappings.some((m) => m.issuer === issuer && m.tier === this.tierOf(project, delegation) && m.name === input.name)) throw problem(409, 'already_exists');
    const { warnings } = this.check(input, project, undefined, delegation, issuer);
    const created: CiMapping = sampleMapping({
      ...(input as Partial<CiMapping>),
      description: input.description ?? '',
      maxTtlSeconds: input.maxTtlSeconds ?? null,
      options: { allowUnprotectedRefs: false, ...input.options },
      tier: this.tierOf(project, delegation),
      ...(delegation ? { delegation } : {}),
      issuer,
      version: 1,
      warnings,
    });
    this.mappings = [...this.mappings, { ...created, warnings: undefined }];
    return { value: created, etag: '"1"' };
  }

  override async replaceMapping(
    issuer: string,
    name: string,
    input: CiMappingInput,
    etag: string,
    project: string | null,
    delegation: string | null = null,
  ): Promise<Versioned<CiMapping>> {
    this.gate();
    this.calls.push(`replaceMapping ${this.tierOf(project, delegation).replace(/^project:/, '')} ${issuer}/${name}`);
    this.ifMatch.push(etag);
    const current = (await this.getMapping(issuer, name, project, delegation)).value;
    if (etag !== `"${current.version}"`) throw problem(412, 'precondition_failed', { currentEtag: `"${current.version}"` });
    const { warnings } = this.check({ ...input, name }, project, name, delegation, issuer);
    // As the server: a save replaces the mapping, so a body without labels stores none.
    const next: CiMapping = { ...current, ...(input as Partial<CiMapping>), labels: input.labels ?? {}, name, version: current.version + 1, warnings };
    this.mappings = this.mappings.map((m) => (m === current ? { ...next, warnings: undefined } : m));
    return { value: next, etag: `"${next.version}"` };
  }

  override async deleteMapping(issuer: string, name: string, project: string | null, delegation: string | null = null): Promise<void> {
    this.gate();
    this.calls.push(`deleteMapping ${this.tierOf(project, delegation).replace(/^project:/, '')} ${issuer}/${name}`);
    const m = (await this.getMapping(issuer, name, project, delegation)).value;
    this.mappings = this.mappings.filter((x) => x !== m);
  }

  /** The issuer's every-job mapping (R-CI-039): read only, never on a public issuer, created by a PUT without an `ETag`. */
  override async getEveryJob(issuer: string): Promise<Versioned<CiMapping> | null> {
    this.gate();
    this.issuer(issuer);
    const m = this.mappings.find((x) => x.issuer === issuer && x.tier === 'every-job');
    return m ? { value: m, etag: `"${m.version}"` } : null;
  }

  override async putEveryJob(issuer: string, input: CiMappingInput, etag: string | null): Promise<Versioned<CiMapping>> {
    this.gate();
    this.calls.push(`putEveryJob ${issuer}`);
    const is = this.issuer(issuer);
    const current = this.mappings.find((x) => x.issuer === issuer && x.tier === 'every-job');
    if (current && !etag) throw problem(428, 'precondition_required');
    if (current && etag !== `"${current.version}"`) throw problem(412, 'precondition_failed', { currentEtag: `"${current.version}"` });
    if (!current && etag) throw problem(412, 'precondition_failed');
    if (etag) this.ifMatch.push(etag);
    if (!input.match.everyJob) throw refused('/match', 'every_job_tier_only');
    if (is.publicIssuer) throw refused('/match', 'every_job_on_public_issuer');
    const g = input.grants;
    (g.inline ?? []).forEach((row, i) =>
      row.actions.forEach((a, j) => {
        if (a !== 'read') throw refused(`/grants/inline/${i}/actions/${j}`, 'every_job_read_only');
      }),
    );
    (g.policies ?? []).forEach((p, i) => {
      if (!this.systemPolicies.includes(p)) throw refused(`/grants/policies/${i}`, 'unknown_policy');
    });
    if ((g.policies ?? []).length + (g.groups ?? []).length + (g.inline ?? []).length === 0) throw refused('/grants', 'empty_grant');
    const next: CiMapping = sampleMapping({
      ...(input as Partial<CiMapping>),
      name: 'every-job',
      description: input.description ?? '',
      priority: 1,
      maxTtlSeconds: input.maxTtlSeconds ?? null,
      options: { allowUnprotectedRefs: false, ...input.options },
      tier: 'every-job',
      issuer,
      version: current ? current.version + 1 : 1,
      warnings: [],
    });
    const stored = { ...next, warnings: undefined };
    this.mappings = current ? this.mappings.map((m) => (m === current ? stored : m)) : [...this.mappings, stored];
    return { value: next, etag: `"${next.version}"` };
  }

  override async deleteEveryJob(issuer: string, etag: string): Promise<void> {
    this.gate();
    this.calls.push(`deleteEveryJob ${issuer}`);
    const current = this.mappings.find((x) => x.issuer === issuer && x.tier === 'every-job');
    if (!current) throw problem(404, 'not_found');
    if (etag !== `"${current.version}"`) throw problem(412, 'precondition_failed', { currentEtag: `"${current.version}"` });
    this.mappings = this.mappings.filter((x) => x !== current);
  }

  /**
   * The provisioning choices (R-CI-040): every one of every issuer, by issuer and priority, as `GET /api/v1/ci/provisioning` lists
   * them with `lastExchangeAt`, null before the first exchange.
   */
  override async listProvisioning(): Promise<readonly CiMapping[]> {
    this.gate();
    return this.mappings
      .filter((m) => m.tier === 'provisioning')
      .sort((a, b) => a.issuer.localeCompare(b.issuer) || a.priority - b.priority)
      .map((m) => ({ ...m, lastExchangeAt: m.lastExchangeAt ?? null }));
  }

  /**
   * As the server's `PUT …/provisioning/{name}` (Q-CI-89, Q-CI-122): created without an `ETag`, replaced with the loaded one; the
   * choice names what it administers, its condition pins one of the issuer's ID claims, and a choice that tests no environment on an
   * issuer whose CI system names one saves with `provisioning_without_environment`.
   */
  override async putProvisioning(issuer: string, name: string, input: CiMappingInput, etag: string | null): Promise<Versioned<CiMapping>> {
    this.gate();
    this.calls.push(`putProvisioning ${issuer}/${name}`);
    const is = this.issuer(issuer);
    const current = this.mappings.find((x) => x.issuer === issuer && x.tier === 'provisioning' && x.name === name);
    if (current && !etag) throw problem(428, 'precondition_required');
    if (current && etag !== `"${current.version}"`) throw problem(412, 'precondition_failed', { currentEtag: `"${current.version}"` });
    if (!current && etag) throw problem(412, 'precondition_failed');
    if (etag) this.ifMatch.push(etag);
    const p = input.provisioning;
    if (!p) throw invalid('/provisioning', 'syntax');
    if (p.projects !== 'all' && p.projects.length === 0) throw invalid('/provisioning/projects', 'syntax');
    if (p.projects !== 'all') {
      p.projects.forEach((k, i) => {
        if (!/^[a-z0-9*?-]{1,32}$/.test(k)) throw invalid(`/provisioning/projects/${i}`, 'pattern');
      });
    }
    const top = input.match.all ?? [];
    if (!top.some((n) => n.claim !== undefined && is.pinClaims.includes(n.claim) && (n.equals !== undefined || n.in !== undefined))) {
      throw refused('/match', 'pin_required');
    }
    const profile = this.profileList.find((x) => x.id === is.kind);
    const env = profile?.roles.environment?.length === 1 ? profile.roles.environment[0]! : null;
    const warnings: CiWarning[] =
      env && !top.some((n) => n.claim === env)
        ? [{ code: 'provisioning_without_environment', pointer: '/match', names: [env], detail: 'the choice pins no environment' }]
        : [];
    const next: CiMapping = sampleMapping({
      ...(input as Partial<CiMapping>),
      name,
      description: input.description ?? '',
      maxTtlSeconds: input.maxTtlSeconds ?? null,
      options: { allowUnprotectedRefs: false },
      labels: input.labels ?? {},
      tier: 'provisioning',
      issuer,
      version: current ? current.version + 1 : 1,
      warnings,
    });
    const stored = { ...next, warnings: undefined };
    this.mappings = current ? this.mappings.map((m) => (m === current ? stored : m)) : [...this.mappings, stored];
    return { value: next, etag: `"${next.version}"` };
  }

  override async deleteProvisioning(issuer: string, name: string, etag: string | null): Promise<void> {
    this.gate();
    this.calls.push(`deleteProvisioning ${issuer}/${name}`);
    const current = this.mappings.find((x) => x.issuer === issuer && x.tier === 'provisioning' && x.name === name);
    if (!current) throw problem(404, 'not_found');
    if (etag && etag !== `"${current.version}"`) throw problem(412, 'precondition_failed', { currentEtag: `"${current.version}"` });
    this.mappings = this.mappings.filter((x) => x !== current);
  }

  /** The user the fake's session is: a project's choice names its writer as `chosenBy` (R-CI-041). */
  writer = 'alice';

  /** As the server's list of a project's choices (R-CI-041): its tier's mappings with `provisioning`, by issuer and priority. */
  override async listProjectProvisioning(project: string): Promise<readonly CiMapping[]> {
    this.gate();
    if (!this.projectRepositories[project]) throw problem(404, 'not_found');
    return this.mappings
      .filter((m) => m.tier === this.tierOf(project) && m.provisioning)
      .sort((a, b) => a.issuer.localeCompare(b.issuer) || a.priority - b.priority)
      .map((m) => ({ ...m, lastExchangeAt: m.lastExchangeAt ?? null, chosenBy: m.chosenBy ?? { name: this.writer, owner: true } }));
  }

  /**
   * As the server's `PUT /projects/{key}/ci/provisioning/{issuer}/{name}` (R-CI-041): created without an `ETag`, replaced with the
   * loaded one; a mapping of the name that is no choice answers 409; what it administers is its own project alone; the condition pins
   * one of the issuer's ID claims.
   */
  override async putProjectProvisioning(project: string, issuer: string, name: string, input: CiMappingInput, etag: string | null): Promise<Versioned<CiMapping>> {
    this.gate();
    this.calls.push(`putProjectProvisioning ${project} ${issuer}/${name}`);
    const is = this.issuer(issuer);
    const tier = this.tierOf(project);
    const current = this.mappings.find((x) => x.issuer === issuer && x.tier === tier && x.name === name);
    if (current && !current.provisioning) throw problem(409, 'conflict');
    if (current && !etag) throw problem(428, 'precondition_required');
    if (current && etag !== `"${current.version}"`) throw problem(412, 'precondition_failed', { currentEtag: `"${current.version}"` });
    if (!current && etag) throw problem(412, 'precondition_failed');
    const p = input.provisioning;
    if (p && (p.projects === 'all' || p.projects.length !== 1 || p.projects[0] !== project)) throw invalid('/provisioning', 'own_project');
    const top = input.match.all ?? [];
    if (!top.some((n) => n.claim !== undefined && is.pinClaims.includes(n.claim) && (n.equals !== undefined || n.in !== undefined))) {
      throw refused('/match', 'pin_required');
    }
    const next: CiMapping = sampleMapping({
      ...(input as Partial<CiMapping>),
      name,
      description: input.description ?? '',
      maxTtlSeconds: input.maxTtlSeconds ?? null,
      options: { allowUnprotectedRefs: false },
      provisioning: { projects: [project] },
      labels: input.labels ?? {},
      tier,
      issuer,
      version: current ? current.version + 1 : 1,
    });
    this.mappings = current ? this.mappings.map((m) => (m === current ? next : m)) : [...this.mappings, next];
    return { value: next, etag: `"${next.version}"` };
  }

  override async deleteProjectProvisioning(project: string, issuer: string, name: string, etag: string | null): Promise<void> {
    this.gate();
    this.calls.push(`deleteProjectProvisioning ${project} ${issuer}/${name}`);
    const current = this.mappings.find((x) => x.issuer === issuer && x.tier === this.tierOf(project) && x.name === name && x.provisioning);
    if (!current) throw problem(404, 'not_found');
    if (etag && etag !== `"${current.version}"`) throw problem(412, 'precondition_failed', { currentEtag: `"${current.version}"` });
    this.mappings = this.mappings.filter((x) => x !== current);
  }

  /** The picks the editor sent (R-CI-038). */
  readonly picks: { issuer: string; project: string | null; pick: CiPick }[] = [];

  /** As the server for a GitHub issuer: the repository's ID or the tenant's, the full ref, the protection for a write, the environment. */
  override async fromPick(issuer: string, pick: CiPick, project: string | null): Promise<CiPickCondition> {
    this.gate();
    this.picks.push({ issuer, project, pick });
    const all: CiCondition[] = [];
    const labels: Record<string, string> = {};
    if (pick.repository) {
      all.push({ claim: 'repository_id', equals: pick.repository.id });
      labels[pick.repository.id] = pick.repository.path;
    } else if (pick.tenant) {
      all.push({ claim: 'repository_owner_id', equals: pick.tenant.id });
      labels[pick.tenant.id] = pick.tenant.name;
    }
    if (pick.branch) all.push({ claim: 'ref', equals: `refs/heads/${pick.branch}` }, { claim: 'ref_type', equals: 'branch' });
    if (pick.write) all.push({ claim: 'ref_protected', equals: true });
    if (pick.environment) all.push({ claim: 'environment', equals: pick.environment });
    return { match: { all }, labels };
  }

  override async evaluate(issuer: string, request: CiEvaluateRequest, project: string | null, delegation: string | null = null): Promise<CiEvaluateResult> {
    this.gate();
    this.evaluations.push({ issuer, project, delegation, request });
    this.issuer(issuer);
    const claims = request.claims;
    const tiers = project
      ? [`project:${project}`]
      : delegation
        ? [`delegation:${delegation}`]
        : ['system', ...new Set(this.mappings.filter((m) => m.tier !== 'system').map((m) => m.tier))];
    const trace: CiTraceEntry[] = [];
    const selected: CiMapping[] = [];
    for (const tier of tiers) {
      const candidates = this.mappings.filter((m) => m.issuer === issuer && m.tier === tier && m.enabled).sort((a, b) => a.priority - b.priority);
      for (const m of candidates) {
        const leaves: CiLeafResult[] = [];
        const matched = truth(m.match, claims, '', leaves);
        const failed = leaves.find((l) => !l.passed);
        trace.push({
          tier,
          mapping: m.name,
          matched,
          contributes: matched,
          leaves,
          ...(failed ? { failedLeaf: failed.pointer, detail: `${failed.claim} ${failed.operator} ${failed.expected.join(', ')}: ${failed.absent ? 'absent' : `value ${failed.actual.join(', ')}`}` } : {}),
        });
        if (matched) {
          selected.push(m);
          break;
        }
      }
    }
    if (selected.length === 0) {
      return { trace, selected: [], failure: 'no_matching_mapping', detail: 'No mapping of the issuer matches these claims.', claimGroups: [] };
    }
    const grants: CiGrants = {
      policies: selected.flatMap((m) => m.grants.policies ?? []),
      groups: selected.flatMap((m) => m.grants.groups ?? []),
      inline: selected.flatMap((m) =>
        (m.grants.inline ?? []).map((row) => ({
          ...row,
          repositories: row.repositories.map((r) => render(r, claims)),
          ...(row.packages ? { packages: { include: row.packages.include?.map((p) => render(p, claims)) } } : {}),
        })),
      ),
    };
    const ttl = Math.min(...selected.map((m) => m.maxTtlSeconds ?? 900), 900);
    const derived = selected.find((m) => m.grants.serviceAccounts?.length || m.grants.groupsFromClaim || m.grants.triggeringUser)?.grants;
    if (derived) Object.assign(grants, { serviceAccounts: derived.serviceAccounts ?? [], groupsFromClaim: derived.groupsFromClaim, triggeringUser: derived.triggeringUser });
    return {
      trace,
      selected: selected.map((m) => m.name),
      grants,
      scope: request.scope ?? 'read deploy',
      ttlSeconds: ttl,
      warnings: [],
      claimGroups: selected.flatMap((m) => this.claimGroups(m, claims)),
    };
  }

  /** The names a mapping's `groupsFromClaim` renders from the claims, each with its group or its reason (Q-CI-107, Q-CI-108). */
  private claimGroups(m: CiMapping, claims: Record<string, unknown>): CiEvaluateResult['claimGroups'] {
    const cg = m.grants.groupsFromClaim;
    if (!cg) return [];
    const raw = claims[cg.claim];
    const values = Array.isArray(raw) ? raw.map(String) : typeof raw === 'string' ? [raw] : [];
    const slug = (v: string): string => v.toLowerCase().split(/[^a-z0-9]+/).filter(Boolean).join('-');
    return values.map((v) => {
      const name = cg.template.replace(/\{\{\s*value\s*\|\s*slug\s*\}\}/g, slug(v)).replace(/\{\{\s*value\s*\}\}/g, v);
      if (!cg.allowed.some((glob) => globRegex(glob).test(name))) return { name, reason: 'not_allowed' as const };
      if (!this.groupNames.includes(name)) return { name, reason: 'no_such_group' as const };
      return { name, groupId: `g-${name}` };
    });
  }

  override async snippet(
    issuer: string,
    mapping: string,
    format: SnippetFormat,
    project: string | null,
    _kind?: string,
    delegation: string | null = null,
  ): Promise<string> {
    this.gate();
    this.calls.push(`snippet ${project ?? (delegation ? `delegation:${delegation}` : 'system')} ${issuer}/${mapping}`);
    if (!delegation) this.issuer(issuer);
    const m = this.mappings.find((x) => x.issuer === issuer && x.name === mapping && x.tier === this.tierOf(project, delegation));
    if (!m) throw problem(404, 'not_found');
    return (
      this.snippets.get(`${issuer}/${mapping}/${format}`) ??
      `# ${format} snippet for ${issuer}/${mapping}\nid_tokens:\n  QUADER_ID_TOKEN:\n    aud: https://quader.example.com\n`
    );
  }

  /** As the server: the choice of the issuer, else 404; the text is a short stand-in of the job unless a test set one. */
  override async provisioningSnippet(issuer: string, choice: string, kind: string, project: string | null = null): Promise<string> {
    this.gate();
    this.calls.push(`provisioning snippet ${project ? `${project} ` : ''}${issuer}/${choice} ${kind}`);
    this.issuer(issuer);
    const tier = project ? this.tierOf(project) : 'provisioning';
    if (!this.mappings.some((x) => x.issuer === issuer && x.name === choice && x.tier === tier && (!project || x.provisioning))) throw problem(404, 'not_found');
    return (
      this.snippets.get(`${issuer}/${choice}/provisioning`) ??
      `# Quader: CI snippet for the provisioning choice "${choice}" of the CI issuer "${issuer}" (${kind}).\nprovision:\n  script:\n    - terraform init -input=false\n    - terraform plan -input=false -out=quader.tfplan\n    - terraform apply -input=false quader.tfplan\n`
    );
  }

  override async listDelegations(issuer: string): Promise<readonly CiDelegation[]> {
    this.gate();
    this.issuer(issuer);
    return this.delegations.filter((d) => d.issuer === issuer).map((d) => this.delegation(issuer, d.id));
  }

  override async getDelegation(issuer: string, id: string): Promise<Versioned<CiDelegation>> {
    this.gate();
    const d = this.delegation(issuer, id);
    return { value: d, etag: `"${d.version}"` };
  }

  /** As the server: a delegate is `user:` or `group:`, `manage` is never allowed, a delegation pins an ID and grants on a repository. */
  private checkDelegation(input: CiDelegationInput): void {
    if (!/^(user|group):.+/.test(input.delegate ?? '')) throw invalid('/delegate', 'principal');
    if ((input.allowedRepositoryIds ?? []).length + (input.allowedTenantIds ?? []).length === 0) throw required('/allowedRepositoryIds');
    if (input.allowedRepositories.length === 0) throw required('/allowedRepositories');
    if ((input.allowedActions as string[]).includes('manage')) throw refused('/allowedActions', 'action_not_allowed');
    if (input.allowedActions.length === 0) throw required('/allowedActions');
  }

  private nextDelegation = 1;

  override async createDelegation(issuer: string, input: CiDelegationInput): Promise<Versioned<CiDelegation>> {
    this.gate();
    this.calls.push(`createDelegation ${issuer} ${input.delegate}`);
    this.issuer(issuer);
    this.checkDelegation(input);
    const id = `0192f0c4-7a7e-7b51-9b1e-${String(this.nextDelegation++).padStart(12, '0')}`;
    const created = sampleDelegation({
      ...(input as Partial<CiDelegation>),
      id,
      tier: `delegation:${id}`,
      issuer,
      allowedRepositoryIds: input.allowedRepositoryIds ?? [],
      allowedTenantIds: input.allowedTenantIds ?? [],
      maxTtlSeconds: input.maxTtlSeconds ?? null,
      description: input.description ?? '',
      mappingCount: 0,
      version: 1,
    });
    this.delegations = [...this.delegations, created];
    return { value: created, etag: '"1"' };
  }

  override async replaceDelegation(issuer: string, id: string, input: CiDelegationInput, etag: string): Promise<Versioned<CiDelegation>> {
    this.gate();
    this.calls.push(`replaceDelegation ${issuer} ${id}`);
    this.ifMatch.push(etag);
    const current = this.delegation(issuer, id);
    if (etag !== `"${current.version}"`) throw problem(412, 'precondition_failed', { currentEtag: `"${current.version}"` });
    this.checkDelegation(input);
    const next: CiDelegation = {
      ...current,
      ...(input as Partial<CiDelegation>),
      id,
      issuer,
      tier: current.tier,
      issuerProfile: current.issuerProfile,
      allowedRepositoryIds: input.allowedRepositoryIds ?? [],
      allowedTenantIds: input.allowedTenantIds ?? [],
      maxTtlSeconds: input.maxTtlSeconds ?? null,
      description: input.description ?? '',
      version: current.version + 1,
    };
    // A narrowing that would leave a mapping of the tier outside is refused, naming them by their principal names (Q-CI-96).
    const outside = this.mappings
      .filter((m) => m.tier === current.tier && outsideDelegation(next, m as unknown as CiMappingInput).length > 0)
      .map((m) => [issuer, current.tier, m.name].join('/'));
    if (outside.length > 0) throw problem(409, 'mappings_outside_delegation', { mappings: outside });
    this.delegations = this.delegations.map((d) => (d.id === id ? next : d));
    return { value: this.delegation(issuer, id), etag: `"${next.version}"` };
  }

  override async deleteDelegation(issuer: string, id: string): Promise<void> {
    this.gate();
    this.calls.push(`deleteDelegation ${issuer} ${id}`);
    const d = this.delegation(issuer, id);
    this.mappings = this.mappings.filter((m) => m.tier !== d.tier);
    this.delegations = this.delegations.filter((x) => x.id !== id);
  }

  override listIssuances(filters: IssuanceFilters, project: string | null): PageFetcher<CiIssuance> {
    return async (cursor, limit): Promise<Page<CiIssuance>> => {
      this.gate();
      this.listFilters.push(filters);
      const mine = (i: CiIssuance): boolean => !project || i.mappingNames.some((n) => this.mappings.some((m) => m.name === n && m.tier === `project:${project}`));
      const all = this.issuances.filter(
        (i) =>
          mine(i) &&
          (!filters.issuer || i.issuer === filters.issuer) &&
          (!filters.repositoryId || i.repositoryId === filters.repositoryId) &&
          (!filters.repositoryPath || i.repositoryPath === filters.repositoryPath) &&
          (!filters.runId || i.runId === filters.runId) &&
          (!filters.jobId || i.jobId === filters.jobId) &&
          (!filters.mapping || i.mappingNames.includes(filters.mapping)) &&
          (filters.active === undefined || i.active === filters.active) &&
          (!filters.from || i.issuedAt >= filters.from) &&
          (!filters.to || i.issuedAt < filters.to),
      );
      const start = cursor === null ? 0 : Number.parseInt(cursor, 10);
      const end = start + limit;
      return { items: all.slice(start, end), nextCursor: end < all.length ? String(end) : null };
    };
  }

  /** The filters of every read of the CI view, in order. */
  readonly viewFilters: CiViewFilters[] = [];
  /** The repositories the view answers; empty derives them from the pipelines' grants. */
  viewRepositoryRows: CiViewRepository[] | null = null;

  /**
   * The CI view by pipeline (R-CI-036), derived from the stored mappings so an edit shows on the next read: one pipeline per
   * mapping, keyed by issuer and name; a policy grant reaches `it/npm-internal`, an inline grant the repositories it names.
   */
  override viewPipelines(filters: CiViewFilters): PageFetcher<CiViewPipeline> {
    return async (cursor, limit): Promise<Page<CiViewPipeline>> => {
      this.gate();
      this.viewFilters.push(filters);
      const all = this.mappings.map((m) => viewPipelineOf(m)).filter((p) => keepsPipeline(p, filters));
      const start = cursor === null ? 0 : Number.parseInt(cursor, 10);
      const end = start + limit;
      return { items: all.slice(start, end), nextCursor: end < all.length ? String(end) : null };
    };
  }

  override viewRepositories(filters: CiViewFilters): PageFetcher<CiViewRepository> {
    return async (cursor, limit): Promise<Page<CiViewRepository>> => {
      this.gate();
      this.viewFilters.push(filters);
      const all = (this.viewRepositoryRows ?? repositoriesOf(this.mappings.map((m) => viewPipelineOf(m)))).filter(
        (r) => (!filters.q || r.repository.includes(filters.q)) && (!filters.pipeline || r.pipelines.some((p) => p.key === filters.pipeline)),
      );
      const start = cursor === null ? 0 : Number.parseInt(cursor, 10);
      const end = start + limit;
      return { items: all.slice(start, end), nextCursor: end < all.length ? String(end) : null };
    };
  }

  override async getIssuance(tokenId: string): Promise<CiIssuanceDetail> {
    this.gate();
    const issuance = this.issuances.find((i) => i.tokenId === tokenId);
    if (!issuance) throw problem(404, 'not_found');
    return { issuance, usage: this.usage };
  }

  override async revokeIssuances(request: CiRevokeRequest): Promise<number> {
    this.gate();
    this.calls.push(`revoke ${JSON.stringify(request)}`);
    if (!request.repositoryId && !request.runId && !request.jobId && !request.mapping) throw invalid('', 'at_least_one');
    let revoked = 0;
    this.issuances = this.issuances.map((i) => {
      const hit =
        i.active &&
        i.issuer === request.issuer &&
        (!request.repositoryId || i.repositoryId === request.repositoryId) &&
        (!request.runId || i.runId === request.runId) &&
        (!request.jobId || i.jobId === request.jobId) &&
        (!request.mapping || i.mappingNames.includes(request.mapping));
      if (!hit) return i;
      revoked++;
      return { ...i, active: false, state: 'revoked', revokedAt: '2026-11-02T09:30:00Z' };
    });
    return revoked;
  }
}

function factOf(repository: string): CiViewRepositoryFact {
  return { repository: repository.includes('/') ? repository : `it/${repository}`, format: 'npm', class: 'local', visibility: 'private' };
}

/** A mapping of the fake as the CI view shows it: a pipeline of its own, pinned by the first ID claim it tests. */
export function viewPipelineOf(m: CiMapping): CiViewPipeline {
  const grants: CiViewGrant[] = [
    ...(m.grants.policies ?? []).map(
      (p): CiViewGrant => ({
        kind: 'policy', policy: p, group: null, ordinal: null, selectors: [], actions: ['read'], narrowed: false, templated: false,
        repositoryCount: 1, repositories: [factOf('npm-internal')],
      }),
    ),
    ...(m.grants.inline ?? []).map((g, n): CiViewGrant => {
      const templated = g.repositories.some((r) => r.includes('{{'));
      const repos = templated ? [] : g.repositories.map(factOf);
      return {
        kind: 'inline', policy: null, group: null, ordinal: n, selectors: [...g.repositories], actions: [...g.actions].sort(),
        narrowed: !!(g.packages?.include?.length || g.paths?.include?.length), templated, repositoryCount: repos.length, repositories: repos,
      };
    }),
  ];
  const actions = [...new Set(grants.flatMap((g) => g.actions))].sort();
  const reached = new Set(grants.flatMap((g) => g.repositories.map((r) => r.repository)));
  const pinLeaf = 'all' in m.match ? (m.match.all as { claim?: string; in?: unknown[]; equals?: unknown }[]).find((l) => l.claim?.endsWith('_id')) : undefined;
  const values = pinLeaf ? (pinLeaf.in ?? [pinLeaf.equals]).map(String) : [];
  const tenant = pinLeaf?.claim === 'namespace_id';
  return {
    key: `${m.issuer}|${m.tier}|${m.name}`,
    issuer: m.issuer,
    issuerKind: 'gitlab',
    recipe: null,
    pin: { kind: pinLeaf ? (tenant ? 'tenant' : 'repository') : 'none', claim: pinLeaf?.claim ?? '', values },
    ref: [],
    environment: [],
    name: tenant || !pinLeaf ? null : `acme/${m.name}`,
    writes: actions.some((a) => WRITES.has(a)),
    actions,
    repositoryCount: reached.size,
    templated: grants.some((g) => g.templated),
    lastExchangeAt: m.name === 'team-a-release' ? '2026-11-02T08:00:00Z' : null,
    mappings: [{ mapping: m, route: m.project ? `/api/v1/projects/${m.project}/ci/mappings/${m.issuer}/${m.name}` : `/api/v1/ci/issuers/${m.issuer}/mappings/${m.name}`, etag: `"${m.version}"`, grants }],
  };
}

function keepsPipeline(p: CiViewPipeline, f: CiViewFilters): boolean {
  const text = [p.issuer, p.name ?? '', ...p.pin.values, ...p.mappings.map((m) => m.mapping.name)].join(' ');
  return (
    (!f.issuer || p.issuer === f.issuer) &&
    (!f.writes || p.writes) &&
    (!f.pipeline || p.key === f.pipeline) &&
    (!f.q || text.includes(f.q)) &&
    (!f.repository || p.mappings.some((m) => m.grants.some((g) => g.repositories.some((r) => r.repository === f.repository))))
  );
}

function repositoriesOf(pipelines: readonly CiViewPipeline[]): CiViewRepository[] {
  const rows = new Map<string, CiViewRepository>();
  for (const p of pipelines) {
    const actions = new Map<string, Set<string>>();
    for (const g of p.mappings.flatMap((m) => m.grants)) {
      for (const r of g.repositories) {
        const set = actions.get(r.repository) ?? new Set<string>();
        g.actions.forEach((a) => set.add(a));
        actions.set(r.repository, set);
      }
    }
    for (const [repository, set] of actions) {
      const row = rows.get(repository) ?? { ...factOf(repository), everyPrivateCiToken: false, actions: [], pipelineCount: 0, pipelines: [] };
      const acts = [...set].sort();
      row.pipelines.push({ key: p.key, issuer: p.issuer, issuerKind: p.issuerKind, pin: p.pin, ref: p.ref, name: p.name ?? p.pin.values.join(', '), mappings: p.mappings.map((m) => m.mapping.name), actions: acts });
      rows.set(repository, { ...row, actions: [...new Set([...row.actions, ...acts])].sort(), pipelineCount: row.pipelines.length });
    }
  }
  return [...rows.values()].sort((a, b) => a.repository.localeCompare(b.repository));
}

export function provideCiFakes(): Provider[] {
  return [{ provide: CiApi, useClass: FakeCiApi }];
}
