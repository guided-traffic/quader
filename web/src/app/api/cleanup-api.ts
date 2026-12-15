import { Injectable, forwardRef, inject } from '@angular/core';
import { ApiClient, newIdempotencyKey } from './client';
import { Schema } from './types';
import { repositoryBase } from './upstream-catalogue-api';
import { seg } from './query';

/** A cleanup rule as the API answers it (storage.md R-STOR-037). */
export type CleanupRule = Schema<'CleanupRule'>;
/** A cleanup rule as a create or a replace sends it. */
export type CleanupRuleInput = Schema<'CleanupRuleInput'>;
export type CleanupConditions = Schema<'CleanupConditions'>;
export type CleanupSpec = Schema<'CleanupSpec'>;
export type CleanupPatterns = Schema<'CleanupPatterns'>;
export type CleanupExecute = Schema<'CleanupExecute'>;
/** A run of a rule: a preview, an apply of its action or an execution of its marks (R-STOR-040). */
export type CleanupRun = Schema<'CleanupRun'>;
export type CleanupRunStatus = CleanupRun['status'];
export type CleanupRunKind = CleanupRun['kind'];
/** A version (or a file) a run selected, marked, removed, found no longer matching or kept (R-STOR-042). */
export type CleanupRunItem = Schema<'CleanupRunItem'>;
export type CleanupRunItemStatus = CleanupRunItem['status'];
/** Why a run kept a version its rule matched (Q-STOR-790): the kind of the protection and, for a format's, its detail. */
export type CleanupKeptReason = Schema<'CleanupKeptReason'>;
/** The answer of Disable all: the rules disabled and the open runs stopped (R-API-043). */
export type CleanupRulesDisabled = Schema<'CleanupRulesDisabled'>;
/** What an unsaved rule would select now (Q-STOR-554): the counts, the bytes, its first 20 units and its warnings; nothing is stored. */
export type CleanupDraftPreview = Schema<'CleanupDraftPreview'>;
/** A version a rule scheduled for deletion (R-STOR-041). */
export type CleanupMark = Schema<'CleanupMark'>;
/** A version a person kept against a rule (R-STOR-041). */
export type CleanupException = Schema<'CleanupException'>;
/** The member `cleanup` of a version's, a repository's row's or a file's read while a rule has it scheduled for deletion (Q-STOR-798). */
export type ScheduledDeletion = Schema<'ScheduledDeletion'>;

/**
 * Where a rule lives: a repository (`<project>/<key>`), or the instance (the administrator's rules, R-STOR-037). Every call of the
 * service names it, so one screen serves both.
 */
export type CleanupScope = { readonly kind: 'repository'; readonly repository: string } | { readonly kind: 'instance' };

/** A rule read with its `ETag`, which a replace and a delete send back (R-API-012). */
export interface LoadedCleanupRule {
  readonly rule: CleanupRule;
  readonly etag: string;
}

/** The rules' base address of a scope. */
export function cleanupBase(scope: CleanupScope): string {
  return scope.kind === 'repository' ? `${repositoryBase(scope.repository)}/cleanup-rules` : '/api/v1/cleanup-rules';
}

/** The address of a run's report, its items as CSV (R-STOR-042): a link the browser downloads with the session's cookie. */
export function cleanupReportUrl(runId: string): string {
  return `/api/v1/cleanup-runs/${seg(runId)}/report`;
}

/** At most so many rules, runs or marks a screen reads in one page; a repository has a handful of rules. */
export const CLEANUP_PAGE = 100;

/**
 * The cleanup rules (tag `cleanup`, storage.md R-STOR-037 to R-STOR-042): the rules of a repository (`manage`, and `delete` to change
 * them) and of the instance (the system role `admin`), their runs, marks and exceptions, a run's items, Keep of a mark and the
 * administrator's **Disable all**. Who may do what is the server's: a refusal is an `ApiError`.
 */
@Injectable({ providedIn: 'root', useClass: forwardRef(() => HttpCleanupApi) })
export abstract class CleanupApi {
  /** The rules of the scope; a repository's list ends with the instance-wide rules that reach it (`readOnly`). */
  abstract rules(scope: CleanupScope): Promise<readonly CleanupRule[]>;
  abstract rule(scope: CleanupScope, key: string): Promise<LoadedCleanupRule>;
  abstract create(scope: CleanupScope, input: CleanupRuleInput, idempotencyKey: string): Promise<LoadedCleanupRule>;
  abstract replace(scope: CleanupScope, key: string, input: CleanupRuleInput, etag: string): Promise<LoadedCleanupRule>;
  abstract remove(scope: CleanupScope, key: string, etag: string): Promise<void>;
  /** `POST …/cleanup-rules/preview`: what a rule with this input would select now; nothing is stored, no event written. */
  abstract previewDraft(scope: CleanupScope, input: CleanupRuleInput): Promise<CleanupDraftPreview>;
  /** `POST …/runs`: a preview (`dryRun`) or a run of the rule's action. */
  abstract run(scope: CleanupScope, key: string, dryRun: boolean): Promise<CleanupRun>;
  /** `POST …/execute`: the button that deletes every version the rule scheduled for deletion. */
  abstract execute(scope: CleanupScope, key: string): Promise<CleanupRun>;
  /** The rule's runs, newest first. */
  abstract runs(scope: CleanupScope, key: string): Promise<readonly CleanupRun[]>;
  /** The versions the rule scheduled for deletion, the oldest mark first. */
  abstract marks(scope: CleanupScope, key: string): Promise<{ readonly items: readonly CleanupMark[]; readonly more: boolean }>;
  /** The versions kept against the rule, newest first. */
  abstract exceptions(scope: CleanupScope, key: string): Promise<readonly CleanupException[]>;
  abstract removeException(scope: CleanupScope, key: string, exceptionId: string): Promise<void>;
  /** Every run of every scope (the administrator), newest first. */
  abstract allRuns(): Promise<readonly CleanupRun[]>;
  abstract getRun(runId: string): Promise<CleanupRun>;
  /** A page of a run's items in their order, of one status when given (`kept`: the versions it kept, with why). */
  abstract runItems(
    runId: string,
    limit: number,
    status?: CleanupRunItemStatus,
  ): Promise<{ readonly items: readonly CleanupRunItem[]; readonly more: boolean }>;
  abstract stop(runId: string): Promise<CleanupRun>;
  /** Keep: removes the mark and keeps the version against its rule (`delete` on the version). */
  abstract keep(markId: string): Promise<void>;
  /** Disables every enabled rule of every scope and stops every open run (R-API-043); answers how many of each. */
  abstract disableAll(): Promise<CleanupRulesDisabled>;
}

interface Paged<T> {
  readonly items: readonly T[];
  readonly nextCursor: string | null;
}

@Injectable()
export class HttpCleanupApi extends CleanupApi {
  private readonly client = inject(ApiClient);

  private ruleUrl(scope: CleanupScope, key: string): string {
    return `${cleanupBase(scope)}/${seg(key)}`;
  }

  async rules(scope: CleanupScope): Promise<readonly CleanupRule[]> {
    return (await this.client.getJson<Paged<CleanupRule>>(cleanupBase(scope), { params: { limit: CLEANUP_PAGE } })).body.items;
  }

  async rule(scope: CleanupScope, key: string): Promise<LoadedCleanupRule> {
    const res = await this.client.getJson<CleanupRule>(this.ruleUrl(scope, key));
    return { rule: res.body, etag: res.etag ?? `"${res.body.revision}"` };
  }

  async create(scope: CleanupScope, input: CleanupRuleInput, idempotencyKey: string): Promise<LoadedCleanupRule> {
    const res = await this.client.post<CleanupRule>(cleanupBase(scope), input, { idempotencyKey });
    return { rule: res.body, etag: res.etag ?? `"${res.body.revision}"` };
  }

  async replace(scope: CleanupScope, key: string, input: CleanupRuleInput, etag: string): Promise<LoadedCleanupRule> {
    const res = await this.client.put<CleanupRule>(this.ruleUrl(scope, key), input, etag);
    return { rule: res.body, etag: res.etag ?? `"${res.body.revision}"` };
  }

  async remove(scope: CleanupScope, key: string, etag: string): Promise<void> {
    await this.client.delete(this.ruleUrl(scope, key), { etag });
  }

  async previewDraft(scope: CleanupScope, input: CleanupRuleInput): Promise<CleanupDraftPreview> {
    return (await this.client.post<CleanupDraftPreview>(`${cleanupBase(scope)}/preview`, input)).body;
  }

  async run(scope: CleanupScope, key: string, dryRun: boolean): Promise<CleanupRun> {
    return (await this.client.post<CleanupRun>(`${this.ruleUrl(scope, key)}/runs`, { dryRun }, { idempotencyKey: newIdempotencyKey() })).body;
  }

  async execute(scope: CleanupScope, key: string): Promise<CleanupRun> {
    return (await this.client.post<CleanupRun>(`${this.ruleUrl(scope, key)}/execute`, undefined, { idempotencyKey: newIdempotencyKey() })).body;
  }

  async runs(scope: CleanupScope, key: string): Promise<readonly CleanupRun[]> {
    return (await this.client.getJson<Paged<CleanupRun>>(`${this.ruleUrl(scope, key)}/runs`, { params: { limit: CLEANUP_PAGE } })).body.items;
  }

  async marks(scope: CleanupScope, key: string): Promise<{ readonly items: readonly CleanupMark[]; readonly more: boolean }> {
    const page = (await this.client.getJson<Paged<CleanupMark>>(`${this.ruleUrl(scope, key)}/marks`, { params: { limit: CLEANUP_PAGE } })).body;
    return { items: page.items, more: page.nextCursor !== null };
  }

  async exceptions(scope: CleanupScope, key: string): Promise<readonly CleanupException[]> {
    return (await this.client.getJson<Paged<CleanupException>>(`${this.ruleUrl(scope, key)}/exceptions`, { params: { limit: CLEANUP_PAGE } })).body.items;
  }

  async removeException(scope: CleanupScope, key: string, exceptionId: string): Promise<void> {
    await this.client.delete(`${this.ruleUrl(scope, key)}/exceptions/${seg(exceptionId)}`);
  }

  async allRuns(): Promise<readonly CleanupRun[]> {
    return (await this.client.getJson<Paged<CleanupRun>>('/api/v1/cleanup-runs', { params: { limit: CLEANUP_PAGE } })).body.items;
  }

  async getRun(runId: string): Promise<CleanupRun> {
    return (await this.client.getJson<CleanupRun>(`/api/v1/cleanup-runs/${seg(runId)}`)).body;
  }

  async runItems(
    runId: string,
    limit: number,
    status?: CleanupRunItemStatus,
  ): Promise<{ readonly items: readonly CleanupRunItem[]; readonly more: boolean }> {
    const params = status ? { limit, status } : { limit };
    const page = (await this.client.getJson<Paged<CleanupRunItem>>(`/api/v1/cleanup-runs/${seg(runId)}/items`, { params })).body;
    return { items: page.items, more: page.nextCursor !== null };
  }

  async stop(runId: string): Promise<CleanupRun> {
    return (await this.client.post<CleanupRun>(`/api/v1/cleanup-runs/${seg(runId)}/stop`, undefined, { idempotencyKey: newIdempotencyKey() })).body;
  }

  async keep(markId: string): Promise<void> {
    await this.client.post<unknown>(`/api/v1/cleanup-marks/${seg(markId)}/keep`, undefined, { idempotencyKey: newIdempotencyKey() });
  }

  async disableAll(): Promise<CleanupRulesDisabled> {
    return (await this.client.post<CleanupRulesDisabled>('/api/v1/cleanup-rules/disable-all', undefined, { idempotencyKey: newIdempotencyKey() })).body;
  }
}
