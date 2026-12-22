import { DOCUMENT } from '@angular/common';
import { Injectable, LOCALE_ID, inject } from '@angular/core';
import { Router } from '@angular/router';
import { BrowserNavigation } from '../../app/core/browser-navigation';

/** A language the Bastion serves: its code, which is its build's address `/ui/<code>/`, and its name in its own words. */
export interface Language {
  readonly code: string;
  readonly name: string;
}

/** The meta element of every page that lists the served languages (bastion.md R-BAS-121, `page.LocalesMeta`). */
const LOCALES_META = 'meta[name="quader-locales"]';

/** A language's name in its own words, as the browser knows it ("Deutsch"), with a capital as it stands alone in a list. */
function nameOf(code: string): string {
  const name = new Intl.DisplayNames([code], { type: 'language' }).of(code) ?? code;
  return name.charAt(0).toLocaleUpperCase(code) + name.slice(1);
}

/**
 * The languages of the Bastion's pages (R-UI-227): the ones the server lists in the page, never a list of the application's own, so a
 * language more needs no change here (Q-UI-2597). A page without the list (the dev server's) knows the language of its build alone.
 */
@Injectable({ providedIn: 'root' })
export class BastionLanguages {
  private readonly router = inject(Router);
  private readonly navigation = inject(BrowserNavigation);

  readonly current: Language;
  readonly all: readonly Language[];

  constructor() {
    const build = inject(LOCALE_ID);
    const listed = inject(DOCUMENT).querySelector<HTMLMetaElement>(LOCALES_META)?.content.split(' ') ?? [];
    // The build of the source language can name itself with a region ("en-US").
    const code = listed.includes(build) ? build : build.split('-')[0]!;
    this.all = (listed.includes(code) ? listed : [code]).map((l) => ({ code: l, name: nameOf(l) }));
    this.current = this.all.find((l) => l.code === code)!;
  }

  /** Opens the same address in another language's build. */
  open(code: string): void {
    if (code !== this.current.code) this.navigation.assign(`/ui/${code}${this.router.url}`);
  }
}
