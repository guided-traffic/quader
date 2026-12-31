import { NgTemplateOutlet } from '@angular/common';
import { TimePipe } from '../../shared/time-pipe';
import {
  Component,
  DestroyRef,
  ElementRef,
  afterRenderEffect,
  computed,
  effect,
  inject,
  input,
  linkedSignal,
  output,
  resource,
  signal,
  untracked,
  viewChild,
} from '@angular/core';
import { Tree, TreeItem, TreeItemGroup } from '@angular/aria/tree';
import { toSignal } from '@angular/core/rxjs-interop';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { PackageDocEntry, PackageDocFile, PackageDocTree, PackageReadme } from '../../api/packages-api';
import { PackageReads } from '../../api/package-reads';
import { ApiError } from '../../api/problem';
import { ErrorNotice } from '../../shared/error-notice';
import { failureOf, valueOf } from '../../shared/paged-resource';
import { AnsibleDocEntry } from './ansible-doc-entry';
import {
  DocNode,
  CHANGELOG_FILE,
  allBranches,
  branchesOf,
  docNodes,
  fileDoc,
  firstDoc,
  holdsDoc,
  parseDoc,
  unavailableText,
} from './docs-model';
import { PackageReadmeView } from './package-readme';
import { Loading } from '../../shared/ui/loading';
import { formatCount } from '../../shared/format-count';
import { Count, CountPill } from '../../shared/ui/figure';
import { DOC_SEARCH_MAX, SearchText, SearchTextHint, characters } from '../../shared/ui/search-text';

/** The silence after the last key before a search is sent (Q-UI-243). */
export const SEARCH_DEBOUNCE_MS = 300;
/** A search text of fewer characters than this is not sent (R-ANS-036). */
export const SEARCH_MIN_LENGTH = 2;

type DocPage =
  | { readonly kind: 'file'; readonly file: PackageDocFile }
  | { readonly kind: 'entry'; readonly entry: PackageDocEntry };

/**
 * The Documentation tab of an Ansible collection (R-UI-060, Q-UI-241, Q-UI-243): the two panes of the file browser, a tree with a
 * search field and the open page. The tree is the answer of `getPackageVersionDocs`, read once per version by the package page and
 * shared with the Contents tab; a search reads it again with `q` and narrows the rows while the counts stay. A page is one call of
 * `getPackageVersionDocEntry` or `getPackageVersionDocFile`. The open page is the query parameter `doc` and the search text `q`, so a
 * link, a reload and the back button restore both; an unknown `doc` shows the first page.
 *
 * The tree is a `role="tree"` of links (`@angular/aria`'s navigation tree): arrow keys move, Enter opens, `aria-current="page"` marks the
 * open entry. The HTML of a page is bound the way the README is; every other value is text.
 */
@Component({
  selector: 'quader-ansible-docs',
  imports: [CountPill, Loading, 
    TimePipe,
    NgTemplateOutlet,
    RouterLink,
    Tree,
    TreeItem,
    TreeItemGroup,
    ErrorNotice,
    PackageReadmeView,
    AnsibleDocEntry,
    SearchText,
    SearchTextHint,
  ],
  templateUrl: './ansible-docs.html',
  styleUrl: './ansible-docs.scss',
})
export class AnsibleDocs {
  private readonly api = inject(PackageReads);
  private readonly router = inject(Router);

  /** The fragment of the address: an option, a return value or a section of the open entry (R-ANS-048); the entry goes to it. */
  protected readonly fragment = toSignal(inject(ActivatedRoute).fragment, { initialValue: null });

  readonly packageId = input.required<string>();
  readonly version = input.required<string>();
  /** The whole tree of the version; null while it loads, and in the state none when the version has no changelog (`stateNone`). */
  readonly tree = input.required<PackageDocTree | null>();
  readonly loading = input(false);
  readonly failure = input<ApiError | null>(null);
  /**
   * The version announces the state none (R-UI-060): the tab shows the version's README and the changelog its archive holds,
   * without a tree. The README is the version's, read by the README operation, since the documentation's files exist only with
   * documentation; the tree is read only for the changelog, which it names with its source in every state.
   */
  readonly stateNone = input(false);
  /** The version has a README (`hasReadme` of the version details). */
  readonly hasReadme = input(false);
  /** The announcement says the version has a changelog (`metadata.docs.changelog`). */
  readonly changelog = input(false);
  /** The version is held by more than one repository: the source line names the one the documentation was read from. */
  readonly severalRepositories = input(false);
  readonly doc = input<string | undefined>();
  readonly q = input<string | undefined>();

  /** The user asks for the tree again (the state `pending`, or a failed read). */
  readonly refresh = output<void>();

  /** The text of the search field; the URL follows it 300 ms after the last key. */
  protected readonly draft = signal('');
  protected readonly searchMax = DOC_SEARCH_MAX;
  private timer: ReturnType<typeof setTimeout> | null = null;

  /** The search text that is in the URL and long enough to be sent. */
  protected readonly committed = computed<string | null>(() => {
    const t = (this.q() ?? '').trim();
    return characters(t) >= SEARCH_MIN_LENGTH ? t : null;
  });
  protected readonly tooShort = computed(() => characters(this.draft().trim()) === 1);

  protected readonly state = computed(() => this.tree()?.state ?? null);

  protected readonly search = resource({
    params: () => {
      const q = this.committed();
      const t = this.tree();
      return q && t?.state === 'available'
        ? { id: this.packageId(), version: this.version(), q, repository: t.repository }
        : undefined;
    },
    loader: ({ params }) =>
      this.api.docs(params.id, params.version, { q: params.q, repository: params.repository }),
  });
  /** The tree the rows are drawn from: the narrowed one once a search has answered, else the whole one. */
  private readonly narrowed = computed<PackageDocTree | null>(() => {
    if (this.committed() === null) return null;
    return valueOf(this.search) ?? null;
  });
  protected readonly searching = computed(() => this.committed() !== null);
  protected readonly searchPending = computed(() => this.searching() && this.search.isLoading());
  /** The search's failure, kept while its notice reads it again (R-UI-216). */
  protected readonly searchFailure = failureOf(this.search);
  protected readonly view = computed(() => this.narrowed() ?? this.tree());

  protected readonly nodes = computed<readonly DocNode[]>(() => {
    const all = this.tree();
    const view = this.view();
    return all && view && all.state === 'available' ? docNodes(view, all, this.narrowed() !== null) : [];
  });

  /**
   * The page that is open: `doc` when the whole tree holds it, else the first page. A tree that is not available names its changelog in
   * every state (R-ANS-053): it is the one page shown then.
   */
  protected readonly current = computed<string | null>(() => {
    const t = this.tree();
    if (t && t.state !== 'available' && t.changelog) return fileDoc(CHANGELOG_FILE);
    if (!t || t.state !== 'available') return null;
    const doc = this.doc();
    return doc && holdsDoc(t, parseDoc(doc)) ? doc : firstDoc(t);
  });
  protected readonly treeValue = computed(() => {
    const c = this.current();
    return c === null ? [] : [c];
  });
  protected readonly hasSelection = computed(() => !!this.doc());

  /** The version has one page, as a role read through a remote has (R-ANS-056): it is shown without a tree and without a search. */
  protected readonly alone = computed(() => {
    const t = this.tree();
    if (t?.state !== 'available' || t.changelog || (t.files ?? []).length > 0) return false;
    return (t.groups ?? []).reduce((sum, g) => sum + g.count, 0) === 1;
  });

  /** What the user opened or closed by hand, forgotten when the search text changes. */
  private readonly overrides = linkedSignal<string | null, ReadonlyMap<string, boolean>>({
    source: this.committed,
    computation: () => new Map<string, boolean>(),
  });
  private readonly openByDefault = computed<ReadonlySet<string>>(() => {
    if (this.narrowed() !== null) return new Set(allBranches(this.nodes()));
    return new Set(['group:files', ...branchesOf(this.nodes(), this.current())]);
  });

  protected readonly page = resource({
    params: () => {
      const address = parseDoc(this.current());
      const t = this.tree();
      if (!address || !t) return undefined;
      // The changelog is read from the repository the tree names it of, which may be another than the documentation's (Q-UI-51480).
      const changelog = address.kind === 'file' && address.name === CHANGELOG_FILE ? t.changelog?.repository : undefined;
      return { id: this.packageId(), version: this.version(), address, repository: changelog ?? t.repository };
    },
    loader: async ({ params }): Promise<DocPage> =>
      params.address.kind === 'file'
        ? { kind: 'file', file: await this.api.docFile(params.id, params.version, params.address.name, params.repository) }
        : {
            kind: 'entry',
            entry: await this.api.docEntry(params.id, params.version, params.address.type, params.address.name, params.repository),
          },
  });
  protected readonly pageValue = computed(() => valueOf(this.page));

  /** The version's README in the state none, one call of the README operation; nothing is asked for a version without one. */
  protected readonly versionReadme = resource({
    params: () => (this.stateNone() && this.hasReadme() ? { id: this.packageId(), version: this.version() } : undefined),
    loader: ({ params }) => this.api.readme(params.id, params.version),
  });
  protected readonly versionReadmeValue = computed(() => valueOf(this.versionReadme) ?? null);
  /** The README's failure, kept while its notice reads it again (R-UI-216). */
  protected readonly versionReadmeFailure = failureOf(this.versionReadme);
  /** The open page's failure, kept while its notice reads it again (R-UI-216). */
  protected readonly pageFailure = failureOf(this.page);

  /** "5 of 32 entries" while a search narrows the tree; the sentence is a live region. */
  protected readonly matchText = computed(() => {
    const t = this.tree();
    const n = this.narrowed();
    if (this.tooShort()) return $localize`:@@docs.search.too-short:Enter at least 2\u00a0characters to search.`;
    if (this.searchPending()) return $localize`:@@docs.search.pending:Searching.`;
    if (!t || !n || n.matchCount === undefined) return '';
    const total = (t.groups ?? []).reduce((sum, g) => sum + g.count, 0);
    return total === 1
      ? $localize`:@@docs.search.count-one:${n.matchCount}:matches: of 1\u00a0entry`
      : $localize`:@@docs.search.count:${n.matchCount}:matches: of ${total}:total:\u00a0entries`;
  });
  protected readonly noMatch = computed(() => {
    const n = this.narrowed();
    return n !== null && (n.files ?? []).length === 0 && this.nodes().length === 0;
  });

  protected readonly reason = computed(() => unavailableText(this.tree()?.reason));

  /** Where the documentation is from; not under a changelog another repository keeps, whose head names that one. */
  protected readonly source = computed(() => {
    const t = this.tree();
    const elsewhere = this.changelogRepository() !== null && this.current() === fileDoc(CHANGELOG_FILE);
    return t?.state === 'available' && !elsewhere ? t : null;
  });

  private readonly pagePane = viewChild<ElementRef<HTMLElement>>('pagePane');

  /** The name of the changelog among the files (R-ANS-053). */
  protected readonly changelogFile = CHANGELOG_FILE;
  /** The member of the archive the changelog was read from, as the tree names it. */
  protected readonly changelogSource = computed(() => this.tree()?.changelog?.source ?? null);
  /**
   * The repository that keeps the changelog, where the version is in several and it is another than the documentation's (R-UI-060): the
   * changelog's head names it. Null where the documentation's keeps it, and where no repository is named.
   */
  protected readonly changelogRepository = computed(() => {
    const t = this.tree();
    return this.severalRepositories() && t?.changelog && t.changelog.repository !== t.repository ? t.changelog.repository : null;
  });
  /**
   * The changelog's title is drawn for the one Quader renders from changelogs/changelog.yaml, which starts with its newest version; a
   * CHANGELOG.md or .rst carries a title of its own, so there the heading stays for a screen reader only (Q-UI-1280).
   */
  protected readonly changelogTitled = computed(() => (this.changelogSource() ?? '').startsWith('changelogs/'));

  /**
   * A file as the README component draws it: its HTML is sanitized either way, a changelog in reStructuredText is a `pre` element. The
   * changelog says itself when it was cut, so its own note replaces the README's.
   */
  protected asReadme(file: PackageDocFile, truncated: boolean): PackageReadme {
    return { contentType: 'text/markdown', html: file.html, truncated, externalImagesBlocked: file.externalImagesBlocked };
  }

  constructor() {
    inject(DestroyRef).onDestroy(() => this.cancelTimer());
    // The field follows the URL when it changes from outside (the back button, a link) and not when it only echoes what was typed.
    effect(() => {
      const q = this.q() ?? '';
      untracked(() => {
        if (q.trim() !== this.draft().trim()) this.draft.set(q);
      });
    });
    // The page pane scrolls with the page (R-UI-215, Q-UI-1112). A new page starts at its top: where the pane's top stands above the
    // view, the view goes to it. **Back to the tree** (one pane at a time) brings the entry that was read into view in the tree.
    let first = true;
    afterRenderEffect(() => {
      this.current();
      this.hasSelection();
      const pane = this.pagePane()?.nativeElement.closest<HTMLElement>('.pane-details');
      untracked(() => {
        const to = this.returnTo;
        this.returnTo = null;
        if (first || !pane) {
          first = !pane;
          return;
        }
        const host = pane.parentElement;
        const main = pane.closest('main');
        const above = (el: Element): boolean => !!main && el.getBoundingClientRect().top < main.getBoundingClientRect().top;
        if (to !== null) {
          // The entry where its group is open, else the tree's top where it stands above the view.
          const row = host?.querySelector<HTMLElement>(`.pane-tree a[data-doc="${CSS.escape(to)}"]`);
          const tree = host?.querySelector<HTMLElement>('.pane-tree');
          if (row) intoView(row, 'nearest');
          else if (tree && above(tree)) intoView(tree, 'start');
          return;
        }
        if (above(pane)) intoView(pane, 'start');
      });
    });
  }

  /** The entry whose page **Back to the tree** left: the tree shows it again. */
  private returnTo: string | null = null;

  protected isOpen(id: string): boolean {
    return this.overrides().get(id) ?? this.openByDefault().has(id);
  }

  protected setOpen(id: string, open: boolean): void {
    if (this.isOpen(id) === open) return;
    this.overrides.update((m) => new Map(m).set(id, open));
  }

  protected onInput(value: string): void {
    this.draft.set(value);
    this.cancelTimer();
    this.timer = setTimeout(() => {
      this.timer = null;
      this.commit();
    }, SEARCH_DEBOUNCE_MS);
  }

  protected clear(): void {
    this.cancelTimer();
    this.draft.set('');
    this.commit();
  }

  protected back(): void {
    this.returnTo = this.doc() ?? null;
    void this.router.navigate([], { queryParams: { doc: null }, queryParamsHandling: 'merge' });
  }

  private cancelTimer(): void {
    if (this.timer !== null) clearTimeout(this.timer);
    this.timer = null;
  }

  private commit(): void {
    const text = this.draft().trim();
    const next = characters(text) >= SEARCH_MIN_LENGTH ? text : null;
    if (next === this.committed()) return;
    void this.router.navigate([], { queryParams: { q: next }, queryParamsHandling: 'merge', replaceUrl: true });
  }

  /** What the number beside a kind counts, also while a search narrows the tree (R-UI-300). */
  protected entriesCount(n: number): Count {
    return { value: n, tip: n === 1 ? $localize`:@@docs.tree.count-one:1\u00a0entry in this group in all` : $localize`:@@docs.tree.count:${formatCount(n)}:count:\u00a0entries in this group in all` };
  }
}

/** Scrolls the view so the element shows, without an animation the reader did not ask for. */
function intoView(el: HTMLElement, block: ScrollLogicalPosition): void {
  el.scrollIntoView?.({ block, inline: 'nearest' });
}
