import { ChangeDetectionStrategy, Component, DestroyRef, computed, inject, input, resource, signal } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { ClientCertificate, ClientCertificatesApi } from '../../api/client-certificates-api';
import { ApiError } from '../../api/problem';
import { Notifier } from '../../core/notifier';
import { SessionStore } from '../../core/session-store';
import { TextField } from '../../shared/access/fields';
import { Confirm } from '../../shared/confirm-dialog';
import { ErrorNotice } from '../../shared/error-notice';
import { ErrorSummary, SummaryItem, fieldMessage } from '../../shared/field-errors';
import { asApiError, failureOf, valueOf } from '../../shared/paged-resource';
import { TimePipe } from '../../shared/time-pipe';
import { HasUnsavedChanges } from '../../shared/unsaved-guard';
import { Busy } from '../../shared/ui/busy';
import { HashDetails, HashFact, fingerprintFact, fingerprintsOf } from '../../shared/ui/hash-details';
import { Loading } from '../../shared/ui/loading';
import { PageHeader } from '../../shared/ui/page-header';
import { certificateDaysLeft, certificateValidity } from './client-certificates-page';
import { AgentForms, AgentMark, lacks, openWhen } from '../../shared/agent-fill';
import { agentFill, lineList, text } from '../../shared/agent-fill-map';

const NAME = /^[a-z0-9][a-z0-9._-]{0,63}$/;
/** The bound of an upload (R-API-017's key material, 64 KiB), counted as the server counts it: bytes of UTF-8. */
const MAX_PEM_BYTES = 64 * 1024;
/** A host pattern in the spelling of a remote's extraHosts: letters, digits, '.', '-', '_' and the wildcards * and ?, no port. */
const HOST = /^[a-z0-9*?._-]{1,253}$/;
/** The most hosts of one certificate (Q-REPO-593). */
const MAX_HOSTS = 20;

type Field = 'name' | 'hosts' | 'pem';
const FIELDS: readonly Field[] = ['name', 'hosts', 'pem'];

/** The host patterns of the field: one per line, trimmed, in lower case, without blank lines, each once. */
export function hostsOf(text: string): string[] {
  return [
    ...new Set(
      text
        .split('\n')
        .map((l) => l.trim().toLowerCase())
        .filter((l) => l !== ''),
    ),
  ];
}

/**
 * A page of Settings › Client certificates (repositories-and-proxy.md R-REPO-034, Q-UI-2102, Q-UI-2112). **New client certificate**: a
 * name, the hosts it may be presented to, one per line, and the PEM bundle, pasted or read from a file, of the certificate chain, the leaf
 * first, and its unencrypted private key, which Quader seals at once and never shows again. A stored certificate: its subject (its
 * fingerprint behind the button beside it, with a copy action, R-UI-283), its issuer, its hosts, its validity, marked when it has ended or
 * ends within 14 days, and the remote repositories that name it.
 * There is no edit: a renewed certificate is stored under a new name and chosen in the repositories. **Delete** asks first; a
 * certificate a remote repository names is refused with the repositories named (`409 certificate_in_use`), shown whole.
 */
@Component({
  selector: 'quader-client-certificates-editor',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [AgentMark, Busy, ErrorNotice, ErrorSummary, HashDetails, Loading, PageHeader, RouterLink, TextField, TimePipe],
  template: `
    <quader-page-header [heading]="title()" [name]="!creating()">
      @if (!creating() && canWrite() && certificate()) {
        <ng-container actions>
          <button class="btn btn-danger" type="button" data-testid="clientcert-delete" [disabled]="busy()" [quaderBusy]="busy()" (click)="remove()" i18n="@@clientcert.delete">
            Delete
          </button>
        </ng-container>
      }
    </quader-page-header>
    @if (creating()) {
      <form data-agent-form="createClientCertificate" class="clientcert-editor" (submit)="save($event)" novalidate>
        <quader-error-summary [items]="summary()" [error]="saveFailure()" />
        @if (saveFailure(); as f) {
          @if (f.refusedFields.size === 0) {
            <quader-error-notice [error]="f" />
          }
        }
        <fieldset class="plain" [disabled]="!canWrite()">
          <div id="clientcert-name">
            <quader-text-field
              [label]="nameLabel"
              [hint]="nameHint"
              width="name"
              name="name"
              [required]="true"
              [value]="name_()"
              (valueChange)="name_.set($event)"
              [error]="ownProblem('name')" [refusal]="saveFailure()" pointer="/name"
            />
            <quader-agent-mark [on]="marks.has('name')" />
          </div>
          <div id="clientcert-hosts">
            <quader-text-field
              [label]="hostsLabel"
              [hint]="hostsHint"
              [help]="hostsHelp"
              type="textarea"
              width="name"
              [grow]="true"
              [minRows]="2"
              name="hosts"
              [required]="true"
              [value]="hosts()"
              (valueChange)="hosts.set($event)"
              [error]="ownProblem('hosts')" [refusal]="saveFailure()" pointer="/hosts"
            />
            <quader-agent-mark [on]="marks.has('hosts')" />
          </div>
          <div id="clientcert-pem">
            <quader-text-field
              [label]="pemLabel"
              [hint]="pemHint"
              [help]="pemHelp"
              type="textarea"
              [keyBlock]="true"
              width="full"
              [grow]="true"
              [minRows]="8"
              name="pem"
              [required]="true"
              [value]="pem()"
              (valueChange)="pem.set($event)"
              [error]="ownProblem('pem')" [refusal]="saveFailure()" pointer="/pem"
            />
            <label class="btn btn-default file-pick">
              <input class="visually-hidden" type="file" accept=".pem,.crt,.cer,.key,text/plain" data-testid="clientcert-file" (change)="readFile($event)" />
              <span i18n="@@clientcert.file">Read from a file</span>
            </label>
          </div>
        </fieldset>
        @if (canWrite()) {
          <div class="form-actions">
            <button class="btn btn-confirm" type="submit" data-testid="clientcert-save" [disabled]="busy()" [quaderBusy]="busy()" i18n="@@clientcert.create">
              Store client certificate
            </button>
            <a class="btn btn-tertiary" routerLink="/admin/settings/client-certificates" i18n="@@clientcert.cancel">Cancel</a>
          </div>
        }
      </form>
    } @else if (loadFailure(); as f) {
      <quader-error-notice [error]="f" (retry)="loadFailure.retry()" />
    } @else if (certificate(); as c) {
      @if (actFailure(); as f) {
        <quader-error-notice [error]="f" />
      }
      <dl class="facts" data-testid="clientcert-facts">
        <dt i18n="@@clientcert.fact.subject">Subject</dt>
        <dd class="digest"><span translate="no">{{ c.subject }}</span><quader-hash-details [hashes]="hashes(c)" [label]="hashesLabel(c)" /></dd>
        <dt i18n="@@clientcert.fact.issuer">Issuer</dt>
        <dd translate="no">{{ c.issuer }}</dd>
        <dt i18n="@@clientcert.fact.hosts">Presented to</dt>
        <dd data-testid="clientcert-hosts">
          <ul class="plain hosts">
            @for (h of c.hosts; track h) {
              <li translate="no">{{ h }}</li>
            }
          </ul>
        </dd>
        <dt i18n="@@clientcert.fact.from">Valid from</dt>
        <dd><time [attr.datetime]="c.notBefore">{{ c.notBefore | time }}</time></dd>
        <dt i18n="@@clientcert.fact.until">Valid until</dt>
        <dd data-testid="clientcert-validity">
          <time [attr.datetime]="c.notAfter">{{ c.notAfter | time }}</time>
          @switch (validity(c)) {
            @case ('expired') {
              &ngsp;<span class="badge bad"
                ><span class="material-icons" aria-hidden="true">error</span><ng-container i18n="@@clientcerts.expired">expired</ng-container></span
              >
            }
            @case ('soon') {
              &ngsp;<span class="badge warn"
                ><span class="material-icons" aria-hidden="true">schedule</span
                ><ng-container i18n="@@clientcerts.expires-in">{daysLeft(c), plural, =1 {expires in 1&nbsp;day} other {expires in {{ daysLeft(c) }}&nbsp;days}}</ng-container></span
              >
            }
          }
        </dd>
      </dl>
      <section class="editor-section" aria-labelledby="clientcert-used-by">
        <h2 class="section-legend" id="clientcert-used-by" i18n="@@clientcert.used-by">Used by</h2>
        @if (c.repositories.length === 0) {
          <p class="hint" i18n="@@clientcert.used-by.none">No remote repository names this certificate.</p>
        } @else {
          <ul class="plain used-by" data-testid="clientcert-used-by">
            @for (r of c.repositories; track r) {
              <li><a [routerLink]="repositoryLink(r)" translate="no">{{ r }}</a></li>
            }
          </ul>
        }
      </section>
    } @else {
      <quader-loading size="page" i18n="@@clientcert.loading">Loading the client certificate.</quader-loading>
    }
  `,
  styles: `
    .clientcert-editor {
      max-inline-size: var(--quader-settings-measure);
    }
    fieldset.plain {
      margin: 0;
      padding: 0;
      border: 0;
      min-inline-size: 0;
    }
    .file-pick {
      margin-block-start: var(--quader-space-2);
    }
    .facts {
      display: grid;
      grid-template-columns: max-content minmax(0, 1fr);
      gap: var(--quader-space-2) var(--quader-space-4);
      margin: 0;
      max-inline-size: var(--quader-settings-measure);
    }
    .facts dt {
      color: var(--quader-text-muted);
    }
    .facts dd {
      margin: 0;
      min-inline-size: 0;
      overflow-wrap: anywhere;
    }
    .digest {
      display: flex;
      align-items: flex-start;
      gap: var(--quader-space-2);
    }
    .editor-section {
      margin: var(--quader-space-5) 0;
    }
    .section-legend {
      margin-block-end: var(--quader-space-2);
      font-size: 1rem;
      font-weight: 600;
    }
    ul.used-by,
    ul.hosts {
      margin: 0;
      padding: 0;
      list-style: none;
    }
    .form-actions {
      display: flex;
      flex-wrap: wrap;
      gap: var(--quader-space-2);
      margin-block-start: var(--quader-space-5);
    }
    @media (max-width: 40rem) {
      .facts {
        grid-template-columns: minmax(0, 1fr);
        gap: 0 0;
      }
      .facts dd {
        margin-block-end: var(--quader-space-2);
      }
    }
  `,
})
export class ClientCertificatesEditor implements HasUnsavedChanges {
  private readonly api = inject(ClientCertificatesApi);
  private readonly session = inject(SessionStore);
  private readonly router = inject(Router);
  private readonly notifier = inject(Notifier);
  private readonly confirm = inject(Confirm);
  private readonly now = signal(Date.now());

  /** Route parameter: the certificate's name; absent for a new certificate. */
  readonly name = input<string | undefined>();

  protected readonly creating = computed(() => this.name() === undefined);
  protected readonly canWrite = computed(() => this.session.has('settings:write'));
  protected readonly title = computed(() => this.name() ?? $localize`:@@clientcert.new-title:New client certificate`);

  /** There is no read of one certificate: the list is read and the name looked up in it. */
  protected readonly load = resource({
    params: () => this.name(),
    loader: async ({ params }) => {
      const c = (await this.api.list()).find((x) => x.name === params);
      if (!c) throw new ApiError(404, { code: 'not_found', detail: $localize`:@@clientcert.not-found:The client certificate does not exist.` }, null);
      return c;
    },
  });
  protected readonly loadFailure = failureOf(this.load);
  protected readonly certificate = computed(() => valueOf(this.load));

  protected readonly name_ = signal('');
  protected readonly hosts = signal('');
  protected readonly pem = signal('');
  protected readonly busy = signal(false);
  protected readonly tried = signal(false);
  protected readonly saveFailure = signal<ApiError | null>(null);
  protected readonly actFailure = signal<ApiError | null>(null);

  protected readonly nameLabel = $localize`:@@clientcert.name:Name`;
  protected readonly nameHint = $localize`:@@clientcert.name-hint:Lower-case letters, digits, dots, hyphens and underscores, at most 64.`;
  protected readonly hostsLabel = $localize`:@@clientcert.hosts:Hosts`;
  protected readonly hostsHint = $localize`:@@clientcert.hosts-hint:One host or pattern per line, such as registry.partner.example or *.partner.example.`;
  protected readonly hostsHelp = $localize`:@@clientcert.hosts-help:Quader presents the certificate only to these hosts. A remote repository whose upstream is another host cannot use it. To add a host later, store the certificate again under a new name.`;
  protected readonly pemLabel = $localize`:@@clientcert.pem:Certificate and private key`;
  protected readonly pemHint = $localize`:@@clientcert.pem-hint:PEM text: the certificate first, then its intermediate certificates, and its private key without a password.`;
  protected readonly pemHelp = $localize`:@@clientcert.pem-help:Quader encrypts the private key when it stores it and never shows it again. Remove a password from the key before, for example with openssl pkey.`;

  /**
   * The new certificate's name and hosts take the assistant's fill (R-AGENT-011, R-AGENT-014); the certificate with its private key
   * is the user's to paste or read from a file. Which page it is is known once the route's name is bound; the marks go with the save.
   */
  protected readonly marks = agentFill(
    () => (this.creating() ? 'createClientCertificate' : null),
    {
      name: text(this.name_),
      hosts: lineList(
        () => this.hosts(),
        (t) => this.hosts.set(t),
        (t) => hostsOf(t),
      ),
    },
    {
      values: () => ({ name: this.name_().trim(), hosts: hostsOf(this.hosts()) }),
      closed: () => (this.canWrite() ? null : lacks('settings:write')),
      missing: (member) =>
        member === 'pem' ? 'The certificate holds its private key, which the assistant never sets: the user pastes it or reads it from a file.' : null,
    },
  );

  constructor() {
    // A stored certificate's page offers its Delete to the assistant as its button does.
    inject(AgentForms).registerOpener(
      'deleteClientCertificate',
      openWhen(
        () => this.remove(),
        () => (this.creating() ? 'A certificate that is not stored yet has nothing to delete.' : this.canWrite() ? null : lacks('settings:write')),
      ),
      inject(DestroyRef),
    );
  }

  /** The draft's own problems, shown once a save was tried. */
  private readonly ownProblems = computed(() => {
    if (!this.tried()) return new Map<Field, string>();
    const out = new Map<Field, string>();
    if (!NAME.test(this.name_().trim())) {
      out.set('name', $localize`:@@clientcert.problem.name:Enter a name of lower-case letters, digits, dots, hyphens and underscores, at most 64.`);
    }
    const hosts = hostsOf(this.hosts());
    const bad = hosts.find((h) => !HOST.test(h));
    if (hosts.length === 0) out.set('hosts', $localize`:@@clientcert.problem.hosts:Enter at least one host the certificate is for.`);
    else if (bad !== undefined) out.set('hosts', $localize`:@@clientcert.problem.host:${bad}:host: is no host name: letters, digits, dots, hyphens, underscores and * or ? only, without port or path.`);
    else if (hosts.length > MAX_HOSTS) out.set('hosts', $localize`:@@clientcert.problem.hosts-many:At most 20\u00a0hosts.`);
    const pem = this.pem().trim();
    if (pem === '') out.set('pem', $localize`:@@clientcert.problem.pem:Paste the certificate and its private key, or read them from a file.`);
    else if (new TextEncoder().encode(pem).length > MAX_PEM_BYTES) out.set('pem', $localize`:@@clientcert.problem.pem-size:At most 64\u00a0KiB.`);
    return out;
  });
  /** The server's field problems by field, the first of each. */
  private readonly serverProblems = computed(() => {
    const out = new Map<Field, { readonly message: string; readonly pointer: string }>();
    for (const [pointer, problem] of this.saveFailure()?.fieldErrors ?? []) {
      const field: Field = pointer.startsWith('/name') ? 'name' : pointer.startsWith('/hosts') ? 'hosts' : 'pem';
      if (!out.has(field)) out.set(field, { message: fieldMessage(problem), pointer });
    }
    return out;
  });
  private readonly labels: Record<Field, string> = { name: this.nameLabel, hosts: this.hostsLabel, pem: this.pemLabel };
  /** A line of the answer carries its pointer: a change at the field settles the refusal, and the line leaves (Q-UI-2558). */
  protected readonly summary = computed<readonly SummaryItem[]>(() =>
    FIELDS.flatMap((f) => {
      const own = this.ownProblems().get(f);
      const server = this.serverProblems().get(f);
      if (own) return [{ label: this.labels[f], message: own, targetId: `clientcert-${f}` }];
      return server ? [{ label: this.labels[f], message: server.message, targetId: `clientcert-${f}`, pointer: server.pointer }] : [];
    }),
  );

  /** The form's own problem of a field, once a save was tried; its shared field shows the answer's at its pointer before it (Q-UI-2562). */
  protected ownProblem(field: Field): string | null {
    return this.ownProblems().get(field) ?? null;
  }

  protected validity(c: ClientCertificate): 'expired' | 'soon' | 'ok' {
    return certificateValidity(c, this.now());
  }

  protected daysLeft(c: ClientCertificate): number {
    return certificateDaysLeft(c, this.now());
  }

  /** The leaf's fingerprint, whole, behind the button beside its subject (R-UI-283). */
  protected hashes(c: ClientCertificate): readonly HashFact[] {
    return [fingerprintFact(c.fingerprint, $localize`:@@clientcert.fact.fingerprint:Fingerprint (SHA-256)`)];
  }

  protected hashesLabel(c: ClientCertificate): string {
    return fingerprintsOf(c.name);
  }

  protected repositoryLink(r: string): string[] {
    const slash = r.indexOf('/');
    return ['/projects', r.slice(0, slash), 'repositories', r.slice(slash + 1), 'settings'];
  }

  /** A file's text joins what the field holds, so a certificate and a key of two files make one bundle. */
  protected async readFile(event: Event): Promise<void> {
    const el = event.target as HTMLInputElement;
    const file = el.files?.[0];
    if (!file) return;
    const text = await file.text();
    const held = this.pem().trim();
    this.pem.set(held === '' ? text : `${held}\n${text}`);
    el.value = '';
  }

  hasUnsavedChanges(): boolean {
    return this.creating() && this.canWrite() && !this.busy() && (this.name_() !== '' || this.hosts() !== '' || this.pem() !== '');
  }

  protected async save(event: Event): Promise<void> {
    event.preventDefault();
    this.tried.set(true);
    if (this.ownProblems().size > 0 || this.busy()) return;
    this.busy.set(true);
    this.saveFailure.set(null);
    try {
      const saved = await this.api.create({ name: this.name_().trim(), hosts: hostsOf(this.hosts()), pem: { value: this.pem().trim() } });
      this.name_.set('');
      this.hosts.set('');
      this.pem.set('');
      this.marks.clear();
      this.tried.set(false);
      this.notifier.status($localize`:@@clientcert.saved:Client certificate ${saved.name}:name: stored.`);
      await this.router.navigate(['/admin/settings/client-certificates']);
    } catch (e) {
      this.saveFailure.set(asApiError(e));
    } finally {
      this.busy.set(false);
    }
  }

  protected async remove(): Promise<void> {
    const name = this.name();
    if (name === undefined) return;
    const ok = await this.confirm.ask({
      agentForm: 'deleteClientCertificate',
      title: $localize`:@@clientcert.delete.title:Delete the client certificate ${name}:name:?`,
      lines: [$localize`:@@clientcert.delete.text:Its private key is removed for good. Store it again to use it once more.`],
      confirmLabel: $localize`:@@clientcert.delete.action:Delete client certificate`,
    });
    if (!ok) return;
    this.busy.set(true);
    this.actFailure.set(null);
    try {
      await this.api.remove(name);
      this.notifier.status($localize`:@@clientcert.deleted:Client certificate ${name}:name: deleted.`);
      await this.router.navigate(['/admin/settings/client-certificates']);
    } catch (e) {
      this.actFailure.set(asApiError(e));
    } finally {
      this.busy.set(false);
    }
  }
}
