import { CdkMenu, CdkMenuItemRadio, CdkMenuTrigger } from '@angular/cdk/menu';
import { DOCUMENT } from '@angular/common';
import { TimePipe } from '../app/shared/time-pipe';
import { Component, computed, inject, signal } from '@angular/core';
import { RouterLink, RouterOutlet } from '@angular/router';
import { LegalStore } from '../app/core/legal-store';
import { LIVE_IDLE_MS, LIVE_SLOW_MS, live } from '../app/core/live-refresh';
import { BASTION_MARK } from '../app/shared/brand/mark-geometry';
import { QuaderMark } from '../app/shared/brand/quader-mark';
import { ErrorNotice } from '../app/shared/error-notice';
import { LegalBar } from '../app/shared/legal-bar';
import { Notices } from '../app/shared/notices';
import { followsWords, formatTime } from '../app/shared/time-format';
import { Loading } from '../app/shared/ui/loading';
import { BastionLanguages } from './data/languages';
import { BastionScheme } from './data/scheme';
import { BastionStateStore } from './data/state';
import { BastionTrail } from './data/trail';

/**
 * The shell of the Bastion's application (R-UI-227): the Bastion's mark and name (Q-UI-1617), the language and the mode in the top
 * bar (a list of the served languages, a toggle between light and dark); the band of an old state above the page; the way from the start to the page (R-UI-273), which each page binds
 * (`BastionTrail`); the page or, while the Bastion has no catalogue to show, its sentence; and the footer
 * with the legal bar: the imprint, the privacy notice (each opens its drawer) and "As of" with the time of the state. It names nothing of the main installation (W-35's B.13). It reads the state at the
 * idle cadence of a live view (R-UI-213), every 30 s while the Bastion is not ready, and never asks for a reload.
 */
@Component({
  selector: 'quader-root',
  imports: [
    CdkMenu,
    CdkMenuItemRadio,
    CdkMenuTrigger,
    TimePipe,
    ErrorNotice,
    LegalBar,
    Loading,
    Notices,
    QuaderMark,
    RouterLink,
    RouterOutlet,
  ],
  template: `
    <a class="skip-link" href="#main" (click)="skipToMain($event)" i18n="@@shell.skip">Skip to main content</a>
    <header class="topbar">
      <div class="topbar-start">
        <a class="product" routerLink="/">
          <quader-mark class="product-mark" [mark]="bastionMark" />
          <!-- The lockup the owner chose (Q-UI-1617's name): "Bastion", and "by Quader" beneath it in spaced capitals; the words stay lower
               case in the markup, so a screen reader says words, not letters. -->
          <span class="product-name">
            <span class="product-word" translate="no">Bastion</span>&ngsp;<span class="product-maker" translate="no">by Quader</span>
          </span>
        </a>
      </div>
      <span></span>
      <div class="topbar-actions">
        @if (languages.all.length > 1) {
          <!-- The language in force; the list opens the same address in another one (Q-UI-5). A crawler finds the languages in the page's
               head (bastion.md R-BAS-121). -->
          <button type="button" class="btn btn-tertiary language-button" [cdkMenuTriggerFor]="languageMenu" [attr.aria-label]="languageLabel" [attr.title]="languageLabel">
            <span class="material-icons" aria-hidden="true">translate</span>
            <span class="topbar-label" translate="no">{{ languages.current.name }}</span>
            <span class="material-icons" aria-hidden="true">arrow_drop_down</span>
          </button>
        }
        <!-- The main installation's toggle (R-UI-002); here the choice is kept in the browser while it differs from the system. -->
        <button
          type="button"
          class="btn btn-icon topbar-icon scheme-toggle"
          [attr.aria-label]="schemeToggle().label"
          [attr.title]="schemeToggle().label"
          (click)="scheme.toggle()"
        >
          <span class="material-icons" aria-hidden="true">{{ schemeToggle().icon }}</span>
        </button>
      </div>
    </header>

    <ng-template #languageMenu>
      <div class="menu" cdkMenu>
        @for (l of languages.all; track l.code) {
          <button
            type="button"
            class="menu-item"
            cdkMenuItemRadio
            [cdkMenuItemChecked]="l === languages.current"
            [attr.lang]="l.code"
            (cdkMenuItemTriggered)="languages.open(l.code)"
          >
            <span class="material-icons" aria-hidden="true">{{ l === languages.current ? 'check' : '' }}</span>
            <span translate="no">{{ l.name }}</span>
          </button>
        }
      </div>
    </ng-template>

    <div class="frame bare-frame">
      <div class="panel">
        @if (store.state()?.stale) {
          <!-- W-35's B.2b: older than stale_after, the band says how old; it names no party. -->
          <section class="stale-band" role="status" data-nosnippet>
            <span class="material-icons icon" aria-hidden="true">schedule</span>
            <p i18n="@@bastion.stale">This information is from {{ confirmedAt() | time }}. Newer information is not available right now.</p>
          </section>
        }
        @if (trail.steps().length > 1 && store.settled() && !store.notReady() && !store.off()) {
          <!-- The way from the start to the page (R-UI-273, W-40's D20), as the main installation draws it above the page. -->
          <nav class="breadcrumbs" i18n-aria-label="@@shell.breadcrumbs" aria-label="Breadcrumb">
            <ol>
              @for (step of trail.steps(); track $index) {
                <li>
                  @if (step.commands; as to) {
                    <a [routerLink]="to" [attr.translate]="step.literal ? 'no' : null">{{ step.label }}</a>
                  } @else {
                    <span aria-current="page" [attr.translate]="step.literal ? 'no' : null">{{ step.label }}</span>
                  }
                </li>
              }
            </ol>
          </nav>
        }
        <main id="main" tabindex="-1">
          <div class="content">
            @if (store.notReady()) {
              <section class="not-ready" aria-labelledby="not-ready-heading">
                <h1 id="not-ready-heading" i18n="@@bastion.not-ready.heading">Not available right now</h1>
                <p i18n="@@bastion.not-ready.text">This page is not available right now. Try again in a few minutes.</p>
                <p class="muted" i18n="@@bastion.not-ready.again">The page tries again by itself.</p>
              </section>
            } @else if (store.off() && store.failure(); as failure) {
              <quader-error-notice [error]="failure" />
            } @else if (!store.settled()) {
              <quader-loading size="page" i18n="@@bastion.loading">Loading.</quader-loading>
            } @else {
              <router-outlet />
            }
            @if (!legal.empty() || confirmedAt()) {
              <footer class="bastion-footer">
                <quader-legal-bar>
                  @if (confirmedAt(); as at) {
                    <!-- The time of the state the pages show (the owner, 2026-12-02: "Datum, Uhrzeit (ohne Wochentag, ohne Sekunde) der
                         letzten Aktualisierung"), its full form in the title; read again with the state, so it changes in place. -->
                    <p class="as-of" data-nosnippet>
                      {{ asOfWords }}&ngsp;<time [attr.datetime]="at" [attr.title]="at | time"
                        >{{ asOf() }}</time
                      >
                    </p>
                  }
                </quader-legal-bar>
              </footer>
            }
          </div>
        </main>
      </div>
    </div>
    <quader-notices />
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      block-size: 100dvh;
    }

    /* The lockup (Q-UI-1617): the tower, 10 px, then two lines left-aligned: "Bastion" in the bar's Bold, "by Quader" beneath it small,
       spaced and in the frame's muted tone (4.5:1 on the bar in both schemes, palette.spec.ts). Below 22.5 rem the shell hides the name. */
    .product {
      gap: 0.625rem;
    }

    .product-name {
      display: flex;
      flex-direction: column;
      align-items: flex-start;
    }

    .product-word {
      line-height: 1.25rem;
    }

    .product-maker {
      color: var(--quader-nav-fg-muted);
      font-size: 0.59375rem;
      font-weight: 600;
      letter-spacing: 0.12em;
      line-height: 0.8125rem;
      text-transform: uppercase;
    }

    /* The banner's form and colours of a warning (shared/banner.ts): the icon a line high on the first line of a text that wraps. */
    .stale-band {
      display: flex;
      align-items: flex-start;
      gap: var(--quader-space-2);
      padding: var(--quader-space-2) var(--quader-space-4);
      background: var(--quader-badge-warn-bg);
      color: var(--quader-badge-warn-fg);

      p {
        margin: 0;
      }

      .icon {
        flex: none;
        font-size: 1.25em;
        line-height: var(--quader-line);
      }
    }

    /* The footer stands at the end of a short page (R-UI-226's rule): the column is at least the panel high. */
    .content {
      box-sizing: border-box;
      min-block-size: 100%;
    }

    .not-ready h1 {
      margin: 0 0 var(--quader-space-4);
      font: var(--quader-type-title-large);
    }

    .muted {
      color: var(--quader-text-muted);
    }

    .bastion-footer {
      margin-block-start: auto;
      padding-block-start: var(--quader-space-8);
    }

    .as-of {
      margin: 0;
    }
  `,
})
export class BastionApp {
  protected readonly bastionMark = BASTION_MARK;
  protected readonly store = inject(BastionStateStore);
  protected readonly trail = inject(BastionTrail);
  protected readonly legal = inject(LegalStore);
  protected readonly languages = inject(BastionLanguages);
  protected readonly scheme = inject(BastionScheme);
  private readonly document = inject(DOCUMENT);

  protected readonly languageLabel = $localize`:@@bastion.language:Language: ${this.languages.current.name}:language:`;
  /** The toggle's icon and name: the mode it switches to. */
  protected readonly schemeToggle = computed(() =>
    this.scheme.shown() === 'dark'
      ? { icon: 'light_mode', label: $localize`:@@bastion.scheme.to-light:Switch to light mode` }
      : { icon: 'dark_mode', label: $localize`:@@bastion.scheme.to-dark:Switch to dark mode` },
  );
  protected readonly confirmedAt = computed(() => this.store.state()?.confirmedAt ?? null);
  /** The time of the shell's last live tick (R-UI-213): what "Today" of the "As of" compares, so it turns into the date after midnight. */
  private readonly now = signal(Date.now());
  /** The words before the state's time: English "As of", German "Stand:". */
  protected readonly asOfWords = $localize`:@@bastion.as-of:As of`;
  /**
   * The state's time to the minute (the formatter's `stamp`), "As of today 8:49 AM" and "Stand: Heute 8:49 Uhr" on the reader's today:
   * today's word cased by the words before it (Q-UI-2419).
   */
  protected readonly asOf = computed(() =>
    formatTime(this.confirmedAt(), { part: 'stamp', now: this.now(), inSentence: followsWords(this.asOfWords) }),
  );

  constructor() {
    void this.store.refresh();
    // Every tick moves the clock of "As of" first, so a failed read turns "Today" into the date after midnight as well.
    live({
      reload: () => {
        this.now.set(Date.now());
        return this.store.refresh();
      },
      every: () => (this.store.notReady() ? LIVE_SLOW_MS : LIVE_IDLE_MS),
    });
  }

  protected skipToMain(event: Event): void {
    event.preventDefault();
    this.document.getElementById('main')?.focus();
  }
}
