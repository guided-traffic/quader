import type { operations } from '../api/generated/schema';
import { AGENT_FORMS, AGENT_VIEWS, AgentFormId, AgentView } from './agent-registry.generated';

export { AGENT_FORMS, AGENT_VIEWS };
export type { AgentFormId, AgentView };

/** An operation of the API (api/openapi.yaml), by its operationId. */
export type OperationId = keyof operations;

/**
 * What a form or dialog names in its marker `data-agent-form` (R-AGENT-010): the operation it submits, the id of its form in the
 * assistant's registry, or `none` for one that submits nothing to the API (a search, a filter, a message).
 */
export type AgentFormMarker = OperationId | 'none';

/** A view the URL shows: its route as the registry writes it, and the parameters the URL fills in. */
export interface AgentViewMatch {
  readonly route: string;
  readonly params: Readonly<Record<string, string>>;
}

interface Pattern {
  readonly view: AgentView;
  readonly re: RegExp;
  /** The literal characters of the route; the more, the more specific. */
  readonly weight: number;
}

/** `{name}` is one segment, `{name…}` one or more; the rest is literal. */
function pattern(view: AgentView): Pattern {
  let re = '';
  let weight = 0;
  for (const part of view.route.split(/(\{[^}]+\})/)) {
    if (part.startsWith('{')) {
      re += part.endsWith('…}') ? '(.+?)' : '([^/]+)';
    } else {
      re += part.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
      weight += part.length;
    }
  }
  return { view, re: new RegExp(`^${re}$`), weight };
}

const PATTERNS: readonly Pattern[] = AGENT_VIEWS.map(pattern).sort((a, b) => b.weight - a.weight);

/**
 * The registry's view of a path of the router (`/projects/web/repositories/npm-local`), without query and fragment; null for a path
 * no route of the registry matches (the page Not found). The most specific route wins.
 */
export function viewOf(path: string): AgentViewMatch | null {
  const bare = path.split(/[?#]/)[0] ?? '';
  for (const p of PATTERNS) {
    const m = p.re.exec(bare);
    if (!m) continue;
    const params: Record<string, string> = {};
    p.view.params.forEach((name, i) => {
      params[name] = decodeURIComponent(m[i + 1] ?? '');
    });
    return { route: p.view.route, params };
  }
  return null;
}

/**
 * The path of a registry route with its parameters filled in, each encoded as one segment, a `{name…}` parameter segment by
 * segment; null for a route the registry does not hold or a parameter that is missing or empty. The `ui_navigate` action of the
 * assistant (R-AGENT-011) leads there.
 */
export function pathOf(route: string, params: Readonly<Record<string, string>>): string | null {
  const view = AGENT_VIEWS.find((v) => v.route === route);
  if (!view) return null;
  let missing = false;
  const path = route.replace(/\{([^}]+)\}/g, (_, raw: string) => {
    const name = raw.replace(/…$/, '');
    const value = params[name];
    if (!value) {
      missing = true;
      return '';
    }
    return raw.endsWith('…') ? value.split('/').map(encodeURIComponent).join('/') : encodeURIComponent(value);
  });
  return missing ? null : path;
}

/**
 * The completeness of the registry's views (R-AGENT-010): the routes of the router (as the route table writes them) that have no
 * entry, and the entries that are no route of the router.
 */
export function viewGaps(routerRoutes: Iterable<string>): { readonly missing: string[]; readonly stale: string[] } {
  const router = new Set(routerRoutes);
  const registry = new Set(AGENT_VIEWS.map((v) => v.route));
  return {
    missing: [...router].filter((r) => !registry.has(r)).sort(),
    stale: [...registry].filter((r) => !router.has(r)).sort(),
  };
}

/** The forms and dialogs on a page, by their markers: the ids of the registry's forms they submit (the view a turn carries). */
export function formsOn(root: ParentNode): AgentFormId[] {
  const known = new Set<string>(AGENT_FORMS);
  const out = new Set<AgentFormId>();
  for (const el of Array.from(root.querySelectorAll('[data-agent-form]'))) {
    for (const id of (el.getAttribute('data-agent-form') ?? '').split(/\s+/)) {
      if (known.has(id)) out.add(id as AgentFormId);
    }
  }
  return [...out].sort();
}
