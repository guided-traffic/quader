import { DOCUMENT } from '@angular/common';
import { HttpHeaders } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { CanMatchFn, Route, Router, Routes, UrlTree } from '@angular/router';

/** The header that names the build of the web interface on every answer of the management API (R-API-017, R-UI-213). */
export const BUILD_HEADER = 'Quader-Build';

/** The meta element of the document that names the build the window was loaded from (`webui.BuildMeta`). */
const BUILD_META = 'meta[name="quader-build"]';

/**
 * The build the window runs and the build the server serves (R-UI-213). The window's is the one its document was served with: the
 * server writes it into the head of every page; a page without it (the development profile's dev server) knows none, and nothing is
 * compared. The server's is the one the last answer of the management API named: during a rolling upgrade the replicas of both
 * releases answer, so it follows whichever answered last.
 */
@Injectable({ providedIn: 'root' })
export class ServedBuild {
  /** The build of this window; null when its document named none. */
  readonly own: string | null = inject(DOCUMENT).querySelector<HTMLMetaElement>(BUILD_META)?.content || null;
  private served: string | null = null;

  /** Takes the build an answer named, if it named one. */
  note(headers: HttpHeaders): void {
    const build = headers.get(BUILD_HEADER);
    if (build) this.served = build;
  }

  /** The build the server answered with, when it is another than the window runs; else null. */
  other(): string | null {
    return this.own !== null && this.served !== null && this.served !== this.own ? this.served : null;
  }
}

/**
 * Thrown by `followServedBuild` so that the navigation fails into `loadGoneScreen`, which loads its address from the server.
 */
export class ServedBuildChanged extends Error {
  constructor(readonly build: string) {
    super(`The server now serves the build ${build}.`);
    this.name = 'ServedBuildChanged';
  }
}

/** The path of an address without its query and fragment: what names the screen. */
function screenOf(router: Router, url: UrlTree): string {
  return router.serializeUrl(url).replace(/[?#].*$/s, '');
}

/**
 * The guard of every navigation (R-UI-213): once the server answered with another build than the window runs, the next navigation to
 * another screen fails with `ServedBuildChanged`, and the router's handler of a failed navigation (`loadGoneScreen`, Q-UI-1370) loads
 * the address from the server, so the reader arrives where the navigation led, on the build that is served. It never acts without a
 * navigation (no notice, no timed reload): a screen that is open stays as it is until the reader leaves it. A navigation that keeps
 * the screen and changes only its query or fragment (a tab, a filter written into the address while the reader types) is let
 * through, and so is the window's first navigation, which was just loaded from the server. A `canMatch` guard, so that it runs on every
 * navigation and before a screen's script is asked for.
 */
export const followServedBuild: CanMatchFn = () => {
  const other = inject(ServedBuild).other();
  if (other === null) return true;
  const router = inject(Router);
  if (!router.navigated) return true;
  const target = router.currentNavigation()?.extractedUrl;
  if (!target || screenOf(router, target) === screenOf(router, router.parseUrl(router.url))) return true;
  throw new ServedBuildChanged(other);
};

/** The routes with `followServedBuild` first on each of the top level, so that it runs on every navigation. */
export function withServedBuild(routes: Routes): Routes {
  return routes.map((route): Route => ({ ...route, canMatch: [followServedBuild, ...(route.canMatch ?? [])] }));
}
