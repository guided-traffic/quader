import { CdkTrapFocus } from '@angular/cdk/a11y';
import { CdkConnectedOverlay, CdkOverlayOrigin } from '@angular/cdk/overlay';
import { DOCUMENT } from '@angular/common';
import { Component, DestroyRef, ElementRef, computed, inject, input, linkedSignal, resource, signal, viewChild } from '@angular/core';
import { REPOSITORIES_SHOWN } from '../../core/repositories-shown';
import { AddressField } from '../../shared/address-field';
import { TabGroup, TabPage } from '../../shared/ui/tabs';
import { MARGIN, POSITIONS, placePanel } from './client-command-menu';
import { DESTINATIONS } from './destinations';
import { BADGE_CHECKS, BadgeCheck, BadgeHost, BadgeTarget, SnippetForm, badgeHosts, badgeSnippet, previewAddress } from './status-badges';

let nextId = 0;

/** A repository the badge may name, with the hosts its snippet may name. */
interface Offered {
  readonly repository: string;
  readonly hosts: readonly BadgeHost[];
}

/**
 * The panel **Badge** of a public package's page and of a version's (api-and-ui.md R-API-087's snippet): a button beside the commands'
 * that opens a panel hung from it, as the commands' panel opens (`<quader-client-command-menu>`), with the three status badges as they
 * are now and, a tab each for Markdown and HTML, the snippet of each to copy in the product's copyable field (`<quader-address-field>`),
 * the picture wrapped in a link to the package's page. Its version is the page's where the page's address names one, else the newest.
 *
 * Offered only where a badge answers a state: a repository whose artifacts are public at the main installation, and at a Bastion what it
 * distributes; for anything else there is no button. The snippet names the Bastion's host where a Bastion distributes the repository (the
 * internet-facing door another site reaches), else this installation's; a select **Host** stands where several do, the first chosen, and
 * a select **Repository** where several public repositories hold the package. The preview loads each picture from the door that serves
 * the page, which draws a state as every door does.
 */
@Component({
  selector: 'quader-status-badge-menu',
  imports: [AddressField, CdkOverlayOrigin, CdkConnectedOverlay, CdkTrapFocus, TabGroup, TabPage],
  template: `
    @if (chosen(); as c) {
      <span cdkOverlayOrigin #origin="cdkOverlayOrigin">
        <button
          #trigger
          type="button"
          class="btn btn-default badge-trigger"
          aria-haspopup="dialog"
          [attr.aria-expanded]="open()"
          [attr.aria-controls]="open() ? panelId : null"
          (click)="toggle()"
        >
          <ng-container i18n="@@pkg.status-badges.button">Badge</ng-container
          ><span class="material-icons" aria-hidden="true">keyboard_arrow_down</span>
        </button>
      </span>
      <ng-template
        cdkConnectedOverlay
        [cdkConnectedOverlayOrigin]="origin"
        [cdkConnectedOverlayOpen]="open()"
        [cdkConnectedOverlayPositions]="positions"
        [cdkConnectedOverlayPush]="true"
        [cdkConnectedOverlayViewportMargin]="margin"
        [cdkConnectedOverlayDisableClose]="true"
        cdkConnectedOverlayPanelClass="client-command-pane"
        (attach)="opened()"
        (detach)="close(true)"
        (overlayOutsideClick)="outside($event)"
        (overlayKeydown)="keydown($event)"
      >
        <div #panel class="menu badge-panel" role="dialog" tabindex="-1" [id]="panelId" [attr.aria-label]="panelLabel()" cdkTrapFocus>
          @if ((repositoriesShown() && offered().length > 1) || c.hosts.length > 1) {
            <div class="badge-selects">
              @if (repositoriesShown() && offered().length > 1) {
                <label class="badge-select">
                  <span i18n="@@pkg.install.repository">Repository</span>
                  <select class="select-input" (change)="pickRepository($event)">
                    @for (o of offered(); track o.repository) {
                      <option [value]="o.repository" [selected]="o.repository === c.repository" translate="no">{{ o.repository }}</option>
                    }
                  </select>
                </label>
              }
              @if (c.hosts.length > 1) {
                <label class="badge-select">
                  <span i18n="@@pkg.status-badges.host">Host</span>
                  <select class="select-input" (change)="pickHost($event)">
                    @for (h of c.hosts; track h.base; let i = $index) {
                      <option [value]="i" [selected]="i === hostIndex()" translate="no">{{ hostName(h) }}</option>
                    }
                  </select>
                </label>
              }
            </div>
          }
          <quader-tab-group [(selectedIndex)]="chosenTab" [keepAll]="true" [compact]="true">
            @for (f of forms; track f.form) {
              <quader-tab [label]="f.label">
                <ul class="badge-list">
                  @for (check of checks; track check) {
                    <li class="badge-row">
                      <img class="badge-preview" [src]="preview(c.repository, check)" [alt]="checkLabel(check)" height="20" />
                      <quader-address-field
                        [value]="snippet(c, check, f.form)"
                        [label]="fieldLabel(check, f.label)"
                        [copyLabel]="copyLabel(check, f.label)"
                      />
                    </li>
                  }
                </ul>
              </quader-tab>
            }
          </quader-tab-group>
        </div>
      </ng-template>
    }
  `,
  styles: `
    :host {
      display: inline-block;
    }
    .badge-trigger {
      gap: var(--quader-space-1);
      padding-inline-end: var(--quader-space-1);
      white-space: nowrap;
    }
    .badge-trigger .material-icons {
      font-size: 1rem;
    }
    /* The panel of the commands' menu, the menu's fill: 40 rem, never wider than the window less its margins. A snippet is longer than
       any panel; its field shows its start and scrolls inside, and its copy button takes it whole. */
    .badge-panel {
      --quader-surface: var(--quader-menu-bg);
      box-sizing: border-box;
      inline-size: min(40rem, calc(100vw - 2rem));
      max-block-size: calc(100vh - 2rem);
      overflow-y: auto;
      padding: var(--quader-space-1) var(--quader-space-3) var(--quader-space-3);
    }
    .badge-panel:focus {
      outline: none;
    }
    .badge-panel:focus-visible {
      outline: var(--quader-focus-ring);
      outline-offset: 2px;
    }
    .badge-selects {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--quader-space-2) var(--quader-space-4);
      padding-block: var(--quader-space-2);
    }
    .badge-select {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--quader-space-1) var(--quader-space-2);
      min-inline-size: 0;
      max-inline-size: 100%;
      font-size: 0.875rem;
      font-weight: 600;
    }
    .badge-select .select-input {
      flex: 0 1 auto;
      inline-size: auto;
      min-inline-size: 0;
      max-inline-size: 100%;
      font-weight: 400;
    }
    .badge-list {
      display: flex;
      flex-direction: column;
      gap: var(--quader-space-3);
      margin: 0;
      padding: var(--quader-space-3) 0 0;
      list-style: none;
    }
    /* Each picture at its own size, 20 px high as drawn, above its snippet: the symbols of the three stand as tall as each other. */
    .badge-row {
      display: flex;
      flex-direction: column;
      align-items: flex-start;
      gap: var(--quader-space-1);
    }
    .badge-preview {
      display: block;
      block-size: 20px;
      inline-size: auto;
    }
  `,
})
export class StatusBadgeMenu {
  readonly format = input.required<string>();
  readonly name = input.required<string>();
  /** The version the page's address names; null for the newest, which the badge follows as new versions arrive. */
  readonly version = input<string | null>(null);
  /** The repositories that hold the package or version, the one a client takes first first (`<project>/<key>`). */
  readonly repositories = input.required<readonly string[]>();

  protected readonly positions = POSITIONS;
  protected readonly margin = MARGIN;
  protected readonly panelId = `status-badges-${nextId++}`;
  protected readonly open = signal(false);
  protected readonly checks = BADGE_CHECKS;
  protected readonly forms: readonly { readonly form: SnippetForm; readonly label: string }[] = [
    { form: 'markdown', label: 'Markdown' },
    { form: 'html', label: 'HTML' },
  ];
  protected readonly chosenTab = signal(0);
  protected readonly repositoriesShown = inject(REPOSITORIES_SHOWN);

  /** The main installation's reads of a repository's destinations; null in the Bastion's application, which is the door itself. */
  private readonly destinationReads = inject(DESTINATIONS);
  private readonly pageOrigin = inject(DOCUMENT).location.origin;

  /** The repositories a badge answers a state for, each with its hosts: read with the page, so the button stands only where it works. */
  private readonly read = resource({
    params: () => ({ repositories: this.repositories() }),
    loader: async ({ params }): Promise<Offered[]> => {
      const reads = this.destinationReads;
      const hosts = await Promise.all(
        params.repositories.map((r) => (reads ? reads.of(r).then((d) => badgeHosts(d, this.pageOrigin)).catch(() => null) : badgeHosts(null, this.pageOrigin))),
      );
      return params.repositories.flatMap((repository, i) => {
        const h = hosts[i];
        return h ? [{ repository, hosts: h }] : [];
      });
    },
  });
  protected readonly offered = computed<readonly Offered[]>(() => (this.read.hasValue() ? this.read.value() : []));
  /** The picked repository; null: the first offered. */
  private readonly pickedRepository = signal<string | null>(null);
  protected readonly chosen = computed<Offered | null>(() => {
    const all = this.offered();
    return all.find((o) => o.repository === this.pickedRepository()) ?? all[0] ?? null;
  });
  /** The picked host of the chosen repository, the first by default and again when the repository changes. */
  protected readonly hostIndex = linkedSignal(() => {
    this.chosen();
    return 0;
  });
  private readonly door = computed<BadgeHost['door']>(() => (this.destinationReads ? 'main' : 'bastion'));

  protected readonly panelLabel = computed(() => $localize`:@@pkg.status-badges.label:Status badges of ${this.name()}:name:`);

  private readonly trigger = viewChild<ElementRef<HTMLButtonElement>>('trigger');
  private readonly panel = viewChild<ElementRef<HTMLElement>>('panel');
  private readonly overlay = viewChild(CdkConnectedOverlay);
  private readonly originRef = viewChild(CdkOverlayOrigin);
  private shift = 0;
  private resized: ResizeObserver | null = null;

  constructor() {
    inject(DestroyRef).onDestroy(() => this.resized?.disconnect());
  }

  private target(repository: string): BadgeTarget {
    return { repository, format: this.format(), name: this.name(), version: this.version() };
  }

  protected preview(repository: string, check: BadgeCheck): string {
    return previewAddress(this.door(), this.target(repository), check);
  }

  protected snippet(c: Offered, check: BadgeCheck, form: SnippetForm): string {
    const host = c.hosts[this.hostIndex()] ?? c.hosts[0]!;
    return badgeSnippet(host, this.target(c.repository), check, form);
  }

  protected hostName(h: BadgeHost): string {
    try {
      return new URL(h.base).host;
    } catch {
      return h.base;
    }
  }

  protected checkLabel(check: BadgeCheck): string {
    switch (check) {
      case 'vulnerabilities':
        return $localize`:@@pkg.status-badges.check.vulnerabilities:Vulnerabilities`;
      case 'malware':
        return $localize`:@@pkg.status-badges.check.malware:Malware scan`;
      case 'signature':
        return $localize`:@@pkg.status-badges.check.signature:Signature`;
    }
  }

  protected fieldLabel(check: BadgeCheck, form: string): string {
    return $localize`:@@pkg.status-badges.field:${form}:form: of the badge ${this.checkLabel(check)}:check:`;
  }

  protected copyLabel(check: BadgeCheck, form: string): string {
    return $localize`:@@pkg.status-badges.copy:Copy the ${form}:form: of the badge ${this.checkLabel(check)}:check:`;
  }

  protected pickRepository(event: Event): void {
    this.pickedRepository.set((event.target as HTMLSelectElement).value);
  }

  protected pickHost(event: Event): void {
    this.hostIndex.set(Number((event.target as HTMLSelectElement).value));
  }

  protected toggle(): void {
    if (this.open()) {
      this.close(true);
      return;
    }
    this.open.set(true);
  }

  /** The panel takes the focus as it opens and is placed again as it grows, as the commands' panel is. */
  protected opened(): void {
    queueMicrotask(() => {
      const panel = this.panel()?.nativeElement ?? document.getElementById(this.panelId);
      panel?.focus({ preventScroll: true });
      this.place(panel);
      if (panel && typeof ResizeObserver !== 'undefined') {
        this.resized?.disconnect();
        this.resized = new ResizeObserver(() => this.place(panel));
        this.resized.observe(panel);
      }
    });
  }

  private place(panel: HTMLElement | null): void {
    const origin = this.originRef()?.elementRef.nativeElement;
    if (origin) this.shift = placePanel(this.overlay()?.overlayRef, origin, panel, this.shift);
  }

  /** Closes the panel; the focus goes back to the button when it was in the panel or nowhere. */
  close(restore: boolean): void {
    if (!this.open()) return;
    const active = document.activeElement;
    const panel = this.panel()?.nativeElement;
    const lost = !active || active === document.body || (panel?.contains(active) ?? false);
    this.resized?.disconnect();
    this.resized = null;
    this.open.set(false);
    if (restore && lost) this.trigger()?.nativeElement.focus({ preventScroll: true });
  }

  protected keydown(event: KeyboardEvent): void {
    if (event.key !== 'Escape' || event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;
    event.preventDefault();
    this.close(true);
  }

  protected outside(event: MouseEvent): void {
    if (this.trigger()?.nativeElement.contains(event.target as Node)) return;
    this.close(true);
  }
}
