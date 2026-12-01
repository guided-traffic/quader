import { Component } from '@angular/core';
import { describe, expect, it } from 'vitest';
import { Repository, RepositoriesApi } from '../../api/repositories-api';
import { FakeRepositoriesApi } from '../../api/testing/fakes-catalog';
import { NPM_REPOSITORIES } from '../../api/testing/fakes-packages';
import { renderScreen, settle } from '../../testing/screen';
import { StatusBadgeMenu } from './status-badge-menu';

// The panel Badge (api-and-ui.md R-API-087's snippet) at the main installation: offered only for a public repository, naming the
// Bastion that distributes it. Rendered in the test DOM, about a second.

const PUBLIC = { artifacts: 'public', wiki: 'public' } as const;

@Component({
  imports: [StatusBadgeMenu],
  template: `<quader-status-badge-menu format="npm" name="@team-a/ui" [repositories]="['web/npm-remote', 'web/npm-local']" />`,
})
class OnePublic {}

@Component({
  imports: [StatusBadgeMenu],
  template: `<quader-status-badge-menu format="npm" name="@team-a/ui" version="1.4.0" [repositories]="['web/npm-remote']" />`,
})
class NonePublic {}

async function render<T>(host: new () => T) {
  const r = await renderScreen(host, {
    setup: (get) => {
      const repos = get(RepositoriesApi) as FakeRepositoriesApi;
      repos.repositories = NPM_REPOSITORIES.map(
        (x): Repository =>
          x.key === 'npm-local'
            ? { ...x, visibility: PUBLIC, bastions: [{ name: 'partners', addresses: ['https://packages.example.com'], disabled: false }] }
            : { ...x, visibility: { artifacts: 'private', wiki: 'private' } },
      );
    },
  });
  document.body.appendChild(r.root);
  await settle(r.fixture);
  await settle(r.fixture);
  return r;
}

describe('the panel Badge (R-API-087)', () => {
  it("offers the public repository's badges with the Bastion's host in the snippet", async () => {
    const r = await render(OnePublic);
    const trigger = r.root.querySelector<HTMLButtonElement>('quader-status-badge-menu button')!;
    expect(trigger.textContent).toContain('Badge');
    trigger.click();
    await settle(r.fixture);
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
    // One public repository: no choice of the repository, and one host: no choice of the host.
    expect(panel.querySelector('select')).toBeNull();
    panel.remove();
  });

  it('is absent where no repository that holds the package is public', async () => {
    const r = await render(NonePublic);
    expect(r.root.querySelector('quader-status-badge-menu button')).toBeNull();
  });
});
