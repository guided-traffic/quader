import { LocationStrategy } from '@angular/common';
import { Component, computed, inject, input, signal } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { NavigationEnd, Router } from '@angular/router';
import { filter, map } from 'rxjs';
import { LegalPageName } from '../api/legal-api';
import { LegalStore } from '../core/legal-store';
import { LegalText } from './legal-text';
import { QuaderDrawer } from './ui/drawer';

/** Where the support note leads: the owner's company, without a parameter that would tell it where the visitor came from. */
export const SUPPORT_URL = 'https://guided-traffic.com';

/** The address of a legal page in the application's routes. */
const PATHS: Record<LegalPageName, string> = { imprint: '/legal/imprint', privacy: '/legal/privacy' };

/**
 * The bar of the imprint and the privacy notice (R-UI-226; the owner, 2026-12-02): the links in one compact rounded bar at the end of
 * the page (`_legal-bar.scss`), and the drawer that a click on a link opens from the right with the page's text
 * (`<quader-drawer>`: a modal dialog named by its heading, the focus moved in and back to the link, Escape, its close button and a
 * click beside it close it, the page behind does not scroll). The main application's footer and the Bastion's show it; the Bastion
 * projects its "As of" into the bar.
 *
 * A link keeps the page's address as its `href`, so a link opened in a new tab or copied leads to the page (`/legal/…`, which stays for
 * direct links); a plain click opens the drawer instead. The link of the page that is open is marked (`aria-current="page"`). The bar
 * links only the pages that have a text; whether it stands at all is its host's choice.
 *
 * The main application's bar also carries the support note of the owner's company left of the legal links (R-UI-226, `supportNote`):
 * on one line with them where it fits, else on a line of its own above them; the imprint and the privacy notice never part.
 */
@Component({
  selector: 'quader-legal-bar',
  imports: [LegalText, QuaderDrawer],
  template: `
    <div class="legal-bar">
      <div class="legal-bar-line">
        @if (supportNote()) {
          <a class="support-note" [href]="supportUrl" target="_blank" rel="noopener noreferrer"
            ><ng-container i18n="@@legal.support-note">Professional support for Quader: guided-traffic.com</ng-container
            ><span class="visually-hidden" i18n="@@pkg.meta.new-tab">(opens in a new tab)</span></a
          >
        }
        @if (!legal.empty()) {
          <nav class="legal-links" i18n-aria-label="@@legal.footer" aria-label="Legal information">
            <ul>
              @if (legal.imprint()) {
                <li>
                  <a
                    [href]="hrefs.imprint"
                    aria-haspopup="dialog"
                    [attr.aria-current]="current() === 'imprint' ? 'page' : null"
                    (click)="show($event, 'imprint')"
                    i18n="@@legal.imprint"
                    >Imprint</a
                  >
                </li>
              }
              @if (legal.privacy()) {
                <li>
                  <a
                    [href]="hrefs.privacy"
                    aria-haspopup="dialog"
                    [attr.aria-current]="current() === 'privacy' ? 'page' : null"
                    (click)="show($event, 'privacy')"
                    i18n="@@legal.privacy"
                    >Privacy notice</a
                  >
                </li>
              }
            </ul>
          </nav>
        }
        <ng-content />
      </div>
    </div>
    <!-- The drawer and the text's renderer stand in a chunk of their own, out of the first page's code: fetched once the page is idle,
         rendered from the first click on a link on. -->
    @defer (when shown() !== null; prefetch on idle) {
      <quader-drawer [(open)]="open" [heading]="heading()" width="min(40rem, 100vw)">
        @if (shown(); as name) {
          <div class="legal-drawer-body">
            <quader-legal-text [name]="name" />
          </div>
        }
      </quader-drawer>
    }
  `,
  styles: `
    @use '../../styles/legal-bar';

    :host {
      display: block;
    }

    .legal-bar {
      @include legal-bar.frame;
    }

    .legal-bar-line {
      @include legal-bar.line;
    }

    ul {
      @include legal-bar.items;
    }

    .support-note {
      @include legal-bar.note;
    }

    .support-note + .legal-links {
      @include legal-bar.after-note;
    }

    /* Above the page's link rule of the content panel and of a bare screen (_shell.scss), which would draw them as links in running text. */
    :host .legal-bar a:not(.btn):not(.tab-link) {
      @include legal-bar.link;
    }

    /* The note is a link of the page's colour, not a muted one (the owner's note, 2026-12-02). */
    :host .legal-bar a.support-note:not(.btn):not(.tab-link) {
      color: var(--quader-link);
    }

    /* The drawer's one scroll (R-UI-215): its head stays, the text below it scrolls while the drawer is open. */
    .legal-drawer-body {
      flex: 1 1 auto;
      min-block-size: 0;
      padding: var(--quader-space-4) var(--quader-space-6) var(--quader-space-6);
      overflow: auto;
      overscroll-behavior: contain;
    }
  `,
})
export class LegalBar {
  protected readonly legal = inject(LegalStore);
  /** The note of the owner's company left of the legal links (R-UI-226): the main application's bar only, never the Bastion's. */
  readonly supportNote = input(false);
  protected readonly supportUrl = SUPPORT_URL;
  private readonly router = inject(Router);
  private readonly location = inject(LocationStrategy);

  protected readonly hrefs: Record<LegalPageName, string> = {
    imprint: this.location.prepareExternalUrl(PATHS.imprint),
    privacy: this.location.prepareExternalUrl(PATHS.privacy),
  };

  private readonly url = toSignal(
    this.router.events.pipe(
      filter((e): e is NavigationEnd => e instanceof NavigationEnd),
      map((e) => e.urlAfterRedirects),
    ),
    { initialValue: this.router.url },
  );
  /** The legal page the address shows, if any. */
  protected readonly current = computed<LegalPageName | null>(() => {
    const path = this.url().split(/[?#]/)[0];
    return path === PATHS.imprint ? 'imprint' : path === PATHS.privacy ? 'privacy' : null;
  });

  /** The page the drawer shows; it stays while the drawer slides out. */
  protected readonly shown = signal<LegalPageName | null>(null);
  protected readonly open = signal(false);
  protected readonly heading = computed(() =>
    this.shown() === 'privacy' ? $localize`:@@legal.privacy:Privacy notice` : $localize`:@@legal.imprint:Imprint`,
  );

  /** A plain click opens the drawer; a click that asks for a new tab or window keeps the browser's way to the page. */
  protected show(event: MouseEvent, name: LegalPageName): void {
    if (event.button !== 0 || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;
    event.preventDefault();
    this.shown.set(name);
    this.open.set(true);
  }
}
