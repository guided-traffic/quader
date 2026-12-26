import {
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  ElementRef,
  computed,
  effect,
  inject,
  input,
  output,
  signal,
  untracked,
  viewChild,
} from '@angular/core';
import { SearchApi, SuggestionKind } from '../../api/search-api';
import { ActiveOption, heldEnter, optionDomId } from '../../shared/ui/active-option';
import { QuaderAvatar } from '../../shared/ui/avatar';
import { Loading } from '../../shared/ui/loading';
import { SHORT_SEARCH_MAX, SearchText, SearchTextHint, characters, holdsText } from '../../shared/ui/search-text';
import { localAdministratorName } from '../../shared/access/local-administrator';
import { addressOf } from './audit-address';

/** The filters the search sets: who acted, with which token, from which address or network (R-UI-037). */
export type SearchKind = 'actor' | 'token' | 'address';

/** One thing the search names: a match it offers, and once chosen the chip beside the field. */
export interface SearchChoice {
  readonly kind: SearchKind;
  /** The filter's value: an actor's name or ID, a token's ID, an address or a network. */
  readonly value: string;
  /** What the row and the chip say first: a person's name, a token's description, the address. */
  readonly label: string;
  /** The line under it: the username, the token's hint and owner, the kind of the match. */
  readonly under: string;
  /** A person's avatar: the seed of the generated one and the uploaded picture. */
  readonly avatar?: { readonly seed: string; readonly url: string | null } | null;
  /** The icon where there is no avatar. */
  readonly icon?: string;
  /** The match is only like the text typed: Enter alone does not take it (Q-API-7500). */
  readonly similar?: boolean;
}

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
/** How long the field waits after the last key before it asks the server. */
export const AUDIT_SEARCH_DEBOUNCE_MS = 250;
/** The matches the server is asked for per kind. */
const PER_KIND = 5;

let nextId = 1;

/**
 * The audit log's search beside its **Filters** (api-and-ui.md R-UI-037, the owner's word of 2026-12-04): one field in which a reader
 * names who acted, with which token, or from which address, each in one step.
 *
 * - **A person or a service account**: typing lists the matching people with their avatar, name and username, and the service accounts
 *   (`GET /api/v1/search/suggestions`, the rule of R-UI-150: nobody types a principal's reference); the last match is always the actor
 *   by the name typed, for a CI identity, a system actor or a person that is gone.
 * - **A token**: the matching personal and service-account tokens, by description, hint, owner or a value pasted whole, each with its
 *   hint and owner; a UUID typed is a token's ID or an actor's.
 * - **An address or a network**: an IPv4 or IPv6 address or a network in CIDR notation is recognised as typed and offered alone; the
 *   server matches it with `<<=`.
 *
 * A choice becomes a chip in the field; one chip per kind, a second choice of a kind replaces the first; the chips and the drawer's
 * filters combine (AND). A combobox with a listbox (the ARIA pattern), as the principal field's: the focus stays in the input, the arrows
 * move the active match, Enter takes it, Escape closes the list and then empties the text, Backspace on an empty text removes the last
 * chip. A late answer of an older text is dropped.
 */
@Component({
  selector: 'quader-audit-search',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [Loading, QuaderAvatar, SearchText, SearchTextHint],
  host: { class: 'audit-search', role: 'search', '[attr.aria-label]': 'label' },
  template: `
    <div #anchor class="anchor">
      <div class="box text-input" (mousedown)="focusInput($event)">
        <span class="material-icons lead" aria-hidden="true">search</span>
        @if (chips().length > 0) {
          <ul class="chips" [attr.aria-label]="chipsLabel">
            @for (c of chips(); track c.kind) {
              <li class="chip" [attr.data-kind]="c.kind">
                <span class="mark" aria-hidden="true">
                  @if (c.avatar; as a) {
                    <quader-avatar class="chip-avatar" [seed]="a.seed" [imageUrl]="a.url" />
                  } @else {
                    <span class="material-icons">{{ c.icon ?? iconOf(c.kind) }}</span>
                  }
                </span>
                <span class="chip-text" [attr.title]="c.label + ' · ' + c.under"
                  ><span class="visually-hidden">{{ kindWord(c.kind) }}:&ngsp;</span><span class="chip-name" translate="no">{{ c.label }}</span></span
                >
                <button type="button" class="chip-remove" [attr.aria-label]="removeLabel(c)" (click)="remove(c)">
                  <span class="material-icons" aria-hidden="true">close</span>
                </button>
              </li>
            }
          </ul>
        }
        <input
          #field
          #bound="quaderSearchText"
          class="bare"
          type="text"
          role="combobox"
          autocomplete="off"
          spellcheck="false"
          aria-autocomplete="list"
          [id]="inputId"
          [attr.aria-label]="label"
          [attr.placeholder]="chips().length === 0 ? placeholder : null"
          [attr.aria-expanded]="open()"
          [attr.aria-controls]="listId"
          [attr.aria-activedescendant]="activeId()"
          [quaderSearchText]="text()"
          [value]="text()"
          (input)="onInput($any($event.target).value)"
          (keydown)="onKeydown($event)"
          (focus)="onFocus()"
          (blur)="onBlur()"
        />
      </div>
      @if (open()) {
        <!-- The pointer keeps the focus in the input (mousedown), so a click reaches its row; a row is never focused. -->
        <div class="popup" (mousedown)="$event.preventDefault()">
          <quader-search-text-hint [of]="bound" />
          <div role="listbox" class="list" [id]="listId" [attr.aria-label]="listLabel" [attr.aria-busy]="phase() === 'searching' ? 'true' : null">
            @for (m of matches(); track key(m); let i = $index) {
              <div
                role="option"
                class="option"
                [id]="optionId(m)"
                [class.active]="active.index() === i"
                [attr.aria-selected]="active.index() === i"
                tabindex="-1"
                (click)="pick(m)"
                (keydown.enter)="pick(m)"
                (mousemove)="active.pointer(i, $event)"
              >
                <span class="mark picture" aria-hidden="true">
                  @if (m.avatar; as a) {
                    <quader-avatar class="option-avatar" [seed]="a.seed" [imageUrl]="a.url" />
                  } @else {
                    <span class="material-icons">{{ m.icon ?? iconOf(m.kind) }}</span>
                  }
                </span>
                <span class="who">
                  <span class="primary" translate="no" [attr.title]="m.label">{{ m.label }}</span>
                  <span class="secondary" [attr.title]="m.under">{{ m.under }}</span>
                </span>
              </div>
            }
          </div>
          @if (state(); as s) {
            @if (phase() === 'searching') {
              <quader-loading class="state" [status]="false">{{ s.text }}</quader-loading>
            } @else {
              <p class="state" [class.failed]="s.failed">{{ s.text }}</p>
            }
          }
        </div>
      }
    </div>
    <p class="visually-hidden" role="status" aria-live="polite">{{ announcement() }}</p>
  `,
  styles: `
    :host {
      display: block;
      position: relative;
      /* As wide as a name, growing into the room the row leaves, so that its chips stay readable (up to 40 rem). */
      flex: 3 1 24rem;
      min-inline-size: 14rem;
      max-inline-size: 40rem;
    }
    /* Narrow, the field has a line of its own. */
    @container content (max-width: 36rem) {
      :host {
        flex-basis: 100%;
      }
    }
    .anchor {
      position: relative;
    }
    .box {
      position: relative;
      box-sizing: border-box;
      display: flex;
      /* The field grows to hold its chips on one line; where the row is too narrow (a phone), they wrap whole. */
      flex-wrap: wrap;
      align-items: center;
      gap: var(--quader-space-1);
      inline-size: 100%;
      min-block-size: 2rem;
      padding-block: 0.125rem;
      padding-inline-start: calc(var(--quader-space-2) + 1.125rem + var(--quader-space-2));
      cursor: text;
    }
    .box:focus-within {
      outline: var(--quader-focus-ring);
      outline-offset: 1px;
    }
    .lead {
      position: absolute;
      inset-inline-start: var(--quader-space-2);
      inset-block-start: calc((2rem - 1.125rem) / 2);
      color: var(--quader-text-muted);
      font-size: 1.125rem;
      pointer-events: none;
    }
    .bare {
      flex: 1 1 4rem;
      min-inline-size: 4rem;
      padding: 0;
      border: 0;
      background: transparent;
      color: inherit;
      font: inherit;
      outline: none;
    }
    .chips {
      display: contents;
      margin: 0;
      padding: 0;
      list-style: none;
    }
    .chip {
      flex: none;
      box-sizing: border-box;
      display: inline-flex;
      align-items: center;
      gap: var(--quader-space-1);
      max-inline-size: 100%;
      min-inline-size: 4rem;
      padding-inline: var(--quader-space-1);
      border-radius: var(--quader-pill-radius);
      background: var(--quader-badge-neutral-bg);
      box-shadow: inset 0 0 0 var(--quader-pill-outline) var(--quader-pill-border);
      color: var(--quader-badge-neutral-fg);
    }
    .chip-text {
      min-inline-size: 0;
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
    }
    .chip-remove {
      flex: none;
      display: inline-flex;
      padding: 0;
      border: 0;
      border-radius: 50%;
      background: transparent;
      color: inherit;
      cursor: pointer;
    }
    .chip-remove:focus-visible {
      outline: var(--quader-focus-ring);
    }
    .chip .material-icons {
      font-size: 1rem;
    }
    /* The mark stands on the neutral fill of its chip or row, so it takes that badge's icon tone: the muted text tone is for the page
       and was 1.4:1 on the dark scheme's grey chip (2026-12-15). */
    .mark {
      flex: none;
      display: inline-flex;
      align-items: center;
      justify-content: center;
      color: var(--quader-badge-neutral-icon);
    }
    .chip-avatar {
      inline-size: 1rem;
      block-size: 1rem;
      border-radius: 50%;
    }
    .popup {
      position: absolute;
      inset-block-start: calc(100% + var(--quader-space-1));
      inset-inline-start: 0;
      z-index: 900;
      box-sizing: border-box;
      inline-size: 100%;
      min-inline-size: min(22rem, 100%);
      margin: 0;
      padding: var(--quader-space-1);
      border: 1px solid var(--quader-menu-border);
      border-radius: var(--quader-radius-m);
      background: var(--quader-menu-bg);
      color: var(--quader-control-fg);
      box-shadow: var(--quader-elevation-2);
      font-size: 0.875rem;
    }
    .option {
      display: flex;
      align-items: center;
      gap: var(--quader-space-3);
      padding: var(--quader-space-1) var(--quader-space-2);
      border-radius: var(--quader-radius-s);
      cursor: pointer;
    }
    /* On the hover fill the second line takes the colour of the row: the muted grey is 4.41:1 there in the dark scheme of Warm. */
    .option:hover,
    .option.active {
      --quader-text-muted: var(--quader-control-fg);
      background: var(--quader-menu-hover);
    }
    .option.active {
      outline: var(--quader-focus-ring);
      outline-offset: -2px;
    }
    .option .mark {
      inline-size: 2rem;
      block-size: 2rem;
      border-radius: 50%;
      overflow: hidden;
      background: var(--quader-badge-neutral-bg);
      color: var(--quader-badge-neutral-fg);
    }
    .option .mark .material-icons {
      font-size: 1.25rem;
    }
    .option-avatar {
      inline-size: 2rem;
      block-size: 2rem;
    }
    .who {
      display: flex;
      flex-direction: column;
      min-inline-size: 0;
    }
    .primary,
    .secondary {
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
    }
    .secondary {
      color: var(--quader-text-muted);
      font: var(--quader-type-body-small);
    }
    quader-search-text-hint:not(:empty) {
      padding: var(--quader-space-2);
    }
    .state {
      margin: 0;
      padding: var(--quader-space-2);
      color: var(--quader-text-muted);
    }
    .state.failed {
      color: var(--quader-status-bad);
    }
  `,
})
export class AuditSearch {
  private readonly searchApi = inject(SearchApi);

  /** The chips: what the search has set, one per kind. */
  readonly chips = input<readonly SearchChoice[]>([]);
  /** The kinds of the server's matches the reader may ask for: people and service accounts (identities:read), tokens (tokens:read). */
  readonly kinds = input<readonly SuggestionKind[]>(['user', 'service_account', 'token']);
  readonly chosen = output<SearchChoice>();
  readonly removed = output<SearchKind>();

  private readonly input = viewChild<ElementRef<HTMLInputElement>>('field');
  protected readonly inputId = `quader-audit-search-${nextId++}`;
  protected readonly listId = `${this.inputId}-list`;
  protected readonly label = $localize`:@@audit.search.label:Search the log by person, token or address`;
  protected readonly placeholder = $localize`:@@audit.search.placeholder:Person, token, IP address or network`;
  protected readonly listLabel = $localize`:@@audit.search.list:Matches`;
  protected readonly chipsLabel = $localize`:@@audit.search.chips:Searched for`;
  protected readonly text = signal('');
  protected readonly open = signal(false);
  private readonly found = signal<readonly SearchChoice[]>([]);
  protected readonly phase = signal<'idle' | 'searching' | 'done' | 'failed'>('idle');
  private generation = 0;
  private abort: AbortController | null = null;

  /** What the text is before the server answers: an address or a network, or an ID, offered at once. */
  private readonly local = computed<readonly SearchChoice[] | null>(() => {
    const t = this.text().trim();
    const address = addressOf(t);
    if (address) {
      return [
        {
          kind: 'address',
          value: address.value,
          label: address.value,
          under: address.network
            ? $localize`:@@audit.search.network:Every address of this network`
            : $localize`:@@audit.search.address:IP address`,
          icon: address.network ? 'lan' : 'router',
        },
      ];
    }
    if (UUID.test(t)) {
      const id = t.toLowerCase();
      return [
        { kind: 'token', value: id, label: id, under: $localize`:@@audit.search.token-id:Token with this ID` },
        { kind: 'actor', value: id, label: id, under: $localize`:@@audit.search.actor-id:Actor with this ID`, icon: 'badge' },
      ];
    }
    return null;
  });

  protected readonly matches = computed<readonly SearchChoice[]>(() => {
    const local = this.local();
    if (local) return local;
    const t = this.text().trim();
    if (t.length < 2) return [];
    // The actor by the name typed: a CI identity, a system actor or a person that is gone, which no suggestion names.
    const byName: SearchChoice = {
      kind: 'actor',
      value: t,
      label: t,
      under: $localize`:@@audit.search.actor-name:Actor with exactly this name`,
      icon: 'person_search',
    };
    // A person or an account whose name is the text typed is offered with its face; the bare name is then not offered twice.
    const found = this.found();
    return found.some((m) => m.kind === 'actor' && m.value === t) ? found : [...found, byName];
  });
  protected readonly active = new ActiveOption(computed(() => this.matches().map((m) => this.key(m))));
  protected readonly activeId = computed(() => {
    const k = this.active.current();
    return this.open() && k !== null ? optionDomId(`${this.inputId}-option`, k) : null;
  });

  protected readonly state = computed<{ text: string; failed: boolean } | null>(() => {
    if (this.local()) return null;
    const phase = this.phase();
    if (phase === 'failed') return { text: $localize`:@@principal-field.failed:The search failed. Change the text to try again.`, failed: true };
    if (phase === 'searching') return { text: $localize`:@@principal-field.searching:Searching…`, failed: false };
    return null;
  });

  protected readonly announcement = computed(() => {
    if (!this.open()) return '';
    const n = this.matches().length;
    return n === 1 ? $localize`:@@principal-field.one-match:1\u00a0match.` : $localize`:@@principal-field.matches:${n}:count:\u00a0matches.`;
  });

  constructor() {
    inject(DestroyRef).onDestroy(() => this.abort?.abort());
    effect((onCleanup) => {
      const text = this.text().trim();
      const generation = ++this.generation;
      this.abort?.abort();
      this.abort = null;
      const local = untracked(() => this.local());
      if (text.length < 2 || local) {
        untracked(() => {
          this.found.set([]);
          this.phase.set('idle');
          this.open.set(!!local);
          this.active.clear();
        });
        return;
      }
      // Longer than the suggestions take (Q-UI-2626): the actor by exactly this name is offered, a CI identity's may be as long.
      const long = characters(text) > SHORT_SEARCH_MAX;
      untracked(() => {
        if (long) this.found.set([]);
        this.phase.set(long ? 'done' : 'searching');
        this.open.set(true);
      });
      if (long) return;
      const timer = setTimeout(() => void this.run(text, generation), AUDIT_SEARCH_DEBOUNCE_MS);
      onCleanup(() => clearTimeout(timer));
    });
  }

  protected key(m: SearchChoice): string {
    return `${m.kind}:${m.value}`;
  }

  protected optionId(m: SearchChoice): string {
    return optionDomId(`${this.inputId}-option`, this.key(m));
  }

  protected iconOf(kind: SearchKind): string {
    switch (kind) {
      case 'token':
        return 'key';
      case 'address':
        return 'router';
    }
    return 'person';
  }

  protected kindWord(kind: SearchKind): string {
    switch (kind) {
      case 'token':
        return $localize`:@@audit.search.kind.token:Token`;
      case 'address':
        return $localize`:@@audit.search.kind.address:Address`;
    }
    return $localize`:@@audit.col.actor:Actor`;
  }

  protected removeLabel(c: SearchChoice): string {
    return $localize`:@@audit.search.remove:Remove ${this.kindWord(c.kind)}:kind: ${c.label}:value:`;
  }

  protected focusInput(event: MouseEvent): void {
    // A press on the box's ground puts the caret in the input; a press on a chip's button is the button's.
    if (!(event.target as HTMLElement).closest('button')) {
      event.preventDefault();
      this.input()?.nativeElement.focus();
    }
  }

  protected onInput(value: string): void {
    this.text.set(value);
    this.active.clear();
  }

  protected onFocus(): void {
    if (this.matches().length > 0) this.open.set(true);
  }

  protected onBlur(): void {
    this.open.set(false);
    this.active.clear();
  }

  protected onKeydown(event: KeyboardEvent): void {
    switch (event.key) {
      case 'ArrowDown':
        event.preventDefault();
        if (this.matches().length > 0) this.open.set(true);
        this.active.next();
        return;
      case 'ArrowUp':
        if (!this.open()) return;
        event.preventDefault();
        this.active.previous();
        return;
      case 'Enter': {
        if (heldEnter(event)) {
          event.preventDefault();
          return;
        }
        // Enter takes the active match, or where none is active the first that holds the text: an address typed and Enter is its filter,
        // a name nobody has is the actor by that name, never somebody whose name is only like it.
        const matches = this.matches();
        const i = this.active.index();
        const match = !this.open() ? undefined : i < 0 ? matches.find((m) => !m.similar) : matches[i];
        if (match || this.text().trim() !== '') event.preventDefault();
        if (match && this.phase() !== 'searching') this.pick(match);
        return;
      }
      case 'Escape':
        if (this.open()) {
          event.preventDefault();
          event.stopPropagation();
          this.open.set(false);
          this.active.clear();
        } else if (this.text() !== '') {
          event.preventDefault();
          event.stopPropagation();
          this.text.set('');
        }
        return;
      case 'Backspace': {
        const last = this.chips().at(-1);
        if (this.text() === '' && last) this.removed.emit(last.kind);
        return;
      }
      case 'Tab':
        this.open.set(false);
        this.active.clear();
        return;
    }
  }

  protected pick(m: SearchChoice): void {
    this.chosen.emit(m);
    this.text.set('');
    this.open.set(false);
    this.active.clear();
  }

  protected remove(c: SearchChoice): void {
    this.removed.emit(c.kind);
    queueMicrotask(() => this.input()?.nativeElement.focus());
  }

  private async run(text: string, generation: number): Promise<void> {
    const abort = new AbortController();
    this.abort = abort;
    try {
      const kinds = this.kinds();
      const answer = kinds.length > 0 ? await this.searchApi.suggest({ q: text, kinds, limit: PER_KIND, signal: abort.signal }) : {};
      if (generation !== this.generation) return;
      const out: SearchChoice[] = [];
      for (const u of answer.users?.items ?? []) {
        if (u.disabled) continue;
        const name = u.origin === 'system' ? localAdministratorName() : u.displayName || u.username;
        out.push({ kind: 'actor', value: u.username, label: name, under: `@${u.username}`, avatar: { seed: u.id, url: u.avatarUrl }, similar: !holdsText(text, u.username, u.displayName) });
      }
      for (const c of answer.serviceAccounts?.items ?? []) {
        out.push({
          kind: 'actor',
          value: c.name,
          label: c.name,
          under: c.project
            ? $localize`:@@principal-field.kind-project-account:Service account of ${c.project}:project:`
            : $localize`:@@principal-field.kind-account:Service account`,
          icon: 'smart_toy',
          similar: !holdsText(text, c.name),
        });
      }
      for (const t of answer.tokens?.items ?? []) {
        const owner = t.technicalToken ? `${t.owner.name} / ${t.technicalToken}` : t.owner.name;
        const state = t.state === 'active' ? '' : ` · ${tokenStateWord(t.state)}`;
        // A token pasted whole begins with its hint.
        const similar = !text.startsWith(t.hint) && !holdsText(text, t.hint, t.description, t.owner.name, t.technicalToken);
        out.push({ kind: 'token', value: t.id, label: t.description || t.hint, under: `${t.hint} · ${owner}${state}`, similar });
      }
      this.found.set(out);
      this.phase.set('done');
    } catch {
      if (generation !== this.generation || abort.signal.aborted) return;
      this.found.set([]);
      this.phase.set('failed');
    }
  }
}

/** A token's state that is not active, in words. */
export function tokenStateWord(state: 'active' | 'expired' | 'revoked'): string {
  switch (state) {
    case 'expired':
      return $localize`:@@audit.search.token-expired:expired`;
    case 'revoked':
      return $localize`:@@audit.search.token-revoked:revoked`;
  }
  return $localize`:@@audit.search.token-active:active`;
}
