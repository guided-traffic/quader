import { Injectable, Provider } from '@angular/core';
import { ExplainApi, ExplainRequest, ExplanationStep, PermissionExplanation } from '../explain-api';

/** A step of an explanation with the defaults of a check that passes, or what `over` says. */
export function explainStep(over: Partial<ExplanationStep> & Pick<ExplanationStep, 'check'>): ExplanationStep {
  return {
    action: null,
    result: 'allow',
    decides: false,
    reason: null,
    detail: `The ${over.check} check.`,
    repository: null,
    level: null,
    endpoint: null,
    rule: null,
    exposure: null,
    sources: [],
    ownership: null,
    cacheFillAction: null,
    ...over,
  };
}

/**
 * The explanation of a question: `deploy` of a name of `web/npm-internal` refused by its owners (the deny example of R-AUTHZ-024),
 * anything else allowed by a policy through a group and the project role. `over` replaces the answer's members.
 */
export function sampleExplanation(q: ExplainRequest, over: Partial<PermissionExplanation> = {}): PermissionExplanation {
  const action = q.actions[0] ?? 'read';
  const principal = q.principal ?? 'user:priya';
  const grant = explainStep({
    check: 'grant',
    action,
    reason: 'allow.grant',
    sources: [
      { kind: 'role', project: 'web', role: 'developer', via: 'group:team-web' },
      { kind: 'policy', name: 'team-web-publish', project: 'web', via: 'group:team-web' },
    ],
  });
  const deny = action === 'deploy' && !!q.package;
  const steps: ExplanationStep[] = [
    explainStep({ check: q.token ? 'credential' : 'principal' }),
    explainStep({ check: 'level', action, result: 'skip', level: 'internal' }),
    { ...grant, decides: !deny },
    ...(q.token ? [explainStep({ check: 'scope', action })] : []),
    ...(deny
      ? [
          explainStep({
            check: 'ownership',
            action,
            result: 'deny',
            decides: true,
            reason: 'deny.ownership',
            ownership: {
              state: 'claimed',
              versions: true,
              verdict: 'not-owner',
              owners: [{ owner: 'group:team-pay', display: 'team-pay', id: null, displayName: null, avatarUrl: null, reason: 'added', addedAt: '2026-12-01T09:00:00Z', addedBy: 'user:priya' }],
              reservation: null,
            },
          }),
          explainStep({ check: 'shadowing', action, result: 'info' }),
        ]
      : []),
  ];
  return {
    decision: deny ? 'deny' : 'allow',
    reason: deny ? 'deny.ownership' : 'allow.grant',
    status: deny ? 403 : 200,
    conditional: false,
    subject: {
      principal,
      kind: principal.startsWith('group:') ? 'group' : principal === 'anonymous' ? 'anonymous' : 'user',
      principals: [principal, 'group:team-web'],
      internal: true,
      projectRole: { project: 'web', role: 'developer', via: ['group:team-web'] },
      capabilities: [],
      scope: q.token ? { inherit: false, admin: false, system: [], grants: 2 } : null,
      token: q.token ? { id: q.token, type: 'personal', expiresAt: null } : null,
      projectIdentity: null,
    },
    coordinate: {
      repository: q.repository,
      class: 'local',
      format: 'npm',
      package: q.package ?? null,
      path: q.path ?? null,
      actions: q.actions,
      endpoint: q.endpoint ?? null,
    },
    steps,
    epoch: 1842,
    ...over,
  };
}

/** Answers every question with `sampleExplanation`; `asked` keeps the questions in order. */
@Injectable()
export class FakeExplainApi extends ExplainApi {
  readonly asked: ExplainRequest[] = [];

  override async explain(q: ExplainRequest): Promise<PermissionExplanation> {
    this.asked.push(q);
    return sampleExplanation(q);
  }
}

export function provideExplainFakes(): Provider[] {
  return [FakeExplainApi, { provide: ExplainApi, useExisting: FakeExplainApi }];
}
