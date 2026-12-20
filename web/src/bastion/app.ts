import { CdkMenu, CdkMenuItemRadio, CdkMenuTrigger } from '@angular/cdk/menu';
import { DOCUMENT } from '@angular/common';
import { TimePipe } from '../app/shared/time-pipe';
import { Component, LOCALE_ID, computed, inject, signal } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { NavigationEnd, Router, RouterLink, RouterOutlet } from '@angular/router';
import { filter, map } from 'rxjs';
import { LegalStore } from '../app/core/legal-store';
import { LIVE_IDLE_MS, LIVE_SLOW_MS, live } from '../app/core/live-refresh';
import { BrowserStorage } from '../app/core/storage';
import { BASTION_MARK } from '../app/shared/brand/mark-geometry';
import { QuaderMark } from '../app/shared/brand/quader-mark';
import { ErrorNotice } from '../app/shared/error-notice';
import { LegalBar } from '../app/shared/legal-bar';
import { Notices } from '../app/shared/notices';
import { followsWords, formatTime } from '../app/shared/time-format';
import { Loading } from '../app/shared/ui/loading';
import { BastionStateStore } from './data/state';
import { BastionTrail } from './data/trail';

type Scheme = 'light' | 'dark';

/** The key of the visitor's mode in the browser (W-35's B.7: no cookie, a choice kept in the browser alone). */
const SCHEME_KEY = 'quader.scheme';

/**
 * The shell of the Bastion's application (R-UI-227): the Bastion's mark and name (Q-UI-1617), the mode and the language in the top
 * bar; the band of an old state above the page; the way from the start to the page (R-UI-273), which each page binds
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
        <!-- The other language: the same address in the other build (Q-UI-5), a link a crawler follows too. -->
        <a class="btn btn-tertiary language-link" [href]="otherLanguage()" [attr.hreflang]="otherLocale" [attr.lang]="otherLocale">
          <span class="material-icons" aria-hidden="true">translate</span>
          <span class="topbar-label">{{ otherLocaleName }}</span>
        </a>
        <button
          type="button"
          class="btn btn-icon topbar-icon"
          [cdkMenuTriggerFor]="schemeMenu"
          i18n-aria-label="@@shell.scheme"
          aria-label="Mode"
          i18n-title="@@shell.scheme"
          title="Mode"
        >
          <span class="material-icons" aria-hidden="true">contrast</span>
        </button>
      </div>
    </header>

    <ng-template #schemeMenu>
      <div class="menu scheme-menu" cdkMenu>
        @for (t of schemes; track t.value) {
          <button
            type="button"
            class="menu-item"
            cdkMenuItemRadio
            [cdkMenuItemChecked]="scheme() === t.value"
            (cdkMenuItemTriggered)="setScheme(t.value)"
          >
            <span class="material-icons" aria-hidden="true">{{ scheme() === t.value ? 'check' : t.icon }}</span>
            <span>{{ t.label }}</span>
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
  private readonly storage = inject(BrowserStorage);
  private readonly document = inject(DOCUMENT);
  private readonly router = inject(Router);
  private readonly locale: 'en' | 'de' = inject(LOCALE_ID).startsWith('de') ? 'de' : 'en';

  protected readonly otherLocale = this.locale === 'de' ? 'en' : 'de';
  /** The other language in its own words, as a language switch names it. */
  protected readonly otherLocaleName = this.locale === 'de' ? 'English' : 'Deutsch';
  protected readonly schemes: readonly { value: Scheme | null; label: string; icon: string }[] = [
    { value: null, label: $localize`:@@shell.scheme.system:Follow the system`, icon: 'brightness_auto' },
    { value: 'light', label: $localize`:@@shell.scheme.light:Light`, icon: 'light_mode' },
    { value: 'dark', label: $localize`:@@shell.scheme.dark:Dark`, icon: 'dark_mode' },
  ];
  protected readonly scheme = signal<Scheme | null>(null);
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

  private readonly url = toSignal(
    this.router.events.pipe(
      filter((e): e is NavigationEnd => e instanceof NavigationEnd),
      map((e) => e.urlAfterRedirects),
    ),
    { initialValue: this.router.url },
  );
  /** The same address in the other language's build: `/ui/<locale>/<route>`. */
  protected readonly otherLanguage = computed(() => `/ui/${this.otherLocale}${this.url() === '/' ? '/' : this.url()}`);

  constructor() {
    const stored = this.storage.get('local', SCHEME_KEY);
    this.applyScheme(stored === 'light' || stored === 'dark' ? stored : null);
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

  protected setScheme(scheme: Scheme | null): void {
    this.applyScheme(scheme);
    if (scheme === null) this.storage.remove('local', SCHEME_KEY);
    else this.storage.set('local', SCHEME_KEY, scheme);
  }

  private applyScheme(scheme: Scheme | null): void {
    this.scheme.set(scheme);
    const root = this.document.documentElement;
    if (scheme === null) root.removeAttribute('data-scheme');
    else root.setAttribute('data-scheme', scheme);
  }

  protected skipToMain(event: Event): void {
    event.preventDefault();
    this.document.getElementById('main')?.focus();
  }
}
