import { CdkMenu, CdkMenuItem, CdkMenuTrigger } from '@angular/cdk/menu';
import { Component, DestroyRef, computed, inject, input, resource, signal } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import {
  CleanupApi,
  CleanupException,
  CleanupMark,
  CleanupRule,
  CleanupRun,
  CleanupRunItem,
  CleanupRunItemStatus,
  CleanupScope,
  cleanupReportUrl,
} from '../../api/cleanup-api';
import { ApiError, isApiError } from '../../api/problem';
import { RepositoriesApi, isMirror } from '../../api/repositories-api';
import { LIVE_FAST_MS, LIVE_SLOW_MS, live, refreshResource } from '../../core/live-refresh';
import { Notifier } from '../../core/notifier';
import { SessionStore } from '../../core/session-store';
import { Confirm } from '../../shared/confirm-dialog';
import { ErrorNotice } from '../../shared/error-notice';
import { Disclosure } from '../../shared/ui/disclosure';
import { failureOf, valueOf } from '../../shared/paged-resource';
import { TimePipe } from '../../shared/time-pipe';
import { Busy } from '../../shared/ui/busy';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { Loading } from '../../shared/ui/loading';
import { PageHeader } from '../../shared/ui/page-header';
import { formatSize } from '../packages/format-size';
import { CleanupActs, inputOfRule } from './cleanup-acts';
import {
  CleanupUnit,
  actionText,
  conditionTexts,
  executeNowText,
  executeText,
  firstMarksText,
  itemVersion,
  keptBoundedText,
  keptText,
  runKindText,
  runOpen,
  runOutcome,
  runStatusBadge,
  skippedRepositories,
  skippedText,
  unitOf,
  units,
  whenText,
  nextRunWords,
  packageColumn,
  versionColumn,
} from './cleanup-model';
import { CleanupExceptions, CleanupKept, CleanupMarks, CleanupRuns } from './cleanup-tables';
import { CleanupRemoteNote } from './cleanup-remote-note';
import { AgentForms, openWhen } from '../../shared/agent-fill';

/** The items of a run the page shows of each kind (what it did, what it kept); the report holds all. */
export const PREVIEW_SAMPLE = 20;

/** What a run did to the units it names first: a preview selected, a marking run marked, a deleting run and an execution removed. */
export function doneStatus(run: Pick<CleanupRun, 'kind' | 'rule'>): CleanupRunItemStatus {
  if (run.kind === 'preview') return 'selected';
  if (run.kind === 'apply' && (run.rule as { action?: string } | null)?.action !== 'delete') return 'marked';
  return 'removed';
}

/** A finished run's detail: the first units of what it did, the first it kept with why, and the repositories it did not judge. */
interface RunDetail {
  readonly items: readonly CleanupRunItem[];
  readonly more: boolean;
  readonly kept: readonly CleanupRunItem[];
  readonly skipped: readonly CleanupRunItem[];
}

async function readDetail(api: CleanupApi, run: CleanupRun): Promise<RunDetail> {
  const none = { items: [], more: false };
  const [done, kept, skipped] = await Promise.all([
    api.runItems(run.id, PREVIEW_SAMPLE, doneStatus(run)),
    run.kept > 0 ? api.runItems(run.id, PREVIEW_SAMPLE, 'kept') : none,
    api.runItems(run.id, PREVIEW_SAMPLE, 'skipped'),
  ]);
  return { items: done.items, more: done.more, kept: kept.items, skipped: skipped.items };
}

/** What the page reads of a rule: the rule with its `ETag`, its runs, its scheduled versions and its kept ones. */
interface RuleData {
  readonly rule: CleanupRule;
  readonly etag: string;
  readonly runs: readonly CleanupRun[];
  readonly marks: readonly CleanupMark[];
  readonly moreMarks: boolean;
  readonly exceptions: readonly CleanupException[];
}

async function readRule(api: CleanupApi, scope: CleanupScope, key: string): Promise<RuleData> {
  const [loaded, runs, marks, exceptions] = await Promise.all([
    api.rule(scope, key),
    api.runs(scope, key),
    api.marks(scope, key),
    api.exceptions(scope, key),
  ]);
  return { rule: loaded.rule, etag: loaded.etag, runs, marks: marks.items, moreMarks: marks.more, exceptions };
}

/**
 * A cleanup rule's page (storage.md R-STOR-037 to R-STOR-042), of a repository at `…/repositories/{key}/cleanup/{rule}` or of the
 * instance at `/admin/cleanup/{rule}`: what the rule does in sentences, **Preview** with the counts, the bytes and the first versions it
 * would hit, **Run now** (asking with the preview's numbers before a run that deletes, Q-STOR-546), the versions it scheduled for
 * deletion with **Keep** and **Delete scheduled versions now** (asking with their count), its runs with their CSV reports and **Stop**,
 * the versions kept against it, and **Edit**, **Disable** or **Enable** and **Delete rule**. Live (R-UI-213): fast while a run is open.
 */
@Component({
  selector: 'quader-cleanup-rule-page',
  imports: [
    PageHeader,
    RouterLink,
    ErrorNotice,
    Loading,
    Busy,
    TimePipe,
    DataTable,
    CdkMenu,
    CdkMenuItem,
    CdkMenuTrigger,
    CleanupRuns,
    CleanupMarks,
    CleanupExceptions,
    CleanupKept,
    CleanupRemoteNote,
    Disclosure,
  ],
  templateUrl: './cleanup-rule-page.html',
  styleUrl: './cleanup.scss',
})
export class CleanupRulePage {
  private readonly api = inject(CleanupApi);
  private readonly session = inject(SessionStore);
  private readonly notifier = inject(Notifier);
  private readonly confirm = inject(Confirm);
  private readonly acts = inject(CleanupActs);
  private readonly router = inject(Router);
  private readonly repositories = inject(RepositoriesApi);

  /** Route parameters: the project and the repository of a repository's rule (none for an instance-wide one), and the rule's key. */
  readonly project = input<string | undefined>();
  readonly key = input<string | undefined>();
  readonly rule = input.required<string>();

  constructor() {
    // The assistant opens the rule's confirmations as their buttons do, where the page offers them (R-AGENT-011); the form named
    // must be of the rule's scope.
    const forms = inject(AgentForms);
    const destroyed = inject(DestroyRef);
    const why = (repository: boolean, more: () => string | null) => (): string | null => {
      if ((this.scope().kind === 'repository') !== repository) return "This rule's page acts on it through the form of its own scope.";
      if (!this.canWrite()) return 'The user may not change this rule: it needs manage and delete on the repository, or the administrator.';
      return more();
    };
    const run = (): string | null =>
      this.r()?.action === 'delete' ? (this.busy() !== null || this.openRun() ? 'A run of the rule is under way.' : null) : 'A rule that schedules runs without a question: tell the user to press Run now.';
    const execute = (): string | null => (this.r()?.enabled && (this.r()?.marks ?? 0) > 0 && !this.openRun() ? null : 'The rule holds no scheduled deletion to execute now.');
    forms.registerOpener('deleteCleanupRule', openWhen(() => this.remove(), why(false, () => null)), destroyed);
    forms.registerOpener('deleteRepositoryCleanupRule', openWhen(() => this.remove(), why(true, () => null)), destroyed);
    forms.registerOpener('runCleanupRule', openWhen(() => this.runNow(), why(false, run)), destroyed);
    forms.registerOpener('runRepositoryCleanupRule', openWhen(() => this.runNow(), why(true, run)), destroyed);
    forms.registerOpener('executeCleanupRule', openWhen(() => this.executeMarks(), why(false, execute)), destroyed);
    forms.registerOpener('executeRepositoryCleanupRule', openWhen(() => this.executeMarks(), why(true, execute)), destroyed);
  }

  protected readonly scope = computed<CleanupScope>(() => {
    const p = this.project();
    const k = this.key();
    return p && k ? { kind: 'repository', repository: `${p}/${k}` } : { kind: 'instance' };
  });
  /** Where the rule lives, in the confirmation's words: the repository, or "the repositories it reaches". */
  private readonly where = computed(() => {
    const s = this.scope();
    return s.kind === 'repository' ? s.repository : $localize`:@@cleanup.where.instance:the repositories it reaches`;
  });

  protected readonly read = resource({
    params: () => ({ scope: this.scope(), key: this.rule() }),
    loader: ({ params }) => readRule(this.api, params.scope, params.key),
  });
  protected readonly data = computed(() => valueOf(this.read));
  protected readonly failure = failureOf(this.read);
  protected readonly r = computed(() => this.data()?.rule ?? null);

  /** The repository's format and class, for the words of its unit and the conditions it offers; none for an instance-wide rule. */
  private readonly repository = resource({
    params: () => {
      const s = this.scope();
      return s.kind === 'repository' ? s.repository : null;
    },
    loader: async ({ params }) => (params ? (await this.repositories.get(params)).value : null),
  });
  protected readonly format = computed(() => valueOf(this.repository)?.format ?? null);
  protected readonly unit = computed<CleanupUnit>(() => {
    const r = this.r();
    if (r?.spec.formats?.length) return unitOf(r.spec.formats, r.spec.conditions);
    const f = this.format();
    return f ? unitOf([f], r?.spec.conditions) : 'version';
  });

  /** Holders of `manage` and `delete` (a repository's rule) or the administrator (an instance-wide one) act on the rule. */
  private readonly rights = resource({
    params: () => this.scope(),
    loader: async ({ params }) => {
      if (this.session.state() !== 'authenticated') return false;
      if (params.kind === 'instance') return this.session.hasRole('admin');
      const [manage, del] = await this.session.check([
        { repository: params.repository, action: 'manage' },
        { repository: params.repository, action: 'delete' },
      ]);
      return !!manage && !!del;
    },
  });
  protected readonly canWrite = computed(() => (valueOf(this.rights) ?? false) && !this.r()?.readOnly);

  protected readonly conditions = computed(() => {
    const r = this.r();
    return r ? conditionTexts(r.spec.conditions, this.unit()) : [];
  });
  protected readonly action = computed(() => (this.r() ? actionText(this.r()!.action) : ''));
  protected readonly when = computed(() => (this.r() ? whenText(this.r()!) : ''));
  protected readonly next = nextRunWords();
  protected readonly execute = computed(() => (this.r() ? executeText(this.r()!, this.unit()) : null));
  protected readonly executeNow = computed(() => executeNowText(this.unit()));
  protected readonly firstMarks = computed(() => firstMarksText(this.unit()));
  /** The rule's patterns, one fact each: what it includes (everything without an include) and what it leaves out. */
  protected readonly patternFacts = computed(() => {
    const r = this.r();
    if (!r) return [];
    const facts: { label: string; include: string; exclude: string }[] = [];
    const add = (label: string, p: CleanupRule['spec']['packages']): void => {
      if (!p || (!p.include?.length && !p.exclude?.length)) return;
      facts.push({ label, include: (p.include?.length ? p.include : ['*']).join(', '), exclude: (p.exclude ?? []).join(', ') });
    };
    add($localize`:@@cleanup.fact.packages:Packages`, r.spec.packages);
    add($localize`:@@cleanup.fact.versions:Versions`, r.spec.versions);
    add($localize`:@@cleanup.fact.paths:Paths`, r.spec.paths);
    return facts;
  });
  protected readonly remoteWarning = computed(() => (this.r()?.warnings ?? []).some((w) => w.code === 'remote_cache'));
  /** A remote in mode mirror, whose next pass fetches again what the rule removed (R-REPO-050). */
  protected readonly mirror = computed(() => isMirror(valueOf(this.repository)));
  protected readonly repositoryRef = computed(() => {
    const s = this.scope();
    return s.kind === 'repository' ? s.repository : '';
  });
  protected readonly openRun = computed(() => (this.data()?.runs ?? []).find(runOpen) ?? null);

  /**
   * The run whose detail stands under the rule: the run a person opened with **Details** (or asked for with **Preview**), else the newest
   * preview while it is the newest run.
   */
  protected readonly preview = computed(() => {
    const runs = this.data()?.runs ?? [];
    const asked = runs.find((x) => x.id === this.asked());
    if (asked) return asked;
    const p = runs.find((x) => x.kind === 'preview');
    return p && runs[0]?.id === p.id ? p : null;
  });
  private readonly asked = signal<string | null>(null);
  protected readonly shownId = computed(() => this.preview()?.id ?? null);
  protected readonly previewItems = resource({
    params: () => {
      const p = this.preview();
      return p && !runOpen(p) ? p : null;
    },
    loader: async ({ params }) => (params ? readDetail(this.api, params) : null),
  });
  protected readonly itemsFailure = failureOf(this.previewItems);
  protected readonly sample = computed(() => valueOf(this.previewItems) ?? null);

  protected readonly busy = signal<'preview' | 'run' | 'execute' | 'toggle' | 'delete' | null>(null);
  protected readonly actFailure = signal<ApiError | null>(null);
  protected readonly stopping = signal<string | null>(null);
  protected readonly keeping = signal<string | null>(null);
  protected readonly removing = signal<string | null>(null);

  protected readonly editLink = computed(() =>
    this.scope().kind === 'repository'
      ? ['/projects', this.project(), 'repositories', this.key(), 'cleanup', this.rule(), 'edit']
      : ['/admin', 'cleanup', this.rule(), 'edit'],
  );
  protected readonly actionsLabel = $localize`:@@cleanup.more-actions:More actions`;

  protected readonly sampleColumns = computed<readonly TableColumn[]>(() => [
    ...(this.scope().kind === 'instance' ? [{ id: 'repository', label: $localize`:@@cleanup.col.repository:Repository` }] : []),
    { id: 'package', label: packageColumn(this.unit()), wrap: true },
    ...(this.unit() === 'file' ? [] : [{ id: 'version', label: versionColumn(this.unit()) }]),
    { id: 'size', label: $localize`:@@cleanup.col.size:Size`, numeric: true },
    { id: 'created', label: $localize`:@@cleanup.col.created:Stored` },
    { id: 'downloaded', label: $localize`:@@cleanup.col.downloaded:Last download` },
  ]);
  protected readonly sampleCaption = computed(() => {
    const p = this.preview();
    switch (p ? doneStatus(p) : 'selected') {
      case 'marked':
        return $localize`:@@cleanup.run.caption-marked:What the run scheduled for deletion`;
      case 'removed':
        return $localize`:@@cleanup.run.caption-removed:What the run deleted`;
      default:
        return $localize`:@@cleanup.preview.caption:What the preview selected`;
    }
  });

  private readonly live = live({
    reload: () => refreshResource(this.read, () => readRule(this.api, this.scope(), this.rule())),
    every: () => (this.openRun() ? LIVE_FAST_MS : LIVE_SLOW_MS),
  });

  protected badge(run: CleanupRun): { text: string; cls: string } {
    return runStatusBadge(run.status, run.error?.code);
  }
  protected outcome(run: CleanupRun): string {
    return runOutcome(run, this.unit());
  }
  protected open(run: CleanupRun): boolean {
    return runOpen(run);
  }
  protected size(n: number): string {
    return formatSize(n);
  }
  protected report(run: CleanupRun): string {
    return cleanupReportUrl(run.id);
  }
  protected itemName(i: CleanupRunItem): string {
    return i.package || i.path;
  }
  protected itemVersion(i: CleanupRunItem): string {
    return itemVersion(i, this.unit());
  }
  protected kind(run: CleanupRun): string {
    return runKindText(run);
  }
  protected keptHeading(run: CleanupRun): string {
    return keptText(run.kept, this.unit());
  }
  protected readonly keptBounded = keptBoundedText;
  protected readonly keptHint = $localize`:@@cleanup.kept.hint:The rule matched them, but a protection keeps them: the latest version, a person's exception or what the format protects.`;

  /** **Details** of a run: its detail stands under the rule, where the page scrolls to. */
  protected showRun(run: CleanupRun): void {
    this.asked.set(run.id);
    queueMicrotask(() => document.getElementById('cleanup-preview-heading')?.scrollIntoView({ block: 'start' }));
  }
  protected readonly skipped = skippedRepositories;
  protected readonly skippedText = skippedText;
  protected marksHeading(n: number): string {
    return units(n, this.unit());
  }

  private async act(kind: NonNullable<ReturnType<typeof this.busy>>, fn: () => Promise<void>): Promise<void> {
    this.busy.set(kind);
    try {
      await fn();
      this.actFailure.set(null);
    } catch (e) {
      if (!isApiError(e)) throw e;
      this.actFailure.set(e);
    } finally {
      this.busy.set(null);
      await this.live.now();
    }
  }

  protected runPreview(): Promise<void> {
    return this.act('preview', async () => {
      const run = await this.api.run(this.scope(), this.rule(), true);
      this.asked.set(run.id);
    });
  }

  /** **Run now**: a rule that schedules marks at once; one that deletes asks first with its preview's numbers (Q-STOR-546). */
  protected runNow(): Promise<void> {
    const r = this.r();
    if (!r) return Promise.resolve();
    return this.act('run', async () => {
      if (r.action === 'delete') {
        const preview = await this.acts.preview(this.scope(), r.key);
        this.asked.set(preview.id);
        if (runOpen(preview)) {
          this.notifier.status($localize`:@@cleanup.preview-long:The preview is still running. Its result shows here once it ends; run the rule then.`);
          return;
        }
        const ok = await this.acts.confirmDelete(preview, this.unit(), this.where());
        if (ok === false) {
          this.notifier.status($localize`:@@cleanup.nothing:The rule selects nothing now.`);
          return;
        }
        if (ok === null) return;
      }
      await this.api.run(this.scope(), r.key, false);
    });
  }

  /** The question comes first and holds no button: the act's spinner shows only while the server works. */
  protected async executeMarks(): Promise<void> {
    const r = this.r();
    if (!r || !(await this.acts.confirmExecute(r, this.unit()))) return;
    await this.act('execute', () => this.api.execute(this.scope(), r.key).then(() => undefined));
  }

  /** **Disable** or **Enable**: a one-time rule without a time of its own runs when it is enabled, which the question says. */
  protected async toggle(): Promise<void> {
    const d = this.data();
    if (!d) return;
    const r = d.rule;
    if (!r.enabled && r.lifetime === 'once' && (!r.runAt || Date.parse(r.runAt) <= Date.now())) {
      const key = r.key;
      const ok = await this.confirm.ask({
        agentForm: ['replaceCleanupRule', 'replaceRepositoryCleanupRule'],
        title: $localize`:@@cleanup.enable-once.title:Enable and run ${key}:rule:?`,
        lines: [$localize`:@@cleanup.enable-once.text:A one-time rule runs when it is enabled. Use Preview first to see what it selects.`],
        confirmLabel: $localize`:@@cleanup.enable-once.action:Enable and run`,
      });
      if (!ok) return;
    }
    await this.act('toggle', () => this.api.replace(this.scope(), r.key, inputOfRule(r, !r.enabled), d.etag).then(() => undefined));
  }

  protected async remove(): Promise<void> {
    const d = this.data();
    if (!d) return;
    const key = d.rule.key;
    const ok = await this.confirm.ask({
      agentForm: ['deleteCleanupRule', 'deleteRepositoryCleanupRule'],
      title: $localize`:@@cleanup.delete.title:Delete the rule ${key}:rule:?`,
      lines: [$localize`:@@cleanup.delete.text:Its scheduled deletions and its kept versions go with it; no version is deleted. Its runs stay in the history.`],
      confirmLabel: $localize`:@@cleanup.delete.action:Delete rule`,
    });
    if (!ok) return;
    await this.act('delete', async () => {
      await this.api.remove(this.scope(), key, d.etag);
      this.notifier.status($localize`:@@cleanup.deleted:The cleanup rule ${key}:rule: is deleted.`);
      const s = this.scope();
      await this.router.navigate(s.kind === 'repository' ? ['/projects', this.project(), 'repositories', this.key(), 'cleanup'] : ['/admin', 'cleanup']);
    });
  }

  protected async stop(run: CleanupRun): Promise<void> {
    this.stopping.set(run.id);
    try {
      await this.api.stop(run.id);
      this.actFailure.set(null);
    } catch (e) {
      if (!isApiError(e)) throw e;
      this.actFailure.set(e);
    } finally {
      this.stopping.set(null);
      await this.live.now();
    }
  }

  protected async keep(m: CleanupMark): Promise<void> {
    this.keeping.set(m.id);
    try {
      await this.api.keep(m.id);
      this.actFailure.set(null);
      this.notifier.status($localize`:@@cleanup.kept:The version is kept: the rule no longer schedules it for deletion.`);
    } catch (e) {
      if (!isApiError(e)) throw e;
      this.actFailure.set(e);
    } finally {
      this.keeping.set(null);
      await this.live.now();
    }
  }

  protected async removeException(e: CleanupException): Promise<void> {
    this.removing.set(e.id);
    try {
      await this.api.removeException(this.scope(), this.rule(), e.id);
      this.actFailure.set(null);
    } catch (err) {
      if (!isApiError(err)) throw err;
      this.actFailure.set(err);
    } finally {
      this.removing.set(null);
      await this.live.now();
    }
  }
}
