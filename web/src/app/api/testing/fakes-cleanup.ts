import { Injectable, Provider } from '@angular/core';
import {
  CleanupApi,
  CleanupDraftPreview,
  CleanupException,
  CleanupMark,
  CleanupRule,
  CleanupRuleInput,
  CleanupRulesDisabled,
  CleanupRun,
  CleanupRunItem,
  CleanupScope,
  LoadedCleanupRule,
} from '../cleanup-api';
import { ApiError } from '../problem';

/** A stored rule of a repository: permanent, daily at 02:30, schedules what was not downloaded for 180 days, keeps the newest 5. */
export function cleanupRule(over: Partial<CleanupRule> = {}): CleanupRule {
  return {
    id: '0193f000-0000-7000-8000-000000000001',
    key: 'stale-versions',
    scope: 'repository',
    repository: 'web-frontend/npm-internal',
    description: '',
    enabled: true,
    lifetime: 'permanent',
    schedule: '30 2 * * *',
    runAt: null,
    action: 'schedule',
    execute: { mode: 'button' },
    spec: { conditions: { notDownloadedForDays: 180, keepNewest: 5 } },
    nextRunAt: '2026-12-06T02:30:00Z',
    revision: 1,
    createdAt: '2026-12-01T09:00:00Z',
    createdBy: null,
    updatedAt: '2026-12-01T09:00:00Z',
    updatedBy: null,
    marks: 0,
    lastRun: null,
    readOnly: false,
    warnings: [],
    ...over,
  };
}

/** A completed run of a rule. */
export function cleanupRun(over: Partial<CleanupRun> = {}): CleanupRun {
  return {
    id: '0193f000-0000-7000-8000-0000000000a1',
    ruleId: '0193f000-0000-7000-8000-000000000001',
    ruleKey: 'stale-versions',
    scope: 'repository',
    repository: 'web-frontend/npm-internal',
    kind: 'apply',
    trigger: 'schedule',
    status: 'completed',
    queuedAt: '2026-12-05T02:30:00Z',
    startedAt: '2026-12-05T02:30:01Z',
    finishedAt: '2026-12-05T02:30:04Z',
    evaluated: 42,
    selected: 3,
    marked: 3,
    unmarked: 0,
    removed: 0,
    unmatched: 0,
    failed: 0,
    kept: 0,
    keptUnlisted: 0,
    bytes: 3_145_728,
    bytesFreed: 2_097_152,
    error: null,
    rule: { action: 'schedule' } as unknown as CleanupRun['rule'],
    ...over,
  };
}

export function cleanupMark(over: Partial<CleanupMark> = {}): CleanupMark {
  return {
    id: '0193f000-0000-7000-8000-0000000000b1',
    repository: 'web-frontend/npm-internal',
    package: '@acme/build-helpers',
    version: '1.0.0',
    revisedAt: null,
    markedAt: '2026-12-05T02:30:03Z',
    executeAt: null,
    ...over,
  };
}

export function cleanupRunItem(over: Partial<CleanupRunItem> = {}): CleanupRunItem {
  return {
    seq: 1,
    repository: 'web-frontend/npm-internal',
    package: '@acme/build-helpers',
    version: '1.0.0',
    path: '',
    status: 'selected',
    sizeBytes: 1_048_576,
    bytesFreed: 1_048_576,
    createdAt: '2026-03-01T10:00:00Z',
    lastDownloadedAt: null,
    revisedAt: null,
    message: null,
    reasons: [],
    ...over,
  };
}

/**
 * The cleanup rules in memory: a create stores the input as a rule, a replace needs the loaded `ETag`, a run answers the next of
 * `nextRuns` (a completed preview by default), Keep and the removal of an exception are recorded. `failure` makes the next write fail.
 */
@Injectable()
export class FakeCleanupApi extends CleanupApi {
  stored: CleanupRule[] = [];
  runList: CleanupRun[] = [];
  markList: CleanupMark[] = [];
  exceptionList: CleanupException[] = [];
  items: CleanupRunItem[] = [];
  /** What the preview of an unsaved rule answers: `items` and the counts of a completed preview by default. */
  draftAnswer: Partial<CleanupDraftPreview> = {};
  /** What the next runs answer, in order; a completed preview of three versions when empty. */
  nextRuns: CleanupRun[] = [];
  failure: ApiError | null = null;
  readonly calls: { op: string; key?: string; body?: unknown }[] = [];

  private fail(): void {
    const f = this.failure;
    if (f) {
      this.failure = null;
      throw f;
    }
  }

  private find(key: string): CleanupRule {
    const r = this.stored.find((x) => x.key === key);
    if (!r) throw new ApiError(404, { code: 'not_found', detail: 'The cleanup rule does not exist.' }, null);
    return r;
  }

  async rules(): Promise<readonly CleanupRule[]> {
    return this.stored;
  }

  async rule(_: CleanupScope, key: string): Promise<LoadedCleanupRule> {
    const r = this.find(key);
    return { rule: r, etag: `"${r.revision}"` };
  }

  private fromInput(input: CleanupRuleInput, base: CleanupRule): CleanupRule {
    return {
      ...base,
      key: input.key,
      description: input.description ?? '',
      enabled: input.enabled ?? true,
      lifetime: input.lifetime,
      schedule: input.schedule ?? null,
      runAt: input.runAt ?? null,
      action: input.action ?? 'schedule',
      execute: input.execute ?? { mode: 'button' },
      spec: input.spec,
    };
  }

  async create(scope: CleanupScope, input: CleanupRuleInput): Promise<LoadedCleanupRule> {
    this.calls.push({ op: 'create', key: input.key, body: input });
    this.fail();
    const r = this.fromInput(input, cleanupRule({ scope: scope.kind, repository: scope.kind === 'repository' ? scope.repository : null }));
    this.stored = [...this.stored, r];
    return { rule: r, etag: `"${r.revision}"` };
  }

  async replace(_: CleanupScope, key: string, input: CleanupRuleInput, etag: string): Promise<LoadedCleanupRule> {
    this.calls.push({ op: 'replace', key, body: input });
    this.fail();
    const cur = this.find(key);
    if (etag !== `"${cur.revision}"`) throw new ApiError(412, { code: 'precondition_failed', detail: 'Stale.' }, null);
    const r = { ...this.fromInput(input, cur), revision: cur.revision + 1 };
    this.stored = this.stored.map((x) => (x.key === key ? r : x));
    return { rule: r, etag: `"${r.revision}"` };
  }

  async remove(_: CleanupScope, key: string): Promise<void> {
    this.calls.push({ op: 'remove', key });
    this.fail();
    this.stored = this.stored.filter((x) => x.key !== key);
  }

  private nextRun(key: string, kind: CleanupRun['kind']): CleanupRun {
    const run = this.nextRuns.shift() ?? cleanupRun({ kind, ruleKey: key, selected: 3, marked: 0 });
    this.runList = [run, ...this.runList];
    return run;
  }

  async previewDraft(_: CleanupScope, input: CleanupRuleInput): Promise<CleanupDraftPreview> {
    this.calls.push({ op: 'previewDraft', key: input.key, body: input });
    this.fail();
    const selected = this.items.filter((i) => i.status !== 'kept');
    const kept = this.items.filter((i) => i.status === 'kept');
    return {
      status: 'completed',
      evaluated: 10,
      selected: selected.length,
      bytes: selected.reduce((n, i) => n + i.sizeBytes, 0),
      bytesFreed: selected.reduce((n, i) => n + i.bytesFreed, 0),
      items: selected.slice(0, 20),
      more: selected.length > 20,
      kept: kept.length,
      keptItems: kept.slice(0, 20),
      error: null,
      warnings: [],
      ...this.draftAnswer,
    };
  }

  async run(_: CleanupScope, key: string, dryRun: boolean): Promise<CleanupRun> {
    this.calls.push({ op: dryRun ? 'preview' : 'run', key });
    this.fail();
    return this.nextRun(key, dryRun ? 'preview' : 'apply');
  }

  async execute(_: CleanupScope, key: string): Promise<CleanupRun> {
    this.calls.push({ op: 'execute', key });
    this.fail();
    return this.nextRun(key, 'execute');
  }

  async runs(_: CleanupScope, key: string): Promise<readonly CleanupRun[]> {
    return this.runList.filter((r) => r.ruleKey === key);
  }

  async marks(): Promise<{ readonly items: readonly CleanupMark[]; readonly more: boolean }> {
    return { items: this.markList, more: false };
  }

  async exceptions(): Promise<readonly CleanupException[]> {
    return this.exceptionList;
  }

  async removeException(_: CleanupScope, key: string, id: string): Promise<void> {
    this.calls.push({ op: 'removeException', key, body: id });
    this.fail();
    this.exceptionList = this.exceptionList.filter((e) => e.id !== id);
  }

  async allRuns(): Promise<readonly CleanupRun[]> {
    return this.runList;
  }

  async getRun(runId: string): Promise<CleanupRun> {
    const r = this.runList.find((x) => x.id === runId);
    if (!r) throw new ApiError(404, { code: 'not_found', detail: 'The run does not exist.' }, null);
    return r;
  }

  async runItems(_: string, limit: number, status?: CleanupRunItem['status']): Promise<{ readonly items: readonly CleanupRunItem[]; readonly more: boolean }> {
    const of = status ? this.items.filter((i) => i.status === status) : this.items;
    return { items: of.slice(0, limit), more: of.length > limit };
  }

  async stop(runId: string): Promise<CleanupRun> {
    this.calls.push({ op: 'stop', body: runId });
    this.fail();
    const r = { ...(await this.getRun(runId)), status: 'stopped' as const };
    this.runList = this.runList.map((x) => (x.id === runId ? r : x));
    return r;
  }

  async keep(markId: string): Promise<void> {
    this.calls.push({ op: 'keep', body: markId });
    this.fail();
    this.markList = this.markList.filter((m) => m.id !== markId);
  }

  async disableAll(): Promise<CleanupRulesDisabled> {
    this.calls.push({ op: 'disableAll' });
    this.fail();
    const disabled = this.stored.filter((r) => r.enabled).length;
    this.stored = this.stored.map((r) => ({ ...r, enabled: false }));
    // As the server: a waiting run ends stopped at once, a running one is told to stop.
    const stopped = this.runList.filter((r) => r.status === 'queued' || r.status === 'running').length;
    this.runList = this.runList.map((r) =>
      r.status === 'queued' ? { ...r, status: 'stopped' as const } : r.status === 'running' ? { ...r, status: 'stopping' as const } : r,
    );
    return { disabled, stopped };
  }
}

/** The fake of the cleanup rules; `provideFakeApis` spreads it. */
export function provideCleanupFakes(): Provider[] {
  return [{ provide: CleanupApi, useClass: FakeCleanupApi }];
}
