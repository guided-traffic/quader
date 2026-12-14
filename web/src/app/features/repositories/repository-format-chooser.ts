import { Component, computed, inject, input, linkedSignal, resource, signal } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { FormatDescriptor, RepositoriesApi, RepositorySummary } from '../../api/repositories-api';
import { creatableFormats } from './repository-class';
import { formsSet } from './repository-set-model';
import { ErrorNotice } from '../../shared/error-notice';
import { FormatTiles } from '../../shared/ui/format-tiles';
import { failureOf, valueOf } from '../../shared/paged-resource';
import { PageHeader } from '../../shared/ui/page-header';
import { Loading } from '../../shared/ui/loading';

/** The installed formats that match a search, by display name or name, case-insensitive (Q-UI-115). */
export function matchingFormats(formats: readonly FormatDescriptor[], query: string): readonly FormatDescriptor[] {
  const q = query.trim().toLowerCase();
  return formats.filter((f) => q === '' || (f.displayName ?? f.name).toLowerCase().includes(q) || f.name.includes(q));
}

/**
 * The first page of a new repository (R-UI-080, Q-UI-340): the installed formats of `GET /api/v1/formats` that a person creates
 * repositories of as tiles under a search field (the shared tiles of R-UI-127), each tile a link to the form of its format
 * (`new/{format}`). A system-only format (`systemOnly`, R-CLAMAV-001) is no tile and no part of the count: the installation creates
 * its one repository itself (Q-UI-1200). Enter in the search field opens the one format that is left. A repository is created in its
 * project (Q-UI-1040): the page is the project's, `/projects/{project}/repositories/new`. The creation form shows this page in its
 * place for a format the installation does not have (`unknownFormat`), and for a system-only format with one sentence that says so and
 * leads to its repository where the reader may see one (`systemOnly`, Q-UI-1201). Above the formats it asks first what to create
 * (R-UI-023, Q-UI-2095): **Repository set**, chosen, leads a format that forms one to its set's form (`new/{format}/set`); **One
 * repository**, chosen by the address's `kind=one`, leads every format to its form. A format that forms no set leads to its form
 * either way.
 */
@Component({
  selector: 'quader-repository-format-chooser',
  imports: [Loading, ErrorNotice, FormatTiles, PageHeader, RouterLink],
  template: `
    <quader-page-header
      i18n-heading="@@repo.new.heading"
      heading="New repository"
      i18n-description="@@repo.new.description"
      description="Choose the package format. It decides what the repository can do."
    />
    @if (unknownFormat(); as name) {
      <p class="banner-warning" role="note">
        <span class="material-icons inline warn" aria-hidden="true">warning</span>
        <span i18n="@@repo.new.unknown-format">This installation has no format <span class="with-stop"><code translate="no">{{ name }}</code>.</span></span>
      </p>
    }
    @if (systemOnly(); as f) {
      <!-- A system-only format at the form's address (Q-UI-1201): no form, one sentence, and its repository where the reader sees it. -->
      <p class="banner-warning" role="note">
        <!-- Why there is no form, nothing to act on: no icon, as ⓘ is the help sign alone (Q-UI-1628). -->
        <span>
          <ng-container i18n="@@repo.new.system-only"
            >This installation creates the repository of <span translate="no">{{ f.displayName ?? f.name }}</span> itself; it is not
            created here.</ng-container
          >
          @if (existingRepo(); as r) {
            &ngsp;<ng-container i18n="@@repo.new.system-only.existing"
              >It is <a [routerLink]="repositoryLink(r)" translate="no">{{ r.project }}/{{ r.key }}</a>.</ng-container
            >
          }
        </span>
      </p>
    }
    @if (loadFailure(); as f) {
      <quader-error-notice [error]="f" (retry)="loadFailure.retry()" />
    } @else if (formats.isLoading()) {
      <quader-loading size="page" i18n="@@repo.formats.loading">Loading the formats.</quader-loading>
    } @else {
      @if (anySet()) {
        <!-- What to create comes first, the set chosen (R-UI-023, Q-UI-2095): it changes where the tiles lead, nothing else. -->
        <fieldset class="choices">
          <legend class="field-label" i18n="@@repo.new.kind">What to create</legend>
          <div class="choice">
            <input type="radio" name="kind" id="kind-set" aria-describedby="kind-set-help" [checked]="set()" (change)="set.set(true)" />
            <span class="choice-text">
              <label class="choice-title" for="kind-set" i18n="@@repo.new.kind.set">Repository set</label>
              <label class="muted" for="kind-set" id="kind-set-help" i18n="@@repo.new.kind.set-help"
                >A local repository for your own packages, a remote repository of a public registry and a virtual repository over both:
                one address to install from and to publish to.</label
              >
            </span>
          </div>
          <div class="choice">
            <input type="radio" name="kind" id="kind-one" aria-describedby="kind-one-help" [checked]="!set()" (change)="set.set(false)" />
            <span class="choice-text">
              <label class="choice-title" for="kind-one" i18n="@@repo.new.kind.one">One repository</label>
              <label class="muted" for="kind-one" id="kind-one-help" i18n="@@repo.new.kind.one-help"
                >A local, a remote or a virtual repository on its own.</label
              >
            </span>
          </div>
          @if (set() && !everySet()) {
            <p class="hint" i18n="@@repo.new.kind.set-note">A format without remote or virtual repositories opens the form of one repository.</p>
          }
        </fieldset>
      }
      <div class="field search">
        <label class="field-label" for="f-format-search" i18n="@@repo.new.search">Search by package type</label>
        <input
          id="f-format-search"
          class="text-input field-w-name"
          type="search"
          autocomplete="off"
          spellcheck="false"
          aria-describedby="format-count"
          [value]="query()"
          (input)="query.set($any($event.target).value)"
          (keydown.enter)="openOnlyMatch($event)"
        />
      </div>
      <p class="hint" role="status" id="format-count">
        @if (all().length === 0) {
          <ng-container i18n="@@repo.new.no-formats">This installation offers no format to create repositories of.</ng-container>
        } @else if (shown().length === 0) {
          <ng-container i18n="@@repo.new.none">No format matches the search.</ng-container>
        } @else {
          <ng-container i18n="@@repo.new.count">{all().length, plural, =1 {{{ shown().length }} of 1&nbsp;format} other {{{ shown().length }} of {{ all().length }}&nbsp;formats}}</ng-container>
        }
      </p>
      <quader-format-tiles [formats]="shown()" [linkOf]="linkFn" [label]="tilesLabel" />
    }
  `,
  styles: `
    .choices {
      min-inline-size: 0;
      margin: 0 0 var(--quader-space-4);
      padding: 0;
      border: 0;

      legend {
        padding: 0;
        margin-block-end: var(--quader-space-2);
      }

      .hint {
        margin: 0;
      }
    }

    .choice {
      display: flex;
      align-items: flex-start;
      gap: var(--quader-space-2);
      margin-block-end: var(--quader-space-3);
    }

    .choice-text {
      display: flex;
      flex-direction: column;
      max-inline-size: var(--quader-settings-measure);
    }

    .choice-title {
      font-weight: 600;
    }

    .muted {
      color: var(--quader-text-muted);
      font-size: var(--quader-text-muted-size);
    }

    .search {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-1);
      margin-block-end: var(--quader-space-1);
    }
  `,
})
export class RepositoryFormatChooser {
  private readonly api = inject(RepositoriesApi);
  private readonly router = inject(Router);

  /** The project of the page: the route parameter `:project`, or the creation form's project where it shows the chooser. */
  readonly project = input<string | undefined>();
  /** The format named in the address that this installation does not have (R-UI-080). */
  readonly unknownFormat = input<string | null>(null);
  /** The system-only format named in the address, whose one repository the installation creates itself (Q-UI-1201). */
  readonly systemOnly = input<FormatDescriptor | null>(null);
  /** The query parameter `kind`: `one` starts with **One repository** chosen, as the form of one repository's Change format asks. */
  readonly kind = input<string | undefined>();

  protected readonly formats = resource({ loader: () => this.api.formats() });
  /**
   * The repository of the system-only format of the address that the reader may see, found by its format (never by a name): the
   * first of the list's answer, none where the reader sees none or the read fails.
   */
  protected readonly existing = resource({
    params: () => this.systemOnly()?.name,
    loader: async ({ params }): Promise<RepositorySummary | null> => {
      try {
        return (await this.api.list({ format: params })(null, 1)).items[0] ?? null;
      } catch {
        return null;
      }
    },
  });
  protected readonly existingRepo = computed(() => valueOf(this.existing) ?? null);
  protected repositoryLink(r: RepositorySummary): string[] {
    return ['/projects', r.project, 'repositories', r.key];
  }
  protected readonly query = signal('');
  protected readonly all = computed(() => creatableFormats(valueOf(this.formats) ?? []));
  /** **Repository set** is chosen: the tiles of the formats that form one lead to its form (R-UI-023). */
  protected readonly set = linkedSignal(() => this.kind() !== 'one');
  protected readonly anySet = computed(() => this.all().some(formsSet));
  protected readonly everySet = computed(() => this.all().every(formsSet));
  protected readonly shown = computed(() => matchingFormats(this.all(), this.query()));
  /** The formats' failure, kept while they read again (R-UI-216). */
  protected readonly loadFailure = failureOf(this.formats);
  protected linkOf(f: FormatDescriptor): string {
    const form = `/projects/${encodeURIComponent(this.project() ?? '')}/repositories/new/${f.name}`;
    return this.set() && formsSet(f) ? `${form}/set` : form;
  }
  protected readonly linkFn = (f: FormatDescriptor): string => this.linkOf(f);
  protected readonly tilesLabel = $localize`:@@repo.new.formats:Package formats`;

  /** Enter in the search field opens the one format that is left. */
  protected openOnlyMatch(event: Event): void {
    const only = this.shown();
    if (only.length !== 1) return;
    event.preventDefault();
    void this.router.navigate([this.linkOf(only[0]!)]);
  }
}
