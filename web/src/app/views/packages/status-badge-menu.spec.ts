import { Component } from '@angular/core';
import { describe, expect, it, vi } from 'vitest';
import { Repository, RepositoriesApi } from '../../api/repositories-api';
import { FakeRepositoriesApi } from '../../api/testing/fakes-catalog';
import { NPM_REPOSITORIES } from '../../api/testing/fakes-packages';
import { renderScreen, settle } from '../../testing/screen';
import { StatusBadgeMenu } from './status-badge-menu';

// The panel Badge (api-and-ui.md R-API-087's snippet) at the main installation: offered only for a repository the version's answer
// marks `badge`, naming the Bastion that distributes it with its web interface on, and reading nothing with the page. Rendered in the test DOM, about a second.

const PUBLIC = { artifacts: 'public', wiki: 'public' } as const;

/** The first Bastion serves clients only: its web interface is off, so no snippet names it. */
const BASTIONS = [
  { name: 'builds', addresses: ['https://builds.example.com'], disabled: false, webInterface: false },
  { name: 'partners', addresses: ['https://packages.example.com'], disabled: false, webInterface: true },
];

@Component({
  imports: [StatusBadgeMenu],
  template: `<quader-status-badge-menu format="npm" name="@team-a/ui" [repositories]="holders" />`,
})
class OnePublic {
  readonly holders = [
    { key: 'web/npm-remote', badge: false },
    { key: 'web/npm-local', badge: true },
  ];
}

@Component({
  imports: [StatusBadgeMenu],
  template: `<quader-status-badge-menu format="npm" name="@team-a/ui" version="1.4.0" [repositories]="holders" />`,
})
class NonePublic {
  readonly holders = [{ key: 'web/npm-remote', badge: false }];
}

async function render<T>(host: new () => T) {
  let reads: { readonly mock: { readonly calls: unknown[][] } } | null = null;
  const r = await renderScreen(host, {
    setup: (get) => {
      const repos = get(RepositoriesApi) as FakeRepositoriesApi;
      reads = vi.spyOn(repos, 'get');
      repos.repositories = NPM_REPOSITORIES.map(
        (x): Repository =>
          x.key === 'npm-local'
            ? { ...x, visibility: PUBLIC, bastions: BASTIONS }
            : { ...x, visibility: { artifacts: 'private', wiki: 'private' } },
      );
    },
  });
  document.body.appendChild(r.root);
  await settle(r.fixture);
  await settle(r.fixture);
  return { ...r, reads: reads! };
}

describe('the panel Badge (R-API-087)', () => {
  it("offers the marked repository's badges with the Bastion's host in the snippet, read with the page", async () => {
    const r = await render(OnePublic);
    const trigger = r.root.querySelector<HTMLButtonElement>('quader-status-badge-menu button')!;
    expect(trigger.textContent).toContain('Badge');
    // The one read of the chosen repository, before the panel opens (R-UI-217's exception); the unmarked one is never asked.
    expect(r.reads.mock.calls.map((c) => c[0])).toEqual(['web/npm-local']);
    trigger.click();
    await settle(r.fixture);
    await settle(r.fixture);
    expect(r.reads.mock.calls.map((c) => c[0])).toEqual(['web/npm-local']);
    const panel = document.getElementById(trigger.getAttribute('aria-controls')!)!;
    const previews = [...panel.querySelectorAll<HTMLImageElement>('img.badge-preview')].map((i) => i.getAttribute('src'));
    expect(previews.slice(0, 3)).toEqual([
      '/api/v1/projects/web/repositories/npm-local/badges/vulnerabilities.svg?package=@team-a/ui',
      '/api/v1/projects/web/repositories/npm-local/badges/malware.svg?package=@team-a/ui',
      '/api/v1/projects/web/repositories/npm-local/badges/signature.svg?package=@team-a/ui',
    ]);
    const fields = [...panel.querySelectorAll<HTMLInputElement>('input.address-field-input')].map((i) => i.value);
    expect(fields[0]).toBe(
      '[![Vulnerabilities of @team-a/ui](https://packages.example.com/ui/data/v1/projects/web/repositories/npm-local/badges/vulnerabilities.svg' +
        '?package=@team-a/ui)](https://packages.example.com/ui/projects/web/packages/npm/@team-a/ui)',
    );
    expect(fields.some((f) => f.startsWith('<a href="https://packages.example.com/'))).toBe(true);
    // One public repository: no choice of the repository, and one host that answers a badge: no choice of the host.
    expect(panel.querySelector('select')).toBeNull();
    panel.remove();
  });

  it('is absent, and asks nothing, where the answer marks no repository', async () => {
    const r = await render(NonePublic);
    expect(r.root.querySelector('quader-status-badge-menu button')).toBeNull();
    expect(r.reads.mock.calls).toEqual([]);
  });
});
