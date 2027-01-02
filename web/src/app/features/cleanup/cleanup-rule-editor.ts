import { Component, DestroyRef, OnInit, computed, effect, inject, input, resource, signal, untracked } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { CleanupApi, CleanupDraftPreview, CleanupRule, CleanupRuleInput, CleanupScope } from '../../api/cleanup-api';
import { newIdempotencyKey } from '../../api/client';
import { ApiError, isApiError } from '../../api/problem';
import { RepositoriesApi, isMirror } from '../../api/repositories-api';
import { FormatCatalog, formatDisplayName } from '../../core/format-names';
import { Notifier } from '../../core/notifier';
import { TextField } from '../../shared/access/fields';
import { ErrorNotice } from '../../shared/error-notice';
import { SummaryItem, ErrorSummary, fieldMessage } from '../../shared/field-errors';
import { failureOf, valueOf } from '../../shared/paged-resource';
import { TimePipe } from '../../shared/time-pipe';
import { HasUnsavedChanges } from '../../shared/unsaved-guard';
import { Busy } from '../../shared/ui/busy';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { Disclosure } from '../../shared/ui/disclosure';
import { Help } from '../../shared/ui/help';
import { Loading } from '../../shared/ui/loading';
import { PageHeader } from '../../shared/ui/page-header';
import { formatSize } from '../packages/format-size';
import { CleanupActs } from './cleanup-acts';
import { CleanupKept } from './cleanup-tables';
import { CleanupRemoteNote } from './cleanup-remote-note';
import {
  CleanupDraft,
  ConditionCaps,
  DraftField,
  capsOfAll,
  capsOfRepository,
  draftOf,
  draftProblems,
  fieldOfPointer,
  inputOf,
  newDraft,
  itemVersion,
  keptText,
  previewOutcome,
  runStatusBadge,
  skippedRepositories,
  skippedText,
  unitOf,
  withoutConflict,
  executeNowText,
  packageColumn,
  versionColumn,
} from './cleanup-model';
import type { AgentFormId } from '../../core/agent-registry';
import { AgentForms, AgentMark, AgentMarks, FillOutcome } from '../../shared/agent-fill';
import { fillDocument } from '../../shared/agent-fill-map';
import { storedPathWords } from '../../shared/folder-names';

/** An input as a preview compares it: a preview is current while the form says what it was taken of. */
function comparable(input: CleanupRuleInput): string {
  return JSON.stringify(input);
}

/**
 * The editor of a cleanup rule (storage.md R-STOR-037, R-STOR-038; the owner's #82), its own page in a repository's tab **Cleanup**
 * ("New cleanup rule for web-frontend/npm-internal") and in the admin area ("New instance-wide cleanup rule"), never a step of a
 * repository's creation. The plain path first (the owner's rule of 2026-11-12): a name, the conditions as sentences with their figures in
 * their fields (the defaults are values: not downloaded for 180 days, keep the newest 5), when it runs (permanently every day at 02:30 UTC,
 * or once), and what it does (schedule for deletion, deleted by the button, or delete at once). Patterns and the description stand behind
 * **Advanced settings**; every help is behind its info sign. A condition the format cannot answer is not offered (generic: files, not
 * versions; Debian and the ClamAV definitions: no release line, the owner's answer "a" to O3 of W-82).
 *
 * **Preview** asks the engine what the form's rule would hit now, without storing anything (`POST …/cleanup-rules/preview`, Q-STOR-554,
 * Q-UI-1703): the count, the bytes and the first versions. A rule that deletes asks first with the numbers of a current preview before it
 * is saved enabled (Q-STOR-546), taking one when none is current.
 */
@Component({
  selector: 'quader-cleanup-rule-editor',
  imports: [AgentMark, PageHeader, RouterLink, TextField, ErrorNotice, ErrorSummary, Disclosure, Help, Busy, Loading, DataTable, TimePipe, CleanupKept, CleanupRemoteNote],
  templateUrl: './cleanup-rule-editor.html',
  styleUrl: './cleanup-rule-editor.scss',
})
export class CleanupRuleEditor implements HasUnsavedChanges, OnInit {
  protected readonly pathWords = storedPathWords;
  private readonly api = inject(CleanupApi);
  private readonly repositories = inject(RepositoriesApi);
  private readonly catalog = inject(FormatCatalog);
  private readonly acts = inject(CleanupActs);
  private readonly router = inject(Router);
  private readonly notifier = inject(Notifier);

  /** Route parameters: the repository of a repository's rule (none for an instance-wide one); the rule's key when it is edited. */
  readonly project = input<string | undefined>();
  readonly key = input<string | undefined>();
  readonly rule = input<string | undefined>();

  protected readonly scope = computed<CleanupScope>(() => {
    const p = this.project();
    const k = this.key();
    return p && k ? { kind: 'repository', repository: `${p}/${k}` } : { kind: 'instance' };
  });
  protected readonly isNew = computed(() => !this.rule());

  /** The repository: its format decides the conditions and the words, its class the warning of a remote's cache. */
  protected readonly repository = resource({
    params: () => {
      const s = this.scope();
      return s.kind === 'repository' ? s.repository : null;
    },
    loader: async ({ params }) => (params ? (await this.repositories.get(params)).value : null),
  });
  protected readonly format = computed(() => valueOf(this.repository)?.format ?? null);
  /** A generic repository's module layout, which gives its own rules the versions of its modules (R-GENERIC-012). */
  private readonly moduleLayout = computed(() => {
    const r = valueOf(this.repository);
    return r && 'generic' in r ? (r.generic?.moduleLayout ?? null) : null;
  });
  protected readonly remote = computed(() => valueOf(this.repository)?.class === 'remote');
  /** A remote in mode mirror, whose next pass fetches again what a rule removed (R-REPO-050). */
  protected readonly mirror = computed(() => isMirror(valueOf(this.repository)));
  protected readonly repositoryRef = computed(() => {
    const s = this.scope();
    return s.kind === 'repository' ? s.repository : '';
  });
  /** The formats an instance-wide rule can reach: every format but the ClamAV definitions, a system repository's (Q-UI-1203). */
  protected readonly formats = resource({
    params: () => (this.scope().kind === 'instance' ? true : null),
    loader: async ({ params }) =>
      params ? (await this.catalog.formats()).filter((f) => f.name !== 'clamav').map((f) => ({ name: f.name, label: formatDisplayName(f.name, f.displayName) })) : [],
  });

  /** The rule edited, read once. */
  protected readonly loaded = resource({
    params: () => (this.rule() ? { scope: this.scope(), key: this.rule()! } : null),
    loader: async ({ params }) => (params ? this.api.rule(params.scope, params.key) : null),
  });
  protected readonly loadFailure = failureOf(this.loaded);
  private etag: string | null = null;

  protected readonly draft = signal<CleanupDraft>(newDraft({ kind: 'instance' }, null));
  private initial = '';
  protected readonly ready = signal(false);

  protected readonly caps = computed<ConditionCaps>(() => {
    if (this.scope().kind === 'instance') return capsOfAll(this.draft().formats);
    const f = this.format();
    return f ? capsOfRepository(f, this.moduleLayout()) : { versioned: true, lines: false, prereleases: false };
  });
  protected readonly unit = computed(() => {
    const formats = this.scope().kind === 'instance' ? this.draft().formats : this.format() ? [this.format()!] : [];
    return unitOf(formats, this.draft().keepNewestRevisions && this.caps().revisions ? { keepNewestRevisions: 1 } : undefined);
  });
  protected readonly executeNow = computed(() => executeNowText(this.unit()));

  protected readonly title = computed(() => {
    const s = this.scope();
    if (!this.isNew()) {
      const key = this.rule()!;
      return $localize`:@@cleanup.editor.edit-title:Edit cleanup rule ${key}:rule:`;
    }
    if (s.kind === 'instance') return $localize`:@@cleanup.editor.new-instance-title:New instance-wide cleanup rule`;
    const repo = s.repository;
    return $localize`:@@cleanup.editor.new-title:New cleanup rule for ${repo}:repository:`;
  });

  /** A save or a preview was tried: the draft's own problems show at their fields. */
  protected readonly attempted = signal(false);
  protected readonly saveFailure = signal<ApiError | null>(null);
  protected readonly busy = signal<'save' | 'preview' | null>(null);
  private saved = false;
  /** The preview shown, and the input it was taken of. */
  protected readonly previewed = signal<CleanupDraftPreview | null>(null);
  private previewInput = '';

  private readonly localProblems = computed(() => draftProblems(this.draft(), this.scope(), this.caps(), this.isNew()));
  /** The answer's problems that still stand, the first of each field, with its pointer: a change at the field settles it (Q-UI-2558). */
  private readonly serverProblems = computed(() => {
    const out = new Map<DraftField, { readonly message: string; readonly pointer: string }>();
    for (const [pointer, problem] of this.saveFailure()?.fieldErrors ?? new Map()) {
      const field = fieldOfPointer(pointer);
      if (field && !out.has(field)) out.set(field, { message: fieldMessage(problem), pointer });
    }
    return out;
  });
  /** The draft's own problem of a field, once a save was tried; a shared field shows the answer's at its pointer before it (Q-UI-2562). */
  protected ownProblem(field: DraftField): string | null {
    return (this.attempted() ? this.localProblems().get(field) : undefined) ?? null;
  }
  /** The problem shown at a field: the draft's own once a save was tried, else the server's. */
  protected problem(field: DraftField): string | null {
    return this.ownProblem(field) ?? this.serverProblems().get(field)?.message ?? null;
  }
  protected readonly summary = computed<SummaryItem[]>(() => {
    const items: SummaryItem[] = [];
    const seen = new Set<DraftField>();
    const add = (field: DraftField, message: string, pointer?: string): void => {
      if (seen.has(field)) return;
      seen.add(field);
      items.push({ label: this.fieldLabel(field), message, targetId: `cleanup-${field}`, ...(pointer ? { pointer } : {}) });
    };
    if (this.attempted()) for (const [f, m] of this.localProblems()) add(f, m);
    for (const [f, p] of this.serverProblems()) add(f, p.message, p.pointer);
    return items;
  });
  /**
   * A failure the fields do not hold: the error notice with everything the answer carried (R-UI-216). A refusal of the fields stands at
   * them and in the summary, and is no notice, also once they are corrected (`refusedFields`).
   */
  protected readonly notice = computed(() => {
    const f = this.saveFailure();
    return f && ![...f.refusedFields.keys()].some((p) => fieldOfPointer(p) !== null) ? f : null;
  });

  protected readonly dirty = computed(() => JSON.stringify(this.draft()) !== this.initial);
  protected readonly saveLabel = computed(() => {
    const d = this.draft();
    if (d.lifetime === 'once' && d.onceWhen === 'now' && d.enabled) return $localize`:@@cleanup.editor.save-run:Save and run`;
    return this.isNew() ? $localize`:@@cleanup.editor.create:Create rule` : $localize`:@@cleanup.editor.save:Save changes`;
  });
  protected readonly cancelLink = computed(() => {
    const s = this.scope();
    const base = s.kind === 'repository' ? ['/projects', this.project(), 'repositories', this.key(), 'cleanup'] : ['/admin', 'cleanup'];
    return this.isNew() ? base : [...base, this.rule()];
  });

  protected readonly sampleCaption = $localize`:@@cleanup.preview.caption:What the preview selected`;
  protected readonly sampleColumns = computed<readonly TableColumn[]>(() => [
    ...(this.scope().kind === 'instance' ? [{ id: 'repository', label: $localize`:@@cleanup.col.repository:Repository` }] : []),
    { id: 'package', label: packageColumn(this.unit()), wrap: true },
    ...(this.unit() === 'file' ? [] : [{ id: 'version', label: versionColumn(this.unit()) }]),
    { id: 'size', label: $localize`:@@cleanup.col.size:Size`, numeric: true },
    { id: 'downloaded', label: $localize`:@@cleanup.col.downloaded:Last download` },
  ]);

  // The words of the fields and their help (R-UI-267: behind the info sign, one or two sentences).
  protected readonly nameLabel = $localize`:@@cleanup.editor.name:Name`;
  protected readonly nameHelp = $localize`:@@cleanup.editor.name-help:The rule's name in its lists, its runs and the audit log. It does not change later.`;
  protected readonly nameHint = $localize`:@@cleanup.editor.name-hint:3 to 64\u00a0letters, digits, hyphens or underscores`;
  protected readonly conditionsHelp = $localize`:@@cleanup.editor.conditions-help:A version is selected when every ticked condition holds. The newest version of every package, and a version a client still needs (an npm tag, Debian's newest per suite), are always kept.`;
  protected readonly notDownloadedHelp = $localize`:@@cleanup.editor.not-downloaded-help:Counted from its last download, or from when it was stored if no client ever downloaded it.`;
  protected readonly olderThanHelp = $localize`:@@cleanup.editor.older-than-help:Counted from when the version was stored here.`;
  protected readonly keepNewestHelp = $localize`:@@cleanup.editor.keep-newest-help:The newest versions of each package, in the format's version order, are never selected.`;
  protected readonly keepRevisionsHelp = $localize`:@@cleanup.editor.keep-revisions-help:The rule then selects recipe revisions, not versions: the older ones of each version, with their binaries. Every other ticked condition reads the revision's own dates.`;
  protected readonly majorHelp = $localize`:@@cleanup.editor.major-help:Selects 1.x and 2.x when 3.0.0 is the newest release; a line of its own, such as an image's -alpine tags, is measured against itself.`;
  protected readonly patchHelp = $localize`:@@cleanup.editor.patch-help:In every minor version below the newest, every version but its highest patch: 2.3.4\u00a0stays, 2.3.0 to 2.3.3\u00a0go.`;
  protected readonly prereleaseHelp = $localize`:@@cleanup.editor.prerelease-help:Only versions the format calls pre-releases, such as 2.0.0-rc.1.`;
  protected readonly scheduleHelp = $localize`:@@cleanup.editor.schedule-help:Marks are reversible: each scheduled version shows the badge Deletion scheduled with Keep, and is checked again when it is deleted.`;
  protected readonly deleteHelp = $localize`:@@cleanup.editor.delete-help:Deletes what the rule selects in each run, without a stage in between. Save asks first with the numbers of a preview.`;
  protected readonly cronHelp = $localize`:@@cleanup.editor.cron-help:Five fields in UTC: minute, hour, day of month, month, day of week. At most every 6\u00a0hours.`;
  protected readonly formatsLabel = $localize`:@@cleanup.editor.formats:Formats`;
  protected readonly repositoriesLabel = $localize`:@@cleanup.editor.repositories:Repositories`;
  protected readonly repositoriesHelp = $localize`:@@cleanup.editor.repositories-help:Selectors of repositories, one per line: @any-local, @any-remote, a project's repositories as web/*, one as web/npm-internal.`;
  protected readonly excludeRepositoriesLabel = $localize`:@@cleanup.editor.repositories-exclude:Repositories left out`;
  protected readonly descriptionLabel = $localize`:@@cleanup.editor.description:Description`;
  /** Who reads the description of an instance-wide rule: the tab of every repository it reaches lists it with the rule (Q-STOR-1221). */
  protected readonly descriptionReaders = $localize`:@@cleanup.editor.description-readers:Everyone who manages a repository the rule reaches can read this.`;
  protected readonly patternHint = $localize`:@@cleanup.editor.pattern-hint:One pattern per line; * stands for any characters`;
  protected readonly packagesIncludeLabel = $localize`:@@cleanup.editor.packages-include:Only these packages`;
  protected readonly packagesExcludeLabel = $localize`:@@cleanup.editor.packages-exclude:Never these packages`;
  protected readonly versionsIncludeLabel = $localize`:@@cleanup.editor.versions-include:Only these versions`;
  protected readonly versionsExcludeLabel = $localize`:@@cleanup.editor.versions-exclude:Never these versions`;
  protected readonly pathsIncludeLabel = $localize`:@@cleanup.editor.paths-include:Only these paths`;
  protected readonly pathsExcludeLabel = $localize`:@@cleanup.editor.paths-exclude:Never these paths`;
  protected readonly conditionsAbout = $localize`:@@cleanup.editor.which:Which versions`;
  protected readonly notDownloadedAria = $localize`:@@cleanup.editor.not-downloaded-aria:Days not downloaded`;
  protected readonly olderThanAria = $localize`:@@cleanup.editor.older-than-aria:Days since it was stored`;
  protected readonly keepNewestAria = $localize`:@@cleanup.editor.keep-newest-aria:Newest versions kept of each package`;
  protected readonly keepRevisionsAria = $localize`:@@cleanup.editor.keep-revisions-aria:Newest revisions kept of each version`;
  protected readonly majorAbout = $localize`:@@cleanup.editor.not-current-major:Not in the current major version`;
  protected readonly patchAbout = $localize`:@@cleanup.editor.older-patch:Older patch levels of older minor versions`;
  protected readonly prereleaseAbout = $localize`:@@cleanup.editor.prereleases:Pre-releases only`;
  protected readonly scheduleAbout = $localize`:@@cleanup.editor.schedule:Schedule them for deletion`;
  protected readonly deleteAbout = $localize`:@@cleanup.editor.delete:Delete them at once`;
  protected readonly cadenceAria = $localize`:@@cleanup.editor.cadence-aria:How often the rule runs`;
  protected readonly cronAria = $localize`:@@cleanup.editor.cron-aria:Schedule`;
  protected readonly timeAria = $localize`:@@cleanup.editor.time-aria:Time of day (UTC)`;
  protected readonly runAtAria = $localize`:@@cleanup.editor.run-at-aria:Date and time of the run`;
  protected readonly executeAtAria = $localize`:@@cleanup.editor.execute-at-aria:Date and time of the deletion`;
  protected readonly afterDaysAria = $localize`:@@cleanup.editor.after-days-aria:Days after being scheduled`;
  protected readonly advancedHeading = $localize`:@@cleanup.editor.advanced:Advanced settings`;
  protected readonly advancedHint = computed(() =>
    this.caps().revisions
      ? $localize`:@@cleanup.editor.advanced-hint-revisions:The revisions of each version, patterns and a description.`
      : $localize`:@@cleanup.editor.advanced-hint:Patterns and a description.`,
  );

  constructor() {
    // A new rule starts from the defaults of its format once the repository is known; an edited one from the stored rule.
    effect(() => {
      const scope = this.scope();
      if (this.isNew()) {
        if (scope.kind === 'repository' && !this.format()) return;
        untracked(() => this.start(newDraft(scope, this.format(), this.moduleLayout())));
        return;
      }
      const l = valueOf(this.loaded);
      if (!l) return;
      untracked(() => {
        this.etag = l.etag;
        this.start(draftOf(l.rule, scope));
      });
    });
  }

  private start(d: CleanupDraft): void {
    if (this.ready()) return;
    this.draft.set(d);
    this.initial = JSON.stringify(d);
    // A stored rule over revisions shows the condition it selects by.
    if (d.keepNewestRevisions) this.advancedOpen.set(true);
    this.ready.set(true);
  }

  /** The fields the assistant set (R-AGENT-014), and **Advanced settings**, which a fill of a field in it opens. */
  protected readonly marks = new AgentMarks();
  protected readonly advancedOpen = signal(false);
  private readonly forms = inject(AgentForms);
  private readonly destroyed = inject(DestroyRef);

  ngOnInit(): void {
    // The assistant's fill (R-AGENT-011) through the rule's input: merged into the draft's, read back by the draft's own reading of a
    // stored rule; what the draft cannot hold (a condition the format lacks) is refused. The route, bound by now, names the form.
    const repository = this.scope().kind === 'repository';
    const form = this.isNew()
      ? repository
        ? 'createRepositoryCleanupRule'
        : 'createCleanupRule'
      : repository
        ? 'replaceRepositoryCleanupRule'
        : 'replaceCleanupRule';
    this.forms.register({ form, values: () => this.input(), fill: (values) => this.agentFill(values, form) }, this.destroyed);
  }

  private agentFill(values: Readonly<Record<string, unknown>>, form: AgentFormId): FillOutcome {
    const outcome = fillDocument(values, {
      form,
      closed: () => (this.ready() ? null : 'The rule is not read yet: fill again in a moment.'),
      doc: () => this.input() as unknown as Readonly<Record<string, unknown>>,
      apply: (next) => {
        const n = next as unknown as CleanupRuleInput;
        const rule = { ...n, execute: n.execute ?? { mode: 'button' }, spec: { ...n.spec, conditions: n.spec?.conditions ?? {} } } as unknown as CleanupRule;
        this.draft.set({ ...draftOf(rule, this.scope()), key: this.isNew() ? (n.key ?? '') : this.draft().key });
      },
      marks: this.marks,
      refuse: (path) => {
        if (path === 'key' && !this.isNew()) return "A rule's key is fixed once it is created.";
        if (path === 'enabled') return "A rule is switched by Disable or Enable on its page; the editor saves it enabled.";
        if ((path.startsWith('spec.formats') || path.startsWith('spec.repositories')) && this.scope().kind !== 'instance') {
          return "A repository's rule reaches its repository alone.";
        }
        return null;
      },
    });
    if (outcome.set.some((m) => /^(description|spec\.conditions\.keepNewestRevisions|spec\.(packages|versions|paths)|spec\.repositories\.exclude)/.test(m))) this.advancedOpen.set(true);
    return outcome;
  }

  /** A mark under a fieldset: any member at or under the paths given carries one. */
  protected under(...paths: string[]): boolean {
    return [...this.marks.marked()].some((m) => paths.some((p) => m === p || m.startsWith(`${p}.`)));
  }

  hasUnsavedChanges(): boolean {
    return !this.saved && this.dirty();
  }

  protected set<K extends keyof CleanupDraft>(field: K, value: CleanupDraft[K]): void {
    this.draft.update((d) => withoutConflict({ ...d, [field]: value }, field));
  }

  protected toggleFormat(name: string, on: boolean): void {
    this.draft.update((d) => ({ ...d, formats: on ? [...d.formats.filter((f) => f !== name), name] : d.formats.filter((f) => f !== name) }));
  }

  protected value(e: Event): string {
    return (e.target as HTMLInputElement).value;
  }
  protected checked(e: Event): boolean {
    return (e.target as HTMLInputElement).checked;
  }

  private fieldLabel(field: DraftField): string {
    switch (field) {
      case 'key':
        return this.nameLabel;
      case 'formats':
        return this.formatsLabel;
      case 'repositories':
        return this.repositoriesLabel;
      case 'description':
        return this.descriptionLabel;
      case 'packages':
        return this.packagesIncludeLabel;
      case 'versions':
        return this.versionsIncludeLabel;
      case 'paths':
        return this.pathsIncludeLabel;
      case 'schedule':
      case 'runAt':
        return $localize`:@@cleanup.editor.when:When`;
      case 'executeAt':
      case 'afterDays':
        return $localize`:@@cleanup.editor.then:Then`;
      default:
        return $localize`:@@cleanup.editor.which:Which versions`;
    }
  }

  /** The input of the draft, enabled as the draft says or as given. */
  private input(enabled?: boolean): CleanupRuleInput {
    const i = inputOf(this.draft(), this.scope(), this.caps());
    return enabled === undefined ? i : { ...i, enabled };
  }

  private valid(): boolean {
    this.attempted.set(true);
    const problems = this.localProblems();
    if (problems.size === 0) return true;
    if (problems.has('keepNewestRevisions')) this.advancedOpen.set(true);
    queueMicrotask(() => (document.querySelector('quader-error-summary .summary') as HTMLElement | null)?.focus());
    return false;
  }

  /** Asks the engine what the form's rule would select now: nothing is stored (Q-STOR-554). */
  private async takePreview(): Promise<CleanupDraftPreview> {
    const input = this.input(true);
    const p = await this.api.previewDraft(this.scope(), input);
    this.previewed.set(p);
    this.previewInput = comparable(input);
    return p;
  }

  /** **Preview**: what the rule would hit now, its count, bytes and first versions, below the form. */
  protected async preview(): Promise<void> {
    if (!this.valid()) return;
    this.busy.set('preview');
    try {
      await this.takePreview();
      this.saveFailure.set(null);
    } catch (e) {
      if (!isApiError(e)) throw e;
      this.saveFailure.set(e);
    } finally {
      this.busy.set(null);
    }
  }

  /** The preview shown, while the form still says what it was taken of. */
  private currentPreview(): CleanupDraftPreview | null {
    const p = this.previewed();
    return p && this.previewInput === comparable(this.input(true)) ? p : null;
  }

  protected async save(event?: Event): Promise<void> {
    event?.preventDefault();
    if (!this.valid()) return;
    this.busy.set('save');
    try {
      const d = this.draft();
      const enabled = d.enabled;
      // A rule that deletes asks first with the numbers of a preview (Q-STOR-546): the current one, or one taken now.
      if (enabled && d.action === 'delete' && (this.isNew() || valueOf(this.loaded)?.rule.action !== 'delete')) {
        const p = this.currentPreview() ?? (await this.takePreview());
        const scope = this.scope();
        const where = scope.kind === 'repository' ? scope.repository : $localize`:@@cleanup.where.instance:the repositories it reaches`;
        if ((await this.acts.confirmDelete(p, this.unit(), where)) === null) return;
      }
      const input = this.input(enabled);
      const loaded = this.isNew()
        ? await this.api.create(this.scope(), input, newIdempotencyKey())
        : await this.api.replace(this.scope(), this.rule()!, input, this.etag!);
      this.saved = true;
      this.marks.clear();
      this.saveFailure.set(null);
      const key = loaded.rule.key;
      this.notifier.status(this.isNew() ? $localize`:@@cleanup.editor.created:The cleanup rule ${key}:rule: is created.` : $localize`:@@cleanup.editor.saved:The cleanup rule ${key}:rule: is saved.`);
      const scope = this.scope();
      await this.router.navigate(
        scope.kind === 'repository' ? ['/projects', this.project(), 'repositories', this.key(), 'cleanup', key] : ['/admin', 'cleanup', key],
      );
    } catch (e) {
      if (!isApiError(e)) throw e;
      this.saveFailure.set(e);
    } finally {
      this.busy.set(null);
    }
  }

  protected readonly skipped = skippedRepositories;
  protected readonly skippedText = skippedText;
  protected selected<T extends { readonly status: string }>(items: readonly T[]): T[] {
    return items.filter((i) => i.status !== 'skipped');
  }

  protected badge(p: CleanupDraftPreview): { text: string; cls: string } {
    return runStatusBadge(p.status);
  }
  protected outcome(p: CleanupDraftPreview): string {
    return previewOutcome(p, this.unit());
  }
  protected keptHeading(p: CleanupDraftPreview): string {
    return keptText(p.kept, this.unit());
  }
  protected itemVersion(i: CleanupDraftPreview['items'][number]): string {
    return itemVersion(i, this.unit());
  }
  protected readonly keptHint = $localize`:@@cleanup.kept.hint:The rule matched them, but a protection keeps them: the latest version, a person's exception or what the format protects.`;
  protected size(n: number): string {
    return formatSize(n);
  }
}
