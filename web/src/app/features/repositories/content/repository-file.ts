import { Component, computed, inject, input, output, resource, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { FilesApi, Item } from '../../../api/files-api';
import { SessionStore } from '../../../core/session-store';
import { systemClosed } from '../../../core/system-clients';
import { isSystemRepositoryName } from '../../../core/upstream-project';
import { DocumentBlock } from '../../../shared/document-block';
import { ErrorNotice } from '../../../shared/error-notice';
import { failureOf, valueOf } from '../../../shared/paged-resource';
import { personName } from '../../../shared/person-name';
import { gateActSlot } from '../../../shared/signatures/gate-act';
import { Loading } from '../../../shared/ui/loading';
import { TimeAgo } from '../../../shared/ui/time-ago';
import { GATE_ACT } from '../../../views/acts';
import { FileView } from '../../../views/files/file-view';
import { ItemPropertiesBlock } from '../../properties/item-properties';
import { AccessHolders, HoldersQuestion } from '../../permissions/access-holders';
import { mayExplain } from '../../permissions/explain-entry';
import { explainRoute } from '../../permissions/explanation-words';
import { nameOf } from './file-paths';

/** The local name of a download: `./` before a name that starts with `-`, which curl would read as an option or standard output. */
const savedName = (name: string): string => (name.startsWith('-') ? `./${name}` : name);

/** A POSIX shell word for `value`: single quotes, with an embedded single quote closed and escaped. */
const shellQuote = (value: string): string => `'${value.replaceAll("'", "'\\''")}'`;

/**
 * The page of one file of a repository at the main installation (R-UI-010, Q-UI-514), below its path, which names it and holds
 * **Download** and, for a holder of `delete`, **Delete** (the page's): the shared view of the file (views/files/file-view.ts, R-UI-223)
 * with the gate's release where its decision is shown (R-SIG-070), and in its closed section **Details**, after every checksum, what only
 * the main installation answers: the file's properties (Q-UI-1840), the download statistics and the item as the API describes it, with
 * its requests by curl. They are for
 * who checks a file, not for who fetches it.
 */
@Component({
  selector: 'quader-repository-file',
  imports: [AccessHolders, DocumentBlock, ErrorNotice, FileView, ItemPropertiesBlock, Loading, RouterLink, TimeAgo],
  // The gate's release and withdrawal at the place the view of its decision offers them (R-SIG-070, R-UI-223).
  providers: [{ provide: GATE_ACT, useFactory: gateActSlot }],
  template: `
    <quader-file-view
      [item]="item()"
      [format]="format()"
      [disabled]="disabled()"
      [detailsHint]="detailsHint()"
      (detailsChange)="detailsOpen.set($event)"
      (changed)="changed.emit()"
    >
      <ng-container ngProjectAs="[fileDetails]">
        <!-- The file's properties, the same block in every format (R-STOR-020, Q-UI-1840); a virtual repository holds only what it
             generates, which carries none, and a system repository only what Quader writes. -->
        @if (properties()) {
          <quader-item-properties [repository]="item().repository" [path]="item().path" [shown]="detailsOpen()" />
        }
        <h3 i18n="@@files.stats.heading">Downloads</h3>
        @if (statsFailure(); as f) {
          <quader-error-notice [error]="f" (retry)="statsFailure.retry()" />
        } @else if (valueOf(stats); as s) {
          <dl class="facts">
            <dt i18n="@@files.stats.downloads">Downloads</dt>
            <dd>{{ s.downloads }}</dd>
            @if (s.lastDownloadAt; as at) {
              <dt i18n="@@files.stats.last">Last download</dt>
              <dd><quader-time-ago [at]="at" /></dd>
            }
            <!-- Told to who manages the file (R-STOR-015); no row for anyone else, nor where the downloader is not known. -->
            @if (s.lastDownloader; as by) {
              <dt i18n="@@files.stats.by">Last downloader</dt>
              <dd translate="no" [attr.title]="by">{{ person(by) }}</dd>
            }
          </dl>
          <p class="hint" i18n="@@files.stats.hint">Counts reach the database within a minute of a download.</p>
        } @else if (detailsOpen()) {
          <quader-loading i18n="@@files.details.loading">Loading the file's details.</quader-loading>
        }
        <!-- Who holds which permission on the file, from the effective read (R-UI-010, R-API-034, Q-UI-1904), for the reader it admits:
             \`policies:read\`, or \`manage\` on the file. Each row's Explain, the trace, for a reader who may explain another principal. -->
        @if (effectiveShown()) {
          <h3 i18n="@@files.effective.heading">Effective permissions</h3>
          <quader-access-holders [question]="holdersQuestion()" [visible]="detailsOpen()" [explainable]="explainable()" />
        }
        @if (explain(); as e) {
          <!-- Who may use the file, and why: the explainer of the admin area, asked about this file (R-UI-028, Q-UI-1814). -->
          <h3 i18n="@@files.access.heading">Access</h3>
          <p class="access">
            <span i18n="@@files.access.text">Who may read, change or delete this file, and why a person can or cannot.</span>
            <a class="btn btn-default" [routerLink]="e.commands" [queryParams]="e.queryParams" data-testid="file-explain" i18n="@@explain.access">Explain access</a>
          </p>
        }
        <h3 i18n="@@files.api.json">The file as the API describes it</h3>
        <quader-document-block [document]="item()" [copyLabel]="copyItem" />
        <h3 i18n="@@files.api.curl">The same request with curl</h3>
        <pre class="code-block" translate="no" tabindex="0">{{ curl() }}</pre>
        @if (downloadCurl()) {
          <h3 i18n="@@files.api.download">Download with curl</h3>
          <pre class="code-block" translate="no" tabindex="0">{{ downloadCurl() }}</pre>
        }
        <!-- The function keeps the token off curl's command line, as every command with a credential does (Q-GENERIC-9, Q-UI-1336). -->
        <p class="hint" i18n="@@files.api.function-hint">
          <code>quader_curl</code> is the function of Set up client of a generic repository and of the manual's Personal access tokens: it
          hands curl the token from <code>QUADER_TOKEN</code> on standard input, so no process list shows it.
        </p>
      </ng-container>
    </quader-file-view>
  `,
  // The headings of Details as the view's own, and the API's view of a file and its curl requests wrap instead of scrolling sideways:
  // a long address is one word.
  styles: `
    h3 {
      margin-block: var(--quader-space-4) var(--quader-space-2);
    }
    pre.code-block {
      white-space: pre-wrap;
      overflow-wrap: anywhere;
    }
    .access {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--quader-space-2) var(--quader-space-3);
      margin: 0;
    }
  `,
})
export class RepositoryFile {
  private readonly files = inject(FilesApi);
  private readonly session = inject(SessionStore);
  protected readonly valueOf = valueOf;

  /** The file, as the items API describes it (R-STOR-016). */
  readonly item = input.required<Item>();
  /** The repository's format: Debian's sentence and the kinds a file without a signature names (R-SIG-009), a generic sibling. */
  readonly format = input('generic');
  /** The repository is disabled: the file has no address, no download and no download with curl (Q-UI-965). */
  readonly disabled = input(false);
  /** The repository is virtual: its files are the ones it generates, without properties (Q-STOR-626). */
  readonly virtual = input(false);
  /** A release was granted or withdrawn in the section Signatures: the page reads the file again for its fact and its Download. */
  readonly changed = output<void>();

  /**
   * The block Properties stands in Details (Q-UI-1840): not for a file a virtual repository generates (Q-STOR-626), and not for a file of
   * a system repository, which Quader writes for its own work and which carries no key a person sets (R-REPO-070, R-REPO-075).
   */
  protected readonly properties = computed(() => !this.virtual() && !isSystemRepositoryName(this.item().repository));
  protected readonly detailsHint = computed(() =>
    this.properties()
      ? $localize`:@@files.details-hint:Every checksum, the properties, the downloads, and the file as the API describes it.`
      : $localize`:@@files.details-hint-no-properties:Every checksum, the downloads, and the file as the API describes it.`,
  );
  protected readonly detailsOpen = signal(false);
  /**
   * **Explain access** in Details (R-UI-028, Q-UI-1814): the explainer asked about this file's repository and path, for a reader who may
   * explain (`policies:read` and `identities:read`); it opens with who holds which permission on the file, a person to explain chosen there.
   */
  protected readonly explain = computed(() =>
    mayExplain(this.session) ? explainRoute({ repository: this.item().repository, path: this.item().path, action: 'read' }) : null,
  );
  protected readonly name = computed(() => nameOf(this.item().path));
  /** The download statistics, read once Details is open. */
  protected readonly stats = resource({
    params: () => (this.detailsOpen() ? { repo: this.item().repository, path: this.item().path } : undefined),
    loader: ({ params }) => this.files.stats(params.repo, params.path),
  });
  protected readonly statsFailure = failureOf(this.stats);
  /**
   * \`manage\` on the file, asked once Details is open by a reader without \`policies:read\` (R-AUTHZ-023, cached by the session): the
   * effective read admits either (R-AUTHZ-024). A failed check offers nothing, as a refusal does.
   */
  private readonly manages = resource({
    params: () =>
      this.detailsOpen() && !this.session.has('policies:read') ? { repository: this.item().repository, path: this.item().path } : undefined,
    loader: async ({ params }) => (await this.session.check([{ ...params, action: 'manage' }]))[0] ?? false,
  });
  /** **Effective permissions** stand in Details for the reader the effective read admits (Q-UI-1904). */
  protected readonly effectiveShown = computed(() => this.session.has('policies:read') || (valueOf(this.manages) ?? false));
  // The same question while the file is read again in place: a new answer of the item is no new read of who holds it.
  protected readonly holdersQuestion = computed<HoldersQuestion>(() => ({ repository: this.item().repository, path: this.item().path, label: this.item().label }), {
    equal: (a, b) => a.repository === b.repository && a.path === b.path && a.label === b.label,
  });
  /** A row's **Explain** names another principal: for a reader who may ask about one (Q-AUTHZ-401). */
  protected readonly explainable = computed(() => mayExplain(this.session));
  protected readonly copyItem = $localize`:@@files.api.copy-json:Copy the description`;
  /**
   * Who last downloaded the file, named as the other pages name a person (`priya`), never in a principal's syntax (`user:priya`); the
   * reference is the title (Q-UI-1004).
   */
  protected readonly person = personName;
  /** The item's request with the function `quader_curl`, which hands curl the token on standard input (Q-GENERIC-9, Q-UI-1336). */
  protected readonly curl = computed(() => `quader_curl --fail ${shellQuote(this.item().itemUrl)}`);
  /** A file of a system repository: its downloads answer 404, so there is no download with curl (Q-UI-898). */
  private readonly system = systemClosed(() => this.item().repository);
  /** The download with curl; none for a file of a system repository, which answers it 404 (Q-UI-898). */
  protected readonly downloadCurl = computed(() => {
    const url = this.item().downloadUrl;
    // A generic file's download commands are the panel of Download, the server's for every client (R-GENERIC-017).
    if (this.format() === 'generic') return '';
    return url && !this.system() && !this.disabled()
      ? `quader_curl --fail --location --output ${shellQuote(savedName(this.name()))} ${shellQuote(url)}`
      : '';
  });
}
