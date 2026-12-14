import { NgTemplateOutlet } from '@angular/common';
import { Listbox, Option } from '@angular/aria/listbox';
import { Component, computed, input, model, output, signal } from '@angular/core';
import { FormatDescriptor, Repository, RepositorySummary } from '../../api/repositories-api';
import { upstreamKeyOf } from '../../core/upstream-project';
import { FormatIconView } from '../../shared/format-icon';
import { placeholderSentence, privateMemberSentence, stateBadge } from '../upstream/upstream-words';
import { WellKnownCandidate, memberState } from './well-known-members';

/** A member's class as the picker names it: a virtual repository of the same format is a member as well (R-REPO-018). */
export type MemberClass = 'local' | 'remote' | 'virtual' | 'unknown';

/** The virtual repository whose members are picked: its project, its key (null while it is created), its format. */
export interface MemberOwner {
  readonly project: string;
  readonly key: string | null;
  readonly format: string;
  /** It takes members of every format: its format's protocol is the files path (Q-UI-2010). */
  readonly everyFormat: boolean;
}

/**
 * The virtual repositories that contain `key`, directly or through other virtual repositories, from the member lists of the project's
 * virtual repositories (R-REPO-018): none of them may become its member, since it would close a cycle.
 */
export function containingVirtuals(key: string | null, virtuals: readonly Repository[]): ReadonlySet<string> {
  const out = new Set<string>();
  if (key === null) return out;
  const parents = new Map<string, string[]>();
  for (const v of virtuals) {
    for (const m of v.virtual?.members ?? []) parents.set(m, [...(parents.get(m) ?? []), v.key]);
  }
  const queue = [key];
  while (queue.length > 0) {
    for (const p of parents.get(queue.shift()!) ?? []) {
      if (!out.has(p) && p !== key) {
        out.add(p);
        queue.push(p);
      }
    }
  }
  return out;
}

/**
 * The repositories a virtual repository may list (R-REPO-017, R-REPO-018, Q-UI-2101): of its own project (Q-REPO-212), of its format
 * (of every format where it takes every format, a virtual one still of its own), not itself, not being deleted, and no virtual
 * repository in `containing`.
 */
export function memberCandidates(
  all: readonly RepositorySummary[],
  owner: MemberOwner,
  containing: ReadonlySet<string>,
): readonly RepositorySummary[] {
  return all.filter(
    (s) =>
      s.project === owner.project &&
      (s.class === 'virtual' ? s.format === owner.format && !containing.has(s.key) : owner.everyFormat || s.format === owner.format) &&
      s.key !== owner.key &&
      s.lifecycle !== 'deleting',
  );
}

/**
 * The member picker of a virtual repository (R-UI-022, R-UI-081, Q-UI-210): two listboxes of `@angular/aria`, the repositories
 * that can be added and the members in resolution order, with Add, Remove, Move up, Move down and Move to top (a pointer or the
 * keyboard, no drag needed: WCAG 2.5.7; Alt with the arrow keys or Home does the same on the member list). Every change is
 * announced in a live region ("npm-remote moved to position 2 of 3"). The creation form's group **Members** and the settings
 * page's section **Members** use it; each screen keeps the deployment target and the save.
 *
 * `pool` is every repository that may be a member (`memberCandidates`: project, format, class, lifecycle and no virtual repository
 * that contains this one); what is not a member yet is offered. A refusal of the server at `/virtual/members/<i>` is shown on that member (`errorAt`).
 *
 * `wellKnown` is the format's well-known repositories of the project `upstream` (R-UI-189, Q-UI-832): a listbox of its own under
 * the project's repositories, **Upstream registries**, each by its display name and `upstream/<key>`, with its state where it is
 * not active; a retired one is not offered. A member that is not active keeps its place in the member list with its state's
 * badge and one sentence (Q-UI-833); an active private one says that the virtual repository's readers do not read through it.
 *
 * `formats` is the catalog where the virtual repository takes members of every format (a format whose protocol is the files path, the
 * generic format, Q-UI-2010): every repository is marked by its format's icon and name beside its class, and one search field above
 * the available repositories narrows them by key or format. Null for a virtual repository of one format, whose list is that format's.
 */
@Component({
  selector: 'quader-member-picker',
  imports: [FormatIconView, Listbox, NgTemplateOutlet, Option],
  host: { '(keydown)': 'onMemberKey($event)' },
  template: `
    <div class="lists">
      <div class="list">
        <h3 [id]="ids.available" i18n="@@virtual.available">Available repositories</h3>
        @if (formats()) {
          <div class="filter">
            <input
              class="text-input"
              type="search"
              autocomplete="off"
              spellcheck="false"
              data-testid="vm-filter"
              i18n-aria-label="@@virtual.filter"
              aria-label="Filter repositories by key or format"
              i18n-placeholder="@@virtual.filter-placeholder"
              placeholder="Filter by key or format"
              [value]="query()"
              (input)="query.set($any($event.target).value)"
            />
            <span class="material-icons" aria-hidden="true">search</span>
          </div>
        }
        <div
          ngListbox
          class="listbox"
          [multi]="true"
          selectionMode="explicit"
          [attr.aria-labelledby]="ids.available"
          [value]="pickedAvailable()"
          (valueChange)="pickedAvailable.set($event)"
          data-testid="vm-available"
        >
          @for (s of available(); track s.key) {
            <div ngOption class="option" [value]="s.key" [label]="s.key">
              <span class="member-key" translate="no">{{ s.key }}</span>&ngsp;
              <ng-container *ngTemplateOutlet="tag; context: { $implicit: s.key }" />
            </div>
          }
        </div>
        @if (available().length === 0) {
          @if (query().trim() !== '') {
            <p class="hint" i18n="@@virtual.available-filtered">No repository matches the filter.</p>
          } @else if (formats()) {
            <p class="hint" i18n="@@virtual.available-empty-any">No other repository of this project is left to add.</p>
          } @else {
            <p class="hint" i18n="@@virtual.available-empty">No other repository of this project and format is left to add.</p>
          }
        }
        @if (availableWellKnown().length > 0) {
          <h3 [id]="ids.wellKnown" class="group-heading" i18n="@@wellknown.picker.heading">Upstream registries</h3>
          <div
            ngListbox
            class="listbox"
            [multi]="true"
            selectionMode="explicit"
            [attr.aria-labelledby]="ids.wellKnown"
            [value]="pickedWellKnown()"
            (valueChange)="pickedWellKnown.set($event)"
            data-testid="vm-upstream"
          >
            @for (c of availableWellKnown(); track c.name) {
              <div ngOption class="option" [value]="c.name" [label]="c.name">
                <span class="member-key">
                  <span translate="no">{{ c.displayName }}</span>
                  <span class="secondary" translate="no">{{ c.name }}</span>
                </span>
                @if (formats() && c.format; as f) {
                  <span class="class-tag"><quader-format-icon [format]="f" /><span translate="no">{{ formatName(f) }}</span></span>
                }
                @if (c.state; as state) {
                  <span class="badge warn"><span class="material-icons" aria-hidden="true">warning</span>{{ badge(state) }}</span>
                }
              </div>
            }
          </div>
        }
      </div>

      <div class="buttons" role="group" [attr.aria-labelledby]="ids.actions">
        <h3 [id]="ids.actions" class="visually-hidden" i18n="@@virtual.actions">Change the members</h3>
        <button class="btn btn-default" type="button" [disabled]="!canWrite() || (pickedAvailable().length === 0 && pickedWellKnown().length === 0)" (click)="add()" i18n="@@virtual.add">Add</button>
        <button class="btn btn-default" type="button" [disabled]="!canWrite() || selectedIndex() < 0" (click)="remove()" i18n="@@virtual.remove">Remove</button>
        <button class="btn btn-default" type="button" [disabled]="!canMoveUp()" (click)="moveUp()" i18n="@@virtual.move-up">Move up</button>
        <button class="btn btn-default" type="button" [disabled]="!canMoveDown()" (click)="moveDown()" i18n="@@virtual.move-down">Move down</button>
        <button class="btn btn-default" type="button" [disabled]="!canMoveUp()" (click)="moveToTop()" i18n="@@virtual.move-top">Move to top</button>
      </div>

      <div class="list">
        <h3 [id]="ids.members" i18n="@@virtual.selected">Members in resolution order</h3>
        <div
          ngListbox
          class="listbox"
          selectionMode="explicit"
          [attr.aria-labelledby]="ids.members"
          [attr.aria-describedby]="ids.keys"
          [value]="pickedMember()"
          (valueChange)="pickedMember.set($event)"
          data-testid="vm-members"
        >
          @for (key of members(); track key; let i = $index) {
            <div ngOption class="option" [value]="key" [label]="key" [attr.aria-invalid]="errorAt()(i) ? 'true' : null">
              <span class="position">{{ i + 1 }}.</span>&ngsp;
              <span class="member-key" translate="no">{{ key }}</span>&ngsp;
              <ng-container *ngTemplateOutlet="tag; context: { $implicit: key }" />
              <!-- A placeholder keeps its place: its state and why the virtual repository skips it (Q-UI-833). -->
              @if (stateOf(key); as state) {
                <span class="member-note" data-testid="vm-placeholder">
                  <span class="badge warn"><span class="material-icons" aria-hidden="true">warning</span>{{ badge(state) }}</span>
                  <span class="note-text">{{ sentence(state) }}</span>
                </span>
              } @else if (privateWellKnown(key)) {
                <span class="member-note"><span class="note-text">{{ privateSentence }}</span></span>
              }
              @if (errorAt()(i); as message) {
                <span class="field-error" role="alert" data-testid="vm-member-error">{{ message }}</span>
              }
            </div>
          }
        </div>
        @if (members().length === 0) {
          <p class="hint">{{ emptyText() }}</p>
        }
        <p [id]="ids.keys" class="hint" i18n="@@virtual.keys-hint">
          Alt with the arrow up or down key moves the selected member, Alt with Home moves it to the top.
        </p>
      </div>
    </div>

    <p class="visually-hidden" role="status" aria-live="polite" data-testid="vm-live">{{ announcement() }}</p>

    <!-- A repository's class, and where it takes every format, its format's icon and name before it (Q-UI-2010). -->
    <ng-template #tag let-key>
      <span class="class-tag">
        @if (formats() && formatOf(key); as f) {
          <quader-format-icon [format]="f" /><span translate="no">{{ formatName(f) }}</span><span aria-hidden="true">·</span>
        }
        {{ classText(key) }}
      </span>
    </ng-template>
  `,
  styles: `
    /* The lists grow the page and scroll nothing of their own (R-UI-215, Q-UI-2020). */
    :host {
      display: block;
      container-type: inline-size;
    }
    h3 {
      margin-block: 0 var(--quader-space-1);
      font: var(--quader-type-title-small);
    }
    /* Narrow: the available repositories, the buttons in a row, the members, one under the other. */
    .lists {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-4);
    }
    .list {
      min-inline-size: 0;
    }
    .listbox {
      min-block-size: 8rem;
      border: 1px solid var(--quader-border);
      border-radius: var(--quader-radius-m);
    }
    /* One row per repository: the position, the key that wraps in its own column, the class; an error under them. */
    .option {
      display: grid;
      grid-template-columns: auto minmax(0, 1fr) auto;
      align-items: baseline;
      column-gap: var(--quader-space-2);
      padding: var(--quader-space-1) var(--quader-space-3);
      cursor: pointer;
    }
    .option > :first-child:not(.position) {
      grid-column: 1 / 3;
    }
    .option[aria-selected='true'] {
      background: var(--quader-btn-tertiary-bg-hover);
      font-weight: 600;
    }
    .option:focus-visible,
    .option[data-active='true'] {
      outline: 2px solid var(--quader-focus-ring, currentColor);
      outline-offset: -2px;
    }
    .member-key {
      overflow-wrap: anywhere;
    }
    .position {
      min-inline-size: 2ch;
      color: var(--quader-text-muted);
    }
    .class-tag {
      display: inline-flex;
      align-items: center;
      gap: var(--quader-space-1);
      color: var(--quader-text-muted);
      font: var(--quader-type-body-small);
      white-space: nowrap;
    }
    .filter {
      position: relative;
      margin-block-end: var(--quader-space-2);

      .text-input {
        inline-size: 100%;
        padding-inline-start: 2rem;
      }
      .material-icons {
        position: absolute;
        inset-block-start: 50%;
        inset-inline-start: var(--quader-space-2);
        transform: translateY(-50%);
        color: var(--quader-text-muted);
        font-size: 1.25rem;
        pointer-events: none;
      }
    }
    .buttons {
      display: flex;
      flex-wrap: wrap;
      gap: var(--quader-space-2);
    }
    /* Wide: the two lists side by side, the buttons between them stick at the top of the view while a long list scrolls past. */
    @container (min-width: 40rem) {
      .lists {
        flex-direction: row;
        align-items: flex-start;
      }
      .list {
        flex: 1 1 0;
      }
      .buttons {
        flex-direction: column;
        flex-wrap: nowrap;
        position: sticky;
        inset-block-start: var(--quader-space-4);
      }
    }
    .group-heading {
      margin-block-start: var(--quader-space-4);
    }
    .secondary {
      display: block;
      color: var(--quader-text-muted);
      font: var(--quader-type-body-small);
      font-weight: 400;
    }
    /* The state's badge and its sentence under the member's key, in the key's column. */
    .member-note {
      grid-column: 2 / -1;
      display: flex;
      flex-wrap: wrap;
      align-items: flex-start;
      gap: var(--quader-space-1) var(--quader-space-2);
      font-weight: 400;
    }
    .note-text {
      color: var(--quader-text-muted);
      font: var(--quader-type-body-small);
    }
    .field-error {
      grid-column: 1 / -1;
      color: var(--quader-status-bad);
      font: var(--quader-type-body-small);
    }
    .hint {
      margin-block: var(--quader-space-1) 0;
    }
  `,
})
export class MemberPicker {
  /** Every repository that may be a member; those that are not members yet are offered. */
  readonly pool = input.required<readonly RepositorySummary[]>();
  /** The format's well-known repositories of the project `upstream`; null while they are being read (R-UI-189). */
  readonly wellKnown = input<readonly WellKnownCandidate[] | null>(null);
  /** The members in resolution order. */
  readonly members = model.required<readonly string[]>();
  readonly canWrite = input(true);
  /** The error text of the member at an index, from a refusal of the server. */
  readonly errorAt = input<(index: number) => string | null>(() => null);
  /** What the member list says while it is empty. */
  readonly emptyText = input($localize`:@@virtual.selected-empty:The repository has no member. Every request for a package answers not found.`);
  /** The catalog, where the virtual repository takes members of every format (Q-UI-2010); null for one of a single format. */
  readonly formats = input<readonly FormatDescriptor[] | null>(null);
  /** What the screen adds to the announcement of a removal (the deployment target it clears), asked before the member goes. */
  readonly removalNote = input<(key: string) => string>(() => '');
  /** A member was removed; the screen clears what named it. */
  readonly removed = output<string>();
  /** Members were added; the screen may preset what follows from them (the creation form's deployment target, Q-UI-347). */
  readonly added = output<readonly string[]>();

  private static next = 1;
  protected readonly ids = (() => {
    const n = MemberPicker.next++;
    return {
      available: `mp-${n}-available`,
      actions: `mp-${n}-actions`,
      members: `mp-${n}-members`,
      wellKnown: `mp-${n}-upstream`,
      keys: `mp-${n}-keys`,
    };
  })();

  /** The listbox values: the options that are selected, one list each. */
  protected readonly pickedAvailable = signal<string[]>([]);
  protected readonly pickedMember = signal<string[]>([]);
  protected readonly pickedWellKnown = signal<string[]>([]);
  /** The text of the live region. */
  protected readonly announcement = signal('');

  private readonly byKey = computed(() => new Map(this.pool().map((s) => [s.key, s] as const)));

  /** The search field's text, which narrows the available repositories by key or format name (Q-UI-2010). */
  protected readonly query = signal('');

  protected readonly available = computed<readonly RepositorySummary[]>(() => {
    const taken = new Set(this.members());
    const q = this.query().trim().toLowerCase();
    return this.pool()
      .filter((s) => !taken.has(s.key))
      .filter((s) => q === '' || s.key.toLowerCase().includes(q) || this.formatName(s.format).toLowerCase().includes(q))
      .sort((a, b) => a.key.localeCompare(b.key));
  });

  /** The well-known repositories that are not members yet and still offered, in catalog order (Q-UI-832). */
  protected readonly availableWellKnown = computed<readonly WellKnownCandidate[]>(() => {
    const taken = new Set(this.members());
    const q = this.query().trim().toLowerCase();
    return (this.wellKnown() ?? []).filter(
      (c) =>
        c.state !== 'retired' &&
        !taken.has(c.name) &&
        (q === '' || [c.name, c.displayName, this.formatName(c.format ?? '')].some((t) => t.toLowerCase().includes(q))),
    );
  });

  /** The format of a repository the picker knows: a key of the pool, or a well-known repository. */
  formatOf(key: string): string | null {
    return this.byKey().get(key)?.format ?? (this.wellKnown() ?? []).find((c) => c.name === key)?.format ?? null;
  }

  /** A format's name as the catalog gives it (R-UI-272); its key where the catalog does not know it. */
  protected formatName(format: string): string {
    return (this.formats() ?? []).find((f) => f.name === format)?.displayName ?? format;
  }

  protected readonly badge = stateBadge;
  protected readonly sentence = placeholderSentence;
  protected readonly privateSentence = privateMemberSentence();

  /** The state of a member that is not active, a placeholder (R-UI-189); null for every other member. */
  stateOf(key: string): ReturnType<typeof memberState> {
    return memberState(key, this.wellKnown());
  }

  /** An active well-known member whose level is private: its readers do not read through it (R-UI-189). */
  protected privateWellKnown(key: string): boolean {
    if (upstreamKeyOf(key) === null) return false;
    const c = (this.wellKnown() ?? []).find((x) => x.name === key);
    return c !== undefined && c.state === null && c.level === 'private';
  }

  protected readonly selectedIndex = computed(() => {
    const picked = this.pickedMember()[0];
    return picked === undefined ? -1 : this.members().indexOf(picked);
  });
  protected readonly canMoveUp = computed(() => this.canWrite() && this.selectedIndex() > 0);
  protected readonly canMoveDown = computed(
    () => this.canWrite() && this.selectedIndex() >= 0 && this.selectedIndex() < this.members().length - 1,
  );

  classOf(key: string): MemberClass {
    // A well-known repository is a remote (R-REPO-066).
    if (upstreamKeyOf(key) !== null) return 'remote';
    const c = this.byKey().get(key)?.class;
    return c === 'local' || c === 'remote' || c === 'virtual' ? c : 'unknown';
  }

  protected classText(key: string): string {
    return memberClassText(this.classOf(key));
  }

  /** Says something in the live region (a discard of the screen). */
  announce(text: string): void {
    this.pickedMember.set([]);
    this.announcement.set(text);
  }

  protected add(): void {
    const keys = [
      ...this.available()
        .map((s) => s.key)
        .filter((k) => this.pickedAvailable().includes(k)),
      ...this.availableWellKnown()
        .map((c) => c.name)
        .filter((k) => this.pickedWellKnown().includes(k)),
    ];
    if (!this.canWrite() || keys.length === 0) return;
    this.members.update((m) => [...m, ...keys]);
    this.pickedAvailable.set([]);
    this.pickedWellKnown.set([]);
    const last = keys[keys.length - 1]!;
    this.pickedMember.set([last]);
    const total = this.members().length;
    this.announcement.set(
      keys.length === 1
        ? $localize`:@@virtual.announce.added:${last}:key: added at position ${total}:position: of ${total}:total:`
        : $localize`:@@virtual.announce.added-many:${keys.length}:count:\u00a0repositories added, ${total}:total:\u00a0members in all`,
    );
    this.added.emit(keys);
  }

  protected remove(): void {
    const at = this.selectedIndex();
    if (!this.canWrite() || at < 0) return;
    const key = this.members()[at]!;
    const note = this.removalNote()(key);
    this.members.update((m) => m.filter((k) => k !== key));
    this.pickedMember.set([]);
    const left = this.members().length;
    const text =
      left === 1
        ? $localize`:@@virtual.announce.removed-one:${key}:key: removed, 1\u00a0member left`
        : $localize`:@@virtual.announce.removed:${key}:key: removed, ${left}:total:\u00a0members left`;
    this.announcement.set(note ? `${text} ${note}` : text);
    this.removed.emit(key);
  }

  protected moveUp(): void {
    this.moveTo(this.selectedIndex() - 1);
  }

  protected moveDown(): void {
    this.moveTo(this.selectedIndex() + 1);
  }

  protected moveToTop(): void {
    this.moveTo(0);
  }

  private moveTo(target: number): void {
    const from = this.selectedIndex();
    if (!this.canWrite() || from < 0 || target < 0 || target >= this.members().length || target === from) return;
    const next = [...this.members()];
    const [key] = next.splice(from, 1);
    next.splice(target, 0, key!);
    this.members.set(next);
    const position = target + 1;
    const total = next.length;
    this.announcement.set($localize`:@@virtual.announce.moved:${key!}:key: moved to position ${position}:position: of ${total}:total:`);
  }

  /** Alt with ArrowUp, ArrowDown or Home on the member list does what the buttons do. */
  protected onMemberKey(event: KeyboardEvent): void {
    if (!event.altKey || !(event.target as Element | null)?.closest('[data-testid="vm-members"]')) return;
    const actions: Record<string, () => void> = {
      ArrowUp: () => this.moveUp(),
      ArrowDown: () => this.moveDown(),
      Home: () => this.moveToTop(),
    };
    const action = actions[event.key];
    if (!action) return;
    event.preventDefault();
    action();
  }
}

/** A member's class in words; nothing for a class the picker does not know. */
export function memberClassText(c: MemberClass): string {
  switch (c) {
    case 'local':
      return $localize`:@@virtual.class.local:Local`;
    case 'remote':
      return $localize`:@@virtual.class.remote:Remote`;
    case 'virtual':
      return $localize`:@@virtual.class.virtual:Virtual`;
    default:
      return '';
  }
}
