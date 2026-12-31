import { Component, computed, effect, inject, input, output, signal, untracked } from '@angular/core';
import { MalwareMark, malwareColumn, malwareShown } from '../../../shared/malware/malware-mark';
import { NoValue } from '../../../shared/ui/no-value';
import { MalwareSignaturesStore } from '../../../core/malware-signatures';
import { UpstreamPopularity } from './upstream-popularity';
import { RouterLink } from '@angular/router';
import { ApiError } from '../../../api/problem';
import { RemoteDownload, downloadActive } from '../../../api/remote-downloads-api';
import {
  UpstreamCatalogueApi,
  UpstreamPackage,
  UpstreamVerdict,
  UpstreamVersion,
  VERDICTS_PER_CALL,
} from '../../../api/upstream-catalogue-api';
import { ErrorNotice } from '../../../shared/error-notice';
import { asApiError } from '../../../shared/paged-resource';
import { DataTable, TableColumn } from '../../../shared/ui/data-table';
import { DeprecationMark } from '../../../shared/ui/deprecation-mark';
import { Switch } from '../../../shared/ui/switch';
import { TimeAgo } from '../../../shared/ui/time-ago';
import { CommitTagsSection, commitTagsHeading } from '../../../views/packages/commit-tags-section';
import { DistTags, tagsByVersion } from '../../../views/packages/dist-tags';
import { MODEL_FORMAT } from '../../../views/packages/model-commit';
import { Busy } from '../../../shared/ui/busy';
import { Tooltip } from '../../../shared/ui/tooltip';
import { formatWords, modelFacts, sizeCell } from './version-facts';
import { versionCommands } from '../../packages/package-links';
import { downloadStateText, failureSentence } from '../downloads/download-words';
import { FailedIndex, FailedIndexes, failedIndexesOf, firstReadLevel } from './failed-indexes';
import { UpstreamActions, VersionSubject } from './upstream-actions';
import { UpstreamDocs } from './upstream-docs';
import { LIVE_FAST_MS, LIVE_IDLE_MS, live } from '../../../core/live-refresh';
import {
  catalogueState,
  decidedByText,
  flagText,
  notCoveredText,
  rangeLineText,
  stateBadge,
  switchLabel,
  verdictText,
} from './upstream-words';
import { Loading } from '../../../shared/ui/loading';
import { NgTemplateOutlet } from '@angular/common';
import { HashDetails, checksumsOf } from '../../../shared/ui/hash-details';
import { VersionWords, versionWords } from '../../../shared/upstream-downloads/download-subject';
import { commitTagName, commitTagsOf, imageHashes } from '../../../shared/commit-tag';
import { TechnicalDetails } from '../../../shared/technical-details';
import { ValueTextView } from '../../../shared/value-list';
import { NameGuide, SiteSearch, UpstreamNameShapes, UpstreamSiteLinks } from './name-guide';

/**
 * The read of the index a lookup started (remote-curation.md Q-CUR-297, Q-CUR-301): the name looked up, the level read, whether it is the
 * person's **Try again**, its row once the server answered the start, and the refusal of the start.
 */
export interface FirstRead {
  readonly name: string;
  readonly level: string;
  readonly again: boolean;
  readonly row: RemoteDownload | null;
  readonly refused: ApiError | null;
}

/** The one act of a version's cache cell (R-CUR-024): it changes what the cell shows. */
export type CacheAct = 'download' | 'examine' | 'discard';

/** How long the version filter waits after the last key before it asks the upstream. */
export const FILTER_DEBOUNCE_MS = 300;

/** A count in the viewer's language, with grouping: "3,893". */
export function groupedCount(n: number): string {
  return new Intl.NumberFormat(($localize as { locale?: string }).locale || 'en-US').format(n);
}

/**
 * A package of the upstream opened in place (remote-curation.md R-CUR-018, R-CUR-024): its description and its state in this repository
 * where no row above shows them (Q-UI-1192); **Download every version…** with its preview at the left and the package's switch at the
 * right for those who decide (**Request every version** for a reader); and its versions newest first, 100 at a time with **Load more**
 * and a filter: per version its published time, its size or that the upstream does not tell it, its flags and the npm tags that name it
 * (Q-UI-1190; the filter finds a version by a tag's name, Q-CUR-182), its switch beside its delivery's badge with the rule that decided
 * under it (a reader's **Request** there), whether the cache holds it or downloads it with the cache's one act on that line, and its
 * vulnerability verdict where it is not stored (a stored version's verdicts are its version page's, Q-CUR-61). No row has a menu or an
 * action cell (Q-CUR-201).
 */
@Component({
  selector: 'quader-upstream-package',
  imports: [
    Loading,
    DataTable,
    DeprecationMark,
    DistTags,
    ErrorNotice,
    FailedIndexes,
    MalwareMark,
    NoValue,
    RouterLink,
    Switch,
    TechnicalDetails,
    TimeAgo,
    UpstreamDocs,
    UpstreamNameShapes,
    UpstreamPopularity,
    UpstreamSiteLinks,
    ValueTextView,
    CommitTagsSection,
    HashDetails,
    NgTemplateOutlet,
    Tooltip,
    Busy,
  ],
  templateUrl: './upstream-package.html',
  styleUrl: './upstream-package.scss',
  host: { '[class.in-row]': 'inRow()' },
})
export class UpstreamPackageView {
  private readonly api = inject(UpstreamCatalogueApi);
  protected readonly actions = inject(UpstreamActions);

  readonly name = input.required<string>();
  readonly project = input.required<string>();
  /** The upstream tells the size of a version: `known`, `perVersion`, `unknown` (R-CUR-007). */
  readonly sizes = input<string>('known');
  /** The words of the list's columns: Version or Tag. */
  readonly versionLabel = input.required<string>();
  /**
   * Opened in a row of the list, whose columns show the package's description, its newest version and its state already: the head
   * says only what the row does not (Q-UI-1192). A lookup by name has no row and says all of it.
   */
  readonly inRow = input(false);
  /** The searches of the provider's site, offered beside a name the upstream does not have (R-CUR-029). */
  readonly sites = input<readonly SiteSearch[]>([]);
  /** The guide of the repository's names: its shapes stand under a name of no shape the lookup reads (R-CUR-029). */
  readonly guide = input<NameGuide | null>(null);
  /**
   * The person asked this lookup with the tab's field: the read of the index it names starts at once. A lookup opened from an address,
   * which a link of another site can be, offers the read as a button, so no page of another site makes a browser fill what the remote
   * does not store (Q-CUR-297, repositories-and-proxy.md Q-REPO-626).
   */
  readonly asked = input(false);
  /** The name the repository stores, where the upstream's answer names it otherwise than it was looked up (gitlabhq/gitlab). */
  readonly resolved = output<string>();
  /**
   * The name a person knows the package by, where it differs from the one the repository stores (an Ansible role's `<owner>.<name>` for
   * its package `role/<id>`, formats/ansible.md Q-ANS-169): the heading takes it. Said before `resolved`, for the stored name.
   */
  readonly titled = output<{ readonly name: string; readonly title: string }>();

  protected readonly pkg = signal<UpstreamPackage | null>(null);
  protected readonly versions = signal<readonly UpstreamVersion[]>([]);
  /** The versions the list shows, by name: the README switches back through them (R-CUR-028). */
  protected readonly versionNames = computed(() => this.namedVersions().map((v) => v.version));
  /**
   * An image's tags that are a hash (flag `commit`, formats/oci.md Q-OCI-356) are a detail of the list, never a version's name (R-UI-283):
   * where the image has tags that are names, those are the table and the commit tags stand under the disclosure **Commit tags** below it,
   * each named "Commit tag" with its hash behind the button at the end of its line. The server lists them after every other tag, so they
   * arrive on the last pages; an image tagged only by hashes lists them in the table.
   */
  protected readonly namedVersions = computed(() => this.versions().filter((v) => !isCommit(v)));
  protected readonly commitVersions = computed(() => this.versions().filter(isCommit));
  /** The commit tags are apart from the table: the image has tags that are names and tags that are a hash. */
  protected readonly commitsApart = computed(() => this.namedVersions().length > 0 && (this.pkg()?.commitTags ?? 0) > 0);
  /** The rows of the table: the names where the commit tags are apart, else every version. */
  protected readonly tableVersions = computed(() => (this.commitsApart() ? this.namedVersions() : this.versions()));
  /** **Load more** of the table: the names' pages; once a commit tag has arrived, the disclosure's. */
  protected readonly tableHasMore = computed(() => this.next() !== null && !(this.commitsApart() && this.commitVersions().length > 0));
  protected readonly commitsOpen = signal(false);
  protected readonly commitTagsHeading = commitTagsHeading();
  protected readonly commitTag = commitTagName();
  /** A commit tag's hash, and its digest where the upstream tells it, one array per row (imageHashes). */
  protected readonly commitFacts = (v: UpstreamVersion) => imageHashes(v, v.digest);
  protected readonly checksumsOf = checksumsOf;
  /** Whether the versions are a model's commits. */
  protected readonly ofCommits = computed(() => this.actions.format() === MODEL_FORMAT);
  protected readonly commitTagsLabel = computed(() => commitTagsOf(this.name()));
  protected readonly next = signal<string | null>(null);
  protected readonly loading = signal(false);
  protected readonly failure = signal<ApiError | null>(null);
  protected readonly filter = signal('');
  /** The name and the filter the versions shown answer. */
  private shownQuestion = '';
  private readonly appliedFilter = signal('');
  private generation = 0;
  private filterTimer: ReturnType<typeof setTimeout> | null = null;

  /** The vulnerability verdicts of the versions that are not stored, by version (R-CUR-009). */
  protected readonly verdicts = signal<ReadonlyMap<string, UpstreamVerdict>>(new Map());
  /** The repository's format is not analysed for vulnerabilities: one sentence instead of a verdict per version (R-CUR-014). */
  protected readonly notCovered = signal(false);

  protected readonly badge = stateBadge;
  protected readonly ruleLine = decidedByText;
  protected readonly rangeText = rangeLineText;
  /**
   * The rule that decided, the line under the delivery: the version's own and the package's in words (the row names them already),
   * a sub-section's by its pattern after "Rule:"; null where the mode decided.
   */
  protected ruleOf(v: UpstreamVersion): { readonly words: string; readonly pattern: boolean } | null {
    const by = v.delivery.decidedBy;
    switch (by.kind) {
      case 'version':
        return { words: $localize`:@@upstream.rule.own-line:Rule: this version`, pattern: false };
      case 'package':
        // A version outside the range of the package's allow names the range, which the line under the package's switch says in
        // full (R-CUR-026); a version inside it, as every version of a package without a range, the package.
        return by.range && !v.delivery.delivered
          ? { words: $localize`:@@upstream.rule.package-range-line:Rule: the package's range`, pattern: false }
          : { words: $localize`:@@upstream.rule.package-line:Rule: the package`, pattern: false };
      case 'section':
        return by.subject ? { words: by.subject, pattern: true } : null;
      default:
        return null;
    }
  }
  protected readonly flag = flagText;
  protected readonly count = groupedCount;
  protected readonly queuedText = downloadStateText;
  protected readonly notCoveredSentence = computed(() => notCoveredText(this.actions.format()));
  protected readonly stateSentence = computed(() => {
    const f = this.failure();
    return f ? catalogueState(f, 'package') : null;
  });
  /** The upstream does not have a well-formed name (R-CUR-029): said with the searches of the provider's site. */
  protected readonly notFound = computed(() => this.failure()?.problem?.code === 'catalogue_not_found');
  protected readonly notFoundText = computed(() => $localize`:@@upstream.lookup.not-found:The upstream has no package named ${this.name()}:name:.`);
  /**
   * An upstream that looks no name up (Debian, RPM, apk) is answered from the indexes Quader has read of it, and a name none of them
   * lists is not called missing upstream (Q-CUR-287): the sentence says which indexes were asked and how more are read.
   */
  protected readonly notIndexedText = computed(() => {
    const p = this.failure()?.problem;
    if (p?.code !== 'catalogue_not_indexed') return null;
    const name = this.name();
    const how = notIndexedHowText(this.actions.format());
    const what =
      p['indexesRead'] === true
        ? $localize`:@@upstream.lookup.not-indexed.read:None of the package indexes Quader has read of this upstream lists ${name}:name:. The upstream does not look names up, so it may list it in an index no one has read yet.`
        : $localize`:@@upstream.lookup.not-indexed.none:Quader has not read a package index of this upstream yet. The upstream does not look names up, so ${name}:name: is found once an index that lists it is read.`;
    const done = this.readsDone();
    return { what, how, read: done.length > 0 && p['indexesRead'] === true ? firstReadDoneText(done) : null };
  });

  // ---- The reads of the index a lookup starts (remote-curation.md Q-CUR-297, Q-CUR-301) ----

  /**
   * The next level whose index Quader has not read, in the order the remote names them: named by a lookup answered from the indexes
   * Quader holds that did not find the name (Debian's first suite, an RPM root, an apk directory, Q-CUR-298, Q-CUR-301); null for any
   * other answer and once every level the remote names is read.
   */
  protected readonly firstIndex = computed(() => {
    const p = this.failure()?.problem;
    if (p?.code !== 'catalogue_not_indexed') return null;
    return typeof p['index'] === 'string' && p['index'] !== '' ? p['index'] : null;
  });
  /** The levels whose read this view started for the name looked up and that ended with the index read, in the order they were read. */
  private readonly done = signal<{ readonly name: string; readonly levels: readonly string[] }>({ name: '', levels: [] });
  protected readonly readsDone = computed(() => (this.done().name === this.name() ? this.done().levels : []));
  /** Whoever may fill the repository as a client would, or manages it, may start the read (the server decides again). */
  protected readonly mayReadFirst = computed(() => this.actions.known() && (this.actions.mayFill() || this.actions.manager()));
  /**
   * The levels the lookup left out because their read failed (Q-CUR-9860), and the names it holds for: as the server named them with the
   * miss, or as a read this view started ended. They stay beside the package found, whose answer names none, under its stored name too.
   */
  private readonly passed = signal<{ readonly names: readonly string[]; readonly levels: readonly FailedIndex[] }>({ names: [], levels: [] });
  /** Those levels as the notice above the answer names them (Q-UI-20610): all but the one read again now. */
  protected readonly failedIndexes = computed(() => {
    const { names, levels } = this.passed();
    if (!names.includes(this.name())) return [];
    const reading = this.firstReading() ? this.firstRead()?.level : undefined;
    return levels.filter((l) => l.level !== reading);
  });
  /** The read is offered as a button: the lookup names a level, the caller may start it, and no start is on its way or was refused. */
  protected readonly offerFirstRead = computed(
    () => this.firstIndex() !== null && this.mayReadFirst() && !this.firstReading() && !this.firstReadRefused(),
  );
  protected readonly offerFirstReadText = computed(() => {
    const level = firstReadLevel(this.firstIndex() ?? '.');
    return level === null
      ? $localize`:@@upstream.lookup.first-read.start-top:Read the upstream's package index`
      : $localize`:@@upstream.lookup.first-read.start:Read the package index of ${level}:level:`;
  });
  /** The last read this view started, for whichever name; `firstRead` is the one of the name shown. */
  private readonly startedRead = signal<FirstRead | null>(null);
  /** The read this view started for the name looked up, followed in place until it ends (R-UI-213). */
  protected readonly firstRead = computed(() => (this.startedRead()?.name === this.name() ? this.startedRead() : null));
  protected readonly firstReadRefused = computed(() => this.firstRead()?.refused ?? null);
  /** The lookups whose read this view started, as [name, level]: a lookup starts it once, and a read that failed is not started again by itself. */
  private readonly firstReadsStarted = new Set<string>();
  /**
   * The start is on its way, the read waits or runs, or it has ended and the lookup is asked again: the view says what loads (R-UI-217)
   * and reads the row fast.
   */
  protected readonly firstReading = computed(() => {
    const r = this.firstRead();
    return !!r && r.refused === null && r.row?.state !== 'cancelled';
  });
  protected readonly firstReadingText = computed(() => {
    const level = firstReadLevel(this.firstRead()?.level ?? '.');
    return level === null
      ? $localize`:@@upstream.lookup.first-read.reading-top:Reading the upstream's package index. It is read once; later lookups answer from it.`
      : $localize`:@@upstream.lookup.first-read.reading:Reading the package index of ${level}:level: from the upstream. It is read once; later lookups answer from it.`;
  });
  /** A read that was cancelled ended without the index; one that failed is among the levels left out. */
  protected readonly firstReadCancelled = computed(() => {
    const r = this.firstRead();
    if (r?.row?.state !== 'cancelled') return null;
    const level = firstReadLevel(r.level);
    return level === null
      ? $localize`:@@upstream.lookup.first-read.cancelled-top:The read of the upstream's package index was cancelled.`
      : $localize`:@@upstream.lookup.first-read.cancelled:The read of the package index of ${level}:level: was cancelled.`;
  });
  /** Why a version's download failed, in the screen's language from the failure's code (R-CUR-011). */
  protected readonly sentence = failureSentence;

  /**
   * The read of a level, started by the person's lookup or click for whoever may fill the repository as a client would or manages it
   * (the server decides again): a row of the download queue charged to the caller, or the row the server names instead, of a read of
   * that level that waits or runs, or that failed within the hour.
   */
  private async startFirstRead(level: string, again = false): Promise<void> {
    const name = this.name();
    const key = JSON.stringify([name, level]);
    if (this.firstReadsStarted.has(key)) return;
    this.firstReadsStarted.add(key);
    const read: FirstRead = { name, level, again, row: null, refused: null };
    this.startedRead.set(read);
    try {
      const row = await this.actions.readFirstIndex(level, again);
      if (this.startedRead() === read) await this.firstReadIs({ ...read, row });
    } catch (e) {
      if (this.startedRead() === read) this.startedRead.set({ ...read, refused: asApiError(e) });
    }
  }

  /** The row of a read that waits or runs, read again. */
  private async followFirstRead(): Promise<void> {
    const before = this.firstRead();
    if (!before?.row || !downloadActive(before.row.state)) return;
    const row = await this.actions.readRow(before.row.id);
    if (this.startedRead() === before) await this.firstReadIs({ ...before, row });
  }

  /**
   * The read's row as last read. Once it has ended done or failed, the lookup is asked again: it finds the package, or names the next
   * level not read, whose read the effect starts for a lookup the person asked (Q-CUR-301), with the levels it left out (Q-CUR-9860).
   */
  private async firstReadIs(read: FirstRead & { readonly row: RemoteDownload }): Promise<void> {
    this.startedRead.set(read);
    const { name, level, row } = read;
    if (row.state !== 'done' && row.state !== 'failed') return;
    if (name !== this.name()) {
      // Another name is looked up meanwhile: its own lookup answers from what was read.
      this.startedRead.set(null);
      return;
    }
    if (row.state === 'done') {
      const before = this.readsDone();
      if (!before.includes(level)) this.done.set({ name, levels: [...before, level] });
    }
    const failed = row.state === 'failed' ? [{ level, retryAt: null, failure: row.failure ?? null }] : [];
    this.passed.update((p) => ({
      names: p.names.includes(name) ? p.names : [name],
      levels: [...(p.names.includes(name) ? p.levels.filter((l) => l.level !== level) : []), ...failed],
    }));
    await this.load(name, this.appliedFilter(), true);
    if (this.startedRead() === read) this.startedRead.set(null);
  }

  /** The offered button: the read of the level the lookup names, started by the person. */
  protected readFirstIndex(): void {
    const level = this.firstIndex();
    if (level !== null) this.readAgain(level, false);
  }

  /** **Try again** after a refused start: the same read. */
  protected retryRefusedRead(): void {
    const r = this.firstRead();
    if (r) this.readAgain(r.level, r.again);
  }

  /** A read the person starts; **Try again** of a level left out says `again`, which a lookup's own start never does (Q-CUR-301). */
  protected readAgain(level: string, again = true): void {
    this.firstReadsStarted.delete(JSON.stringify([this.name(), level]));
    void this.startFirstRead(level, again);
  }
  /** A name of no shape the lookup reads (422 validation_failed on /name, R-CUR-029): the shapes it takes, where the format names its guide. */
  protected readonly shapeRefused = computed(() => {
    const p = this.failure()?.problem;
    return !!this.guide() && p?.code === 'validation_failed' && (p.errors ?? []).some((e) => e.pointer === '/name');
  });

  protected readonly noVersions = $localize`:@@upstream.versions.empty:The upstream lists no version of this package.`;
  /** The empty list of a lookup the search guard kept from the upstream (Q-CUR-280): what the repository holds, nothing here. */
  protected readonly noVersionsHeld = $localize`:@@upstream.versions.empty-guarded:This repository holds no version of this package.`;
  /** The sentence of the answer's note (Q-UI-2142): why the upstream was not asked; null for an answer the upstream gave. */
  protected readonly noteText = computed(() => upstreamPackageNoteText(this.pkg()?.note ?? null));
  protected readonly noVersionMatches = $localize`:@@upstream.versions.empty-filtered:No version matches.`;

  // The size is a column and the download a button at the row's end (Q-CUR-305); the published time stands under the version, the switch
  // beside the delivery's badge and the rule that decided under it, the verdicts under the cache's state, so that the list keeps the
  // form of a table at 1,024 px beside the side bar (Q-CUR-157). A format without vulnerability verdicts says so once, above the list
  // (R-CUR-014); a stored version still leads to its malware and signature verdicts.
  protected readonly columns = computed<readonly TableColumn[]>(() => [
    { id: 'version', label: this.versionLabel() },
    { id: 'size', label: $localize`:@@upstream.col.size:Size`, numeric: true },
    { id: 'delivery', label: $localize`:@@upstream.col.delivery:Delivery` },
    { id: 'cache', label: $localize`:@@upstream.col.cache:Cache` },
    ...(this.malware() ? [malwareColumn('version')] : []),
    ...(this.downloadColumn() ? [{ id: 'actions', label: $localize`:@@repo.col.actions:Actions`, hideLabel: true, end: true }] : []),
  ]);
  /**
   * A reader asks for the package, and fills the repository with it, only where they may read its files, which the answer says for them
   * (Q-CUR-46530): without it no act stands on the screen. Whoever decides acts by `manage`.
   */
  private readonly mayTake = computed(() => this.pkg()?.mayDownload ?? false);
  private readonly mayFill = computed(() => this.mayTake() && this.actions.mayFill());
  /** The column of the download button: for whoever decides, and for a reader who may fill the repository where it delivers a version listed. */
  protected readonly downloadColumn = computed(
    () => this.actions.known() && (this.actions.manager() || (this.mayFill() && this.versions().some((v) => v.delivery.delivered))),
  );
  protected readonly sizeCell = sizeCell;
  protected readonly sizeNotTold = $localize`:@@upstream.size.not-told:The upstream does not tell the size.`;
  protected readonly formats = formatWords;
  protected readonly modelFacts = computed(() => modelFacts(this.versions()));
  protected readonly downloadsLink = computed(() => ['/projects', this.project(), 'repositories', this.actions.repository().split('/').at(-1)!, 'downloads']);
  private readonly malwareMarks = inject(MalwareSignaturesStore);
  /** The stored versions carry their malware state (R-MAL-039, Q-API-467): the column **Malware scan** (R-UI-255). */
  protected readonly malware = computed(() => malwareShown(this.malwareMarks, this.versions()));

  /** A download of a version shown waits or runs: the versions are read every few seconds until it has ended (R-UI-213). */
  protected readonly downloading = computed(() => this.versions().some((v) => v.queued !== null));

  /**
   * The questions the versions shown answer, as [name, filter]: a write reads them again in place, a new question from the first page.
   * A lookup's answer adds the stored name and the version its text named, so that showing them asks nothing anew (Q-CUR-288).
   */
  private shownFor = new Set<string>();

  constructor() {
    // The disclosure opened before its first commit tag arrived reads on until one has: the commit tags are the last pages (Q-OCI-356).
    effect(() => {
      if (this.commitsOpen() && this.commitsApart() && this.commitVersions().length === 0 && this.next() !== null && !this.loading()) {
        untracked(() => this.more());
      }
    });
    effect(() => {
      const name = this.name();
      const filter = this.appliedFilter();
      this.actions.changed();
      untracked(() => {
        const key = JSON.stringify([name, filter]);
        if (this.shownFor.has(key) && this.pkg() !== null && !this.loading()) {
          // A write (a switch, a download, a request): the pages shown are read again, so Load more and the place stay (R-UI-213).
          this.refresh().catch((e: unknown) => this.failure.set(asApiError(e)));
          return;
        }
        this.shownFor = new Set([key]);
        void this.load(name, filter, true);
      });
    });
    // A lookup the person asked that names the level of a first read starts it for whoever may fill the repository (Q-CUR-297); one
    // opened from an address offers it as a button, and a reader is told how an index is read.
    effect(() => {
      const level = this.firstIndex();
      // The miss shown is of the name looked up: a second name whose miss names the same level starts its own read of it.
      const missed = this.passed().names.includes(this.name());
      if (level !== null && missed && this.asked() && this.mayReadFirst()) untracked(() => void this.startFirstRead(level));
    });
    live({
      reload: async () => {
        await Promise.all([this.refresh(), this.followFirstRead()]);
      },
      every: () =>
        this.downloading() || this.firstReading() || this.readingOn() || this.actions.unsettled() > 0 ? LIVE_FAST_MS : LIVE_IDLE_MS,
    });
  }

  /**
   * The versions shown again, in place (R-UI-213): the pages from the first until as many versions as are shown, then the rows at
   * once, so the open menu, the focus and the filter stay. A failure keeps the rows and is thrown (the back-off of `live`).
   */
  private async refresh(): Promise<void> {
    if (this.loading() || this.pkg() === null) return;
    const generation = this.generation;
    const name = this.name();
    const filter = this.appliedFilter();
    const shown = this.versions().length;
    const versions: UpstreamVersion[] = [];
    let cursor: string | null = null;
    let page: UpstreamPackage;
    do {
      // A read again is no new lookup: a list the upstream answers only a person's lookup is not read (formats/ollama.md Q-OLL-75).
      page = await this.api.package(this.actions.repository(), name, cursor, filter, true);
      if (generation !== this.generation || this.loading()) return;
      versions.push(...page.versions.filter((v) => !versions.some((x) => x.version === v.version)));
      cursor = page.done ? null : page.nextCursor;
    } while (cursor !== null && versions.length < shown);
    this.pkg.set(this.settle(page));
    this.versions.set(versions.map((v) => this.settleVersion(v)));
    this.next.set(cursor);
    void this.readVerdicts(name, versions.filter((v) => !this.verdicts().has(v.version)), generation);
  }

  private async load(name: string, filter: string, fresh: boolean): Promise<void> {
    const generation = fresh ? ++this.generation : this.generation;
    // Another version filter is a new question: its load shows, not the versions of the filter before (R-UI-217, Q-UI-1234). A read
    // after a write asks the same question and keeps the rows while it reads.
    const question = `${name} ${filter}`;
    if (fresh && question !== this.shownQuestion) this.versions.set([]);
    this.shownQuestion = question;
    this.loading.set(true);
    try {
      const page = this.settle(await this.api.package(this.actions.repository(), name, fresh ? null : this.next(), filter));
      if (generation !== this.generation) return;
      this.pkg.set(page);
      // The version the lookup's text named (nginx:1.27, requests==2.32.3) filtered the versions: the filter's field shows it, so that
      // it reads as the person's own filter and is cleared as one (Q-CUR-288).
      const asked = fresh ? page.askedVersion : null;
      if (asked) {
        if (this.filterTimer !== null) clearTimeout(this.filterTimer);
        this.filter.set(asked);
        this.appliedFilter.set(asked);
        this.shownQuestion = `${page.name} ${asked}`;
      }
      const shownFilter = asked ?? filter;
      this.shownFor.add(JSON.stringify([name, shownFilter])).add(JSON.stringify([page.name, shownFilter]));
      // A name looked up in another shape than the one the repository stores (a provider's gitlabhq/gitlab, a copied install command) is
      // named as stored, so that the acts below decide on the stored package (R-CUR-029, Q-CUR-286).
      if (fresh && page.displayName) this.titled.emit({ name: page.name, title: page.displayName });
      if (fresh && page.name !== name) this.resolved.emit(page.name);
      this.versions.update((vs) => (fresh ? page.versions : [...vs, ...page.versions.filter((v) => !vs.some((x) => x.version === v.version))]));
      this.next.set(page.done ? null : page.nextCursor);
      this.failure.set(null);
      // The package found is named as stored: the levels its lookup left out stand beside it under that name too (Q-UI-20610).
      this.passed.update((p) => (p.names.includes(name) && !p.names.includes(page.name) ? { ...p, names: [...p.names, page.name] } : p));
      void this.readVerdicts(name, page.versions, generation);
    } catch (e) {
      if (generation === this.generation) {
        const failure = asApiError(e);
        if (failure.problem?.code === 'catalogue_not_indexed') this.passed.set({ names: [name], levels: failedIndexesOf(failure.problem['failedIndexes']) });
        this.failure.set(failure);
      }
    } finally {
      if (generation === this.generation) this.loading.set(false);
    }
  }

  /** A page as the rows show it: a switch's answer stands until the catalogue's read agrees with it (UpstreamActions.settled). */
  private settle(page: UpstreamPackage): UpstreamPackage {
    return {
      ...page,
      ...(page.level ? { level: this.actions.settled(this.name(), page.level) } : {}),
      versions: page.versions.map((v) => this.settleVersion(v)),
    };
  }

  private settleVersion(v: UpstreamVersion): UpstreamVersion {
    return { ...v, delivery: this.actions.settled(`${this.name()} ${v.version}`, v.delivery) };
  }

  /** The verdicts of a page's versions that are not stored, 50 at a time; a failure leaves them unsaid. */
  private async readVerdicts(name: string, page: readonly UpstreamVersion[], generation: number): Promise<void> {
    const missing = page.filter((v) => v.stored === 'none').map((v) => v.version);
    for (let i = 0; i < missing.length; i += VERDICTS_PER_CALL) {
      try {
        const answer = await this.api.vulnerabilities(this.actions.repository(), name, missing.slice(i, i + VERDICTS_PER_CALL));
        if (generation !== this.generation) return;
        if (answer.notCovered) {
          this.notCovered.set(true);
          return;
        }
        this.verdicts.update((m) => {
          const next = new Map(m);
          for (const v of answer.versions) next.set(v.version, v);
          return next;
        });
      } catch {
        return;
      }
    }
  }

  protected retry(): void {
    void this.load(this.name(), this.appliedFilter(), true);
  }

  protected more(): void {
    if (this.next() !== null && !this.loading()) void this.load(this.name(), this.appliedFilter(), false);
  }

  protected setFilter(value: string): void {
    this.filter.set(value);
    if (this.filterTimer !== null) clearTimeout(this.filterTimer);
    this.filterTimer = setTimeout(() => this.appliedFilter.set(value.trim()), FILTER_DEBOUNCE_MS);
  }

  /**
   * The answer is the part of the upstream's list a stopped read gathered (Q-CUR-299, Q-UI-2392): the budget let one call read so much
   * of an image with thousands of tags. The view asks again every few seconds (R-UI-213), each answer reads on, and the list grows in
   * place until it is whole.
   */
  protected readonly readingOn = computed(() => this.pkg()?.partial === true);

  /** "Showing 100 of 3,893", where the upstream tells the total and more are left. */
  protected readonly showing = computed(() => {
    const p = this.pkg();
    const n = this.versions().length;
    if (!p || p.partial || p.total === null || p.total <= n) return null;
    return $localize`:@@upstream.versions.showing:Showing ${groupedCount(n)}:shown: of ${groupedCount(p.total)}:total:`;
  });

  /** "Showing 100 of 2,316 read so far", with the spinner, while the upstream's list is read on (Q-UI-2392). */
  protected readonly readingOnText = computed(() => {
    const p = this.pkg();
    if (!p?.partial) return null;
    const read = groupedCount(p.total ?? this.versions().length);
    const shown = groupedCount(Math.min(this.versions().length, p.total ?? this.versions().length));
    return $localize`:@@upstream.versions.reading-on:Showing ${shown}:shown: of ${read}:read: read so far; the upstream lists more versions, which are read on.`;
  });

  protected versionLink(version: string): string[] {
    return versionCommands(this.project(), this.actions.format(), this.name(), version);
  }

  protected verdictOf(v: UpstreamVersion): string | null {
    const verdict = this.verdicts().get(v.version);
    return verdict ? verdictText(verdict) : null;
  }

  protected blockedVerdict(v: UpstreamVersion): boolean {
    return this.verdicts().get(v.version)?.verdict === 'blocked';
  }

  /**
   * The cache's one act of a version (R-CUR-024, Q-CUR-305), by the state it changes: the download into the cache where it is not stored and delivered
   * (a holder of `manage`, or a reader who may fill the repository with it), **Download for examination** where it is not stored and not
   * delivered, **Discard** where it is stored for examination (both `manage`); none while a download waits or runs. The server decides
   * each call again.
   */
  cacheAct(v: UpstreamVersion): CacheAct | null {
    if (!this.actions.known() || v.queued) return null;
    const manager = this.actions.manager();
    if (v.stored === 'none') {
      // A cloud model runs at the provider: its row says nothing is downloaded, so it offers no download into the cache either, for
      // delivery or for examination (formats/ollama.md Q-OLL-68). A client's pull through the remote still fetches its stub.
      if (v.flags.includes('cloud')) return null;
      if (v.refused) return null;
      if (v.delivery.delivered) return manager || this.mayFill() ? 'download' : null;
      return manager ? 'examine' : null;
    }
    return manager && !v.delivery.delivered ? 'discard' : null;
  }

  /** The act of the button at the row's end: a download, of either kind; **Discard** stands in the cache's cell. */
  protected downloadAct(v: UpstreamVersion): 'download' | 'examine' | null {
    const act = this.cacheAct(v);
    return act === 'discard' ? null : act;
  }

  protected cacheActText(act: CacheAct): string {
    switch (act) {
      case 'download':
        return $localize`:@@upstream.act.download:Download into the cache`;
      case 'examine':
        return $localize`:@@upstream.act.examine:Download for examination`;
      case 'discard':
        return $localize`:@@upstream.act.discard:Discard`;
    }
  }

  protected runCache(act: CacheAct, v: UpstreamVersion): void {
    const s = this.subjectOf(v);
    if (act === 'discard') void this.actions.discard(s);
    else void this.actions.downloadVersion(s, act === 'download');
  }

  /** A reader may ask for a version of a package they may download, that is not delivered, that no block holds and whose request is not open (R-CUR-015). */
  mayRequest(v: UpstreamVersion): boolean {
    return this.actions.known() && !this.actions.manager() && this.mayTake() && !v.delivery.delivered && !v.request && v.delivery.reason !== 'blocked';
  }

  protected request(v: UpstreamVersion): void {
    void this.actions.ask(this.subjectOf(v));
  }

  /** The switch's name for assistive technology: what it delivers ("Deliver lodash 4.17.21"). */
  protected switchLabel(v: UpstreamVersion): string {
    return switchLabel(this.name(), this.versionWords(v));
  }

  /**
   * A model's commit by the branches and tags of the upstream that name it, else by its date, with its hash (R-UI-283, R-CUR-018); null for
   * a version that is written as itself. An image's commit tag has a row of its own in the template, with the image's digest.
   */
  protected commit(v: UpstreamVersion): VersionWords | null {
    if (!this.ofCommits()) return null;
    const refs = (this.tags().get(v.version) ?? []).map((name) => ({ name, kind: 'revision' as const }));
    const words = versionWords(MODEL_FORMAT, { version: v.version, refs, committedAt: v.published });
    return words.hash === null ? null : words;
  }

  /** The version as its row names it, in its acts' names, dialogs and sentences: never by a hash (R-UI-283). */
  protected versionWords(v: UpstreamVersion): string {
    return v.flags.includes('commit') ? this.commitTag : (this.commit(v)?.text ?? v.version);
  }

  /** What an act on the version is about. */
  private subjectOf(v: UpstreamVersion): VersionSubject {
    return { name: this.name(), version: v.version, words: this.versionWords(v) };
  }

  protected busyVersion(v: UpstreamVersion): boolean {
    return this.actions.isBusy(this.subjectOf(v));
  }

  /**
   * A version's switch turned (R-CUR-024): the row takes the server's decision at once and the versions are read again in place; a
   * refused write leaves the row, and so the switch, as it was.
   */
  protected async switchVersion(v: UpstreamVersion, on: boolean): Promise<void> {
    const out = await this.actions.switchVersion(this.subjectOf(v), on);
    if (out === null) return;
    this.versions.update((vs) => vs.map((x) => (x.version === v.version ? { ...x, delivery: out.decision } : x)));
  }

  // ---- The package's acts ----

  /** The package level's decision, which the package's switch shows (R-CUR-024); the package's for a reader, who has no switch. */
  protected readonly level = computed(() => {
    const p = this.pkg();
    return p ? (p.level ?? p.delivery) : null;
  });

  /** The rule under the package's switch: the package's own, or a sub-section's pattern; none where the mode decides. */
  protected readonly levelRule = computed(() => {
    const level = this.level();
    const by = level?.decidedBy;
    if (by?.kind === 'package') return $localize`:@@upstream.rule.this-package:Rule: this package`;
    if (level && by?.kind === 'section' && by.subject) return decidedByText(level);
    return null;
  });

  protected readonly packageSwitchLabel = computed(() => switchLabel(this.name()));

  /** The package's switch is shown to whoever may set rules, once the catalogue answered the package level. */
  protected readonly hasPackageSwitch = computed(() => this.actions.manager() && !!this.pkg()?.level);

  protected downloadEvery(): void {
    const name = this.name();
    void this.actions.downloadBulk({ level: 'package', name }, $localize`:@@upstream.preview.title-package:Every version of ${name}:name:`);
  }

  /** The package's switch turned (R-CUR-024): its head takes the server's decision at once; the versions are read again. */
  protected async switchPackage(on: boolean): Promise<void> {
    const p = this.pkg();
    if (!p) return;
    const out = await this.actions.switchPackage(this.name(), on, p.versionRules);
    if (out === null) return;
    this.pkg.update((x) => (x ? { ...x, level: out.decision } : x));
  }

  /**
   * The line under the package's switch (R-CUR-026): "All versions", or the range of the package's allow in words, where the package is
   * delivered; nothing where it is not. A reader without a switch reads it from the package's decision.
   */
  protected readonly rangeLine = computed(() => {
    const d = this.level();
    if (!d?.delivered) return null;
    return rangeLineText(this.levelRange());
  });

  /** The range of the package's allow, null where it has none. */
  protected readonly levelRange = computed(() => {
    const by = this.level()?.decidedBy;
    return by?.kind === 'package' && by.effect === 'allow' ? (by.range ?? null) : null;
  });

  /** **Limit versions…** for those who decide, beside the range's line or in its place where the package is not delivered. */
  protected readonly mayLimit = computed(() => this.hasPackageSwitch() && this.actions.known());

  /**
   * An image with a range whose latest is not delivered (Q-CUR-223): `docker pull` without a tag asks for latest and is refused; the head
   * says so to those who can switch latest on, until a row read shows it delivered.
   */
  protected readonly latestOutside = computed(
    () =>
      this.actions.format() === 'oci' &&
      this.hasPackageSwitch() &&
      !!this.levelRange() &&
      !!this.level()?.delivered &&
      !this.versions().some((v) => v.version === 'latest' && v.delivery.delivered),
  );

  /** **Limit versions…** (R-CUR-026): the dialog's answer stands in the head at once, the versions are read again (R-UI-213). */
  protected async limitVersions(): Promise<void> {
    const l = this.level();
    if (!l) return;
    const out = await this.actions.limitVersions({
      name: this.name(),
      range: this.levelRange(),
      delivered: l.delivered,
      versions: this.versions().map((v) => v.version),
    });
    if (out === null) return;
    this.pkg.update((x) => (x ? { ...x, level: out.decision } : x));
  }

  protected requestPackage(): void {
    void this.actions.ask({ name: this.name() });
  }

  /** A reader who may download the package may ask for it while it is not delivered, no block holds it and nobody's request for it is open. */
  protected readonly mayRequestPackage = computed(() => {
    const p = this.pkg();
    return !!p && this.actions.known() && !this.actions.manager() && this.mayTake() && !p.delivery.delivered && !p.request && p.delivery.reason !== 'blocked';
  });

  /** The npm tags of the package by the version they name, `latest` first (Q-UI-1190); empty for every other format. */
  protected readonly tags = computed(() => tagsByVersion(this.pkg()?.tags));
}

/** A first read ended done and the lookup still did not find the name: which index Quader read for it. */
function firstReadDoneText(levels: readonly string[]): string {
  if (levels.length > 1) {
    const names = levels.map((l) => firstReadLevel(l) ?? '.').join(', ');
    return $localize`:@@upstream.lookup.first-read.done-many:Quader has read the package indexes of ${names}:levels: for this lookup.`;
  }
  const name = firstReadLevel(levels[0] ?? '.');
  return name === null
    ? $localize`:@@upstream.lookup.first-read.done-top:Quader has read the upstream's package index for this lookup.`
    : $localize`:@@upstream.lookup.first-read.done:Quader has read the package index of ${name}:level: for this lookup.`;
}

/**
 * The sentence of a lookup's note, in the screen's language (R-UI-214, Q-UI-2142): `guarded`, the name is one the repository keeps away
 * from its upstream, so what it shows is what the repository holds (Q-CUR-280); `guardedPart`, the same where the repository holds a part
 * of the version list only (Q-NUGET-42900); `notAllowed`, a reader is not shown a package the rules
 * do not deliver, which they can still request (Q-CUR-280).
 */
export function upstreamPackageNoteText(note: UpstreamPackage['note']): string | null {
  switch (note) {
    case 'guarded':
      return $localize`:@@upstream.package.note.guarded:This name was not looked up at the upstream, because this repository keeps it away from its upstream. The versions are those the repository holds.`;
    case 'guardedPart':
      return $localize`:@@upstream.package.note.guarded-part:This name was not looked up at the upstream, because this repository keeps it away from its upstream. The repository holds only part of the version list; the versions are those of that part.`;
    case 'notAllowed':
      return $localize`:@@upstream.package.note.not-allowed:This package is not allowed in this repository. Its versions at the upstream are shown to those who decide what it delivers; you can request it.`;
    default:
      return null;
  }
}

/** How an index of an upstream that looks no name up is read (Q-CUR-287): a client's install, or Read the index at the tab's level. */
function notIndexedHowText(format: string): string {
  switch (format) {
    case 'deb':
      return $localize`:@@upstream.lookup.not-indexed.how-deb:An index is read when a client installs through this repository, or with Read the index beside a suite once this package is closed.`;
    case 'rpm':
      return $localize`:@@upstream.lookup.not-indexed.how-rpm:An index is read when a client installs through this repository, or with Read the index beside a root once this package is closed; Read another root there takes one the tab does not list.`;
    case 'apk':
      return $localize`:@@upstream.lookup.not-indexed.how-apk:An index is read when a client installs through this repository, or with Read the index beside a directory once this package is closed; Read another directory there takes one the tab does not list.`;
    default:
      return $localize`:@@upstream.lookup.not-indexed.how:An index is read when a client installs through this repository.`;
  }
}

/** A version that is an image's tag named by a hash (formats/oci.md Q-OCI-356). */
function isCommit(v: UpstreamVersion): boolean {
  return v.flags.includes('commit');
}
