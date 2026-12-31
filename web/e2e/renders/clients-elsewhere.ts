import { Page, expect } from '@playwright/test';
import type { Schema } from './answer';
import { reloadWith } from './reload';

/** The two answers with a client's addresses: they stand in the snippets, in a guide's sections and in `registryUrl`. */
type Addressed = Schema<'ClientSetup' | 'Guide'>;

const addressed = (url: URL): boolean => /^\/api\/v1\/.*\/(client-setup|guide)$/.test(url.pathname);

/**
 * The answer of an installation whose clients use `name`, a host of its own; `readOnly` where that host has exposure rules, and
 * `personalTokens` whether it takes a token its reader creates.
 */
function at(name: string, readOnly: boolean, personalTokens = true): (body: Addressed) => Addressed {
  return (body) => {
    const own = new URL(body.registryUrl);
    const text = JSON.stringify(body).replaceAll(own.origin, `https://${name}`).replaceAll(own.host, name);
    const moved: Addressed = JSON.parse(text);
    const snippets = readOnly ? moved.snippets.filter((s) => s.tab !== 'publish') : moved.snippets;
    const host = { name, publishLeftOut: snippets.length < moved.snippets.length, personalTokens };
    if (!('sections' in moved) || !readOnly) return { ...moved, snippets, host };
    return { ...moved, snippets, host, sections: moved.sections.filter((s) => s.topic !== 'publish' && s.topic !== 'maintain') };
  };
}

/** The answer where no host can be named. */
function nowhere(body: Addressed): Addressed {
  const none = { registryUrl: '', host: { name: null, publishLeftOut: false, personalTokens: true }, snippets: [] };
  return 'sections' in body ? { ...body, ...none, sections: [] } : { ...body, ...none };
}

type State = 'host' | 'read-only' | 'no-token' | 'nowhere';

/**
 * A page with a client's addresses, opened on a host that serves no packages (R-EP-005, Q-EP-64020): the clients' own host, one with
 * exposure rules where the page offers a publish, one that takes no token a reader creates, then an installation that names none. The
 * profile's quader has one endpoint, which serves every family, so the walk answers the reads as a quader answers whose clients have
 * an endpoint of their own.
 */
export function clientsElsewhere(sentence: string, states: readonly State[]): (page: Page) => AsyncGenerator<string> {
  const changes: Record<State, (body: Addressed) => Addressed> = {
    host: at('packages.example.com', false),
    'read-only': at('partners.example.com:8443', true),
    'no-token': at('packages.example.com', false, false),
    nowhere,
  };
  return async function* (page: Page): AsyncGenerator<string> {
    for (const state of states) {
      await reloadWith<'ClientSetup' | 'Guide'>(page, addressed, changes[state]);
      await expect(page.locator(`main [data-testid="${sentence}"]`).first()).toBeVisible();
      yield state;
    }
  };
}

/** The tab Details of a repository whose files another host serves: the address for downloads by path names it (Q-EP-65420). */
export async function* addressesElsewhere(page: Page): AsyncGenerator<string> {
  await reloadWith<'RepositoryRead'>(
    page,
    (url) => /^\/api\/v1\/projects\/[^/]+\/repositories\/[^/]+$/.test(url.pathname),
    (b) => ({ ...b, addresses: (b.addresses ?? []).map((a) => a.replace(new URL(a).origin, 'https://packages.example.com')) }),
  );
  await expect(page.locator('main .repository-details quader-address-field input')).toHaveValue(/^https:\/\/packages\.example\.com\//);
  yield 'elsewhere';
}
