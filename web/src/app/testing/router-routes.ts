import { Route, Routes, UrlMatcher } from '@angular/router';
import {
  allNamespacesMatcher,
  namespaceMatcher,
  packageMatcher,
  versionMatcher,
  versionsMatcher,
} from '../features/packages/packages.routes';
import { filesMatcher } from '../features/repositories/files-matchers';
import { advisoryMatcher } from '../features/vulnerabilities/vulnerabilities.routes';

/** The route matchers of the router as the table of R-UI-003 writes the segments they capture. */
const MATCHERS = new Map<UrlMatcher, string>([
  [filesMatcher, 'files/{path…}'],
  [packageMatcher, '{format}/{name…}'],
  [versionMatcher, '{format}/{name…}@{version}'],
  [versionsMatcher, '{format}/{name…}/-/versions'],
  [namespaceMatcher, '-/namespaces/{format}/{name…}'],
  [allNamespacesMatcher, '{format}/{name…}'],
  [advisoryMatcher, 'advisories/{ecosystem}/{id}'],
]);

/**
 * Every route of the router that opens a page, written as the table writes it (`:name` is `{name}`): a route with a component, a
 * redirect, or a guard that decides where a full path leads (`/`, `/admin`). The lazy areas are loaded; the not-found route is left
 * out, the table's "anything else".
 */
export async function routerRoutes(rs: Routes, prefix: string, out: Set<string>): Promise<void> {
  for (const r of rs) {
    let segment: string;
    if (r.matcher) {
      const written = MATCHERS.get(r.matcher);
      if (written === undefined) throw new Error(`a route matcher below ${prefix || '/'} that router-routes.ts does not know`);
      segment = written;
    } else {
      segment = (r.path ?? '')
        .split('/')
        .map((s) => (s.startsWith(':') ? `{${s.slice(1)}}` : s))
        .join('/');
    }
    if (segment === '**') continue;
    const path = segment === '' ? prefix : `${prefix}/${segment}`;
    const page =
      r.loadComponent !== undefined ||
      r.component !== undefined ||
      r.redirectTo !== undefined ||
      (r.pathMatch === 'full' && (r.canActivate?.length ?? 0) > 0);
    if (page) out.add(path || '/');
    if (r.children) await routerRoutes(r.children, path, out);
    if (r.loadChildren) await routerRoutes((await (r as Required<Pick<Route, 'loadChildren'>>).loadChildren()) as Routes, path, out);
  }
}

