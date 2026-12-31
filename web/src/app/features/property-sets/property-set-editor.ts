import { ChangeDetectionStrategy, Component, DestroyRef, computed, effect, inject, input, resource, signal, untracked } from '@angular/core';
import { AgentForms, AgentMark } from '../../shared/agent-fill';
import { FillField, agentFill } from '../../shared/agent-fill-map';
import { Router, RouterLink } from '@angular/router';
import { PropertiesApi, PropertyValueType } from '../../api/properties-api';
import { ApiError } from '../../api/problem';
import { RepositoriesApi } from '../../api/repositories-api';
import { Notifier } from '../../core/notifier';
import { SessionStore } from '../../core/session-store';
import { TextField } from '../../shared/access/fields';
import { Confirm } from '../../shared/confirm-dialog';
import { ErrorNotice } from '../../shared/error-notice';
import { ErrorSummary, SummaryItem } from '../../shared/field-errors';
import { asApiError, failureOf, valueOf } from '../../shared/paged-resource';
import { HasUnsavedChanges } from '../../shared/unsaved-guard';
import { Busy } from '../../shared/ui/busy';
import { Help } from '../../shared/ui/help';
import { Loading } from '../../shared/ui/loading';
import { PageHeader } from '../../shared/ui/page-header';
import { DefinitionDraft, DraftProblem, SetDraft, allowedOf, draftOf, draftProblems, emptyDraft, inputOf, sameDraft } from './property-set-model';

let nextId = 1;
const newId = (): number => nextId++;

/** The namespace every installation reserves; a format's own the server refuses at its entry (Q-STOR-620). */
const RESERVED = ['quader.'];

const TYPES: readonly PropertyValueType[] = ['any', 'single', 'multi'];

/**
 * The editor of a property set (storage.md R-STOR-021, Q-UI-1842), a page of Settings › Property sets: its name (fixed once
 * created), its description, its properties in the editor's order (a key, whether its value is free, one of a list or several of it, the
 * list one per line, the default in its field) and the repositories whose editor offers it. A reader without
 * `repositories:write-config` sees it read only. **Delete** asks first; a set assigned to a repository is refused with the repositories
 * named (`409 property_set_in_use`), shown whole.
 */
@Component({
  selector: 'quader-property-set-editor',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [AgentMark, Busy, ErrorNotice, ErrorSummary, Help, Loading, PageHeader, RouterLink, TextField],
  template: `
    <quader-page-header [heading]="title()" [name]="!creating()">
      @if (!creating() && canWrite() && loaded()) {
        <ng-container actions>
          <button class="btn btn-danger" type="button" data-testid="propset-delete" [disabled]="busy()" [quaderBusy]="busy()" (click)="remove()" i18n="@@propset.delete">
            Delete
          </button>
        </ng-container>
      }
    </quader-page-header>
    @if (loadFailure(); as f) {
      <quader-error-notice [error]="f" (retry)="loadFailure.retry()" />
    } @else if (!ready()) {
      <quader-loading size="page" i18n="@@propset.loading">Loading the property set.</quader-loading>
    } @else {
      @let d = draft();
      <form data-agent-form="createPropertySet replacePropertySet" class="propset-editor" (submit)="save($event)" novalidate>
        <quader-error-summary [items]="summary()" [error]="saveFailure()" />
        @if (actFailure(); as f) {
          <quader-error-notice [error]="f" />
        }
        <fieldset class="plain" [disabled]="!canWrite()">
          @if (creating()) {
            <div id="propset-name">
              <quader-text-field
                [label]="nameLabel"
                [hint]="nameHint"
                width="name"
                name="name"
                [required]="true"
                [value]="d.name"
                (valueChange)="set({ name: $event })"
                [error]="problemText('name')"
              />
              <quader-agent-mark [on]="marks.has('name')" />
            </div>
          }
          <div id="propset-description">
            <quader-text-field
              [label]="descriptionLabel"
              type="textarea"
              width="full"
              [grow]="true"
              [minRows]="1"
              name="description"
              [value]="d.description"
              (valueChange)="set({ description: $event })"
              [error]="problemText('description')"
            />
            <quader-agent-mark [on]="marks.has('description')" />
          </div>

          <fieldset class="editor-section" id="propset-properties">
            <legend class="section-legend" i18n="@@propset.properties">Properties</legend>
            @if (d.definitions.length === 0) {
              <p class="hint" i18n="@@propset.properties-empty">No property yet.</p>
            }
            <div class="defs" role="list">
              @for (p of d.definitions; track p.id; let i = $index) {
                <div class="def" role="listitem" [attr.data-key]="p.property">
                  <div class="def-field def-key" [id]="'propset-key-' + p.id">
                    <label class="field-label" [for]="'propset-key-input-' + p.id" i18n="@@propset.key">Key</label>
                    <input
                      class="text-input field-w-full"
                      type="text"
                      autocomplete="off"
                      spellcheck="false"
                      [id]="'propset-key-input-' + p.id"
                      [value]="p.property"
                      [attr.aria-invalid]="problemText('property/' + p.id) ? 'true' : null"
                      (input)="setDef(p.id, { property: $any($event.target).value })"
                    />
                    @if (problemText('property/' + p.id); as e) {
                      <p class="field-error">{{ e }}</p>
                    }
                  </div>
                  <div class="def-field def-type">
                    <span class="label-row"
                      ><label class="field-label help-anchor" [for]="'propset-type-' + p.id" i18n="@@propset.type">Value</label
                      ><quader-help [text]="typeHelp" [about]="typeName"
                    /></span>
                    <select class="select-input" [id]="'propset-type-' + p.id" (change)="setDef(p.id, { valueType: $any($event.target).value })">
                      @for (t of types; track t) {
                        <option [value]="t" [selected]="t === p.valueType">{{ typeWord(t) }}</option>
                      }
                    </select>
                  </div>
                  @if (p.valueType !== 'any') {
                    <div class="def-field def-allowed" [id]="'propset-allowed-' + p.id">
                      <label class="field-label" [for]="'propset-allowed-input-' + p.id" i18n="@@propset.allowed">Allowed values, one per line</label>
                      <textarea
                        class="text-input field-w-full"
                        rows="3"
                        spellcheck="false"
                        [id]="'propset-allowed-input-' + p.id"
                        [value]="p.allowed"
                        [attr.aria-invalid]="problemText('allowed/' + p.id) ? 'true' : null"
                        (input)="setDef(p.id, { allowed: $any($event.target).value })"
                      ></textarea>
                      @if (problemText('allowed/' + p.id); as e) {
                        <p class="field-error">{{ e }}</p>
                      }
                    </div>
                  }
                  <div class="def-field def-default">
                    <label class="field-label" [for]="'propset-default-' + p.id" i18n="@@propset.default">Default</label>
                    @if (p.valueType === 'any') {
                      <input
                        class="text-input field-w-full"
                        type="text"
                        autocomplete="off"
                        spellcheck="false"
                        [id]="'propset-default-' + p.id"
                        [value]="p.defaultValue"
                        (input)="setDef(p.id, { defaultValue: $any($event.target).value })"
                      />
                    } @else {
                      <select class="select-input" [id]="'propset-default-' + p.id" (change)="setDef(p.id, { defaultValue: $any($event.target).value })">
                        <option value="" [selected]="p.defaultValue === ''" i18n="@@propset.default-none">None</option>
                        @for (a of allowed(p); track a) {
                          <option [value]="a" [selected]="a === p.defaultValue" translate="no">{{ a }}</option>
                        }
                      </select>
                    }
                  </div>
                  @if (canWrite()) {
                    <!-- On a line of its own under the fields, named by the key it removes: beside the fields it stood on no line of text. -->
                    <button class="btn btn-tertiary def-remove" type="button" (click)="removeDef(p.id)">
                      <span class="material-icons" aria-hidden="true">delete</span>{{ removeLabel(p, i) }}
                    </button>
                  }
                </div>
              }
            </div>
            @if (problemText('properties'); as e) {
              <p class="field-error">{{ e }}</p>
            }
            @if (canWrite()) {
              <button class="btn btn-default" type="button" data-testid="propset-add" (click)="addDef()">
                <span class="material-icons" aria-hidden="true">add</span>
                <ng-container i18n="@@propset.add">Add property</ng-container>
              </button>
            }
            <quader-agent-mark [on]="marks.has('properties')" />
          </fieldset>

          <fieldset class="editor-section" id="propset-repositories">
            <legend class="section-legend"
              ><span class="help-anchor" i18n="@@propset.repositories">Repositories</span><quader-help [text]="repositoriesHelp" [about]="repositoriesName"
            /></legend>
            @if (d.repositories.length === 0) {
              <p class="hint" i18n="@@propset.repositories-empty">Offered in no repository yet.</p>
            } @else {
              <ul class="plain assigned" data-testid="propset-assigned">
                @for (r of d.repositories; track r) {
                  <li>
                    <a [routerLink]="repositoryLink(r)" translate="no">{{ r }}</a>
                    @if (canWrite()) {
                      <button class="btn btn-tertiary btn-icon" type="button" [attr.aria-label]="unassignLabel(r)" (click)="unassign(r)">
                        <span class="material-icons" aria-hidden="true">close</span>
                      </button>
                    }
                  </li>
                }
              </ul>
            }
            @if (canWrite()) {
              <div class="assign">
                <label class="visually-hidden" for="propset-assign" i18n="@@propset.assign-label">Repository to add</label>
                <input
                  id="propset-assign"
                  class="text-input field-w-name"
                  type="text"
                  autocomplete="off"
                  spellcheck="false"
                  list="propset-repositories-list"
                  placeholder="project/repository"
                  i18n-placeholder="@@propset.assign-placeholder"
                  [value]="assignText()"
                  (input)="assignText.set($any($event.target).value)"
                  (keydown.enter)="$event.preventDefault(); assign()"
                />
                <datalist id="propset-repositories-list">
                  @for (r of candidates(); track r) {
                    <option [value]="r"></option>
                  }
                </datalist>
                <button class="btn btn-default" type="button" [disabled]="!assignable()" (click)="assign()" i18n="@@propset.assign">Add repository</button>
              </div>
            }
            <quader-agent-mark [on]="marks.has('repositories')" />
          </fieldset>
        </fieldset>
        @if (canWrite()) {
          <div class="form-actions">
            <button class="btn btn-confirm" type="submit" data-testid="propset-save" [disabled]="busy()" [quaderBusy]="busy()">
              @if (creating()) {
                <ng-container i18n="@@propset.create">Create property set</ng-container>
              } @else {
                <ng-container i18n="@@propset.save">Save changes</ng-container>
              }
            </button>
            <a class="btn btn-tertiary" routerLink="/admin/settings/property-sets" i18n="@@propset.cancel">Cancel</a>
          </div>
        }
      </form>
    }
  `,
  styles: `
    .propset-editor {
      max-inline-size: var(--quader-settings-measure);
    }
    fieldset.plain {
      margin: 0;
      padding: 0;
      border: 0;
      min-inline-size: 0;
    }
    .form-actions {
      display: flex;
      flex-wrap: wrap;
      gap: var(--quader-space-2);
      margin-block-start: var(--quader-space-5);
    }
    .editor-section {
      margin: var(--quader-space-5) 0;
      padding: 0;
      border: 0;
      min-inline-size: 0;
    }
    .section-legend {
      margin-block-end: var(--quader-space-2);
      font-size: 1rem;
      font-weight: 600;
    }
    .defs {
      container-type: inline-size;
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-3);
      margin-block-end: var(--quader-space-3);
    }
    /* A property on one line: its key, its type, its default and its remove; the allowed values under them, across. */
    .def {
      display: grid;
      grid-template-columns: minmax(0, 1.2fr) max-content minmax(0, 1fr);
      gap: var(--quader-space-2) var(--quader-space-3);
      align-items: end;
      padding-block-end: var(--quader-space-3);
      border-block-end: 1px solid var(--quader-border);
    }
    .def-field {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-1);
      min-inline-size: 0;
    }
    .def-key {
      grid-column: 1;
      grid-row: 1;
    }
    .def-type {
      grid-column: 2;
      grid-row: 1;
    }
    .def-default {
      grid-column: 3;
      grid-row: 1;
    }
    .def-allowed {
      grid-column: 1 / -1;
      grid-row: 2;
    }
    .def-remove {
      grid-column: 1 / -1;
      grid-row: 3;
      justify-self: start;
    }
    .label-row {
      display: flex;
      align-items: center;
    }
    ul.assigned {
      margin: 0;
      padding: 0;
      list-style: none;
    }
    .select-input {
      max-inline-size: 100%;
    }
    .def .field-error {
      margin: 0;
      color: var(--quader-status-bad);
      font: var(--quader-type-body-small);
    }
    /* A phone: one field under the other, the remove beside the key. */
    @container (max-width: 34rem) {
      .def {
        grid-template-columns: minmax(0, 1fr);
      }
      .def-key,
      .def-type,
      .def-allowed,
      .def-default,
      .def-remove {
        grid-column: 1;
        grid-row: auto;
      }
    }
    .assigned li {
      display: flex;
      align-items: center;
      gap: var(--quader-space-1);
    }
    .assign {
      display: flex;
      flex-wrap: wrap;
      gap: var(--quader-space-2);
      margin-block-start: var(--quader-space-2);
    }
    .field-error {
      margin: 0 0 var(--quader-space-2);
      color: var(--quader-status-bad);
      font: var(--quader-type-body-small);
    }
  `,
})
export class PropertySetEditor implements HasUnsavedChanges {
  private readonly api = inject(PropertiesApi);
  private readonly repositoriesApi = inject(RepositoriesApi);
  private readonly session = inject(SessionStore);
  private readonly router = inject(Router);
  private readonly notifier = inject(Notifier);
  private readonly confirm = inject(Confirm);

  /** Route parameter: the set's name; absent for a new set. */
  readonly name = input<string | undefined>();

  protected readonly creating = computed(() => this.name() === undefined);
  protected readonly canWrite = computed(() => this.session.has('repositories:write-config'));
  protected readonly title = computed(() => this.name() ?? $localize`:@@propset.new-title:New property set`);

  protected readonly load = resource({
    params: () => this.name(),
    loader: ({ params }) => this.api.set(params),
  });
  protected readonly loadFailure = failureOf(this.load);
  protected readonly loaded = computed(() => valueOf(this.load) !== undefined);
  protected readonly ready = computed(() => this.creating() || this.loaded());

  /** The repositories a set may be offered in: local and remote ones (a virtual repository takes none). */
  private readonly repositories = resource({
    params: () => (this.canWrite() ? true : undefined),
    loader: () => this.repositoriesApi.listAll(),
  });
  protected readonly candidates = computed(() => {
    const held = new Set(this.draft().repositories);
    return (valueOf(this.repositories) ?? [])
      .filter((r) => r.class !== 'virtual')
      .map((r) => `${r.project}/${r.key}`)
      .filter((r) => !held.has(r))
      .sort();
  });

  private base = emptyDraft();
  private etag = '';
  protected readonly draft = signal<SetDraft>(emptyDraft());
  protected readonly assignText = signal('');
  protected readonly busy = signal(false);
  protected readonly tried = signal(false);
  protected readonly saveFailure = signal<ApiError | null>(null);
  protected readonly actFailure = signal<ApiError | null>(null);

  /**
   * The assistant's fill of the set (R-AGENT-011): its name while it is new, its description, its properties as a whole, and the
   * repositories that offer it. The person saves.
   */
  protected readonly marks = agentFill(
    ['createPropertySet', 'replacePropertySet'],
    {
      name: this.draftField(
        (d) => d.name,
        (v) => (this.creating() ? (typeof v === 'string' ? { name: v } : 'a text') : 'The name of a property set is fixed once it is created.'),
      ),
      description: this.draftField((d) => d.description, (v) => (typeof v === 'string' ? { description: v } : 'a text')),
      properties: this.draftField((d) => inputOf(d).properties, (v) => definitionsOf(v)),
      repositories: this.draftField(
        (d) => d.repositories,
        (v) =>
          Array.isArray(v) && v.every((r) => typeof r === 'string' && /^[^/\s]+\/[^/\s]+$/.test(r))
            ? { repositories: [...new Set(v as string[])].sort() }
            : 'a list of repositories, each project/key, local or remote',
      ),
    },
    {
      values: () => inputOf(this.draft()),
      closed: () => (this.canWrite() ? null : 'Only a holder of repositories:write-config changes a property set.'),
    },
  );

  /** A member of the draft: what it reads, and the change a value makes or what the member takes. */
  private draftField(read: (d: SetDraft) => unknown, change: (v: unknown) => Partial<SetDraft> | string): FillField {
    return {
      read: () => read(this.draft()),
      write: (v) => {
        const c = change(v);
        if (typeof c === 'string') return c;
        this.set(c);
        return null;
      },
    };
  }

  constructor() {
    // Deleting the set, opened for the assistant as by its button (R-AGENT-011).
    inject(AgentForms).registerOpener(
      'deletePropertySet',
      () => (this.name() !== undefined && this.canWrite() ? void this.remove() : 'Only a stored set is deleted, by a holder of repositories:write-config.'),
      inject(DestroyRef),
    );
    effect(() => {
      const l = valueOf(this.load);
      if (!l) return;
      untracked(() => {
        this.base = draftOf(l.set, newId);
        this.etag = l.etag;
        this.draft.set(this.base);
      });
    });
  }

  protected readonly problems = computed<readonly DraftProblem[]>(() => (this.tried() ? draftProblems(this.draft(), RESERVED, this.creating()) : []));
  protected readonly summary = computed<readonly SummaryItem[]>(() =>
    this.problems().map((p) => ({ label: this.fieldLabel(p.field), message: problemWords(p), targetId: targetOf(p.field) })),
  );

  protected readonly nameLabel = $localize`:@@propset.name:Name`;
  protected readonly nameHint = $localize`:@@propset.name-hint:Letters, digits, dots, hyphens and underscores, at most 64.`;
  protected readonly descriptionLabel = $localize`:@@propset.description:Description`;
  protected readonly typeName = $localize`:@@propset.type:Value`;
  protected readonly typeHelp = $localize`:@@propset.type-help:Free: any text. One of a list: the editor offers the allowed values as a choice. Several of a list: as boxes to tick.`;
  protected readonly repositoriesName = $localize`:@@propset.repositories:Repositories`;
  protected readonly repositoriesHelp = $localize`:@@propset.repositories-help:Local and remote repositories whose editor of properties offers this set's keys. A repository's manager can choose its sets in its settings too.`;
  protected readonly types = TYPES;

  protected typeWord(t: PropertyValueType): string {
    switch (t) {
      case 'any':
        return $localize`:@@propset.type.any:Free`;
      case 'single':
        return $localize`:@@propset.type.single:One of a list`;
      case 'multi':
        return $localize`:@@propset.type.multi:Several of a list`;
    }
  }

  protected allowed(p: DefinitionDraft): readonly string[] {
    return allowedOf(p);
  }

  protected problemText(field: string): string | null {
    const p = this.problems().find((x) => x.field === field);
    return p ? problemWords(p) : null;
  }

  private fieldLabel(field: string): string {
    if (field === 'name') return this.nameLabel;
    if (field === 'description') return this.descriptionLabel;
    const id = Number(field.slice(field.indexOf('/') + 1));
    const key = this.draft().definitions.find((d) => d.id === id)?.property;
    return key ? key : $localize`:@@propset.properties:Properties`;
  }

  protected set(change: Partial<SetDraft>): void {
    this.draft.update((d) => ({ ...d, ...change }));
  }

  protected setDef(id: number, change: Partial<DefinitionDraft>): void {
    this.draft.update((d) => ({ ...d, definitions: d.definitions.map((x) => (x.id === id ? { ...x, ...change } : x)) }));
  }

  protected addDef(): void {
    this.draft.update((d) => ({ ...d, definitions: [...d.definitions, { id: newId(), property: '', valueType: 'any', allowed: '', defaultValue: '' }] }));
  }

  protected removeDef(id: number): void {
    this.draft.update((d) => ({ ...d, definitions: d.definitions.filter((x) => x.id !== id) }));
  }

  protected removeLabel(p: DefinitionDraft, i: number): string {
    return p.property ? $localize`:@@propset.remove:Remove ${p.property}:key:` : $localize`:@@propset.remove-n:Remove property ${i + 1}:n:`;
  }

  protected readonly assignable = computed(() => {
    const r = this.assignText().trim();
    return r.includes('/') && !this.draft().repositories.includes(r);
  });

  protected assign(): void {
    if (!this.assignable()) return;
    const r = this.assignText().trim();
    this.draft.update((d) => ({ ...d, repositories: [...d.repositories, r].sort() }));
    this.assignText.set('');
  }

  protected unassign(r: string): void {
    this.draft.update((d) => ({ ...d, repositories: d.repositories.filter((x) => x !== r) }));
  }

  protected unassignLabel(r: string): string {
    return $localize`:@@propset.unassign:Remove ${r}:repository:`;
  }

  protected repositoryLink(r: string): string[] {
    const slash = r.indexOf('/');
    return ['/projects', r.slice(0, slash), 'repositories', r.slice(slash + 1), 'settings'];
  }

  hasUnsavedChanges(): boolean {
    return this.canWrite() && !this.busy() && !sameDraft(this.base, this.draft());
  }

  protected async save(event: Event): Promise<void> {
    event.preventDefault();
    this.tried.set(true);
    if (this.problems().length > 0 || this.busy()) return;
    this.busy.set(true);
    this.saveFailure.set(null);
    this.actFailure.set(null);
    try {
      const input = inputOf(this.draft());
      const name = this.name();
      const saved = name === undefined ? await this.api.create(input) : await this.api.replace(name, input, this.etag);
      this.base = draftOf(saved.set, newId);
      this.etag = saved.etag;
      this.draft.set(this.base);
      this.tried.set(false);
      this.notifier.status($localize`:@@propset.saved:Property set ${saved.set.name}:name: saved.`);
      await this.router.navigate(['/admin/settings/property-sets']);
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
      agentForm: 'deletePropertySet',
      title: $localize`:@@propset.delete.title:Delete the property set ${name}:name:?`,
      lines: [$localize`:@@propset.delete.text:The keys already set on files keep their values; editors no longer offer the set.`],
      confirmLabel: $localize`:@@propset.delete.action:Delete property set`,
    });
    if (!ok) return;
    this.busy.set(true);
    this.actFailure.set(null);
    try {
      await this.api.remove(name, this.etag);
      this.base = this.draft();
      this.notifier.status($localize`:@@propset.deleted:Property set ${name}:name: deleted.`);
      await this.router.navigate(['/admin/settings/property-sets']);
    } catch (e) {
      this.actFailure.set(asApiError(e));
    } finally {
      this.busy.set(false);
    }
  }
}

/** The properties of a fill, as the draft holds them; what they take where one does not fit. */
function definitionsOf(v: unknown): Partial<SetDraft> | string {
  const takes = 'a list of properties: property (a key), valueType (any, single or multi), allowedValues (texts) and defaultValue (a text or null)';
  if (!Array.isArray(v)) return takes;
  const definitions: DefinitionDraft[] = [];
  for (const p of v as unknown[]) {
    const o = (typeof p === 'object' && p !== null ? p : {}) as Record<string, unknown>;
    const allowed = o['allowedValues'] ?? [];
    const type = o['valueType'] ?? 'any';
    const def = o['defaultValue'] ?? null;
    if (
      typeof o['property'] !== 'string' ||
      !TYPES.includes(type as PropertyValueType) ||
      !Array.isArray(allowed) ||
      !allowed.every((a) => typeof a === 'string') ||
      (def !== null && typeof def !== 'string')
    ) {
      return takes;
    }
    definitions.push({ id: newId(), property: o['property'], valueType: type as PropertyValueType, allowed: allowed.join('\n'), defaultValue: def ?? '' });
  }
  return { definitions };
}

function targetOf(field: string): string {
  if (field === 'name' || field === 'description' || field === 'properties') return `propset-${field}`;
  const [kind, id] = field.split('/');
  return kind === 'property' ? `propset-key-${id}` : `propset-allowed-${id}`;
}

function problemWords(p: DraftProblem): string {
  switch (p.kind) {
    case 'name':
      return $localize`:@@propset.problem.name:Enter a name of letters, digits, dots, hyphens and underscores, at most 64.`;
    case 'description':
      return $localize`:@@propset.problem.description:A description has at most 1,024\u00a0characters.`;
    case 'too-many':
      return $localize`:@@propset.problem.too-many:A set has at most 200\u00a0properties.`;
    case 'key-empty':
      return $localize`:@@props.key.empty:Enter a key.`;
    case 'key-long':
      return $localize`:@@props.key.long:A key has at most 255\u00a0characters.`;
    case 'key-character':
      return $localize`:@@props.key.character:A key has no = , ; or | and no control or invisible characters.`;
    case 'key-space':
      return $localize`:@@props.key.space:A key does not start or end with a space.`;
    case 'key-reserved':
      return $localize`:@@propset.problem.reserved:Keys below quader. are set by Quader.`;
    case 'key-twice':
      return $localize`:@@propset.problem.twice:This key is in the set twice.`;
    case 'allowed-empty':
      return $localize`:@@propset.problem.allowed-empty:Enter at least one allowed value.`;
    case 'allowed-many':
      return $localize`:@@propset.problem.allowed-many:At most 1,000\u00a0allowed values.`;
    case 'value-long':
      return $localize`:@@props.value.long:A value has at most 2,400\u00a0characters.`;
    case 'value-direction':
      return $localize`:@@propset.problem.value-direction:An allowed value holds no invisible character that changes the direction of the text.`;
  }
}
