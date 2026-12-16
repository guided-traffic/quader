import { Component, DestroyRef, computed, effect, inject, signal, untracked } from '@angular/core';
import { AgentForms, rowConfirmation } from '../../shared/agent-fill';
import { ApiError } from '../../api/problem';
import { CreateOllamaKeyRequest, OllamaApi, OllamaKey } from '../../api/ollama-api';
import { LIVE_IDLE_MS, live } from '../../core/live-refresh';
import { Notifier } from '../../core/notifier';
import { OllamaKeysOffer } from '../../core/ollama-keys-offer';
import { Confirm } from '../../shared/confirm-dialog';
import { DraftStore } from '../../shared/drafts';
import { ErrorNotice } from '../../shared/error-notice';
import { PagedResource, asApiError } from '../../shared/paged-resource';
import { TokenDraft, TokenForm, TokenFormRequest } from '../../shared/access/token-form';
import { expiresSoon, scopeSummary } from '../../shared/access/token-table';
import { Checkbox } from '../../shared/ui/checkbox';
import { DataTable, TableColumn } from '../../shared/ui/data-table';
import { HashDetails, HashFact, fingerprintFact, fingerprintsOf } from '../../shared/ui/hash-details';
import { Loading } from '../../shared/ui/loading';
import { PageHeader } from '../../shared/ui/page-header';
import { TimeAgo } from '../../shared/ui/time-ago';

/** The request of `POST /api/v1/ollama-keys` from the form's: the key, the description, the lifetime and the scope (R-UI-284). */
export function ollamaKeyRequest(r: TokenFormRequest): CreateOllamaKeyRequest {
  return {
    publicKey: r.publicKey ?? '',
    description: r.description,
    ...(r.ttlSeconds !== undefined ? { ttlSeconds: r.ttlSeconds } : {}),
    ...(r.expiresAt !== undefined ? { expiresAt: r.expiresAt } : {}),
    ...(r.scope !== undefined ? { scope: r.scope } : {}),
  };
}

/**
 * The details of a key behind its button (R-UI-283): the fingerprint `ssh-keygen -lf` prints and the line as registered, each whole with
 * its copy action. Neither is a column: a key is named by what its owner wrote.
 */
export function ollamaKeyFacts(k: Pick<OllamaKey, 'fingerprint' | 'publicKey'>): readonly HashFact[] {
  return [
    fingerprintFact(k.fingerprint),
    { label: $localize`:@@ollama-key.public-key:Public key`, value: k.publicKey, copyLabel: $localize`:@@ollama-key.copy-public-key:Copy public key` },
  ];
}

/**
 * The user's Ollama keys (api-and-ui.md R-UI-284, identity-and-authentication.md R-AUTH-049): the public keys of the Ollama servers that
 * pull and push as the user. The header's **Add Ollama key** opens the form above the list, as **Create token** does on the personal
 * tokens' page: the key, the description its comment fills, the lifetime and the scope of a token. After **Add** the key stands in the
 * list; nothing is shown once, as nothing of it is secret. A row names the key by its description; its fingerprint and its line are
 * details behind the button at its end.
 */
@Component({
  selector: 'quader-profile-ollama-keys',
  imports: [Checkbox, DataTable, ErrorNotice, HashDetails, Loading, PageHeader, TimeAgo, TokenForm],
  template: `
    <quader-page-header [heading]="heading" [description]="intro">
      @if (!formOpen()) {
        <button actions class="btn btn-confirm" type="button" (click)="openForm()" i18n="@@ollama-key.add">Add Ollama key</button>
      }
    </quader-page-header>

    <div class="toolbar">
      <quader-checkbox [checked]="showAll()" (checkedChange)="showAll.set($event)">
        <ng-container i18n="@@ollama-key.show-all">Show revoked and expired keys</ng-container>
      </quader-checkbox>
    </div>

    @if (formOpen()) {
      <section class="card" aria-labelledby="ollama-key-form-heading">
        <h2 id="ollama-key-form-heading" i18n="@@ollama-key.add">Add Ollama key</h2>
        @if (formNotice(); as e) {
          <quader-error-notice [error]="e" />
        }
        <quader-token-form
          mode="ollama"
          tokenType="olk"
          [submitLabel]="addLabel"
          [busy]="busy()"
          [failure]="formError()"
          [restore]="restored()"
          (submitted)="add($event)"
          (draft)="lastDraft = $event"
          (cancelled)="closeForm()"
        />
      </section>
    }

    @if (actionError(); as e) {
      <quader-error-notice [error]="e" />
    }
    @if (list.error(); as e) {
      <quader-error-notice [error]="e" (retry)="list.reload()" />
    }
    @if (list.loaded()) {
      <quader-data-table
        [caption]="heading"
        [columns]="columns"
        [empty]="list.items().length === 0"
        [emptyText]="emptyText()"
        [hasMore]="list.hasMore()"
        [loading]="list.loading()"
        loadingText="Loading the Ollama keys."
        i18n-loadingText="@@ollama-key.loading"
        (more)="list.more()"
        data-testid="ollama-keys"
      >
        @for (k of list.items(); track k.id) {
          <tr>
            <th scope="row" class="wrap-name">
              <span translate="no">{{ k.description }}</span
              ><quader-hash-details [hashes]="facts(k)" [label]="fingerprintsOf(k.description)" />
              @if (k.comment !== '' && k.comment !== k.description) {
                <span class="secondary block" translate="no">{{ k.comment }}</span>
              }
            </th>
            <td>{{ summary(k) }}</td>
            <td>
              @if (k.expiresAt; as at) {
                <quader-time-ago [at]="at" absolute="title" />
                @if (soon(k)) {
                  <br /><span class="badge warn"
                    ><span class="material-icons" aria-hidden="true">schedule</span
                    ><ng-container i18n="@@token-table.soon">Expires soon</ng-container></span
                  >
                }
              } @else {
                <span class="no-time" i18n="@@token-table.never">Never</span>
              }
            </td>
            <td>
              @if (k.lastUsedAt; as at) {
                <quader-time-ago [at]="at" absolute="title" />
              } @else {
                <span class="muted no-time" i18n="@@token-table.not-used">Not used yet</span>
              }
            </td>
            <td class="actions">
              @switch (k.state) {
                @case ('active') {
                  <button class="btn btn-tertiary" type="button" (click)="revoke(k)">
                    <ng-container i18n="@@token-table.revoke">Revoke</ng-container>
                    <span class="visually-hidden"> {{ k.description }}</span>
                  </button>
                }
                @case ('expired') {
                  <span class="warn"><span class="material-icons" aria-hidden="true">history</span> <ng-container i18n="@@token-table.state.expired">Expired</ng-container></span>
                }
                @default {
                  <span class="bad"><span class="material-icons" aria-hidden="true">block</span> <ng-container i18n="@@token-table.state.revoked">Revoked</ng-container></span>
                }
              }
            </td>
          </tr>
        }
      </quader-data-table>
    } @else if (list.loading() && !list.error()) {
      <quader-loading size="page" i18n="@@ollama-key.loading">Loading the Ollama keys.</quader-loading>
    }
  `,
  styleUrl: '../../shared/access/access.scss',
})
export class ProfileOllamaKeys {
  private readonly api = inject(OllamaApi);
  private readonly confirmer = inject(Confirm);
  private readonly notifier = inject(Notifier);
  private readonly drafts = inject(DraftStore);
  private readonly offer = inject(OllamaKeysOffer);

  protected readonly heading = $localize`:@@ollama-key.heading:Ollama keys`;
  protected readonly intro = $localize`:@@ollama-key.intro:Ollama signs in to a registry with its server's key, which a private repository and every push need.`;
  protected readonly addLabel = $localize`:@@ollama-key.add-submit:Add`;
  protected readonly list = new PagedResource<OllamaKey>((k) => k.id);
  protected readonly showAll = signal(false);
  protected readonly formOpen = signal(false);
  protected readonly busy = signal(false);
  protected readonly formError = signal<ApiError | null>(null);
  /** A refusal the form shows at its field (a key another user holds, 409) is not repeated above the form. */
  protected readonly formNotice = computed(() => {
    const e = this.formError();
    return e && e.status !== 409 && e.fieldErrors.get('/publicKey') === undefined ? e : null;
  });
  protected readonly actionError = signal<ApiError | null>(null);
  protected readonly restored = signal<TokenDraft | null>(null);
  protected lastDraft: TokenDraft | null = null;

  protected readonly emptyText = computed(() =>
    this.showAll()
      ? $localize`:@@ollama-key.empty:No Ollama keys yet.`
      : $localize`:@@ollama-key.empty-active:No active Ollama keys. Revoked and expired ones are shown with the switch above.`,
  );
  protected readonly columns: readonly TableColumn[] = [
    { id: 'key', label: $localize`:@@ollama-key.col.key:Key`, width: '10rem' },
    { id: 'scope', label: $localize`:@@token-table.scope:Scope`, width: '9rem' },
    { id: 'expires', label: $localize`:@@token-table.expires:Expires` },
    { id: 'lastUsed', label: $localize`:@@token-table.last-used:Last used` },
    { id: 'actions', label: $localize`:@@token-table.actions:Actions`, hideLabel: true },
  ];
  protected readonly facts = ollamaKeyFacts;
  protected readonly fingerprintsOf = fingerprintsOf;

  private readonly now = computed(() => {
    this.list.items();
    return Date.now();
  });

  constructor() {
    inject(AgentForms).registerOpener('revokeOllamaKey', () => rowConfirmation('key'), inject(DestroyRef));
    effect(() => {
      this.showAll();
      untracked(() => void this.reload());
    });
    // A key's last use and its expiry move without its owner: the keys are read again every minute in place (R-UI-213).
    live({ reload: () => this.list.refresh(), every: () => LIVE_IDLE_MS });
    // A draft kept across re-authentication (R-UI-042) reopens the form: recent authentication applies (R-AUTH-049).
    untracked(() => {
      const draft = this.drafts.take<TokenDraft>();
      if (draft) {
        this.restored.set(draft);
        this.openForm();
        this.notifier.status($localize`:@@ollama-key.draft-restored:Your entries were restored. Add the key again.`);
      }
    });
  }

  private reload(): Promise<void> {
    return this.list.start(this.api.keys(this.showAll() ? 'all' : 'active'));
  }

  protected openForm(): void {
    this.formError.set(null);
    this.formOpen.set(true);
  }

  protected closeForm(): void {
    this.formOpen.set(false);
    this.restored.set(null);
  }

  protected summary(k: OllamaKey): string {
    return scopeSummary(k.scope);
  }

  protected soon(k: OllamaKey): boolean {
    return expiresSoon(k, this.now());
  }

  protected async add(request: TokenFormRequest): Promise<void> {
    this.busy.set(true);
    this.formError.set(null);
    try {
      await this.api.createKey(ollamaKeyRequest(request));
      this.closeForm();
      this.notifier.status($localize`:@@ollama-key.added:Ollama key added.`);
      void this.offer.reload();
      await this.reload();
    } catch (e) {
      const error = asApiError(e);
      this.formError.set(error);
      if (error.code === 'reauthentication_required' && this.lastDraft) this.drafts.keep(this.lastDraft);
    } finally {
      this.busy.set(false);
    }
  }

  protected async revoke(k: OllamaKey): Promise<void> {
    const description = k.description;
    const answer = await this.confirmer.ask({
      agentForm: 'revokeOllamaKey',
      title: $localize`:@@ollama-key.revoke-title:Revoke this Ollama key?`,
      lines: [
        $localize`:@@ollama-key.revoke-text:The Ollama server of “${description}:description:” can no longer pull or push as you. This cannot be undone; the key can be added again.`,
      ],
      confirmLabel: $localize`:@@tokens.revoke-confirm:Revoke`,
    });
    if (answer === null) return;
    this.actionError.set(null);
    try {
      await this.api.revokeKey(k.id);
      this.notifier.status($localize`:@@ollama-key.revoked:Ollama key revoked.`);
      await this.reload();
    } catch (e) {
      this.actionError.set(asApiError(e));
    }
  }
}
