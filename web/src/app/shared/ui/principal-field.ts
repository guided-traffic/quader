import {
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  afterRenderEffect,
  ElementRef,
  computed,
  effect,
  inject,
  input,
  model,
  output,
  signal,
  untracked,
  viewChild,
} from '@angular/core';
import { announceEdit } from '../field-edit';
import { ProblemWords, standingFieldError } from '../field-errors';
import type { ApiError } from '../../api/problem';
import { CiApi } from '../../api/ci-api';
import { LimitsApi } from '../../api/limits-api';
import { ProjectsApi } from '../../api/projects-api';
import { SearchApi, SuggestionKind } from '../../api/search-api';
import { ActiveOption, heldEnter, optionDomId } from './active-option';
import { QuaderAvatar } from './avatar';
import { Help } from './help';
import { Loading } from './loading';
import { FormatCatalog, formatDisplayName } from '../../core/format-names';
import { ProjectContext } from '../../core/project-context';
import { FormatIconView } from '../format-icon';
import { ProjectMark } from './project-mark';
import { localAdministratorName } from '../access/local-administrator';
import { SHORT_SEARCH_MAX, SearchText, SearchTextHint, holdsText } from './search-text';
import { principalIcon, principalPrimary, principalSecondary } from './principal-words';

/**
 * The kinds of principal a field names. A technical token and a CI project are the two kinds of the download limits' rule dialog
 * (R-UI-179): no policy names them, so their matches come from the limits' own suggestions. A project is no principal, but it is chosen
 * the same way where one is named (a Bastion's projects, R-UI-240): its matches come from the admin area's suggestions of projects. A CI
 * mapping of the project (`ci:<issuer>/<project>/<mapping>`) owns names (R-AUTHZ-018): its matches are the project's mappings (Q-UI-1731).
 * A repository (`repository:<project>/<key>`) is chosen the same way in a filter: its matches are the suggestions of the repositories the
 * caller may read (Q-UI-43610).
 */
export type PrincipalKind = 'user' | 'group' | 'service_account' | 'technical_token' | 'ci_project' | 'project' | 'ci_mapping' | 'repository';

/** Where a field inside a project searches its people: the project's principal lookup, or the project's members (Q-UI-1731). */
export type PrincipalSource = 'lookup' | 'members';

/** The kinds the principal lookup of a project and the admin area's suggestions know. */
type DirectoryKind = 'user' | 'group' | 'service_account';

/** One principal the field offers or holds: what its row shows and the reference a write takes. */
export interface PrincipalChoice {
  /** `user:<name>`, `group:<name>` or `sa:<name>` (`sa:<project>/<name>` for a project's account). */
  readonly ref: string;
  /**
   * `other` is a reference the field holds but never offers: a CI identity a stored policy entry names (`ci:…`), which a CI
   * mapping's own policies grant instead (Q-UI-583). Its chip shows the reference and can be removed.
   */
  readonly kind: PrincipalKind | 'other';
  /** The username, the group's name, the service account's stored name or the project's key; the whole reference for `other`. */
  readonly name: string;
  readonly displayName?: string | null;
  /** The seed of a user's generated avatar. */
  readonly id?: string | null;
  readonly avatarUrl?: string | null;
  /** The project of a service account, null for an instance-wide one. */
  readonly project?: string | null;
  /** The second line of a technical token (its account), of a CI project (its issuer and ID) or of a repository (its format). */
  readonly detail?: string | null;
  /** The format of a repository, whose icon leads its match. */
  readonly format?: string | null;
  /** The name is only like the text searched for: Enter alone does not take it (Q-API-7500). */
  readonly similar?: boolean;
}

/** Debounce of the search while the person types. */
export const PRINCIPAL_DEBOUNCE_MS = 250;
/** The least number of characters both searches accept (Q-API-281, Q-AUTHZ-182). */
export const PRINCIPAL_MIN_CHARS = 2;
/** Matches the admin area's search asks for per kind (R-API-060 allows 10). */
const SUGGEST_LIMIT = 10;
/** Matches of repositories: as many as the list shows without a scrollbar of its own, inside a drawer that scrolls (R-UI-215). */
const REPOSITORY_LIMIT = 7;

/** The reference of a project's CI mapping, `ci:<issuer>/<project>/<mapping>`, as an owner names it (R-AUTHZ-018). */
export function ciMappingRef(issuer: string, project: string, mapping: string): string {
  return `ci:${issuer}/${project}/${mapping}`;
}

/**
 * A CI mapping from its reference, a project's (`ci:<issuer>/<project>/<mapping>`) or the system tier's (`ci:<issuer>/<mapping>`): the
 * mapping's name, its project and its issuer; null for any other CI identity.
 */
function ciMappingOf(ref: string): PrincipalChoice | null {
  const m = /^ci:([^/:]+)\/(?:([^/]+)\/)?([^/]+)$/.exec(ref);
  return m ? { ref, kind: 'ci_mapping', name: m[3]!, project: m[2] ?? null, detail: m[1]! } : null;
}

/**
 * The reference of a principal as the field holds it: kind and name parsed from `user:`, `group:` or `sa:`. `ci:` is a project's CI
 * mapping where the field names that kind (`ciMappings`), and a CI identity (`other`) everywhere else.
 */
export function choiceFromRef(ref: string, ciMappings = false): PrincipalChoice {
  if (ciMappings) {
    const mapping = ciMappingOf(ref);
    if (mapping) return mapping;
  }
  const at = ref.indexOf(':');
  const prefix = at < 0 ? '' : ref.slice(0, at);
  const name = at < 0 ? ref : ref.slice(at + 1);
  if (prefix === 'group') return { ref, kind: 'group', name };
  if (prefix === 'project' || prefix === 'repository') return { ref, kind: prefix, name };
  if (prefix === TECHNICAL_TOKEN_PREFIX) return { ref, kind: 'technical_token', name };
  if (prefix === CI_PROJECT_PREFIX) return { ref, kind: 'ci_project', name };
  if (prefix === 'sa') {
    const slash = name.indexOf('/');
    return { ref, kind: 'service_account', name, project: slash < 0 ? null : name.slice(0, slash) };
  }
  if (prefix === 'user') return { ref, kind: 'user', name };
  return { ref, kind: 'other', name: ref };
}

/** The field's own prefixes of the two kinds of the limits: no API reads them, the rule dialog turns them into its `who`. */
export const TECHNICAL_TOKEN_PREFIX = 'technical-token';
export const CI_PROJECT_PREFIX = 'ci-project';

/**
 * The reference of a user name, a group name or a service account name the API keeps without its kind; of a technical token its
 * ID, of a CI project `<issuer>:<project ID>`.
 */
export function refOf(kind: PrincipalKind, name: string): string {
  switch (kind) {
    case 'service_account':
      return `sa:${name}`;
    case 'technical_token':
      return `${TECHNICAL_TOKEN_PREFIX}:${name}`;
    case 'ci_project':
      return `${CI_PROJECT_PREFIX}:${name}`;
    default:
      return `${kind}:${name}`;
  }
}

/** The match of the suggestions, marked where its names do not hold the text and are only like it (R-API-062). */
function likeness(c: PrincipalChoice, text: string): PrincipalChoice {
  return holdsText(text, c.name, c.displayName) ? c : { ...c, similar: true };
}

let nextId = 1;

/** Matches a field shows of a project's members and of its CI mappings, as many as the project's lookup answers (R-API-077). */
const PROJECT_LIMIT = 20;

/**
 * Places the open list (fixed, in the top layer) under its field, as wide as the field and at most half the window or 24 rem high;
 * above the field where the room below is smaller than the list and the room above larger, as a menu flips. A list that fits has no cap,
 * so it is no box that scrolls inside a drawer that does (R-UI-215).
 */
function placeList(popup: HTMLElement, anchor: HTMLElement): void {
  const field = anchor.getBoundingClientRect();
  const gap = 4;
  const edge = 8;
  const cap = Math.min(window.innerHeight / 2, 384);
  const below = window.innerHeight - field.bottom - gap - edge;
  const above = field.top - gap - edge;
  const height = popup.scrollHeight + popup.offsetHeight - popup.clientHeight;
  const need = Math.min(height, cap);
  popup.style.insetInlineStart = `${field.left}px`;
  popup.style.inlineSize = `${field.width}px`;
  if (need > below && above > below) {
    const room = Math.min(cap, above);
    popup.style.maxBlockSize = height > room ? `${room}px` : 'none';
    popup.style.insetBlockStart = `${field.top - gap - Math.min(need, room)}px`;
  } else {
    const room = Math.max(0, Math.min(cap, below));
    popup.style.maxBlockSize = height > room ? `${room}px` : 'none';
    popup.style.insetBlockStart = `${field.bottom + gap}px`;
  }
}

/**
 * The one field that names a person, a group or a service account (R-UI-150, Q-UI-580): it searches while one types and lists
 * the matches under the field, each with the avatar (or the kind's icon), the name and under it the username or the kind; the
 * chosen principals are chips in the field. Nobody types a reference (`user:`, `group:`, `sa:`).
 *
 * Where the matches come from decides who may search (Q-UI-581): inside a project (`project`) the project's principal lookup
 * (Q-AUTHZ-182), which its Owner and a holder of `identities:read` call; everywhere else the suggestions of the admin area's
 * kinds (`GET /api/v1/search/suggestions`, `identities:read`). A technical token and a CI project, the kinds of the download
 * limits' rules, come from `GET /api/v1/limits/subjects` (inside a project with `project`). A CI mapping of the project comes from the
 * project's mappings; a caller who may not call the lookup searches the project's members (`source`, Q-UI-1731). A repository comes from
 * the suggestions of the repositories the caller may read.
 * The field never widens what its caller may search: a refused search shows its failure.
 *
 * A combobox with a listbox (the ARIA pattern): the focus stays in the input, `aria-activedescendant` names the active match,
 * the arrows move it, Enter takes it (without one the only match, unless it is just a similar name), Escape closes the list and then empties the text, Backspace on an empty text removes the
 * last chip. A newer answer keeps the active match where it still lists it and leaves none active where it does not
 * (`ActiveOption`, Q-UI-700). Enter never submits the form around the field while there is text to search. The text searches after
 * `PRINCIPAL_MIN_CHARS` characters and a pause of `PRINCIPAL_DEBOUNCE_MS`; a late answer of an older text is dropped.
 */
@Component({
  selector: 'quader-principal-field',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [FormatIconView, Help, Loading, ProjectMark, QuaderAvatar, SearchText, SearchTextHint],
  template: `
    <div class="field">
      @if (help()) {
        <!-- As a text field's (R-UI-267): the help sign after the label's last word, outside the label. -->
        <span class="field-label-line"
          ><label class="field-label help-anchor" [for]="inputId">{{ label() }}</label><quader-help [text]="help()" [about]="label()"
        /></span>
      } @else {
        <label class="field-label" [for]="inputId">{{ label() }}</label>
      }
      <div #anchor class="anchor field-w-name" [class.full]="width() === 'full'">
        <div class="box text-input" [class.invalid]="!!standingError()" [class.readonly]="readonly()">
          @if (chosen().length > 0) {
            <ul class="chips" [attr.aria-label]="chosenLabel()">
              @for (c of chosen(); track c.ref) {
                <li class="chip">
                  @if (c.kind === 'project') {
                    <quader-project-mark [key]="c.name" [name]="c.displayName" [imageUrl]="context.pictureOf(c.name)" />
                  } @else {
                    <span class="mark picture" aria-hidden="true">
                      @if (c.kind === 'user') {
                        <quader-avatar class="chip-avatar" [seed]="c.id || c.ref" [imageUrl]="c.avatarUrl" />
                      } @else {
                        <span class="material-icons">{{ iconOf(c) }}</span>
                      }
                    </span>
                  }
                  <span class="chip-name" translate="no" [attr.title]="primaryOf(c)">{{ primaryOf(c) }}</span>
                  <span class="visually-hidden">{{ secondaryOf(c) }}</span>
                  @if (!readonly()) {
                    <button type="button" class="chip-remove" [attr.aria-label]="removeLabel(c)" (click)="remove(c, $event)">
                      <span class="material-icons" aria-hidden="true">close</span>
                    </button>
                  }
                </li>
              }
            </ul>
          }
          @if (!readonly() && (multiple() || chosen().length === 0)) {
            <input
              #field
              class="bare"
              type="text"
              role="combobox"
              autocomplete="off"
              spellcheck="false"
              aria-autocomplete="list"
              [id]="inputId"
              [name]="name()"
              [attr.aria-expanded]="open()"
              [attr.aria-controls]="listId"
              [attr.aria-activedescendant]="activeId()"
              [attr.aria-describedby]="describedBy()"
              [attr.aria-invalid]="standingError() ? 'true' : null"
              [quaderSearchText]="text()"
              [searchTextMax]="searchMax"
              [value]="text()"
              (input)="onInput($any($event.target).value)"
              (keydown)="onKeydown($event)"
              (focus)="onFocus()"
              (blur)="onBlur()"
            />
          }
        </div>
        @if (open()) {
          <!-- The pointer keeps the focus in the input (mousedown), so a click reaches its row. A row is never focused (the focus
               stays in the input, aria-activedescendant names the row); tabindex -1 and Enter keep it operable should a tool focus it.
               The list stands in the top layer (popover), fixed under its field: a dialog's or a drawer's body scrolls, and a list
               that hung in it was cut by it (Add member, Q-UI-1146). -->
          <div #popup class="popup" popover="manual" (mousedown)="$event.preventDefault()">
            @if (bound(); as b) {
              <quader-search-text-hint [of]="b" />
            }
            <!-- aria-busy while the text's search runs: assistive technology waits for the answer, and so do the tests (choosePrincipal) -->
            <div role="listbox" class="list" [id]="listId" [attr.aria-label]="listLabel()" [attr.aria-busy]="phase() === 'searching' ? 'true' : null">
              @for (m of matches(); track m.ref; let i = $index) {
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
                  @if (m.kind === 'project') {
                    <!-- A project's mark, as in every list of projects (Q-UI-424). -->
                    <quader-project-mark [key]="m.name" [name]="m.displayName" [imageUrl]="context.pictureOf(m.name)" size="medium" />
                  } @else {
                    <span class="mark picture" [class.format]="m.kind === 'repository'" aria-hidden="true">
                      @if (m.kind === 'user') {
                        <quader-avatar class="option-avatar" [seed]="m.id || m.ref" [imageUrl]="m.avatarUrl" />
                      } @else if (m.kind === 'repository') {
                        <quader-format-icon [format]="m.format ?? ''" />
                      } @else {
                        <span class="material-icons">{{ iconOf(m) }}</span>
                      }
                    </span>
                  }
                  <span class="who">
                    <span class="primary" translate="no" [attr.title]="primaryOf(m)">{{ primaryOf(m) }}</span>
                    <span class="secondary" [attr.translate]="m.kind === 'user' || m.kind === 'project' || m.kind === 'repository' ? 'no' : null" [attr.title]="secondaryOf(m)">{{ secondaryOf(m) }}</span>
                  </span>
                </div>
              }
            </div>
            @if (state(); as s) {
              @if (phase() === 'searching') {
                <!-- The matches of the text before stay while the next answer is read: they still name people (Q-UI-1234). -->
                <quader-loading class="state" [status]="false">{{ s.text }}</quader-loading>
              } @else {
                <p class="state" [class.failed]="s.failed">{{ s.text }}</p>
              }
            }
          </div>
        }
      </div>
      @if (hint()) {
        <p class="hint" [id]="inputId + '-hint'">{{ hint() }}</p>
      }
      <p class="visually-hidden" role="status" aria-live="polite">{{ announcement() }}</p>
    </div>
    @if (standingError(); as text) {
      <p class="field-error" [id]="inputId + '-error'">{{ text }}</p>
    }
  `,
  styles: `
    :host {
      display: block;
      inline-size: 100%;
    }
    .field {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-1);
      margin-block-end: var(--quader-space-3);
    }
    .field:has(+ .field-error) {
      margin-block-end: var(--quader-space-1);
    }
    .hint {
      margin: 0;
    }
    .field-error {
      margin: 0 0 var(--quader-space-3);
      color: var(--quader-status-bad);
      font: var(--quader-type-body-small);
    }
    /* The field is as wide as a name (Q-UI-335); the list under it takes at least the room a name and its username need. */
    .anchor {
      position: relative;
    }
    .anchor.full {
      inline-size: 100%;
    }
    .box {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--quader-space-1);
      inline-size: 100%;
      cursor: text;
    }
    .box:focus-within {
      outline: var(--quader-focus-ring);
      outline-offset: 1px;
    }
    .box.invalid {
      border-color: var(--quader-status-bad);
      border-width: 2px;
    }
    .box.readonly {
      border-color: transparent;
      background: var(--quader-control-disabled-bg);
      cursor: default;
    }
    .bare {
      flex: 1 1 6rem;
      min-inline-size: 6rem;
      padding: 0;
      border: 0;
      background: transparent;
      color: inherit;
      font: inherit;
      outline: none;
    }
    .chips {
      display: flex;
      flex-wrap: wrap;
      gap: var(--quader-space-1);
      max-inline-size: 100%;
      margin: 0;
      padding: 0;
      list-style: none;
    }
    .chip {
      box-sizing: border-box;
      display: inline-flex;
      align-items: center;
      gap: var(--quader-space-1);
      max-inline-size: 100%;
      padding-inline: var(--quader-space-1);
      border-radius: var(--quader-pill-radius);
      background: var(--quader-badge-neutral-bg);
      box-shadow: inset 0 0 0 var(--quader-pill-outline) var(--quader-pill-border);
      color: var(--quader-badge-neutral-fg);
    }
    /* A flex item is as wide as its content unless it may shrink: without it a principal of 70 characters (a CI mapping's) made a
       policy's page scroll 119 px sideways at 390 px instead of cutting the name (2026-11-25). */
    .chip-name {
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
    .chip-remove .material-icons {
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
    .chip .mark .material-icons {
      font-size: 1rem;
    }
    .chip-avatar {
      inline-size: 1rem;
      block-size: 1rem;
      border-radius: 50%;
    }
    /* In the top layer, placed by placeList() under the field (above it where the window has more room there); without the popover
       (an engine without it) it hangs under the field as before. */
    .popup {
      position: absolute;
      inset-block-start: calc(100% + var(--quader-space-1));
      inset-inline-start: 0;
      z-index: 900;
      box-sizing: border-box;
      /* As wide as the field: a list wider than its field leaves a drawer or a dialog at the side. */
      inline-size: 100%;
      max-block-size: min(50vh, 24rem);
      margin: 0;
      overflow-y: auto;
      padding: var(--quader-space-1);
      border: 1px solid var(--quader-menu-border);
      border-radius: var(--quader-radius-m);
      background: var(--quader-menu-bg);
      color: var(--quader-control-fg);
      box-shadow: var(--quader-elevation-2);
      font-size: 0.875rem;
    }
    .popup:popover-open {
      position: fixed;
      inset-block-end: auto;
      inset-inline-end: auto;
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
    /* The avatar of a match and the kind's icon take the same round place (th.person of the lists, 32 px). */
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
    /* A repository's match is led by its format's icon, as its row in a list is, without the round fill. */
    .option .mark.format {
      border-radius: 0;
      background: transparent;
      color: var(--quader-text-muted);
      font-size: 2rem;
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
export class PrincipalField {
  /** The projects' own icons, for their marks (R-UI-051). */
  protected readonly context = inject(ProjectContext);
  private readonly projectsApi = inject(ProjectsApi);
  private readonly limitsApi = inject(LimitsApi);
  private readonly ciApi = inject(CiApi);
  private readonly searchApi = inject(SearchApi);
  private readonly catalog = inject(FormatCatalog);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);

  readonly label = input.required<string>();
  readonly name = input('');
  readonly hint = input('');
  /** What the field decides, behind the help sign after the label (R-UI-267); empty shows no sign. */
  readonly help = input('');
  /** The form's own sentence under the field, shown as it stands (as the visibility level's); the answer's refusal is `refusal`. */
  readonly error = input<string | null>(null);
  /** The refused answer whose problem at `pointer` the field shows until its value changes (Q-UI-2562); null while there is none. */
  readonly refusal = input<ApiError | null | undefined>(null);
  /** The member of the request the field edits: the answer's problem there or below it is the field's. */
  readonly pointer = input<string | null>(null);
  /** The form's own sentence of the answer's problem at `pointer`; null says it in its code's words (`fieldMessage`). */
  readonly words = input<ProblemWords | null>(null);
  /** The answer's refusal until the person changes the value, else the screen's check as it stands (`standingFieldError`, Q-UI-2564). */
  protected readonly standingError = standingFieldError(this.error, this.refusal, this.pointer, this.words);
  readonly readonly = input(false);
  /** The kinds the field names; users only by default. */
  readonly kinds = input<readonly PrincipalKind[]>(['user']);
  /** One choice (the default) or many. */
  readonly multiple = input(false);
  /** The project the principal is named in: its lookup is the source; null takes the admin area's suggestions. */
  readonly project = input<string | null>(null);
  /**
   * Which service accounts the admin area's search offers: `instance` (the default) the instance-wide ones, which role bindings,
   * group members and global policies name; `all` every account, for a filter by owner or actor.
   */
  readonly accounts = input<'instance' | 'all'>('instance');
  /** References that are taken already elsewhere (the members of a list): not offered. */
  readonly exclude = input<readonly string[]>([]);
  /** Whether the admin area's search offers the local administrator: `false` where the server never accepts it, a group's members among them. */
  readonly localAdministrator = input(true);
  /** The field's width: a name (the default) or the column. */
  readonly width = input<'name' | 'full'>('name');
  /**
   * Where a field inside a project searches its people: the project's lookup, or the project's members for a caller who may read them
   * but not call the lookup (a Maintainer, Q-UI-1731).
   */
  readonly source = input<PrincipalSource>('lookup');
  /** What the screen already knows of the chosen references (a member's avatar and display name), so that their chips show it. */
  readonly described = input<readonly PrincipalChoice[]>([]);
  /** The chosen references. */
  readonly value = model<readonly string[]>([]);
  /** A principal was chosen from the list, with what its row showed. */
  readonly picked = output<PrincipalChoice>();

  private readonly input = viewChild<ElementRef<HTMLInputElement>>('field');
  /** The bound of the text and whether it was cut (Q-UI-2626): the directory's suggestions take the shorter search text. */
  protected readonly bound = viewChild(SearchText);
  protected readonly searchMax = SHORT_SEARCH_MAX;
  private readonly anchor = viewChild<ElementRef<HTMLElement>>('anchor');
  private readonly popup = viewChild<ElementRef<HTMLElement>>('popup');
  protected readonly inputId = `quader-principal-${nextId++}`;
  protected readonly listId = `${this.inputId}-list`;
  protected readonly text = signal('');
  protected readonly open = signal(false);
  private readonly found = signal<readonly PrincipalChoice[]>([]);
  private readonly more = signal(false);
  protected readonly phase = signal<'idle' | 'searching' | 'done' | 'failed'>('idle');
  /** What the field learned of a reference it chose or found, so a chip shows the name and the avatar. */
  private readonly known = signal<ReadonlyMap<string, PrincipalChoice>>(new Map());
  private generation = 0;
  private abort: AbortController | null = null;

  protected readonly chosen = computed(() => {
    const described = new Map(this.described().map((c) => [c.ref, c]));
    const ci = this.kinds().includes('ci_mapping');
    return this.value().map((ref) => this.known().get(ref) ?? described.get(ref) ?? choiceFromRef(ref, ci));
  });
  protected readonly matches = computed(() => {
    const skip = new Set([...this.exclude(), ...this.value()]);
    return this.found().filter((m) => !skip.has(m.ref));
  });
  /** The active match, held by its reference across a new answer (Q-UI-700). */
  protected readonly active = new ActiveOption(computed(() => this.matches().map((m) => m.ref)));
  protected readonly activeId = computed(() => {
    const ref = this.active.current();
    return this.open() && ref !== null ? optionDomId(`${this.inputId}-option`, ref) : null;
  });
  protected readonly describedBy = computed(() => {
    const ids = [this.hint() ? `${this.inputId}-hint` : '', this.standingError() ? `${this.inputId}-error` : '', this.bound()?.hintId() ?? ''].filter(Boolean);
    return ids.length ? ids.join(' ') : null;
  });
  /** The line under the matches: searching, nothing found, more to narrow, or the failure. */
  protected readonly state = computed<{ text: string; failed: boolean } | null>(() => {
    const phase = this.phase();
    if (phase === 'failed') return { text: $localize`:@@principal-field.failed:The search failed. Change the text to try again.`, failed: true };
    if (phase === 'searching') return { text: $localize`:@@principal-field.searching:Searching…`, failed: false };
    if (phase === 'done' && this.matches().length === 0) {
      const text = this.text().trim();
      return {
        text:
          this.source() === 'members'
            ? $localize`:@@principal-field.none-member:No member of the project matches “${text}:text:”.`
            : this.kinds().includes('user')
              ? $localize`:@@principal-field.none-user:Nobody matches “${text}:text:”. A person can be found after their first sign-in.`
              : $localize`:@@principal-field.none:Nothing matches “${text}:text:”.`,
        failed: false,
      };
    }
    if (phase === 'done' && this.more()) return { text: $localize`:@@principal-field.more:More match. Type more of the name.`, failed: false };
    return null;
  });
  /** What a screen reader hears when the matches change. */
  protected readonly announcement = computed(() => {
    if (!this.open()) return '';
    const s = this.state();
    if (s && this.matches().length === 0) return s.text;
    const n = this.matches().length;
    return n === 1 ? $localize`:@@principal-field.one-match:1\u00a0match.` : $localize`:@@principal-field.matches:${n}:count:\u00a0matches.`;
  });

  constructor() {
    inject(DestroyRef).onDestroy(() => this.abort?.abort());
    // The open list in the top layer, under its field, again on every scroll and resize while it is open and whenever its rows
    // change: it follows its field as a menu does.
    afterRenderEffect((onCleanup) => {
      const popup = this.popup()?.nativeElement;
      const anchor = this.anchor()?.nativeElement;
      this.matches();
      this.state();
      if (!popup || !anchor || typeof popup.showPopover !== 'function') return;
      if (!popup.matches(':popover-open')) popup.showPopover();
      const place = (): void => placeList(popup, anchor);
      place();
      window.addEventListener('scroll', place, true);
      window.addEventListener('resize', place);
      onCleanup(() => {
        window.removeEventListener('scroll', place, true);
        window.removeEventListener('resize', place);
      });
    });
    // A new text searches after the pause; a text below the minimum clears the list.
    effect((onCleanup) => {
      const text = this.text().trim();
      const generation = ++this.generation;
      this.abort?.abort();
      this.abort = null;
      if (text.length < PRINCIPAL_MIN_CHARS) {
        untracked(() => {
          this.found.set([]);
          this.more.set(false);
          this.phase.set('idle');
          this.open.set(false);
          this.active.clear();
        });
        return;
      }
      untracked(() => {
        this.phase.set('searching');
        this.open.set(true);
      });
      const timer = setTimeout(() => void this.run(text, generation), PRINCIPAL_DEBOUNCE_MS);
      onCleanup(() => clearTimeout(timer));
    });
  }

  protected optionId(match: PrincipalChoice): string {
    return optionDomId(`${this.inputId}-option`, match.ref);
  }

  protected listLabel(): string {
    return $localize`:@@principal-field.list:Matches for ${this.label()}:field:`;
  }

  protected chosenLabel(): string {
    return $localize`:@@principal-field.chosen:Chosen for ${this.label()}:field:`;
  }

  protected removeLabel(c: PrincipalChoice): string {
    return $localize`:@@principal-field.remove:Remove ${this.primaryOf(c)}:name:`;
  }

  protected iconOf(c: PrincipalChoice): string {
    return principalIcon(c);
  }

  protected primaryOf(c: PrincipalChoice): string {
    return principalPrimary(c);
  }

  /** The line under the name: the username of a person, a project's key, the kind of a group or a service account and its project. */
  protected secondaryOf(c: PrincipalChoice): string {
    return principalSecondary(c);
  }

  protected focusInput(): void {
    this.input()?.nativeElement.focus();
  }

  protected onInput(value: string): void {
    this.text.set(value);
    this.active.clear();
  }

  protected onFocus(): void {
    if (this.text().trim().length >= PRINCIPAL_MIN_CHARS) this.open.set(true);
  }

  protected onBlur(): void {
    this.open.set(false);
    this.active.clear();
  }

  protected onKeydown(event: KeyboardEvent): void {
    const count = this.matches().length;
    switch (event.key) {
      case 'ArrowDown':
        event.preventDefault();
        if (this.text().trim().length >= PRINCIPAL_MIN_CHARS) this.open.set(true);
        this.active.next();
        return;
      case 'ArrowUp':
        if (!this.open()) return;
        event.preventDefault();
        this.active.previous();
        return;
      case 'Enter': {
        // A held Enter acts once (Q-UI-701): its repeats neither take a match nor submit the form around the field.
        if (heldEnter(event)) {
          event.preventDefault();
          return;
        }
        // Enter takes the active match, or the only one unless its name is just like the text; while there is text it never submits the
        // form around the field.
        const active = this.active.index();
        const only = active < 0 && count === 1 && !this.matches()[0]!.similar;
        const match = this.open() ? this.matches()[only ? 0 : active] : undefined;
        if (match || this.text().trim() !== '') event.preventDefault();
        if (match) this.pick(match);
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
      case 'Backspace':
        if (this.text() === '' && this.multiple() && this.value().length > 0) {
          this.value.set(this.value().slice(0, -1));
          announceEdit(this.host.nativeElement);
        }
        return;
      case 'Tab':
        this.open.set(false);
        this.active.clear();
        return;
    }
  }

  protected pick(match: PrincipalChoice): void {
    this.known.update((m) => new Map(m).set(match.ref, match));
    this.value.set(this.multiple() ? [...this.value().filter((r) => r !== match.ref), match.ref] : [match.ref]);
    this.picked.emit(match);
    announceEdit(this.host.nativeElement);
    this.text.set('');
    this.open.set(false);
    this.active.clear();
    // After a single choice the input gives way to the chip; the focus stays in the field on its remove button.
    queueMicrotask(() => {
      const target = this.input()?.nativeElement ?? this.host.nativeElement.querySelector<HTMLElement>('.chip-remove');
      target?.focus();
    });
  }

  protected remove(c: PrincipalChoice, event: Event): void {
    event.stopPropagation();
    this.value.set(this.value().filter((r) => r !== c.ref));
    // A chip removed by a click is an edit as a typed one is: the refusal at the field's pointer leaves (Q-UI-2578).
    announceEdit(this.host.nativeElement);
    queueMicrotask(() => this.focusInput());
  }

  private async run(text: string, generation: number): Promise<void> {
    const abort = new AbortController();
    this.abort = abort;
    try {
      const { items, more } = await this.search(text, abort.signal);
      if (generation !== this.generation) return;
      this.found.set(items);
      this.more.set(more);
      this.phase.set('done');
    } catch {
      if (generation !== this.generation || abort.signal.aborted) return;
      this.found.set([]);
      this.more.set(false);
      this.phase.set('failed');
    }
  }

  /**
   * The matches of the text: the people, groups and accounts from the project's lookup or the admin area's suggestions, the
   * technical tokens and CI projects from the limits' suggestions (`GET /api/v1/limits/subjects`, R-UI-179).
   */
  private async search(text: string, signal: AbortSignal): Promise<{ items: PrincipalChoice[]; more: boolean }> {
    const all = this.kinds();
    const limitKinds = all.flatMap((k) => (k === 'technical_token' ? ['technicalToken' as const] : k === 'ci_project' ? ['ci' as const] : []));
    const kinds = all.filter((k): k is DirectoryKind => k === 'user' || k === 'group' || k === 'service_account');
    const none = Promise.resolve({ items: [], more: false });
    const [directory, subjects, projects, mappings, repositories] = await Promise.all([
      kinds.length > 0 ? this.searchDirectory(text, kinds, signal) : none,
      limitKinds.length > 0 ? this.searchSubjects(text, limitKinds, signal) : none,
      all.includes('project') ? this.searchProjects(text, signal) : none,
      all.includes('ci_mapping') ? this.searchMappings(text) : none,
      all.includes('repository') ? this.searchRepositories(text, signal) : none,
    ]);
    return {
      items: [...directory.items, ...subjects.items, ...projects.items, ...mappings.items, ...repositories.items],
      more: directory.more || subjects.more || projects.more || mappings.more || repositories.more,
    };
  }

  /**
   * The project's CI mappings whose name or issuer holds the text (`GET /api/v1/projects/{key}/ci/mappings`, its Owner and `ci:read`),
   * read once per field: a mapping that is switched off is not offered, as a disabled user is not (Q-UI-1731).
   */
  private mappingList: Promise<readonly PrincipalChoice[]> | null = null;
  private async searchMappings(text: string): Promise<{ items: PrincipalChoice[]; more: boolean }> {
    const project = this.project();
    if (!project) return { items: [], more: false };
    this.mappingList ??= this.ciApi.listMappings('', project).then(
      (all) =>
        all
          .filter((m) => m.enabled)
          .map((m): PrincipalChoice => ({ ref: ciMappingRef(m.issuer, project, m.name), kind: 'ci_mapping', name: m.name, project, detail: m.issuer })),
      (e: unknown) => {
        this.mappingList = null;
        throw e;
      },
    );
    const needle = text.toLowerCase();
    const items = (await this.mappingList).filter((m) => m.name.toLowerCase().includes(needle) || (m.detail ?? '').toLowerCase().includes(needle));
    return { items: items.slice(0, PROJECT_LIMIT), more: items.length > PROJECT_LIMIT };
  }

  /** The projects whose key or display name matches, from the admin area's suggestions (R-API-060): what the caller may see. */
  private async searchProjects(text: string, signal: AbortSignal): Promise<{ items: PrincipalChoice[]; more: boolean }> {
    const answer = await this.searchApi.suggest({ q: text, kinds: ['project'], limit: SUGGEST_LIMIT, signal });
    const items = (answer.projects?.items ?? []).map((p): PrincipalChoice => ({ ref: refOf('project', p.key), kind: 'project', name: p.key, displayName: p.displayName }));
    return { items: items.map((c) => likeness(c, text)), more: !!answer.projects?.more };
  }

  /** The repositories whose name matches, from the search's suggestions (R-API-060): what the caller may read, each with its format. */
  private async searchRepositories(text: string, signal: AbortSignal): Promise<{ items: PrincipalChoice[]; more: boolean }> {
    const [answer, formats] = await Promise.all([
      this.searchApi.suggest({ q: text, kinds: ['repository'], limit: REPOSITORY_LIMIT, signal }),
      // The formats' names, which the page has read already; without them a format shows its key.
      this.catalog.formats().catch(() => []),
    ]);
    const names = new Map(formats.map((f) => [f.name, f.displayName]));
    const items = (answer.repositories?.items ?? []).map((r): PrincipalChoice => {
      const name = `${r.project}/${r.key}`;
      return { ref: refOf('repository', name), kind: 'repository', name, format: r.format, detail: formatDisplayName(r.format, names.get(r.format)) };
    });
    return { items: items.map((c) => likeness(c, text)), more: !!answer.repositories?.more };
  }

  private async searchSubjects(
    text: string,
    kinds: readonly ('technicalToken' | 'ci')[],
    signal: AbortSignal,
  ): Promise<{ items: PrincipalChoice[]; more: boolean }> {
    const found = await this.limitsApi.subjects(text, kinds, this.project(), signal);
    const items = found.map((s): PrincipalChoice =>
      s.kind === 'technicalToken'
        ? { ref: refOf('technical_token', s.id), kind: 'technical_token', name: s.name, detail: s.account }
        : {
            ref: refOf('ci_project', s.id),
            kind: 'ci_project',
            name: s.projectPath || s.id,
            detail: `${s.issuer} · ${s.projectId}`,
          },
    );
    return { items, more: found.length >= 20 };
  }

  private async searchDirectory(
    text: string,
    kinds: readonly DirectoryKind[],
    signal: AbortSignal,
  ): Promise<{ items: PrincipalChoice[]; more: boolean }> {
    const key = this.project();
    if (key && this.source() === 'members') {
      const page = await this.projectsApi.members(key, text)(null, PROJECT_LIMIT);
      const items = page.items
        .filter((m) => kinds.includes(m.kind))
        .map((m): PrincipalChoice => ({ ref: m.principal, kind: m.kind, name: m.name, displayName: m.displayName ?? null, id: m.id ?? null, avatarUrl: m.avatarUrl ?? null }));
      return { items, more: page.nextCursor !== null };
    }
    if (key) {
      const found = await this.projectsApi.lookupPrincipals(key, text, kinds);
      return {
        items: found.map((p) => ({
          ref: p.principal,
          kind: p.kind,
          name: p.name,
          displayName: p.displayName ?? null,
          id: p.id ?? null,
          avatarUrl: p.avatarUrl ?? null,
          project: p.project ?? null,
        })),
        more: found.length >= 20,
      };
    }
    const answer = await this.searchApi.suggest({ q: text, kinds: kinds as readonly SuggestionKind[], limit: SUGGEST_LIMIT, signal });
    const items: PrincipalChoice[] = [];
    for (const u of answer.users?.items ?? []) {
      if (!u.disabled && (u.origin !== 'system' || this.localAdministrator())) items.push({ ref: refOf('user', u.username), kind: 'user', name: u.username, displayName: u.origin === 'system' ? localAdministratorName() : u.displayName, id: u.id, avatarUrl: u.avatarUrl });
    }
    for (const g of answer.groups?.items ?? []) items.push({ ref: refOf('group', g.name), kind: 'group', name: g.name });
    for (const a of answer.serviceAccounts?.items ?? []) {
      if (this.accounts() === 'all' || !a.project) {
        items.push({ ref: refOf('service_account', a.name), kind: 'service_account', name: a.name, project: a.project });
      }
    }
    const more = !!(answer.users?.more || answer.groups?.more || answer.serviceAccounts?.more);
    return { items: items.map((c) => likeness(c, text)), more };
  }
}
