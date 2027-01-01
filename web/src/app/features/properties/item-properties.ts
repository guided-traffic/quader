import { ChangeDetectionStrategy, Component, DestroyRef, computed, inject, input, resource } from '@angular/core';
import { AgentForms } from '../../shared/agent-fill';
import { RouterLink } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import { ItemProperties, PropertiesApi } from '../../api/properties-api';
import { isApiError } from '../../api/problem';
import { LIVE_SLOW_MS, live, refreshResource } from '../../core/live-refresh';
import { filesCommands } from '../../core/project-links';
import { SessionStore } from '../../core/session-store';
import { ErrorNotice } from '../../shared/error-notice';
import { failureOf, valueOf } from '../../shared/paged-resource';
import { QuaderDialog } from '../../shared/ui/dialog';
import { Help } from '../../shared/ui/help';
import { LiteralText } from '../../shared/ui/literal-text';
import { Loading } from '../../shared/ui/loading';
import { PropertiesDialog, PropertiesDialogData } from './properties-dialog';
import { splitProperties } from './property-rules';

/** Where the block reads: the repository and the path, or, where the holder refuses the reader, a virtual repository that serves it. */
interface Read {
  readonly repository: string;
  readonly path: string;
  readonly through: readonly string[];
}

/** The read of the block: at the repository, else through the first virtual repository that answers (Q-STOR-626). */
async function readProperties(api: PropertiesApi, r: Read): Promise<ItemProperties> {
  try {
    return await api.read(r.repository, r.path);
  } catch (e) {
    if (!isApiError(e) || e.status !== 404 || r.through.length === 0) throw e;
    for (const v of r.through) {
      try {
        const read = await api.read(v, r.path);
        // The member is named by its key where it lies in the virtual repository's project (Quader-Resolved-From).
        const from = read.resolvedFrom;
        return from && !from.includes('/') ? { ...read, resolvedFrom: `${v.slice(0, v.indexOf('/'))}/${from}` } : read;
      } catch (inner) {
        if (!isApiError(inner) || inner.status !== 404) throw inner;
      }
    }
    throw e;
  }
}

/**
 * The block **Properties** of a file, a folder or a version (storage.md R-STOR-020, Q-UI-1840): the item's own keys with their
 * values, then under **Set by Quader** the keys below a reserved namespace (`quader.`, `npm.`), read only, the same for every format. A
 * version's block, its lead file's properties, leaves out the keys that describe one file (`fileKeys`: a provider zip's platform, Q-UI-2065). It
 * reads when it is shown (in a closed section, only once that is open) and again while it is seen (R-UI-213). A value stands in the order
 * of its characters, a bidirectional control in it as a mark (`<quader-literal-text>`, Q-STOR-80000). A holder of `annotate`
 * gets **Edit properties**, the editor with the repository's property sets. Through a virtual repository the keys are its member's,
 * named with a link, and nothing is changed here.
 */
@Component({
  selector: 'quader-item-properties',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [ErrorNotice, Help, LiteralText, Loading, RouterLink],
  template: `
    <div class="props-head">
      @if (level() === 2) {
        <h2 class="props-heading" i18n="@@props.heading">Properties</h2>
      } @else {
        <h3 class="props-heading" i18n="@@props.heading">Properties</h3>
      }
      @if (mayEdit()) {
        <button class="btn btn-default" type="button" data-testid="props-edit" (click)="edit()">
          <span class="material-icons" aria-hidden="true">edit</span>
          <ng-container i18n="@@props.edit">Edit properties</ng-container>
        </button>
      }
    </div>
    @if (failure(); as f) {
      <quader-error-notice [error]="f" (retry)="failure.retry()" />
    } @else if (value(); as v) {
      @if (v.resolvedFrom; as member) {
        <p class="hint props-from" data-testid="props-from">
          <span class="material-icons inline" aria-hidden="true">call_split</span><ng-container i18n="@@props.from">From</ng-container>&ngsp;<a
            [routerLink]="memberLink(member)"
            translate="no"
            >{{ member }}</a
          ><ng-container i18n="@@props.from-read-only">: read only here, change them in that repository.</ng-container>
        </p>
      }
      @if (split().own.length > 0) {
        <dl class="facts props-own" data-testid="props-own">
          @for (e of split().own; track e.key) {
            <dt><code translate="no">{{ e.key }}</code></dt>
            <dd class="props-values">
              @for (value of e.values; track $index) {
                <code class="props-value" translate="no"><quader-literal-text [text]="value === '' ? '&quot;&quot;' : value" /></code>&ngsp;
              }
            </dd>
          }
        </dl>
      } @else {
        <p class="hint props-none" data-testid="props-none">{{ noneText() }}</p>
      }
      @if (split().reserved.length > 0) {
        <h4 class="props-reserved-heading"
          ><span class="help-anchor" i18n="@@props.reserved">Set by Quader</span><quader-help [text]="reservedHelp" [about]="reservedName"
        /></h4>
        <dl class="facts props-reserved" data-testid="props-reserved">
          @for (g of split().reserved; track g.prefix) {
            @for (e of g.entries; track e.key) {
              <dt>
                <code translate="no"><span class="props-namespace">{{ g.prefix }}</span>{{ e.key.slice(g.prefix.length) }}</code>
              </dt>
              <dd class="props-values">
                @for (value of e.values; track $index) {
                  <code class="props-value" translate="no"><quader-literal-text [text]="value === '' ? '&quot;&quot;' : value" /></code>&ngsp;
                }
              </dd>
            }
          }
        </dl>
      }
    } @else if (shown()) {
      <quader-loading i18n="@@props.loading">Loading the properties.</quader-loading>
    }
  `,
  styles: `
    /* The headings and the lists stand in the panel's grid of facts (fact-groups): the lists share its term column. */
    :host {
      display: contents;
    }
    /* Everything of the block but the lists stands across the grid's two columns, as the panel's other headings do. */
    :host-context(.fact-groups) > * {
      grid-column: 1 / -1;
    }
    .props-head {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--quader-space-2) var(--quader-space-4);
      margin-block: var(--quader-space-4) var(--quader-space-2);
    }
    .props-heading {
      margin: 0;
    }
    /* Among a version's sections, as their headings (package-version-view.scss). */
    h2.props-heading {
      font: var(--quader-type-title-medium);
    }
    .props-head:has(h2) {
      margin-block-start: var(--quader-space-5);
    }
    :host-context(.fact-groups) dl.facts {
      grid-column: 1 / -1;
      grid-template-columns: subgrid;
    }
    .props-values {
      display: flex;
      flex-wrap: wrap;
      gap: var(--quader-space-1);
    }
    /* Each value apart from the next, a value may hold a space: a line drawn inside, which takes no room. */
    .props-value {
      padding-inline: var(--quader-space-1);
      border-radius: 4px;
      box-shadow: inset 0 0 0 1px var(--quader-border);
      overflow-wrap: anywhere;
    }
    .props-namespace {
      color: var(--quader-text-muted);
    }
    .props-reserved-heading {
      margin-block: var(--quader-space-3) var(--quader-space-2);
      font-size: var(--quader-text-size);
      font-weight: 600;
    }
    .props-none,
    .props-from {
      margin-block: 0 var(--quader-space-2);
    }
  `,
})
export class ItemPropertiesBlock {
  private readonly api = inject(PropertiesApi);
  private readonly session = inject(SessionStore);
  private readonly dialog = inject(QuaderDialog);

  /** `<project>/<key>` of the repository that holds the item. */
  readonly repository = input.required<string>();
  readonly path = input.required<string>();
  /** What the editor names the item by where its own name is a hash (R-UI-283); else its own name. */
  readonly title = input<string>();
  /** A folder: the editor offers to change everything below it too. */
  readonly folder = input(false);
  /** Read only now: the block stands in a closed section until it is opened (details on demand). */
  readonly shown = input(true);
  /** The level of the heading: 3 inside a section's Details, 2 among a version's sections. */
  readonly level = input<2 | 3>(3);
  /** The repository may change properties at all: false for a virtual repository, whose properties are its members' (422). */
  readonly writable = input(true);
  /** Virtual repositories that serve the item, read where the repository refuses the reader (a version's holders). */
  readonly through = input<readonly string[]>([]);
  /** The block of a version, its lead file's properties: the keys that describe one file are left out (Q-UI-2065). */
  readonly version = input(false);

  private readonly params = computed<Read | undefined>(() =>
    this.shown() ? { repository: this.repository(), path: this.path(), through: this.through() } : undefined,
  );
  protected readonly read = resource({ params: () => this.params(), loader: ({ params }) => readProperties(this.api, params) });
  protected readonly value = computed(() => valueOf(this.read));
  protected readonly failure = failureOf(this.read);
  protected readonly split = computed(() => {
    const v = this.value();
    if (!v) return { own: [], reserved: [] };
    const shown = this.version()
      ? Object.fromEntries(Object.entries(v.properties).filter(([key]) => !v.fileKeys.includes(key)))
      : v.properties;
    return splitProperties(shown, v.reservedPrefixes);
  });

  /** Whether the reader may set properties here (`annotate` on the path, R-UI-005), never through a virtual repository. */
  private readonly annotate = resource({
    params: () => (this.shown() && this.writable() ? { repository: this.repository(), path: this.path() } : undefined),
    loader: async ({ params }) => (await this.session.check([{ repository: params.repository, path: params.path, action: 'annotate' }]))[0] === true,
  });
  protected readonly mayEdit = computed(() => valueOf(this.annotate) === true && this.value() !== undefined && !this.value()?.resolvedFrom);

  protected readonly noneText = computed(() => (this.folder() ? $localize`:@@props.none-folder:This folder has no properties.` : $localize`:@@props.none:No properties.`));
  protected readonly reservedName = $localize`:@@props.reserved:Set by Quader`;
  protected readonly reservedHelp = $localize`:@@props.reserved-help:Quader and the format write the keys below quader. and below the format's own namespace. Nobody changes them.`;

  protected memberLink(member: string): string[] {
    return filesCommands(member, this.path().split('/'));
  }

  private readonly live = live({
    reload: () => {
      const p = this.params();
      return p ? refreshResource(this.read, () => readProperties(this.api, p)) : undefined;
    },
    every: () => LIVE_SLOW_MS,
    when: () => this.shown(),
  });

  constructor() {
    // The editor opens for the assistant as by its button (R-AGENT-011).
    inject(AgentForms).registerOpener(
      'patchItemProperties',
      () => (this.mayEdit() ? void this.edit() : 'Only a caller who may annotate the item edits its properties.'),
      inject(DestroyRef),
    );
  }

  protected async edit(): Promise<void> {
    const v = this.value();
    if (!v) return;
    const data: PropertiesDialogData = {
      repository: this.repository(),
      path: this.path(),
      title: this.title(),
      folder: this.folder(),
      own: this.split().own,
      reservedPrefixes: v.reservedPrefixes,
    };
    const ref = this.dialog.open<PropertiesDialog, PropertiesDialogData, boolean>(PropertiesDialog, { data, width: '44rem', maxWidth: '95vw' });
    if (await firstValueFrom(ref.closed)) await this.live.now();
  }
}
