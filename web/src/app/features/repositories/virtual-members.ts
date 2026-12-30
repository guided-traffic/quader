import { Component, computed, inject, input, linkedSignal, output, resource, signal, viewChild } from '@angular/core';
import { IndexState, IndexStateApi } from '../../api/index-state-api';
import { ApiError } from '../../api/problem';
import {
  Repository,
  RepositoriesApi,
  RepositoryResolution,
  RepositorySummary,
} from '../../api/repositories-api';
import { SelectField, SelectOption, TextField } from '../../shared/access/fields';
import { ErrorNotice } from '../../shared/error-notice';
import { fieldErrorAt } from '../../shared/field-errors';
import { asApiError, failureOf, valueOf } from '../../shared/paged-resource';
import { MemberClass, MemberPicker, containingVirtuals, memberCandidates, memberClassText } from './member-picker';
import { isFilesAddress } from '../../api/refs';
import { WellKnownMembers, memberState } from './well-known-members';
import { Busy } from '../../shared/ui/busy';
import { TimeAgo } from '../../shared/ui/time-ago';
import { LIVE_IDLE_MS, live, refreshResource } from '../../core/live-refresh';
import { VirtualFormatName, perFormat } from '../../shared/per-format';
import explainExamples from '../../../../../internal/api/v1/explain_examples.json';

/** What the editor asks its screen to store: the ordered member keys and the default deployment target (`null`: none). */
export interface MemberChange {
  readonly members: readonly string[];
  readonly deployTarget: string | null;
}

/**
 * A path as each format's client sends it below a virtual repository's address, for the hint of **Explain a path** (R-UI-022, R-REPO-019):
 * the format's own route of a package, as `GET …/resolution` takes it. The rows are the server's test cases too
 * (`TestR_REPO_019_EachFormatsExampleIsExplainedAsItsRequestIsDecided`, which also holds what the server reads each path as); a format
 * with the class `virtual` adds its row, or the build fails.
 */
const EXPLAIN_EXAMPLES: Readonly<Record<VirtualFormatName, { readonly path: string }>> = explainExamples;

/** The hint of **Explain a path**: the format's example of a client's path, or none for a format the table does not know. */
export function explainPathHint(format: string): string {
  const example = perFormat(EXPLAIN_EXAMPLES, format, null)?.path ?? null;
  return example === null
    ? $localize`:@@virtual.explain-hint-plain:The path as a package client sends it.`
    : $localize`:@@virtual.explain-hint:The path as a package client sends it, for example ${example}:example:.`;
}

/** A path as a reader compares two of them: without the slashes around it and with its escapes decoded where they decode. */
function comparable(path: string): string {
  const bare = path.trim().replace(/^\/+|(?<!\/)\/+$/g, '');
  try {
    return decodeURIComponent(bare);
  } catch {
    return bare;
  }
}

/**
 * The stored path the explanation read (`descriptor.path`, R-REPO-019, Q-UI-2410), shown under the path asked where it names another
 * document than the path asked (`lodash` for `lodash/1.2.0`), null where it is the same path in another spelling (a slash at either
 * end, `%2f` for `/`).
 */
export function readPath(asked: string, stored: string): string | null {
  return comparable(asked) === comparable(stored) ? null : stored;
}

/** A remote member's release of one suite, as the last build of the virtual repository merged it (H-727). */
export interface MemberRelease {
  readonly suite: string;
  /** The release's `Date`, RFC 3339. */
  readonly date: string;
}

/**
 * The release dates of a virtual Debian repository's members, by member, from its index state (R-API-090, R-DEB-014, H-727): for each
 * remote member the `Date` of each suite's release the last build merged, in the order of the suites, so that a member frozen on an old
 * release is seen. A local member has none.
 */
export function releasesByMember(state: IndexState | null | undefined): ReadonlyMap<string, readonly MemberRelease[]> {
  const out = new Map<string, MemberRelease[]>();
  for (const u of state?.units ?? []) {
    for (const r of u.deb?.memberReleases ?? []) {
      const list = out.get(r.member) ?? [];
      list.push({ suite: u.unit, date: r.date });
      out.set(r.member, list);
    }
  }
  return out;
}

/** The words of a decision of the resolution explanation (R-REPO-019); an unknown decision is shown as the server wrote it. */
export function decisionText(decision: string): string {
  switch (decision) {
    case 'hit':
      return $localize`:@@virtual.decision.hit:Holds it and would serve it`;
    case 'miss':
      return $localize`:@@virtual.decision.miss:Does not hold it`;
    case 'negative':
      return $localize`:@@virtual.decision.negative:Remembered as not having it`;
    case 'disabled':
      return $localize`:@@virtual.decision.disabled:Disabled, so not asked`;
    case 'not_admitted':
      return $localize`:@@virtual.decision.not-admitted:Its include and exclude patterns do not admit the path`;
    case 'pinned-out':
      return $localize`:@@virtual.decision.pinned-out:Not asked: a pin rule names other members for this package`;
    case 'claimed-elsewhere':
      return $localize`:@@virtual.decision.claimed-elsewhere:Not asked: another repository claims this name`;
    case 'refused-claimed':
      return $localize`:@@virtual.decision.refused-claimed:Refused: a local repository claims this name`;
    case 'not-allowed':
      return $localize`:@@virtual.decision.not-allowed:Refused: its delivery rules do not allow this package or version`;
    case 'no-read':
      return $localize`:@@virtual.decision.no-read:You may not read it`;
    case 'no-cache-fill':
      return $localize`:@@virtual.decision.no-cache-fill:Not asked: you may not fill its cache`;
    case 'offline':
      return $localize`:@@virtual.decision.offline:Offline, so not asked`;
    case 'circuit-open':
      return $localize`:@@virtual.decision.circuit-open:Not asked: its upstream circuit is open`;
    default:
      return decision;
  }
}

/**
 * The decision of a placeholder (R-UI-189, R-REPO-072): a member of the project `upstream` that is not switched on, in the words of
 * its badge, from the explanation's `upstreamState`.
 */
export function placeholderDecisionText(state: 'switched-off' | 'not-switched-on' | 'retired'): string {
  switch (state) {
    case 'not-switched-on':
      return $localize`:@@virtual.decision.not-switched-on:Not switched on, so not asked`;
    case 'switched-off':
      return $localize`:@@virtual.decision.switched-off:Switched off, so not asked`;
    case 'retired':
      return $localize`:@@virtual.decision.retired:No longer offered, so not asked`;
  }
}

/**
 * The member editor of a virtual repository (R-UI-022, Q-UI-210): the member picker (`quader-member-picker`, the two listboxes and
 * their buttons, shared with the creation form), the default deployment target among the members that are local, and a save of its
 * own. A server refusal (422 with a pointer such as `/virtual/members/1`) is shown on the member it names. The effective resolution
 * order is the stored `effectiveMembers` (R-REPO-018): a virtual member's own members in its place, each with the virtual members it
 * is reached through; a sample path is explained member by member by `GET …/resolution`.
 *
 * The repositories of the virtual repository's own project and format that are not the repository itself are offered, virtual ones
 * too unless they contain it (R-REPO-017, R-REPO-018, Q-REPO-212, Q-UI-2101), and the format's well-known repositories of the project
 * `upstream` in a group of their own (R-UI-189, Q-REPO-371). A member that takes no part (not switched on, switched off, no
 * longer offered) keeps its place; the section's head counts them and the effective order marks them as skipped (Q-UI-833).
 *
 * Of a virtual Debian repository the effective order shows, beside each remote member, the `Date` of the release of each suite that the
 * last build merged from it, with its age (H-727): a member whose upstream cannot be reached keeps contributing its stored copy, and only
 * its date shows that it stands still. There is no threshold and no warning; the date is read again by itself while the list is seen.
 */
@Component({
  selector: 'quader-virtual-members',
  imports: [Busy, ErrorNotice, MemberPicker, SelectField, TextField, TimeAgo],
  templateUrl: './virtual-members.html',
  styleUrl: './virtual-members.scss',
})
export class VirtualMembers {
  private readonly api = inject(RepositoriesApi);
  private readonly index = inject(IndexStateApi);

  /** The stored repository; a new one (after a save or a reload) is the new baseline. */
  readonly repo = input.required<Repository>();
  /** The caller may change the configuration. */
  readonly canWrite = input(false);
  readonly saving = input(false);
  /** The failure of the last save. */
  readonly failure = input<ApiError | null>(null);
  readonly save = output<MemberChange>();
  /** The stored document changed meanwhile (412): the screen reads it again. */
  readonly reload = output<void>();

  private readonly picker = viewChild(MemberPicker);

  protected readonly storedMembers = computed<readonly string[]>(() => this.repo().virtual?.members ?? []);
  private readonly storedTarget = computed<string | null>(() => this.repo().virtual?.deployTarget ?? null);

  protected readonly members = linkedSignal<readonly string[]>(() => this.storedMembers());
  protected readonly deployTarget = linkedSignal<string | null>(() => this.storedTarget());

  protected readonly candidates = resource({ loader: () => this.api.listAll() });
  /** The member lists of the project's virtual repositories of the format: which of them contain this one (R-REPO-018). */
  private readonly virtuals = resource({
    params: () => ({ project: this.repo().project ?? '', format: this.repo().format }),
    loader: ({ params }) => this.api.virtualDocuments(params.project, params.format),
  });
  private readonly formatsRead = resource({ loader: () => this.api.formats() });
  /**
   * The virtual repository takes members of every format: its format's protocol is the files path (the generic format, Q-REPO-543); the
   * picker then marks each repository by its format (Q-UI-2010). Null while the catalog loads, and for a virtual repository of one format.
   */
  protected readonly pickerFormats = computed(() => {
    const all = valueOf(this.formatsRead);
    const own = all?.find((f) => f.name === this.repo().format);
    return all && own && isFilesAddress(own.protocolBasePath) ? all : null;
  });
  private readonly wellKnownMembers = inject(WellKnownMembers);
  /** The format's well-known repositories, with what the caller learns of their states (Q-UI-840); null while they load. */
  private readonly wellKnownRead = resource({
    params: () =>
      valueOf(this.candidates) && valueOf(this.formatsRead)
        ? { format: this.repo().format, every: this.pickerFormats(), readable: valueOf(this.candidates) ?? [], writes: this.canWrite() }
        : undefined,
    loader: async ({ params }) =>
      params.every
        ? this.wellKnownMembers.ofEvery(params.every, params.readable, params.writes)
        : this.wellKnownMembers.of(await this.wellKnownMembers.format(params.format), params.readable, params.writes),
  });
  protected readonly wellKnown = computed(() => valueOf(this.wellKnownRead) ?? null);
  private readonly ref = computed(() => `${this.repo().project ?? ''}/${this.repo().key}`);
  /** The index state of a virtual Debian repository, for its members' release dates (H-727); undefined for any other format. */
  private readonly debState = resource({
    params: () => (this.repo().format === 'deb' ? this.ref() : undefined),
    loader: ({ params }) => this.readDebState(params),
  });
  protected readonly releases = computed(() => releasesByMember(valueOf(this.debState)));
  /**
   * The failure of the candidates or of the well-known repositories (R-UI-216): shown where they stand, so a pool that could not be
   * read never reads as "no repository to add", and read again by itself (Q-UI-1196).
   */
  protected readonly candidatesFailure = failureOf([this.candidates, this.virtuals, this.formatsRead, this.wellKnownRead, this.debState]);

  /** The members that take no part, by name (R-UI-189): the section's head names them. */
  protected readonly skipped = computed(() => this.members().filter((k) => memberState(k, this.wellKnown()) !== null));
  protected readonly skippedText = computed(() => {
    const names = this.skipped();
    if (names.length === 0) return '';
    const list = names.join(', ');
    return names.length === 1
      ? $localize`:@@wellknown.skipped.one:1\u00a0member takes no part: ${list}:names:.`
      : $localize`:@@wellknown.skipped.many:${names.length}:count:\u00a0members take no part: ${list}:names:.`;
  });

  /** The repositories that may be members (`memberCandidates`); none until the member lists of the virtual repositories are read. */
  protected readonly pool = computed<readonly RepositorySummary[]>(() => {
    const r = this.repo();
    const virtuals = valueOf(this.virtuals);
    if (!virtuals) return [];
    const owner = { project: r.project ?? '', key: r.key, format: r.format, everyFormat: this.pickerFormats() !== null };
    return memberCandidates(valueOf(this.candidates) ?? [], owner, containingVirtuals(r.key, virtuals));
  });

  private readonly classes = computed(() => new Map(this.pool().map((s) => [s.key, s.class] as const)));
  /** The class of every repository of the project: an effective member may lie below a virtual member the pool no longer offers. */
  private readonly allClasses = computed(
    () => new Map((valueOf(this.candidates) ?? []).filter((s) => s.project === (this.repo().project ?? '')).map((s) => [s.key, s.class] as const)),
  );

  protected readonly dirty = computed(
    () =>
      this.members().length !== this.storedMembers().length ||
      this.members().some((k, i) => k !== this.storedMembers()[i]) ||
      this.deployTarget() !== this.storedTarget(),
  );

  protected readonly targetOptions = computed<readonly SelectOption[]>(() => [
    { value: '', label: $localize`:@@virtual.target.none:None: the repository is read-only` },
    ...this.members()
      .filter((k) => this.classOf(k) === 'local')
      .map((k) => ({ value: k, label: k })),
  ]);

  /** A refusal of the server that does not belong to a member or the target. */
  protected readonly generalFailure = computed(() => {
    const f = this.failure();
    if (!f) return null;
    if (f.status === 412) return f;
    return f.refusedFields.size === 0 ? f : null;
  });
  protected readonly stale = computed(() => this.failure()?.status === 412);

  // The effective resolution order is the stored expansion (R-REPO-018); the explanation of a path is asked for on demand.
  protected readonly effective = computed(() =>
    (this.repo().virtual?.effectiveMembers ?? []).map((m, i) => ({
      key: m.key,
      position: i + 1,
      chain: m.chain.join(' › '),
      target: m.chain.length === 0 && m.key === this.storedTarget(),
      skipped: memberState(m.key, this.wellKnown()) !== null,
    })),
  );
  protected readonly samplePath = signal('');

  constructor() {
    // A build changes the dates without the viewer's act (R-UI-213): read again in place, at the cadence of a summary.
    live({
      reload: () => refreshResource(this.debState, () => this.readDebState(this.ref())),
      every: () => (this.repo().format === 'deb' ? LIVE_IDLE_MS : null),
    });
  }

  /** The index state; a caller who may not read the repository's indexes is shown no dates, which is no failure. */
  private async readDebState(ref: string): Promise<IndexState | null> {
    try {
      return await this.index.state(ref);
    } catch (e) {
      if (e instanceof ApiError && e.status === 403) return null;
      throw e;
    }
  }
  protected readonly explaining = signal(false);
  protected readonly explainHint = computed(() => explainPathHint(this.repo().format));
  protected readonly explanation = signal<RepositoryResolution | null>(null);
  protected readonly explainError = signal<ApiError | null>(null);
  /** The path the shown explanation answers, as it was asked: the field may hold the next one already. */
  private readonly explainedPath = signal('');
  /** The stored path the explanation read, where it is not the path asked (Q-UI-2410). */
  protected readonly reads = computed(() => {
    const x = this.explanation();
    return x ? readPath(this.explainedPath(), x.descriptor.path) : null;
  });

  /**
   * Both names of the official image explained. A member has a rule of its own only where a name has two spellings, in a remote of Docker
   * Hub (formats/oci.md Q-OCI-37920), and there they differ by `library/`.
   */
  protected readonly imageNames = computed(() => {
    const short = (this.explanation()?.descriptor.package ?? '').replace(/^library\//, '');
    return { short, long: `library/${short}` };
  });

  protected classOf(key: string): MemberClass {
    if (key.startsWith('upstream/')) return 'remote';
    const c = this.classes().get(key) ?? this.allClasses().get(key);
    return c === 'local' || c === 'remote' || c === 'virtual' ? c : 'unknown';
  }

  protected classText(key: string): string {
    return memberClassText(this.classOf(key));
  }

  /** The error text of the member at `index`: a cycle or any other refusal the server pointed at it. */
  protected readonly memberErrorAt = (index: number): string | null =>
    fieldErrorAt(this.failure(), `/virtual/members/${index}`);

  /** What a removal adds to its announcement: the deployment target it clears. */
  protected readonly removalNote = (key: string): string =>
    this.deployTarget() === key
      ? $localize`:@@virtual.announce.target-cleared:The deployment target is now none.`
      : '';

  protected onRemoved(key: string): void {
    if (this.deployTarget() === key) this.deployTarget.set(null);
  }

  protected setTarget(value: string): void {
    this.deployTarget.set(value === '' ? null : value);
  }

  protected submit(event: Event): void {
    event.preventDefault();
    if (!this.canWrite() || !this.dirty() || this.saving()) return;
    this.save.emit({ members: [...this.members()], deployTarget: this.deployTarget() });
  }

  protected discard(): void {
    this.members.set(this.storedMembers());
    this.deployTarget.set(this.storedTarget());
    this.picker()?.announce($localize`:@@virtual.announce.discarded:Changes discarded.`);
  }

  protected async explain(event: Event): Promise<void> {
    event.preventDefault();
    await this.explainAgain();
  }

  /** Reads the path's resolution; its notice's Retry reads it again, and its failure stays until the answer (R-UI-216). */
  protected async explainAgain(): Promise<void> {
    const path = this.samplePath().trim();
    if (path === '' || this.explaining()) return;
    this.explaining.set(true);
    try {
      const r = this.repo();
      const answer = await this.api.resolution(`${r.project ?? ''}/${r.key}`, path);
      this.explainedPath.set(path);
      this.explanation.set(answer);
      this.explainError.set(null);
    } catch (e) {
      this.explanation.set(null);
      this.explainError.set(asApiError(e));
    } finally {
      this.explaining.set(false);
    }
  }

  /**
   * The sentence of a path that names nothing a member stores (`422 not_applicable`, R-REPO-019) in place of the code's, which speaks of a
   * setting: the virtual repository answers such a path without its members, itself or through another repository (npm's external
   * dependencies, Q-NPM-130). The notice offers no Retry for it (Q-UI-2409).
   */
  protected explainRefusal(e: ApiError): string | null {
    return e.code === 'not_applicable'
      ? $localize`:@@virtual.explain-not-applicable:This path names no file or document that a member stores: the virtual repository answers it without its members, as it does a service index, a listing or a search. Explain the path of a package's file or document instead.`
      : null;
  }

  protected decision(m: RepositoryResolution['members'][number]): string {
    return m.upstreamState ? placeholderDecisionText(m.upstreamState) : decisionText(m.decision);
  }
}
