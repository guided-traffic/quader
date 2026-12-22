import { Component, computed, effect, inject, input, resource, signal, untracked } from '@angular/core';
import { MalwareMark, malwareShown } from '../../shared/malware/malware-mark';
import { NoValue } from '../../shared/ui/no-value';
import { GradeLabel } from '../../shared/vulnerability/grade';
import { gradesShown } from '../../shared/vulnerability/grade-words';
import { SecurityCell, packageSecurityColumns } from '../../shared/vulnerability/security-cell';
import { RowDescription } from '../../shared/ui/row-description';
import { MalwareSignaturesStore } from '../../core/malware-signatures';
import { Router, RouterLink } from '@angular/router';
import { NamespaceClaim, NamespaceRepository, PackageSort, PackageSummary, PackagesApi } from '../../api/packages-api';
import { LIVE_IDLE_MS, live } from '../../core/live-refresh';
import { formatModifier, formatName } from '../../core/format-names';
import { ErrorNotice } from '../../shared/error-notice';
import { PagedResource, failureOf, valueOf } from '../../shared/paged-resource';
import { DataTable, TableColumn, TableSort } from '../../shared/ui/data-table';
import { DeprecationMark } from '../../shared/ui/deprecation-mark';
import { Loading } from '../../shared/ui/loading';
import { PageHeader } from '../../shared/ui/page-header';
import { ProjectLink } from '../../shared/ui/project-link';
import { SignatureBadge } from '../../views/signatures/signature-badge';
import { NamespaceRules, namespaceCommands, namespaceHeading, namespacesOf } from '../../views/packages/namespaces';
import { packageCommands } from './package-links';
import { PackageName } from '../../views/packages/package-name';
import { PackageTags } from '../../views/packages/package-tags';
import { LatestCell, latestColumn } from '../../views/packages/package-list-cells';
import { collectionUpload } from '../repositories/content/ansible-upload-targets';
import { SessionStore } from '../../core/session-store';
import { Disclosure } from '../../shared/ui/disclosure';
import { PrincipalChoice } from '../../shared/ui/principal-field';
import { PrincipalLine } from '../../shared/ui/principal-line';
import { OwnerRef, ownerChoice } from './owners-model';
import { PublishersTable } from './publishers-table';

/** The sorts of the page's column headers. */
const NAMESPACE_SORTS: readonly string[] = ['name', '-name', 'updatedAt', '-updatedAt', 'grade', '-grade'];

/**
 * The page of a name (R-UI-220, Q-UI-1290 to Q-UI-1294): a namespace (Ansible Galaxy), a scope (npm) or a path prefix (OCI), made from
 * what exists, in every format that has one. It lists the packages of the name the reader may read, in the project of its address or,
 * at `/namespaces/…`, in every project; and, to a reader of a repository's configuration, what decides a publish into the name: the
 * local repositories of the format with their claims, their package ownership and their automatic claims, in plain words. It has no
 * description, logo or owner of its own: the name is no object. A reader of the packages alone sees the packages.
 */
@Component({
  selector: 'quader-namespace-page',
  imports: [DataTable, DeprecationMark, Disclosure, ErrorNotice, GradeLabel, LatestCell, Loading, MalwareMark, SecurityCell, NoValue, PackageName, PackageTags, PageHeader, PrincipalLine, ProjectLink, PublishersTable, RouterLink, RowDescription, SignatureBadge],
  templateUrl: './namespace-page.html',
  styleUrl: './namespace-page.scss',
})
export class NamespacePage {
  private readonly api = inject(PackagesApi);
  private readonly rules = inject(NamespaceRules);
  private readonly router = inject(Router);
  private readonly session = inject(SessionStore);

  /** Route parameter `:project`; absent at `/namespaces/…`, the page across every project. */
  readonly project = input<string | undefined>();
  readonly format = input.required<string>();
  /** The namespace with its slashes (`team/app`). */
  readonly name = input.required<string>();
  /** The query parameter `sort`: a column header's, the name by default (R-UI-003). */
  readonly sort = input<string | undefined>();
  /** The sort the server applies: the name, the update or the stored grade over the whole list (Q-UI-373). */
  protected readonly apiSort = computed<PackageSort>(() => {
    const s = this.sort();
    return s !== undefined && NAMESPACE_SORTS.includes(s) ? (s as PackageSort) : 'name';
  });
  protected readonly tableSort = computed<TableSort>(() => {
    const s = this.apiSort();
    return { column: s.replace('-', ''), direction: s.startsWith('-') ? 'desc' : 'asc' };
  });

  protected readonly formatLabel = formatName(() => this.format());
  protected readonly scope = computed(() => this.project() ?? null);
  private readonly rule = computed(() => this.rules.of(this.format()));

  protected readonly facts = resource({
    params: () => ({ format: this.format(), name: this.name(), project: this.project() }),
    loader: ({ params }) => this.api.namespace(params.format, params.name, params.project),
  });
  protected readonly factsFailure = failureOf(this.facts);
  protected readonly list = new PagedResource<PackageSummary>((p) => p.id);

  protected readonly heading = computed(() => namespaceHeading(valueOf(this.facts)?.kind ?? this.rule()?.kind ?? 'namespace', this.name()));
  /** The format's name before a noun, "VS Code extension" (formatModifier, Q-UI-2513): the description and the sentence of who may publish. */
  protected readonly formatModifierLabel = computed(() => formatModifier(this.format(), this.formatLabel()));
  protected readonly description = computed(() => {
    const where = this.project();
    const format = this.formatModifierLabel();
    return where
      ? $localize`:@@ns.description.project:The ${format}:format: packages of the name in ${where}:project: that you may read.`
      : $localize`:@@ns.description.all:The ${format}:format: packages of the name in every project that you may read.`;
  });
  /** The namespaces that hold this one (`team` of `team/app`), outermost first, each with its page. */
  protected readonly parents = computed(() => namespacesOf(this.rule(), this.name() + (this.rule()?.separator ?? '') + 'x').slice(0, -1));
  /** What every name of the namespace starts with: `acme.`, `@acme/`, `team/app/`. */
  protected readonly prefix = computed(() => this.name() + (this.rule()?.separator ?? ''));
  protected readonly publishing = computed(() => valueOf(this.facts)?.publishing ?? null);
  /**
   * **Upload collection** in the head of an Ansible namespace's page (R-ANS-061, Q-UI-1324): the dialog with the repositories of the
   * page's scope (its project, or every project) the reader may publish into; none for another format.
   */
  protected readonly upload = collectionUpload(() => (this.format() === 'ansible' ? (this.project() ?? null) : undefined));

  private readonly malwareMarks = inject(MalwareSignaturesStore);
  /** The rows carry the malware state of their newest version (R-MAL-039): the column **Malware scan** (R-UI-255). */
  protected readonly malware = computed(() => malwareShown(this.malwareMarks, this.list.items()));
  /** The rows carry their newest version's grade (`include=vulnerabilities`): the column **Vulnerabilities** (R-UI-094). */
  protected readonly graded = computed(() => gradesShown(this.list.items()));
  protected readonly columns = computed<readonly TableColumn[]>(() => [
    { id: 'name', label: $localize`:@@pkg.col.package:Package`, width: '16rem', prefer: true, sortable: true },
    ...(this.project() ? [] : [{ id: 'project', label: $localize`:@@projects.col.project:Project`, width: '10rem' }]),
    // The version with its time under it, the page's sort by time (the owner's "Paketliste bei 1024 px: Option e").
    latestColumn(true),
    ...packageSecurityColumns(this.graded(), this.malware(), true),
  ]);
  protected readonly caption = computed(() => this.heading());
  protected readonly emptyText = $localize`:@@ns.list.empty:No package of this name that you may read.`;

  /**
   * The repositories whose holders the reader may list (R-AUTHZ-024): every one for `policies:read`, else those it manages (`manage` on
   * the repository, asked once for the page's repositories).
   */
  /** By value: the facts read again every minute (R-UI-213) ask nothing again while their repositories stay. */
  private readonly listedRepositories = computed(() => (this.publishing()?.repositories ?? []).map((r) => `${r.project}/${r.key}`), {
    equal: (a, b) => a.join('\n') === b.join('\n'),
  });
  private readonly listable = resource({
    params: () => this.listedRepositories(),
    loader: async ({ params }): Promise<ReadonlySet<string>> => {
      if (params.length === 0) return new Set();
      if (this.session.has('policies:read')) return new Set(params);
      const allowed = await this.session.check(params.map((repository) => ({ repository, action: 'manage' })));
      return new Set(params.filter((_, i) => allowed[i]));
    },
  });
  /** The repositories whose list **Who may publish a new name** is open. */
  private readonly opened = signal<ReadonlySet<string>>(new Set());

  constructor() {
    effect(() => {
      const filters = { project: this.project(), format: [this.format()], namespace: this.name(), sort: this.apiSort(), include: ['vulnerabilities'] };
      untracked(() => void this.list.start(this.api.list(filters)));
    });
    // Clients publish into the name and its claims change: what the page shows is read again in place while it is seen (R-UI-213).
    live({
      reload: () => {
        this.facts.reload();
        return this.list.refresh();
      },
      every: () => LIVE_IDLE_MS,
    });
  }

  /** A column header chosen: its sort goes into the address, so a reload and a link show the same order. */
  protected sortBy(s: TableSort): void {
    void this.router.navigate([], { queryParams: { sort: `${s.direction === 'desc' ? '-' : ''}${s.column}` }, queryParamsHandling: 'merge', replaceUrl: true });
  }

  protected placeOf(row: PackageSummary): { project: string; key: string } {
    const [project = '', key = ''] = (row.repositories[0] ?? '').split('/');
    return { project, key };
  }

  protected packageLink(row: PackageSummary): string[] {
    return packageCommands(this.project() ?? this.placeOf(row).project, row.format, row.key ?? row.name);
  }

  protected namespaceLink(ns: string, project: string | null): string[] {
    return namespaceCommands(project, this.format(), ns);
  }

  /** The repositories with a claim that covers the whole namespace: a first publish of a new name elsewhere is no auto claim there. */
  protected claimsAll(r: NamespaceRepository): boolean {
    return r.claims.some((c) => c.covers === 'all');
  }

  protected claimScope(c: NamespaceClaim): string {
    return c.scope === 'global'
      ? $localize`:@@ns.claim.global:in every virtual repository of the format`
      : $localize`:@@ns.claim.members:in the virtual repositories that contain this repository`;
  }

  protected claimCovers(c: NamespaceClaim): string {
    return c.covers === 'all'
      ? $localize`:@@ns.claim.all:every name of it`
      : $localize`:@@ns.claim.some:some names of it`;
  }

  protected mayList(r: NamespaceRepository): boolean {
    return (this.listable.hasValue() ? this.listable.value() : new Set<string>()).has(`${r.project}/${r.key}`);
  }

  protected isOpen(r: NamespaceRepository): boolean {
    return this.opened().has(`${r.project}/${r.key}`);
  }

  protected setOpen(r: NamespaceRepository, open: boolean): void {
    const key = `${r.project}/${r.key}`;
    this.opened.update((s) => {
      const next = new Set(s);
      if (open) next.add(key);
      else next.delete(key);
      return next;
    });
  }

  /** A reservation's owner as the claim line names it: the avatar of a person, the icon of a group, an account or a CI mapping. */
  protected ownerOf(o: OwnerRef): PrincipalChoice {
    return ownerChoice(o, new Map());
  }

  protected claimSource(c: NamespaceClaim): string {
    return c.source === 'manual' ? $localize`:@@ns.claim.manual:set by hand` : $localize`:@@ns.claim.auto:claimed by a first publish`;
  }
}
